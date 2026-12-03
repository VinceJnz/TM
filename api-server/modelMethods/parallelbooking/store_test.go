package parallelbooking

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/modelMethods/paymentLedger"
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestFreeTripAttendance(t *testing.T) {
	db := testdb.Open(t, "")
	ctx := context.Background()
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, date, endDate string
	if err := db.Get(&schema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT (today+1)::text,(today+3)::text FROM (SELECT (CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date AS today) days`).Scan(&date, &endDate); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES
 (100,'Guide','guide','guide@example.test'),(101,'Hiker','hiker','hiker@example.test'),
 (102,'Other member','other','other@example.test')`); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db, Schema: bookingschema.Name(schema)}
	id, err := s.Create(ctx, "Multi-day hike", date, endDate, "Bring suitable boots", 100)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Join(ctx, id, 101); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Cancel(ctx, id, 102); err != nil {
		t.Fatal(err)
	}
	trips, err := s.List(ctx, 101)
	if err != nil || len(trips) != 1 || !trips[0].Joined || trips[0].Date != date || trips[0].EndDate != endDate || trips[0].Requirements != "Bring suitable boots" {
		t.Fatalf("trips=%+v, error=%v", trips, err)
	}
	other, err := s.List(ctx, 102)
	if err != nil || len(other) != 1 || other[0].Joined {
		t.Fatalf("other trips=%+v, error=%v", other, err)
	}
	if _, err := s.Roster(ctx, id, 102, false); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unassigned leader roster error=%v", err)
	}
	names, err := s.Roster(ctx, id, 100, false)
	if err != nil || len(names) != 1 || names[0] != "Hiker" {
		t.Fatalf("roster=%v, error=%v", names, err)
	}
	if err := s.Join(ctx, id, 102, 100, 101); !errors.Is(err, ErrParticipants) {
		t.Fatalf("expected conflicting participant, got %v", err)
	}
	names, err = s.Roster(ctx, id, 100, false)
	if err != nil || len(names) != 1 {
		t.Fatalf("conflicting group was partially booked: %v, %v", names, err)
	}
	if err := s.Join(ctx, id, 102, 100, 102); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(ctx, id, 100); err != nil {
		t.Fatal(err)
	}
	names, err = s.Roster(ctx, id, 100, false)
	if err != nil || len(names) != 3 {
		t.Fatalf("another member removed an attendee: %v, %v", names, err)
	}
	if err := s.Cancel(ctx, id, 102); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(ctx, id, 101); err != nil {
		t.Fatal(err)
	}
	names, err = s.Roster(ctx, id, 100, false)
	if err != nil || len(names) != 0 {
		t.Fatalf("roster after cancellation=%v, error=%v", names, err)
	}
	limit := 1
	limited, err := s.Publish(ctx, "Limited trip", date, endDate, "Bring boots", 100, &limit, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, limited, 101, false, 101); !errors.Is(err, ErrAcknowledgement) {
		t.Fatalf("missing acknowledgement: %v", err)
	}
	if err := s.Confirm(ctx, limited, 101, true, 101); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, limited, 102, true, 102); !errors.Is(err, ErrTripFull) {
		t.Fatalf("trip capacity: %v", err)
	}
	names, err = s.Roster(ctx, limited, 100, false)
	if err != nil || len(names) != 1 {
		t.Fatalf("roster exceeded capacity: %v, %v", names, err)
	}
	lodge, err := s.RegisterInventory(ctx, Inventory{Kind: "lodge", Name: "Club lodge", Units: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterInventory(ctx, Inventory{Kind: "lodge", Name: "CLUB LODGE", Units: 4}); !errors.Is(err, ErrInventoryName) {
		t.Fatalf("inventory name uniqueness: %v", err)
	}
	first := Allocation{InventoryID: lodge.ID, TripID: id, Arrival: date, Departure: endDate, Beds: 3}
	if _, err := s.AllocateLodge(ctx, first); err != nil {
		t.Fatal(err)
	}
	overlap := Allocation{InventoryID: lodge.ID, TripID: limited, Arrival: date, Departure: endDate, Beds: 2}
	if _, err := s.AllocateLodge(ctx, overlap); !errors.Is(err, ErrLodgeCapacity) {
		t.Fatalf("overlapping allocation: %v", err)
	}
	overlap.Beds = 1
	if _, err := s.AllocateLodge(ctx, overlap); err != nil {
		t.Fatal(err)
	}
	allocations, err := s.LodgeAllocations(ctx, lodge.ID)
	if err != nil || len(allocations) != 2 {
		t.Fatalf("lodge allocations: %v, %v", allocations, err)
	}
	if _, err := s.RegisterInventoryVariant(ctx, lodge.ID, InventoryVariant{Name: "Weekly", ChargingUnit: "week"}); !errors.Is(err, ErrVariantUnavailable) {
		t.Fatalf("invalid lodge charging unit: %v", err)
	}
	variant, err := s.RegisterInventoryVariant(ctx, lodge.ID, InventoryVariant{Name: "Member night", ChargingUnit: "night", MemberOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	price := InventoryPrice{EffectiveOn: date, AmountMinor: 2599}
	if err := s.PublishInventoryPrice(ctx, lodge.ID, variant.ID, price); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishInventoryPrice(ctx, lodge.ID, variant.ID, price); !errors.Is(err, ErrPriceExists) {
		t.Fatalf("duplicate price: %v", err)
	}
	prices, err := s.InventoryPrices(ctx, lodge.ID, variant.ID)
	if err != nil || len(prices) != 1 || prices[0] != price {
		t.Fatalf("published prices: %v, %v", prices, err)
	}
	equipment, err := s.RegisterInventory(ctx, Inventory{Kind: "equipment", Name: "Tent", Units: 1})
	if err != nil {
		t.Fatal(err)
	}
	day, err := s.RegisterInventoryVariant(ctx, equipment.ID, InventoryVariant{Name: "Day rate", ChargingUnit: "day"})
	if err != nil {
		t.Fatal(err)
	}
	request := ReservationRequest{InventoryID: equipment.ID, VariantID: day.ID, Arrival: date, Departure: endDate, Units: 1}
	if _, err := s.QuoteInventory(ctx, 101, request); !errors.Is(err, ErrPriceMissing) {
		t.Fatalf("missing price: %v", err)
	}
	if err := s.PublishInventoryPrice(ctx, equipment.ID, day.ID, InventoryPrice{EffectiveOn: date}); err != nil {
		t.Fatal(err)
	}
	firstQuote, err := s.QuoteInventory(ctx, 101, request)
	if err != nil {
		t.Fatal(err)
	}
	otherQuote, err := s.QuoteInventory(ctx, 102, request)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, firstQuote.ID, 102); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("confirm another user's quote: %v", err)
	}
	if err := s.ConfirmFreeReservation(ctx, firstQuote.ID, 101); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, otherQuote.ID, 102); !errors.Is(err, ErrReservationCapacity) {
		t.Fatalf("stock was overbooked: %v", err)
	}
	if err := s.CancelReservation(ctx, firstQuote.ID, 101); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, otherQuote.ID, 102); err != nil {
		t.Fatal(err)
	}
	publicVariant, err := s.RegisterInventoryVariant(ctx, lodge.ID, InventoryVariant{Name: "Public", ChargingUnit: "night"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PublishInventoryPrice(ctx, lodge.ID, publicVariant.ID, InventoryPrice{EffectiveOn: date, AmountMinor: 1500}); err != nil {
		t.Fatal(err)
	}
	lodgeRequest := ReservationRequest{InventoryID: lodge.ID, VariantID: publicVariant.ID, Arrival: date, Departure: endDate, Units: 1}
	if _, err := s.QuoteInventory(ctx, 101, lodgeRequest); !errors.Is(err, ErrReservationCapacity) {
		t.Fatalf("direct booking used allocated lodge beds: %v", err)
	}
	if err := s.Join(ctx, id, 101); err != nil {
		t.Fatal(err)
	}
	lodgeRequest.AllocationID = &allocations[0].ID
	lodgeRequest.TripID = &id
	quote, err := s.QuoteInventory(ctx, 101, lodgeRequest)
	if err != nil || quote.TotalMinor != 3000 {
		t.Fatalf("allocated lodge quote=%+v error=%v", quote, err)
	}
	if lines, err := s.InventoryQuoteLines(ctx, quote.ID, 101); err != nil || len(lines) != 2 || lines[0].UnitPriceMinor != 1500 {
		t.Fatalf("quote lines=%v error=%v", lines, err)
	}
	if _, err := s.InventoryQuoteLines(ctx, quote.ID, 102); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("another owner accessed quote lines: %v", err)
	}
	if err := s.ConfirmFreeReservation(ctx, quote.ID, 101); !errors.Is(err, ErrPaymentRequired) {
		t.Fatalf("paid quote confirmed without payment: %v", err)
	}
	attempt, err := s.PrepareInventoryCheckout(ctx, quote.ID, 101, "member@example.test", "https://tm.example.test/#/bookingv2reservations")
	if err != nil || attempt.Amount != 3000 || attempt.BookingID != quote.ID {
		t.Fatalf("checkout attempt=%+v error=%v", attempt, err)
	}
	retry, err := s.PrepareInventoryCheckout(ctx, quote.ID, 101, "alternate@example.test", "https://different.example.test")
	if err != nil || retry.ID != attempt.ID || retry.Attempt.ReturnURL != attempt.Attempt.ReturnURL || retry.Email != attempt.Email {
		t.Fatalf("checkout replay changed provider data: %v", err)
	}
	if err := s.CancelReservation(ctx, quote.ID, 101); !errors.Is(err, ErrReservationClosed) {
		t.Fatalf("pending payment was cancelled: %v", err)
	}
	if err := s.RecordInventoryPayment(ctx, attempt.ID, "cs_synthetic", "evt_wrong", "nzd", 2999, time.Now()); !errors.Is(err, ErrInventoryPayment) {
		t.Fatalf("incorrect payment accepted: %v", err)
	}
	for _, event := range []string{"evt_test", "evt_replay"} {
		if err := s.RecordInventoryPayment(ctx, attempt.ID, "cs_synthetic", event, "nzd", 3000, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	reservations, err := s.ListReservations(ctx, 101)
	if err != nil || len(reservations) == 0 || reservations[0].Status != "confirmed" {
		t.Fatalf("payment did not confirm the reserved bed: %v, %v", reservations, err)
	}
	partial := paymentLedger.ProviderRefund{ID: "re_partial", SessionID: "cs_synthetic", Currency: "nzd", Status: "succeeded", Amount: 1000}
	for i := 0; i < 2; i++ {
		if err := s.RecordInventoryRefund(ctx, quote.ID, 100, partial); err != nil {
			t.Fatal(err)
		}
	}
	tooMuch := partial
	tooMuch.ID = "re_excess"
	tooMuch.Amount = 2001
	if err := s.RecordInventoryRefund(ctx, quote.ID, 100, tooMuch); !errors.Is(err, ErrInventoryRefund) {
		t.Fatalf("accepted refund above payment: %v", err)
	}
	final := partial
	final.ID = "re_remaining"
	final.Amount = 2000
	if err := s.RecordInventoryRefund(ctx, quote.ID, 100, final); err != nil {
		t.Fatal(err)
	}
	reservations, err = s.ListReservations(ctx, 101)
	if err != nil || len(reservations) == 0 || reservations[0].Status != "cancelled" || reservations[0].RefundedMinor != 3000 {
		t.Fatalf("full refund did not release the reservation: %v, %v", reservations, err)
	}
	percent := 100
	if _, err := s.CreateInventoryVoucher(ctx, InventoryVoucher{Code: "FREE-LODGE", VariantID: &publicVariant.ID, Percent: &percent, MaxUses: 1, ExpiresOn: endDate}); err != nil {
		t.Fatal(err)
	}
	lodgeRequest.VoucherCode = "FREE-LODGE"
	discounted, err := s.QuoteInventory(ctx, 101, lodgeRequest)
	if err != nil || discounted.TotalMinor != 0 || discounted.DiscountMinor != 3000 {
		t.Fatalf("voucher quote=%+v error=%v", discounted, err)
	}
	duplicateVoucher, err := s.QuoteInventory(ctx, 101, lodgeRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, discounted.ID, 101); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmFreeReservation(ctx, duplicateVoucher.ID, 101); !errors.Is(err, ErrInventoryVoucher) {
		t.Fatalf("limited voucher was reused: %v", err)
	}
	seasonalStock, err := s.RegisterInventory(ctx, Inventory{Kind: "equipment", Name: "Summer tent", Units: 1})
	if err != nil {
		t.Fatal(err)
	}
	var seasonID, startDay int
	if err := db.Get(&seasonID, `INSERT INTO et_seasons(season) VALUES('One day') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&startDay, `SELECT EXTRACT(DOY FROM make_date(2001,EXTRACT(MONTH FROM $1::date)::integer,
      CASE WHEN EXTRACT(MONTH FROM $1::date)=2 THEN LEAST(28,EXTRACT(DAY FROM $1::date)::integer)
      ELSE EXTRACT(DAY FROM $1::date)::integer END))::integer`, date); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE st_users SET user_age_group_id=1 WHERE id=101"); err != nil {
		t.Fatal(err)
	}
	age, status := 1, 0
	restricted, err := s.RegisterInventoryVariant(ctx, seasonalStock.ID, InventoryVariant{Name: "Restricted", ChargingUnit: "day", AgeGroupID: &age, MemberStatusID: &status, SeasonID: &seasonID})
	if err != nil {
		t.Fatal(err)
	}
	length := 1
	if err := s.PublishInventoryPrice(ctx, seasonalStock.ID, restricted.ID, InventoryPrice{EffectiveOn: date, AmountMinor: 2500, SeasonStartDay: &startDay, SeasonLength: &length}); err != nil {
		t.Fatal(err)
	}
	var nextDate string
	if err := db.Get(&nextDate, "SELECT ($1::date+1)::text", date); err != nil {
		t.Fatal(err)
	}
	seasonalRequest := ReservationRequest{InventoryID: seasonalStock.ID, VariantID: restricted.ID, Arrival: date, Departure: nextDate, Units: 1}
	if price, err := s.QuoteInventory(ctx, 101, seasonalRequest); err != nil || price.TotalMinor != 2500 {
		t.Fatalf("eligible variant quote: %v, %v", price, err)
	}
	if _, err := s.QuoteInventory(ctx, 102, seasonalRequest); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("ineligible age group: %v", err)
	}
	seasonalRequest.Departure = endDate
	if _, err := s.QuoteInventory(ctx, 101, seasonalRequest); !errors.Is(err, ErrPriceMissing) {
		t.Fatalf("out-of-season variant was accepted: %v", err)
	}
	if err := s.ReleaseLodgeAllocation(ctx, lodge.ID, allocations[0].ID); err != nil {
		t.Fatal(err)
	}
	availableAllocations, err := s.MemberAllocations(ctx, 101)
	if err != nil {
		t.Fatal(err)
	}
	for _, allocation := range availableAllocations {
		if allocation.ID == allocations[0].ID {
			t.Fatal("released allocation still available")
		}
	}
	if err := s.ConfirmFreeReservation(ctx, discounted.ID, 101); err != nil {
		t.Fatalf("existing reservation was lost: %v", err)
	}
	lodgeRequest.AllocationID = nil
	lodgeRequest.TripID = nil
	lodgeRequest.VoucherCode = ""
	if _, err := s.QuoteInventory(ctx, 101, lodgeRequest); err != nil {
		t.Fatalf("released beds were not available to general bookings: %v", err)
	}
	var legacy int
	if err := db.Get(&legacy, "SELECT count(*) FROM at_bookings"); err != nil || legacy != 0 {
		t.Fatalf("legacy bookings=%d, error=%v", legacy, err)
	}
}
