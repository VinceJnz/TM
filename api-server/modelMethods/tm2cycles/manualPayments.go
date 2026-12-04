package tm2cycles

import (
	"context"
	"database/sql"

	"api-server/v2/modelMethods/resourcequery"
)

type ManualPayment struct {
	ID          int64   `json:"id" db:"id"`
	CycleID     int64   `json:"cycle_id" db:"cycle_id"`
	MemberName  string  `json:"member_name" db:"member_name"`
	ProductName string  `json:"product_name" db:"product_name"`
	AmountMinor int64   `json:"amount_minor" db:"amount_minor"`
	StartsOn    string  `json:"starts_on" db:"starts_on"`
	EndsOn      string  `json:"ends_on" db:"ends_on"`
	ReceivedOn  *string `json:"received_on" db:"received_on"`
}

func (s Store) StartManualPayment(ctx context.Context, requester int, request PurchaseRequest) (sql.NullInt64, error) {
	var id sql.NullInt64
	function, err := s.function(ctx, "start_manual_membership_payment")
	if err == nil {
		err = s.DB.GetContext(ctx, &id, "SELECT "+function+"($1,$2,$3,$4,$5::date,$6::date,date_trunc('second',statement_timestamp()))",
			requester, request.CycleID, request.VariantID, request.AmountMinor, request.StartsOn, request.EndsOn)
	}
	return id, err
}

func (s Store) ManualPayments(ctx context.Context, requester *int, page resourcequery.Page) ([]ManualPayment, resourcequery.PageInfo, error) {
	function, err := s.function(ctx, "manual_membership_payments_for")
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[ManualPayment](ctx, s.DB, page,
		`SELECT id,cycle_id,member_name,product_name,amount_minor,to_char(starts_on,'YYYY-MM-DD') AS starts_on,
			to_char(ends_on,'YYYY-MM-DD') AS ends_on,to_char(received_on,'YYYY-MM-DD') AS received_on FROM `+function+"($1)", requester)
}

func (s Store) RecordManualPayment(ctx context.Context, id, actor int, received int64, date, reference string) (string, error) {
	var result string
	function, err := s.function(ctx, "record_manual_membership_payment")
	if err == nil {
		err = s.DB.GetContext(ctx, &result, "SELECT "+function+"($1,$2,$3,$4::date,$5)", id, actor, received, date, reference)
	}
	return result, err
}
