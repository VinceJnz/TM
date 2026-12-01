package parallelbooking

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

type InventoryVoucher struct {
	ID         int    `json:"id"`
	Code       string `json:"code"`
	VariantID  *int   `json:"variant_id,omitempty" db:"variant_id"`
	FixedMinor *int64 `json:"fixed_minor,omitempty" db:"fixed_minor"`
	Percent    *int   `json:"percent,omitempty"`
	MaxUses    int    `json:"max_uses" db:"max_uses"`
	ExpiresOn  string `json:"expires_on" db:"expires_on"`
}

var ErrInventoryVoucher = errors.New("inventory voucher is unavailable")

const inventoryVoucherColumns = `id,code,variant_id,fixed_minor,percent,max_uses,expires_on::text AS expires_on`

func (s Store) ListInventoryVouchers(ctx context.Context) ([]InventoryVoucher, error) {
	items := []InventoryVoucher{}
	err := s.DB.SelectContext(ctx, &items, s.query(`SELECT `+inventoryVoucherColumns+
		` FROM booking_v2.at_inventory_vouchers ORDER BY id DESC LIMIT 100`))
	return items, err
}

func (s Store) CreateInventoryVoucher(ctx context.Context, item InventoryVoucher) (InventoryVoucher, error) {
	err := s.DB.GetContext(ctx, &item, s.query(`INSERT INTO booking_v2.at_inventory_vouchers
 (code,variant_id,fixed_minor,percent,max_uses,expires_on)
 SELECT $1,$2,$3,$4,$5,$6::date
 WHERE $6::date>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 AND ($2::integer IS NULL OR EXISTS(SELECT 1 FROM booking_v2.at_inventory_variants WHERE id=$2))
 ON CONFLICT DO NOTHING RETURNING `+inventoryVoucherColumns), item.Code, item.VariantID, item.FixedMinor, item.Percent, item.MaxUses, item.ExpiresOn)
	if errors.Is(err, ErrUnavailable) {
		return InventoryVoucher{}, ErrInventoryVoucher
	}
	return item, err
}

func (s Store) applyInventoryVoucher(ctx context.Context, tx *sqlx.Tx, item *Reservation, code string) error {
	if code == "" {
		return nil
	}
	var voucher InventoryVoucher
	err := tx.GetContext(ctx, &voucher, s.query(`SELECT `+inventoryVoucherColumns+` FROM booking_v2.at_inventory_vouchers v
 WHERE code=$1 AND (variant_id IS NULL OR variant_id=$2) AND expires_on>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 AND (SELECT count(*) FROM booking_v2.at_inventory_voucher_uses x WHERE x.voucher_id=v.id AND x.state IN ('held','redeemed'))<v.max_uses`), code, item.VariantID)
	if errors.Is(err, ErrUnavailable) {
		return ErrInventoryVoucher
	}
	if err != nil {
		return err
	}
	if voucher.Percent != nil {
		item.DiscountMinor = item.TotalMinor * int64(*voucher.Percent) / 100
	} else {
		item.DiscountMinor = *voucher.FixedMinor
	}
	if item.DiscountMinor > item.TotalMinor {
		item.DiscountMinor = item.TotalMinor
	}
	if item.DiscountMinor == 0 {
		return nil
	}
	item.TotalMinor -= item.DiscountMinor
	item.VoucherID = &voucher.ID
	return nil
}

func (s Store) takeInventoryVoucher(ctx context.Context, tx *sqlx.Tx, item Reservation, state string) error {
	if item.VoucherID == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),$2)`, s.Schema+":voucher", item.VoucherID); err != nil {
		return err
	}
	var id int
	err := tx.GetContext(ctx, &id, s.query(`INSERT INTO booking_v2.at_inventory_voucher_uses(reservation_id,voucher_id,state)
 SELECT $1,v.id,$3 FROM booking_v2.at_inventory_vouchers v WHERE v.id=$2
 AND v.expires_on>=(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date
 AND (SELECT count(*) FROM booking_v2.at_inventory_voucher_uses x WHERE x.voucher_id=v.id AND x.state IN ('held','redeemed'))<v.max_uses
 RETURNING reservation_id`), item.ID, item.VoucherID, state)
	if errors.Is(err, ErrUnavailable) {
		return ErrInventoryVoucher
	}
	return err
}

func (s Store) settleInventoryVoucher(ctx context.Context, tx *sqlx.Tx, reservationID int, state string) error {
	_, err := tx.ExecContext(ctx, s.query(`UPDATE booking_v2.at_inventory_voucher_uses SET state=$2
 WHERE reservation_id=$1 AND state='held'`), reservationID, state)
	return err
}
