package parallelbooking

import (
	"api-server/v2/internal/bookingschema"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"context"
	"errors"
	"testing"
)

func TestInventoryVariantManagementPreservesQuotes(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := migrations.ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	var schema, start, end string
	if err := db.QueryRow(`SELECT current_schema(),(`+nzToday+`+1)::text,(`+nzToday+`+2)::text`).Scan(&schema, &start, &end); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES (101,'Hiker','hiker','hiker@example.test')`); err != nil {
		t.Fatal(err)
	}
	var season int
	if err := db.Get(&season, `INSERT INTO et_seasons(season) VALUES ('Test season') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db, Schema: bookingschema.Name(schema)}
	stock, err := s.RegisterInventory(ctx, Inventory{Name: "Test lodge", Kind: "lodge", Units: 6})
	if err != nil {
		t.Fatal(err)
	}
	initial := InventoryPrice{EffectiveOn: start, Draft: true, AmountMinor: 2150}
	product := InventoryVariant{Name: "Season description", SKU: "LODGE-01", ChargingUnit: "night", SeasonID: &season, InitialPrice: &initial}
	if _, err := s.RegisterInventoryVariant(ctx, stock.ID, product); !errors.Is(err, ErrInventorySeasonRange) {
		t.Fatalf("invalid initial rate was accepted: %v", err)
	}
	product.SeasonID = nil
	created, err := s.RegisterInventoryVariant(ctx, stock.ID, product)
	if err != nil || created.SKU != "LODGE-01" {
		t.Fatalf("initial rate and SKU were not registered atomically: %+v %v", created, err)
	}
	rates, err := s.InventoryPrices(ctx, stock.ID, created.ID)
	if err != nil || len(rates) != 1 || !rates[0].Draft || rates[0].AmountMinor != 2150 {
		t.Fatalf("initial draft rate was not saved: %+v %v", rates, err)
	}
	product.Name, product.SKU = "Another description", "lodge-01"
	if _, err := s.RegisterInventoryVariant(ctx, stock.ID, product); !errors.Is(err, ErrVariantSKU) {
		t.Fatalf("duplicate SKU did not return a conflict: %v", err)
	}
	option := InventoryVariant{Name: "Standard", ChargingUnit: "night", SeasonID: &season}
	saved, err := s.RegisterInventoryVariant(ctx, stock.ID, option)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterInventoryVariant(ctx, stock.ID, option); !errors.Is(err, ErrVariantName) {
		t.Fatalf("duplicate name did not return a name conflict: %v", err)
	}
	option.Name, option.Version = "Corrected", saved.Version
	if err := s.ChangeInventoryVariant(ctx, stock.ID, saved.ID, option, false); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeInventoryVariant(ctx, stock.ID, saved.ID, option, false); !errors.Is(err, ErrStaleInventory) {
		t.Fatalf("stale edit was accepted: %v", err)
	}
	if err := s.PublishInventoryPrice(ctx, stock.ID, saved.ID, InventoryPrice{EffectiveOn: start, AmountMinor: 1750}); !errors.Is(err, ErrInventorySeasonRange) {
		t.Fatalf("seasonal rate registered without dates: %v", err)
	}
	firstDay, length := 1, 365
	draft := InventoryPrice{EffectiveOn: start, Draft: true, AmountMinor: 1750, SeasonStartDay: &firstDay, SeasonLength: &length}
	if err := s.PublishInventoryPrice(ctx, stock.ID, saved.ID, draft); err != nil {
		t.Fatal(err)
	}
	req := ReservationRequest{InventoryID: stock.ID, VariantID: saved.ID, Arrival: start, Departure: end, Units: 1}
	if _, err := s.QuoteInventory(ctx, 101, req); !errors.Is(err, ErrPriceMissing) {
		t.Fatalf("draft price was used: %v", err)
	}
	if err := s.ChangeDraftInventoryRate(ctx, stock.ID+1, saved.ID, start, false); !errors.Is(err, ErrInventoryDraft) {
		t.Fatalf("draft was reachable through another offering: %v", err)
	}
	if err := s.ChangeDraftInventoryRate(ctx, stock.ID, saved.ID, start, false); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishInventoryPrice(ctx, stock.ID, saved.ID, draft); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeDraftInventoryRate(ctx, stock.ID, saved.ID, start, true); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeDraftInventoryRate(ctx, stock.ID, saved.ID, start, false); !errors.Is(err, ErrInventoryDraft) {
		t.Fatalf("published rate was deletable: %v", err)
	}
	order, err := s.QuoteInventory(ctx, 101, req)
	if err != nil || order.TotalMinor != 1750 {
		t.Fatalf("published rate not quoted: %+v %v", order, err)
	}
	option.Version++
	option.SeasonID = nil
	if err := s.ChangeInventoryVariant(ctx, stock.ID, saved.ID, option, false); !errors.Is(err, ErrVariantInUse) {
		t.Fatalf("changed eligibility after quoting: %v", err)
	}
	if err := s.ChangeInventoryVariant(ctx, stock.ID, saved.ID, option, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.QuoteInventory(ctx, 101, req); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("retired variant accepted new quote: %v", err)
	}
	attempt, err := s.PrepareInventoryCheckout(ctx, order.ID, 101, "hiker@example.test", "https://example.test")
	if err != nil || attempt.Amount != 1750 {
		t.Fatalf("original quote changed: %+v %v", attempt, err)
	}
}
