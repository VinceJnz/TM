package migrations

import (
	"context"
	"testing"

	"api-server/v2/internal/testdb"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/lib/pq"
)

func TestTM2EventProductReservationExcludesDirectAndOtherEvents(t *testing.T) {
	db := testdb.Open(t, "")
	if err := ApplyFresh(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var namespace string
	if err := db.Get(&namespace, tm2cycles.NamespaceQuery); err != nil {
		t.Fatal(err)
	}
	ns := pq.QuoteIdentifier(namespace)
	if _, err := db.Exec(`
		INSERT INTO st_users (id, name, username, email) VALUES (51, 'Test leader', 'test-leader', 'leader@example.test');
		INSERT INTO ` + ns + `.at_tm2_events (name, leader_user_id, committee_group_id, time_zone,
		    starts_at, ends_at, booking_opens_at, booking_closes_at, cancellation_cutoff_at)
		VALUES
		    ('First event', 51, 2, 'Pacific/Auckland', '2026-12-04 12:00+13', '2026-12-06 12:00+13', '2026-10-01', '2026-11-25', '2026-11-25'),
		    ('Conflicting event', 51, 2, 'Pacific/Auckland', '2026-12-05 12:00+13', '2026-12-07 12:00+13', '2026-10-01', '2026-11-25', '2026-11-25'),
		    ('Adjacent event', 51, 2, 'Pacific/Auckland', '2026-12-06 12:00+13', '2026-12-08 12:00+13', '2026-10-01', '2026-11-25', '2026-11-25');
		INSERT INTO ` + ns + `.at_tm2_products (name, state) VALUES ('Synthetic lodge', 'published');
		INSERT INTO ` + ns + `.at_tm2_stock_pools (product_id, name, stock_unit, quantity) VALUES (1, 'Beds', 'bed_night', 30);
		INSERT INTO ` + ns + `.at_tm2_variants (product_id, stock_pool_id, name, price_minor, currency, charge_unit, stock_code)
		VALUES (1, 1, 'Adult', 6000, 'NZD', 'night', 'ADULT'), (1, 1, 'Youth', 3000, 'NZD', 'night', 'YOUTH');
		INSERT INTO ` + ns + `.at_tm2_bookings (owner_user_id, start_date, end_date, state)
		VALUES (51, '2026-12-05', '2026-12-06', 'confirmed');
		INSERT INTO ` + ns + `.at_tm2_booking_lines (booking_id, product_id, variant_id, stock_pool_id, start_date, end_date,
		    quantity, charge_unit, charged_units, unit_price_minor, currency)
		VALUES (1, 1, 2, 1, '2026-12-05', '2026-12-06', 1, 'night', 1, 3000, 'NZD');`); err != nil {
		t.Fatal(err)
	}
	reserve := "SELECT " + ns + ".reserve_event_product($1, 1, $2::bigint[], true)"
	var count int
	err := db.Get(&count, reserve, 1, pq.Array([]int64{1}))
	if pg, ok := err.(*pq.Error); !ok || pg.Constraint != "tm2_event_product_direct_booking_conflict" {
		t.Fatalf("expected direct-booking conflict across variants, got %v", err)
	}
	if _, err := db.Exec("UPDATE " + ns + ".at_tm2_bookings SET state = 'cancelled' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&count, reserve, 1, pq.Array([]int64{1})); err != nil || count != 2 {
		t.Fatalf("wanted two reserved nights, got %d: %v", count, err)
	}
	err = db.Get(&count, reserve, 2, pq.Array([]int64{2}))
	if pg, ok := err.(*pq.Error); !ok || pg.Code != "23505" {
		t.Fatalf("expected overlap across event variants, got %v", err)
	}
	if err := db.Get(&count, "SELECT count(*) FROM "+ns+".at_tm2_event_products WHERE event_id = 2"); err != nil || count != 0 {
		t.Fatalf("conflicting assignment left rows behind: %d, %v", count, err)
	}
	if err := db.Get(&count, reserve, 3, pq.Array([]int64{2})); err != nil || count != 2 {
		t.Fatalf("adjacent event should reserve two nights, got %d: %v", count, err)
	}
}
