package parallelbooking

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

type TripInventoryLink struct {
	InventoryID int         `json:"inventory_id"`
	Reserve     *Allocation `json:"reserve,omitempty"`
}

func (s Store) checkStockForQuote(ctx context.Context, tx *sqlx.Tx, item *Reservation, variant reservationVariant) error {
	if item.GuestID == nil || variant.Kind != "lodge" {
		return s.checkStock(ctx, tx, *item, variant)
	}
	var allocations []int
	err := tx.SelectContext(ctx, &allocations, s.query(`SELECT id FROM booking_v2.at_lodge_allocations
 WHERE trip_id=$1 AND inventory_id=$2 AND released_at IS NULL AND arrival<=$3::date AND departure>=$4::date
 ORDER BY id`), *item.TripID, item.InventoryID, item.Arrival, item.Departure)
	if err != nil {
		return err
	}
	if len(allocations) == 0 {
		return s.checkStock(ctx, tx, *item, variant)
	}
	for _, id := range allocations {
		item.AllocationID = &id
		err := s.checkStock(ctx, tx, *item, variant)
		if !errors.Is(err, ErrReservationCapacity) {
			return err
		}
	}
	return ErrReservationCapacity
}

type TripInventoryOption struct {
	VariantID   int    `json:"variant_id" db:"variant_id"`
	InventoryID int    `json:"inventory_id" db:"inventory_id"`
	Offering    string `json:"offering"`
	Variant     string `json:"variant"`
	SKU         string `json:"sku"`
	Kind        string `json:"kind"`
	Unit        string `json:"unit"`
	Units       int    `json:"units"`
	TotalMinor  int64  `json:"total_minor" db:"total_minor"`
}

type TripInventoryItem struct {
	Inventory
	Offered bool `json:"offered"`
}

type TripInventoryCatalogue struct {
	Items       []TripInventoryItem `json:"items"`
	Allocations []Allocation        `json:"allocations"`
}

const tripInventoryOptionColumns = `v.id AS variant_id,i.id AS inventory_id,i.name AS offering,v.name AS variant,
 COALESCE(v.sku,'') AS sku,i.kind,v.charging_unit AS unit,i.units`

func (s Store) TripInventoryCatalogue(ctx context.Context, trip, actor int, anyTrip bool) (TripInventoryCatalogue, error) {
	result := TripInventoryCatalogue{Items: []TripInventoryItem{}, Allocations: []Allocation{}}
	var allowed int
	if err := s.DB.GetContext(ctx, &allowed, s.query(`SELECT id FROM booking_v2.at_trips WHERE id=$1 AND ($3 OR leader_id=$2)`), trip, actor, anyTrip); err != nil {
		return result, err
	}
	err := s.DB.SelectContext(ctx, &result.Items, s.query(`SELECT i.id,i.name,i.kind,i.units,i.location,i.retired,link.trip_id IS NOT NULL AS offered
 FROM booking_v2.at_inventory i LEFT JOIN booking_v2.at_trip_inventory link ON link.trip_id=$1 AND link.inventory_id=i.id
 WHERE NOT i.retired OR link.trip_id IS NOT NULL ORDER BY offered DESC,lower(i.name),i.id LIMIT 500`), trip)
	if err != nil {
		return result, err
	}
	err = s.DB.SelectContext(ctx, &result.Allocations, s.query(`SELECT id,inventory_id,trip_id,arrival::text,departure::text,beds,released_at IS NOT NULL AS released
 FROM booking_v2.at_lodge_allocations WHERE trip_id=$1 ORDER BY arrival,id LIMIT 100`), trip)
	return result, err
}

func (s Store) ChangeTripInventory(ctx context.Context, trip, actor int, anyTrip bool, link TripInventoryLink, remove bool) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockTrip(ctx, tx, trip); err != nil {
		return err
	}
	var allowed int
	if err := tx.GetContext(ctx, &allowed, s.query(`SELECT id FROM booking_v2.at_trips WHERE id=$1 AND ($3 OR leader_id=$2)`), trip, actor, anyTrip); err != nil {
		return err
	}
	if remove {
		_, err = tx.ExecContext(ctx, s.query(`DELETE FROM booking_v2.at_trip_inventory WHERE trip_id=$1 AND inventory_id=$2`), trip, link.InventoryID)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := s.lockInventory(ctx, tx, link.InventoryID); err != nil {
		return err
	}
	var kind string
	if err := tx.GetContext(ctx, &kind, s.query(`SELECT kind FROM booking_v2.at_inventory WHERE id=$1 AND NOT retired`), link.InventoryID); err != nil {
		return err
	}
	if link.Reserve != nil {
		if kind != "lodge" {
			return ErrVariantUnavailable
		}
		allocation := *link.Reserve
		allocation.TripID, allocation.InventoryID = trip, link.InventoryID
		if _, err = s.allocateLodge(ctx, tx, allocation); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_inventory(trip_id,inventory_id)
 VALUES($1,$2) ON CONFLICT DO NOTHING`), trip, link.InventoryID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

const confirmedTripParticipant = `EXISTS(SELECT 1 FROM booking_v2.at_trip_attendance a
 WHERE a.trip_id=$1 AND a.user_id=$3 AND ($2=$3 OR a.booker_id=$2)
 AND (a.order_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_booking_orders paid WHERE paid.id=a.order_id AND paid.status='confirmed')))`

type TripInventoryPerson struct {
	Person
	Confirmed bool `json:"confirmed"`
}

func (s Store) TripInventoryPeople(ctx context.Context, trip, actor int) ([]TripInventoryPerson, error) {
	people := []TripInventoryPerson{}
	err := s.DB.SelectContext(ctx, &people, s.query(`SELECT u.id,u.name,
 (a.trip_id IS NOT NULL AND (a.order_id IS NULL OR paid.status='confirmed')) AS confirmed
 FROM st_users u LEFT JOIN booking_v2.at_trip_attendance a ON a.user_id=u.id AND a.trip_id=$1 AND (a.booker_id=$2 OR u.id=$2)
 LEFT JOIN booking_v2.at_booking_orders paid ON paid.id=a.order_id
 WHERE u.id=$2 OR a.trip_id IS NOT NULL ORDER BY (u.id=$2) DESC,lower(u.name),u.id LIMIT 100`), trip, actor)
	return people, err
}

func (s Store) TripInventoryOptions(ctx context.Context, trip, actor, guest int, arrival, departure string) ([]TripInventoryOption, error) {
	options := []TripInventoryOption{}
	err := s.DB.SelectContext(ctx, &options, s.query(`SELECT `+tripInventoryOptionColumns+`,rates.total_minor
 FROM booking_v2.at_trip_inventory link JOIN booking_v2.at_trips t ON t.id=link.trip_id
 JOIN booking_v2.at_inventory i ON i.id=link.inventory_id JOIN booking_v2.at_inventory_variants v ON v.inventory_id=i.id
 JOIN st_users u ON u.id=$3 LEFT JOIN et_member_status m ON m.id=u.member_status_id
 CROSS JOIN LATERAL (SELECT sum(price)::bigint AS total_minor FROM (`+inventoryChargePrices+`) charges
 HAVING count(*)>0 AND count(price)=count(*)) rates
 WHERE t.id=$1 AND NOT v.retired AND NOT i.retired AND $4::date>=GREATEST(t.start_date,`+nzToday+`)
 AND $5::date<=CASE WHEN i.kind='equipment' THEN t.end_date+1 ELSE t.end_date END
 AND (`+confirmedTripParticipant+` OR (t.published AND t.start_date>=`+nzToday+` AND ($2=$3 OR u.user_account_hidden IS NOT TRUE)))
 AND `+inventoryProfileEligible+` ORDER BY lower(i.name),lower(v.name),v.id LIMIT 100`), trip, actor, guest, arrival, departure)
	return options, err
}

func (s Store) validateTripInventoryReservation(ctx context.Context, tx *sqlx.Tx, owner int, item ReservationRequest) error {
	var allowed int
	return tx.GetContext(ctx, &allowed, s.query(`SELECT link.inventory_id
 FROM booking_v2.at_trip_inventory link JOIN booking_v2.at_trips t ON t.id=link.trip_id
 JOIN booking_v2.at_inventory i ON i.id=link.inventory_id
 WHERE t.id=$1 AND i.id=$6 AND `+confirmedTripParticipant+`
 AND $4::date>=t.start_date AND $5::date<=CASE WHEN i.kind='equipment' THEN t.end_date+1 ELSE t.end_date END`),
		*item.TripID, owner, *item.GuestID, item.Arrival, item.Departure, item.InventoryID)
}

type TripInventorySelection struct {
	GuestID     int    `json:"guest_id" db:"guest_id"`
	GuestName   string `json:"guest_name,omitempty" db:"guest_name"`
	InventoryID int    `json:"inventory_id" db:"inventory_id"`
	VariantID   int    `json:"variant_id" db:"variant_id"`
	Offering    string `json:"offering,omitempty"`
	Variant     string `json:"variant,omitempty"`
	SKU         string `json:"sku,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Arrival     string `json:"arrival"`
	Departure   string `json:"departure"`
	Units       int    `json:"units"`
	TotalMinor  int64  `json:"total_minor" db:"total_minor"`
}

func (s Store) TripInventorySelections(ctx context.Context, trip, booker int) ([]TripInventorySelection, error) {
	items := []TripInventorySelection{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT choice.guest_id,u.name AS guest_name,choice.inventory_id,choice.variant_id,
 i.name AS offering,v.name AS variant,COALESCE(v.sku,'') AS sku,i.kind,choice.arrival::text,choice.departure::text,choice.units,choice.preview_minor AS total_minor
 FROM booking_v2.at_trip_inventory_selections choice JOIN st_users u ON u.id=choice.guest_id
 JOIN booking_v2.at_inventory i ON i.id=choice.inventory_id JOIN booking_v2.at_inventory_variants v ON v.id=choice.variant_id
 WHERE choice.trip_id=$1 AND choice.booker_id=$2 ORDER BY lower(u.name),lower(i.name),choice.arrival,choice.variant_id LIMIT 100`), trip, booker)
	return items, err
}

func (s Store) SaveTripInventorySelection(ctx context.Context, trip, booker int, in TripInventorySelection, remove bool) error {
	if remove {
		_, err := s.DB.ExecContext(ctx, s.query(`DELETE FROM booking_v2.at_trip_inventory_selections
 WHERE trip_id=$1 AND booker_id=$2 AND guest_id=$3 AND inventory_id=$4 AND arrival=$5 AND departure=$6 AND variant_id=$7`),
			trip, booker, in.GuestID, in.InventoryID, in.Arrival, in.Departure, in.VariantID)
		return err
	}
	options, err := s.TripInventoryOptions(ctx, trip, booker, in.GuestID, in.Arrival, in.Departure)
	if err != nil {
		return err
	}
	for _, option := range options {
		if option.VariantID == in.VariantID && option.InventoryID == in.InventoryID && in.Units <= option.Units && (option.Kind != "lodge" || in.Units == 1) {
			_, err := s.DB.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_trip_inventory_selections
 (trip_id,booker_id,guest_id,inventory_id,arrival,departure,variant_id,units,preview_minor) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
 ON CONFLICT(trip_id,booker_id,guest_id,inventory_id,arrival,departure) DO UPDATE
 SET variant_id=EXCLUDED.variant_id,units=EXCLUDED.units,preview_minor=EXCLUDED.preview_minor`),
				trip, booker, in.GuestID, in.InventoryID, in.Arrival, in.Departure, in.VariantID, in.Units, option.TotalMinor)
			return err
		}
	}
	return ErrUnavailable
}
