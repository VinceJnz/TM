package parallelbooking

import (
	"context"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type MembershipPlan struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	AgeGroupID *int   `json:"age_group_id,omitempty" db:"age_group_id"`
}

type MembershipRequest struct {
	PlanID      int    `json:"plan_id"`
	StartsOn    string `json:"starts_on"`
	People      []int  `json:"participant_ids,omitempty"`
	VoucherCode string `json:"voucher_code,omitempty"`
}

var ErrMembershipCoverage = errors.New("membership coverage is unavailable for the selected people or dates")

func (s Store) MembershipPlans(ctx context.Context) ([]MembershipPlan, error) {
	items := []MembershipPlan{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT id,name,kind,age_group_id FROM booking_v2.at_membership_plans ORDER BY lower(name),id LIMIT 100`))
	return items, err
}

func (s Store) PublishMembershipPlan(ctx context.Context, plan MembershipPlan, price InventoryPrice) (MembershipPlan, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return MembershipPlan{}, err
	}
	defer tx.Rollback()
	err = tx.GetContext(ctx, &plan.ID, s.query(`INSERT INTO booking_v2.at_membership_plans(name,kind,age_group_id)
 SELECT $1,$2,$3 WHERE ($3::integer IS NULL OR EXISTS (SELECT 1 FROM et_user_age_groups WHERE id=$3))
 ON CONFLICT DO NOTHING RETURNING id`), plan.Name, plan.Kind, plan.AgeGroupID)
	if err != nil {
		return MembershipPlan{}, err
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_membership_prices(plan_id,effective_on,amount_minor)
 VALUES($1,$2,$3)`), plan.ID, price.EffectiveOn, price.AmountMinor); err != nil {
		return MembershipPlan{}, err
	}
	return plan, tx.Commit()
}

func (s Store) MembershipPrices(ctx context.Context, planID int) ([]InventoryPrice, error) {
	items := []InventoryPrice{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT effective_on::text AS effective_on,amount_minor FROM booking_v2.at_membership_prices
 WHERE plan_id=$1 ORDER BY effective_on DESC LIMIT 100`), planID)
	return items, err
}

func (s Store) PublishMembershipPrice(ctx context.Context, planID int, price InventoryPrice) error {
	var id int
	err := s.DB.GetContext(ctx, &id, s.query(`INSERT INTO booking_v2.at_membership_prices(plan_id,effective_on,amount_minor)
 SELECT id,$2::date,$3 FROM booking_v2.at_membership_plans WHERE id=$1 ON CONFLICT DO NOTHING RETURNING plan_id`),
		planID, price.EffectiveOn, price.AmountMinor)
	if errors.Is(err, ErrUnavailable) {
		return ErrPriceExists
	}
	return err
}

func (s Store) MembershipOrders(ctx context.Context, owner int) ([]Reservation, error) {
	items := []Reservation{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT `+reservationColumns+` FROM booking_v2.at_booking_orders
 WHERE owner_id=$1 AND membership_plan_id IS NOT NULL ORDER BY id DESC LIMIT 100`), owner)
	return items, err
}

func (s Store) IsOwnedOrder(ctx context.Context, id, owner int, membership bool) (bool, error) {
	var exists bool
	err := s.DB.GetContext(ctx, &exists, s.query(`SELECT EXISTS(SELECT 1 FROM booking_v2.at_booking_orders
 WHERE id=$1 AND owner_id=$2 AND (membership_plan_id IS NOT NULL)=$3)`), id, owner, membership)
	return exists, err
}

func (s Store) MembershipPeople(ctx context.Context, owner int, query string) ([]Person, error) {
	items := []Person{}
	err := s.DB.SelectContext(ctx, &items, `SELECT id,name FROM st_users WHERE (id=$1 OR user_account_hidden IS NOT TRUE)
 AND strpos(lower(name),lower($2))>0 ORDER BY lower(name),lower(username),id LIMIT 25`, owner, query)
	return items, err
}

func (s Store) MembershipOrderPeople(ctx context.Context, id, owner int) ([]Person, error) {
	items := []Person{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT u.id,u.name
 FROM booking_v2.at_membership_order_people p JOIN st_users u ON u.id=p.person_id
 JOIN booking_v2.at_booking_orders o ON o.id=p.order_id WHERE o.id=$1 AND o.owner_id=$2 ORDER BY lower(u.name),u.id`), id, owner)
	if err == nil && len(items) == 0 {
		err = ErrUnavailable
	}
	return items, err
}

func (s Store) QuoteMembership(ctx context.Context, owner int, request MembershipRequest) (Reservation, error) {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return Reservation{}, err
	}
	defer tx.Rollback()
	var plan MembershipPlan
	err = tx.GetContext(ctx, &plan, s.query(`SELECT id,name,kind,age_group_id FROM booking_v2.at_membership_plans WHERE id=$1`), request.PlanID)
	if err != nil {
		return Reservation{}, err
	}
	people := request.People
	if len(people) == 0 {
		people = []int{owner}
	}
	if (plan.Kind == "couple" && len(people) != 2) || (plan.Kind == "family" && (len(people) < 2 || len(people) > 8)) ||
		(plan.Kind != "couple" && plan.Kind != "family" && len(people) != 1) {
		return Reservation{}, ErrMembershipCoverage
	}
	var eligible int
	err = tx.GetContext(ctx, &eligible, `SELECT count(*) FROM st_users
 WHERE id=ANY($1::integer[]) AND (id=$2 OR user_account_hidden IS NOT TRUE)
 AND ($3::integer IS NULL OR user_age_group_id=$3)
 AND $4::date >= (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date`, pq.Array(people), owner, plan.AgeGroupID, request.StartsOn)
	if err != nil {
		return Reservation{}, err
	}
	if eligible != len(people) {
		return Reservation{}, ErrMembershipCoverage
	}
	var price int64
	err = tx.GetContext(ctx, &price, s.query(`SELECT amount_minor FROM booking_v2.at_membership_prices WHERE plan_id=$1
 AND effective_on<=$2::date ORDER BY effective_on DESC LIMIT 1`), plan.ID, request.StartsOn)
	if errors.Is(err, ErrUnavailable) {
		return Reservation{}, ErrPriceMissing
	}
	if err != nil {
		return Reservation{}, err
	}
	start, err := time.Parse("2006-01-02", request.StartsOn)
	if err != nil {
		return Reservation{}, ErrMembershipCoverage
	}
	unit, end := "annual", start.AddDate(1, 0, 0).Format("2006-01-02")
	if plan.Kind == "life" {
		unit, end = "lifetime", ""
	}
	item := Reservation{ReservationRequest: ReservationRequest{Arrival: request.StartsOn, Departure: end, Units: 1},
		MembershipPlanID: &plan.ID, OwnerID: owner, InventoryName: plan.Name, VariantName: plan.Kind, ChargingUnit: unit, TotalMinor: price}
	if err = s.applyInventoryVoucher(ctx, tx, &item, request.VoucherCode); err != nil {
		return Reservation{}, err
	}
	err = tx.QueryRowContext(ctx, s.query(`INSERT INTO booking_v2.at_booking_orders
 (owner_id,membership_plan_id,arrival,departure,units,inventory_name,variant_name,charging_unit,total_minor,voucher_id,discount_minor)
 VALUES($1,$2,$3::date,NULLIF($4,'')::date,1,$5,$6,$7,$8,$9,$10) RETURNING id,status,expires_at`),
		owner, plan.ID, item.Arrival, item.Departure, item.InventoryName, item.VariantName, unit, item.TotalMinor, item.VoucherID, item.DiscountMinor).Scan(&item.ID, &item.Status, &item.ExpiresAt)
	if err != nil {
		return Reservation{}, err
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_membership_order_people(order_id,person_id)
 SELECT $1,id FROM unnest($2::integer[]) AS selected(id)`), item.ID, pq.Array(people)); err != nil {
		return Reservation{}, err
	}
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO booking_v2.at_inventory_quote_lines(reservation_id,charge_on,unit_price_minor)
 VALUES($1,$2::date,$3)`), item.ID, item.Arrival, price); err != nil {
		return Reservation{}, err
	}
	if err = s.checkMembershipOrder(ctx, tx, item, false); err != nil {
		return Reservation{}, err
	}
	return item, tx.Commit()
}

func (s Store) checkMembershipOrder(ctx context.Context, tx *sqlx.Tx, item Reservation, lock bool) error {
	if lock {
		var people []int
		if err := tx.SelectContext(ctx, &people, s.query(`SELECT person_id FROM booking_v2.at_membership_order_people
   WHERE order_id=$1 ORDER BY person_id`), item.ID); err != nil {
			return err
		}
		for _, person := range people {
			if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema+":membership", person); err != nil {
				return err
			}
		}
	}
	var invalid bool
	err := tx.GetContext(ctx, &invalid, s.query(`SELECT $2::date < (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date OR EXISTS(
 SELECT 1 FROM booking_v2.at_membership_order_people p JOIN st_users u ON u.id=p.person_id
 JOIN booking_v2.at_membership_plans plan ON plan.id=$4
 WHERE p.order_id=$1 AND plan.age_group_id IS NOT NULL AND u.user_age_group_id IS DISTINCT FROM plan.age_group_id
 ) OR EXISTS(
 SELECT 1 FROM booking_v2.at_membership_order_people selected
 JOIN booking_v2.at_membership_order_people covered ON covered.person_id=selected.person_id
 JOIN booking_v2.at_booking_orders other ON other.id=covered.order_id
 WHERE selected.order_id=$1 AND other.id<>$1 AND other.status IN ('confirmed','pending_payment')
 AND daterange(other.arrival,other.departure,'[)') && daterange($2::date,NULLIF($3,'')::date,'[)'))`),
		item.ID, item.Arrival, item.Departure, item.MembershipPlanID)
	if err != nil {
		return err
	}
	if invalid {
		return ErrMembershipCoverage
	}
	return nil
}
