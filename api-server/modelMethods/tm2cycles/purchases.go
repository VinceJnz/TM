package tm2cycles

import (
	"context"
	"time"

	"github.com/lib/pq"
)

type PurchaseRequest struct {
	CycleID     int64  `json:"cycle_id"`
	VariantID   int64  `json:"variant_id"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
	StartsOn    string `json:"starts_on"`
	EndsOn      string `json:"ends_on"`
}

type Purchase struct {
	ID              int64     `db:"id"`
	ProductName     string    `db:"product_name"`
	VariantName     string    `db:"variant_name"`
	AmountMinor     int64     `db:"amount_minor"`
	Currency        string    `db:"currency"`
	CheckoutExpires time.Time `db:"checkout_expires_at"`
	CheckoutEmail   string    `db:"checkout_email"`
}

func (s Store) function(ctx context.Context, name string) (string, error) {
	var namespace string
	if err := s.DB.GetContext(ctx, &namespace, NamespaceQuery); err != nil {
		return "", err
	}
	return pq.QuoteIdentifier(namespace) + "." + pq.QuoteIdentifier(name), nil
}

func (s Store) StartCheckout(ctx context.Context, owner int, input PurchaseRequest, now time.Time) (Purchase, error) {
	var result Purchase
	function, err := s.function(ctx, "start_membership_checkout")
	if err != nil {
		return result, err
	}
	err = s.DB.GetContext(ctx, &result, "SELECT * FROM "+function+"($1,$2,$3,$4,$5,$6::date,$7::date,$8)",
		owner, input.CycleID, input.VariantID, input.AmountMinor, input.Currency, input.StartsOn, input.EndsOn, now)
	return result, err
}

func (s Store) FinalizeCheckout(ctx context.Context, purchaseID int64, sessionID string, amount int64, currency string, paidAt time.Time) (bool, error) {
	var settled bool
	function, err := s.function(ctx, "finalize_verified_membership_checkout")
	if err == nil {
		err = s.DB.GetContext(ctx, &settled, "SELECT "+function+"($1,$2,$3,$4,$5)", purchaseID, sessionID, amount, currency, paidAt)
	}
	return settled, err
}

func (s Store) ExpireCheckout(ctx context.Context, purchaseID int64, sessionID string, expiredAt time.Time) error {
	function, err := s.function(ctx, "expire_verified_membership_checkout")
	if err == nil {
		_, err = s.DB.ExecContext(ctx, "SELECT "+function+"($1,$2,$3)", purchaseID, sessionID, expiredAt)
	}
	return err
}

func (s Store) AttachCheckout(ctx context.Context, purchaseID int64, sessionID string) (bool, error) {
	var attached bool
	function, err := s.function(ctx, "attach_membership_checkout")
	if err == nil {
		err = s.DB.GetContext(ctx, &attached, "SELECT COALESCE("+function+"($1,$2),false)", purchaseID, sessionID)
	}
	return attached, err
}

func (s Store) CompleteFreeCheckout(ctx context.Context, owner int, input PurchaseRequest, confirmedAt time.Time) (bool, error) {
	var settled bool
	function, err := s.function(ctx, "complete_free_membership_checkout")
	if err == nil {
		err = s.DB.GetContext(ctx, &settled, "SELECT "+function+"($1,$2,$3,$4,$5::date,$6::date,$7)",
			owner, input.CycleID, input.VariantID, input.Currency, input.StartsOn, input.EndsOn, confirmedAt)
	}
	return settled, err
}
