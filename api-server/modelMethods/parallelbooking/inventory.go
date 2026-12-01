package parallelbooking

import (
	"context"
	"errors"
)

type Inventory struct {
	ID    int    `json:"id"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Units int    `json:"units"`
}

var ErrInventoryName = errors.New("inventory name already in use")

func (s Store) ListInventory(ctx context.Context) ([]Inventory, error) {
	items := []Inventory{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT id,kind,name,units FROM booking_v2.at_inventory
     ORDER BY kind,lower(name),id LIMIT 100`))
	return items, err
}

func (s Store) RegisterInventory(ctx context.Context, in Inventory) (Inventory, error) {
	err := s.DB.GetContext(ctx, &in, s.query(`INSERT INTO booking_v2.at_inventory(kind,name,units)
     VALUES ($1,$2,$3) ON CONFLICT DO NOTHING RETURNING id,kind,name,units`), in.Kind, in.Name, in.Units)
	if errors.Is(err, ErrUnavailable) {
		return Inventory{}, ErrInventoryName
	}
	return in, err
}

type Allocation struct {
	Released    bool   `json:"released" db:"released"`
	ID          int    `json:"id"`
	InventoryID int    `json:"inventory_id" db:"inventory_id"`
	TripID      int    `json:"trip_id" db:"trip_id"`
	TripTitle   string `json:"trip_title,omitempty" db:"trip_title"`
	Arrival     string `json:"arrival"`
	Departure   string `json:"departure"`
	Beds        int    `json:"beds"`
}

var ErrLodgeCapacity = errors.New("insufficient lodge beds")
var ErrAllocationDates = errors.New("allocation must fall within the trip dates")

func (s Store) LodgeAllocations(ctx context.Context, inventoryID int) ([]Allocation, error) {
	items := []Allocation{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT a.id,a.inventory_id,a.trip_id,t.title AS trip_title,a.arrival::text AS arrival,a.departure::text AS departure,a.beds,a.released_at IS NOT NULL AS released
 FROM booking_v2.at_lodge_allocations a JOIN booking_v2.at_trips t ON t.id=a.trip_id WHERE a.inventory_id=$1 ORDER BY a.arrival,a.id LIMIT 100`), inventoryID)
	return items, err
}

func (s Store) AllocateLodge(ctx context.Context, in Allocation) (Allocation, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return Allocation{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema+":inventory", in.InventoryID); err != nil {
		return Allocation{}, err
	}
	var capacity int
	err = tx.GetContext(ctx, &capacity, s.query(`SELECT units FROM booking_v2.at_inventory WHERE id=$1 AND kind='lodge'`), in.InventoryID)
	if err != nil {
		return Allocation{}, err
	}
	var valid bool
	err = tx.GetContext(ctx, &valid, s.query(`SELECT EXISTS(SELECT 1 FROM booking_v2.at_trips
 WHERE id=$1 AND $2::date>=start_date AND $3::date<=end_date AND $2::date>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date)`), in.TripID, in.Arrival, in.Departure)
	if err != nil {
		return Allocation{}, err
	}
	if !valid {
		return Allocation{}, ErrAllocationDates
	}
	var maximum int
	err = tx.GetContext(ctx, &maximum, s.query(`SELECT COALESCE(max(allocated),0) FROM (
 SELECT (SELECT COALESCE(sum(a.beds),0) FROM booking_v2.at_lodge_allocations a
 WHERE a.inventory_id=$1 AND a.released_at IS NULL AND a.arrival<=($2::date+night.day_index) AND a.departure>($2::date+night.day_index)) + (SELECT COALESCE(sum(r.units),0) FROM booking_v2.at_inventory_reservations r
 WHERE r.inventory_id=$1 AND (r.allocation_id IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_lodge_allocations closed WHERE closed.id=r.allocation_id AND closed.released_at IS NOT NULL)) AND r.arrival<=($2::date+night.day_index)
 AND r.departure>($2::date+night.day_index) AND r.status IN ('confirmed','pending_payment')) AS allocated
 FROM generate_series(0,$3::date-$2::date-1) AS night(day_index)
 ) usage`), in.InventoryID, in.Arrival, in.Departure)
	if err != nil {
		return Allocation{}, err
	}
	if maximum+in.Beds > capacity {
		return Allocation{}, ErrLodgeCapacity
	}
	err = tx.GetContext(ctx, &in.ID, s.query(`INSERT INTO booking_v2.at_lodge_allocations(inventory_id,trip_id,arrival,departure,beds)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING id`), in.InventoryID, in.TripID, in.Arrival, in.Departure, in.Beds)
	if errors.Is(err, ErrUnavailable) {
		return Allocation{}, ErrLodgeCapacity
	}
	if err != nil {
		return Allocation{}, err
	}
	return in, tx.Commit()
}

func (s Store) ReleaseLodgeAllocation(ctx context.Context, inventoryID, allocationID int) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema+":inventory", inventoryID); err != nil {
		return err
	}
	var id int
	if err = tx.GetContext(ctx, &id, s.query(`UPDATE booking_v2.at_lodge_allocations
 SET released_at=COALESCE(released_at,CURRENT_TIMESTAMP) WHERE id=$1 AND inventory_id=$2 RETURNING id`), allocationID, inventoryID); err != nil {
		return err
	}
	return tx.Commit()
}
