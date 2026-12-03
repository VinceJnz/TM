package parallelbooking

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"context"
	"errors"
	"testing"
)

func TestTripInventoryForEachParticipant(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, start, end string
	if err := db.QueryRow(`SELECT current_schema(),(`+nzToday+`+2)::text,(`+nzToday+`+4)::text`).Scan(&schema, &start, &end); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email,member_status_id,user_age_group_id,user_account_hidden) VALUES
 (101,'Trip Leader','leader','leader@example.test',1,1,false),
 (102,'Adult Member','adult','adult@example.test',1,1,false),
 (103,'Youth Guest','youth','youth@example.test',0,2,false),
 (104,'Private Youth','private','private@example.test',0,2,true),
 (105,'Other Youth','other','other@example.test',0,2,false)`); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db, Schema: bookingschema.Name(schema)}
	trip, err := s.Create(ctx, "Booking weekend", start, end, "", 101)
	if err != nil {
		t.Fatal(err)
	}
	stock, err := s.RegisterInventory(ctx, Inventory{Kind: "lodge", Name: "Trip lodge", Units: 1})
	if err != nil {
		t.Fatal(err)
	}
	adult, err := s.RegisterInventoryVariant(ctx, stock.ID, InventoryVariant{Name: "Adult", SKU: "ADULT-1", ChargingUnit: "night", MemberOnly: true,
		DescriptionChoices: []byte(`{"source":"Adult","values":{"age":"1"}}`), InitialPrice: &InventoryPrice{EffectiveOn: start, AmountMinor: 1500}})
	if err != nil || len(adult.DescriptionChoices) == 0 {
		t.Fatalf("create adult variant with description metadata: %+v, %v", adult, err)
	}
	youth, err := s.RegisterInventoryVariant(ctx, stock.ID, InventoryVariant{Name: "Youth", SKU: "YOUTH-1", ChargingUnit: "night",
		InitialPrice: &InventoryPrice{EffectiveOn: start}})
	if err != nil {
		t.Fatal(err)
	}
	adultAge, youthAge, member, nonmember := 1, 2, 1, 0
	link := TripInventoryLink{VariantID: adult.ID, MemberStatusID: &member, AgeGroupID: &adultAge,
		Reserve: &Allocation{Arrival: start, Departure: end, Beds: 1}}
	if err := s.ChangeTripInventory(ctx, trip, 102, false, link, false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("another organiser could allocate beds: %v", err)
	}
	if err := s.ChangeTripInventory(ctx, trip, 101, false, link, false); err != nil {
		t.Fatal(err)
	}
	catalogue, err := s.TripInventoryCatalogue(ctx, trip, 101, false)
	if err != nil || len(catalogue.Allocations) != 1 {
		t.Fatalf("allocation missing after attachment: %+v, %v", catalogue, err)
	}
	allocated := catalogue.Allocations[0].ID
	if err := s.ChangeTripInventory(ctx, trip, 101, false, TripInventoryLink{VariantID: youth.ID, AgeGroupID: &youthAge, MemberStatusID: &nonmember, AllocationID: &allocated}, false); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		person, variant int
		total           int64
	}{{102, adult.ID, 3000}, {103, youth.ID, 0}, {104, 0, 0}} {
		options, err := s.TripInventoryOptions(ctx, trip, 102, check.person, start, end)
		if check.variant == 0 {
			if err != nil || len(options) != 0 {
				t.Fatalf("private participant options leaked: %+v, %v", options, err)
			}
		} else if err != nil || len(options) != 1 || options[0].VariantID != check.variant || options[0].TotalMinor != check.total {
			t.Fatalf("person %d received wrong options: %+v, %v", check.person, options, err)
		}
	}
	guest := 103
	req := ReservationRequest{TripID: &trip, GuestID: &guest, InventoryID: stock.ID, VariantID: youth.ID, Arrival: start, Departure: end, Units: 1}
	selection := TripInventorySelection{GuestID: guest, InventoryID: stock.ID, VariantID: youth.ID, Arrival: start, Departure: end, Units: 1}
	if err := s.SaveTripInventorySelection(ctx, trip, 102, selection, false); err != nil {
		t.Fatal(err)
	}
	selected, err := s.TripInventorySelections(ctx, trip, 102)
	if err != nil || len(selected) != 1 || selected[0].GuestID != guest {
		t.Fatalf("selection not available to its booker: %+v, %v", selected, err)
	}
	foreign, err := s.TripInventorySelections(ctx, trip, 105)
	if err != nil || len(foreign) != 0 {
		t.Fatalf("another booker's selections leaked: %+v, %v", foreign, err)
	}
	if _, err := s.QuoteInventory(ctx, 102, req); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("guest could quote before attendance: %v", err)
	}
	if err := s.Join(ctx, trip, 102, 102, 103); err != nil {
		t.Fatal(err)
	}
	if err := s.Join(ctx, trip, 105); err != nil {
		t.Fatal(err)
	}
	if _, err := s.QuoteInventory(ctx, 105, req); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("foreign attendee could be selected: %v", err)
	}
	wrong := req
	wrong.VariantID = adult.ID
	if _, err := s.QuoteInventory(ctx, 102, wrong); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("youth got adult rate: %v", err)
	}
	first, err := s.QuoteInventory(ctx, 102, req)
	if err != nil || first.AllocationID == nil || *first.AllocationID != allocated {
		t.Fatalf("guest quote did not use the shared bed allocation: %+v, %v", first, err)
	}
	selected, err = s.TripInventorySelections(ctx, trip, 102)
	if err != nil || len(selected) != 0 {
		t.Fatalf("quote did not consume its saved selection: %+v, %v", selected, err)
	}
	other := 105
	req.GuestID = &other
	second, err := s.QuoteInventory(ctx, 105, req)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	go func() { results <- s.ConfirmFreeReservation(ctx, first.ID, 102) }()
	go func() { results <- s.ConfirmFreeReservation(ctx, second.ID, 105) }()
	one, two := <-results, <-results
	if !((one == nil && errors.Is(two, ErrReservationCapacity)) || (two == nil && errors.Is(one, ErrReservationCapacity))) {
		t.Fatalf("one allocated bed should produce one successful confirmation: %v, %v", one, two)
	}
	orders, err := s.ListReservations(ctx, 102)
	if err != nil || len(orders) != 1 || orders[0].GuestName != "Youth Guest" {
		t.Fatalf("booker did not retain the guest’s order: %+v, %v", orders, err)
	}
}
