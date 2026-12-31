package tm2cycles

import (
	"context"
	"time"

	"api-server/v2/modelMethods/resourcequery"
)

type Application struct {
	ID        int64      `db:"id" json:"id"`
	UserID    int        `db:"user_id" json:"user_id"`
	Name      string     `db:"name" json:"name"`
	CycleID   int64      `db:"cycle_id" json:"cycle_id"`
	StartsOn  string     `db:"starts_on" json:"starts_on"`
	EndsOn    string     `db:"ends_on" json:"ends_on"`
	Status    string     `db:"status" json:"status"`
	Version   int64      `db:"version" json:"version"`
	Requested time.Time  `db:"requested_at" json:"requested_at"`
	Decided   *time.Time `db:"decided_at" json:"decided_at"`
	Reviewer  *int       `db:"reviewer" json:"reviewer,omitempty"`
	Reason    string     `db:"reason" json:"reason"`
}

const localDay = `(statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date`

func (s Store) Applications(ctx context.Context, owner *int, page resourcequery.Page) ([]Application, resourcequery.PageInfo, error) {
	return resourcequery.SelectPage[Application](ctx, s.DB, page, `
 SELECT a.id,a.user_id,u.name,a.cycle_id,a.requested_at,a.decided_at,a.reason,a.version,
   CASE WHEN $1::integer IS NULL THEN a.decided_by END AS reviewer,
   CASE WHEN a.status='pending' AND c.ends_on<=`+localDay+` THEN 'expired' ELSE a.status END AS status,
   to_char(c.starts_on,'YYYY-MM-DD') AS starts_on,to_char(c.ends_on,'YYYY-MM-DD') AS ends_on
 FROM at_tm2_membership_applications a JOIN st_users u ON u.id=a.user_id
 JOIN at_tm2_membership_cycles c ON c.id=a.cycle_id WHERE ($1 IS NULL OR a.user_id=$1)`, owner)
}

func (s Store) Apply(ctx context.Context, owner int, cycle int64) (int64, error) {
	var id int64
	err := s.DB.GetContext(ctx, &id, `
 INSERT INTO at_tm2_membership_applications(user_id,cycle_id)
 SELECT $1,$2 WHERE EXISTS (SELECT FROM membership_offers($1,`+localDay+`) WHERE cycle_id=$2)
 AND NOT EXISTS (SELECT FROM membership_history_for($1) WHERE cycle_id=$2)
 ON CONFLICT DO NOTHING RETURNING id`, owner, cycle)
	return id, err
}

func (s Store) Decide(ctx context.Context, id, actor int, version int64, status, reason string) error {
	var updated int64
	return s.DB.GetContext(ctx, &updated, `
 UPDATE at_tm2_membership_applications a SET status=$4,reason=$5,version=a.version+1,
 decided_at=statement_timestamp(),decided_by=$2
 FROM at_tm2_membership_cycles c
 WHERE a.id=$1 AND a.user_id<>$2 AND a.version=$3 AND a.status='pending'
 AND c.id=a.cycle_id AND c.ends_on>`+localDay+` RETURNING a.id`, id, actor, version, status, reason)
}

type Summary struct {
	Active   bool    `db:"active" json:"active"`
	Eligible bool    `db:"eligible" json:"eligible"`
	Until    *string `db:"covered_until" json:"covered_until"`
}

func (s Store) Summary(ctx context.Context, owner int, day string) (Summary, error) {
	var out Summary
	err := s.DB.GetContext(ctx, &out, `SELECT active,eligible,to_char(covered_until,'YYYY-MM-DD') AS covered_until
 FROM membership_summary($1,nullif($2,'')::date)`, owner, day)
	return out, err
}

type PurchaseHistory struct {
	ID        int64  `db:"id" json:"id"`
	CycleID   int64  `db:"cycle_id" json:"cycle_id"`
	VariantID int64  `db:"variant_id" json:"variant_id"`
	Product   string `db:"product_name" json:"product_name"`
	Variant   string `db:"variant_name" json:"variant_name"`
	StartsOn  string `db:"starts_on" json:"starts_on"`
	EndsOn    string `db:"ends_on" json:"ends_on"`
	Amount    int64  `db:"amount_minor" json:"amount_minor"`
	Currency  string `db:"currency" json:"currency"`
	State     string `db:"state" json:"state"`
}

func (s Store) History(ctx context.Context, owner int, page resourcequery.Page) ([]PurchaseHistory, resourcequery.PageInfo, error) {
	return resourcequery.SelectPage[PurchaseHistory](ctx, s.DB, page, `
 SELECT id,cycle_id,variant_id,product_name,variant_name,amount_minor,currency,state,
 to_char(starts_on,'YYYY-MM-DD') AS starts_on,to_char(ends_on,'YYYY-MM-DD') AS ends_on
 FROM membership_history_for($1)`, owner)
}

type Policy struct {
	SameCheckout bool  `db:"same_checkout" json:"same_checkout"`
	Version      int64 `db:"version" json:"version"`
}

func (s Store) Policy(ctx context.Context) (Policy, error) {
	var out Policy
	err := s.DB.GetContext(ctx, &out, `SELECT same_checkout,version FROM at_tm2_membership_pricing WHERE singleton`)
	return out, err
}

func (s Store) UpdatePolicy(ctx context.Context, actor int, version int64, same bool) error {
	var updated int64
	return s.DB.GetContext(ctx, &updated, `UPDATE at_tm2_membership_pricing SET same_checkout=$1,
 version=version+1,modified_at=statement_timestamp(),modified_by=$2
 WHERE singleton AND version=$3 RETURNING version`, same, actor, version)
}
