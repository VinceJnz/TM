package parallelbooking

import "context"

type TripApproval struct {
	ID           int    `json:"id"`
	Booker       string `json:"booker"`
	Participants string `json:"participants"`
	Variant      string `json:"variant"`
}

func (s Store) TripApprovals(ctx context.Context, trip, actor int, anyTrip bool) ([]TripApproval, error) {
	var allowed bool
	err := s.DB.GetContext(ctx, &allowed, s.query(`SELECT EXISTS(SELECT 1 FROM booking_v2.at_trips
 WHERE id=$1 AND leader_approval AND ($3 OR leader_id=$2))`), trip, actor, anyTrip)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrUnavailable
	}
	items := []TripApproval{}
	err = s.DB.SelectContext(ctx, &items, s.query(`SELECT o.id,u.name AS booker,o.variant_name AS variant,
 (SELECT string_agg(pu.name,', ' ORDER BY lower(pu.name),pu.id) FROM booking_v2.at_trip_order_people p
 JOIN st_users pu ON pu.id=p.person_id WHERE p.order_id=o.id) AS participants
 FROM booking_v2.at_booking_orders o JOIN st_users u ON u.id=o.owner_id
 WHERE o.trip_id=$1 AND o.trip_entry AND o.status='awaiting_approval' ORDER BY o.id LIMIT 100`), trip)
	return items, err
}

func (s Store) ReviewTripApproval(ctx context.Context, trip, order, actor int, anyTrip, approve bool) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var item Reservation
	err = tx.GetContext(ctx, &item, s.query(`SELECT `+reservationColumns+` FROM booking_v2.at_booking_orders o
 WHERE id=$1 AND trip_entry AND trip_id=$2 AND status='awaiting_approval' AND EXISTS(
 SELECT 1 FROM booking_v2.at_trips t WHERE t.id=o.trip_id AND t.leader_approval AND ($4 OR t.leader_id=$3)
 AND t.start_date>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date) FOR UPDATE`), order, trip, actor, anyTrip)
	if err != nil {
		return err
	}
	state := "declined"
	if approve {
		state = "draft"
		if item.TotalMinor == 0 {
			if err = s.holdForFulfillment(ctx, tx, item); err != nil {
				return err
			}
			if err = s.takeInventoryVoucher(ctx, tx, item, "redeemed"); err != nil {
				return err
			}
			state = "confirmed"
		}
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_booking_orders SET status=$2,reviewed_by=$3,reviewed_at=CURRENT_TIMESTAMP,
 expires_at=CASE WHEN $2='draft' THEN CURRENT_TIMESTAMP+interval '24 hours' ELSE expires_at END
 WHERE id=$1`), order, state, actor); err != nil {
		return err
	}
	return tx.Commit()
}
