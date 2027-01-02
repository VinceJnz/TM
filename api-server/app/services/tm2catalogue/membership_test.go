package tm2catalogue

import (
	"errors"
	"testing"

	store "api-server/v2/modelMethods/tm2catalogue"
)

func TestMembershipFeeIsSharedForJoiningAndRenewal(t *testing.T) {
	yes, no := true, false
	input := store.CreateProduct{Name: "Annual", Visibility: "authenticated", Variants: []store.Variant{
		{Name: "Adult", StockCode: "ADULT", ChargeUnit: "membership_term", Currency: "NZD", Rates: []store.Rate{
			{AgeGroupID: 1, IsMember: &yes}, {AgeGroupID: 1, IsMember: &no},
		}},
	}}
	if err := validate(&input); err != nil {
		t.Fatal(err)
	}
	input.Variants[0].Rates = input.Variants[0].Rates[:1]
	input.Variants = append(input.Variants, store.Variant{Name: "Different fee", StockCode: "OTHER", ChargeUnit: "membership_term", Currency: "NZD", PriceMinor: 300, Rates: []store.Rate{{AgeGroupID: 1, IsMember: &no}}})
	if err := validate(&input); !errors.Is(err, ErrInvalidProduct) {
		t.Fatal("separate prices for the same membership age band should fail")
	}
}
