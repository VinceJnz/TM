package tm2bookings

import (
	"context"
	"time"

	"api-server/v2/modelMethods/resourcequery"
)

type CancellationParticipant struct {
	ID          int64      `json:"id" db:"id"`
	DisplayName string     `json:"display_name" db:"display_name"`
	PaidMinor   int64      `json:"paid_minor" db:"paid_minor"`
	Penalty     int64      `json:"penalty_minor" db:"penalty_minor"`
	Currency    string     `json:"currency" db:"currency"`
	CancelledAt *time.Time `json:"cancelled_at" db:"cancelled_at"`
}

type CancellationDetails struct {
	CancellationParticipant
	StartDate   string `json:"start_date" db:"start_date"`
	EndDate     string `json:"end_date" db:"end_date"`
	RefundMinor int64  `json:"refund_minor" db:"refund_minor"`
	RefundState string `json:"refund_state" db:"refund_state"`
}

type CancellationCandidate struct {
	CancellationParticipant
	BookingID        int64  `json:"booking_id" db:"booking_id"`
	EventName        string `json:"event_name" db:"event_name"`
	ExceptionApplied bool   `json:"exception_applied" db:"exception_applied"`
}

type CancellationRefund struct {
	ID          int64     `db:"id"`
	SessionID   string    `db:"session_id"`
	AmountMinor int64     `db:"amount_minor"`
	Currency    string    `db:"currency"`
	Key         string    `db:"idempotency_key"`
	ProviderID  string    `db:"provider_reference"`
	CreatedAt   time.Time `db:"created_at"`
}

func (s Store) CancellationDetails(ctx context.Context, bookingID, owner int) ([]CancellationDetails, error) {
	items := []CancellationDetails{}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.SelectContext(ctx, &items, `SELECT id,display_name,to_char(start_date,'YYYY-MM-DD') AS start_date,
			to_char(end_date,'YYYY-MM-DD') AS end_date,paid_minor,penalty_minor,currency,cancelled_at,refund_minor,refund_state
			FROM `+ns+`.event_booking_cancellation_details($1,$2)`, bookingID, owner)
	}
	return items, err
}

func (s Store) CancellationCandidates(ctx context.Context, actor int, page resourcequery.Page) ([]CancellationCandidate, resourcequery.PageInfo, error) {
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[CancellationCandidate](ctx, s.DB, page,
		`SELECT id,booking_id,event_name,display_name,paid_minor,penalty_minor,currency,cancelled_at,exception_applied
			FROM `+ns+`.committee_cancellation_candidates($1)`, actor)
}

func (s Store) CancelParticipant(ctx context.Context, bookingID, participantID, actor int, penalty int64, agreed *int64, reason string) (string, error) {
	var result string
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &result, "SELECT "+ns+".cancel_event_participant($1,$2,$3,$4,$5,$6)",
			bookingID, participantID, actor, penalty, agreed, reason)
	}
	return result, err
}

func (s Store) ClaimRefund(ctx context.Context) (CancellationRefund, error) {
	var item CancellationRefund
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &item, `SELECT id,session_id,amount_minor,currency,idempotency_key,provider_reference,created_at
			FROM `+ns+`.claim_cancellation_refund()`)
	}
	return item, err
}

func (s Store) RecordRefund(ctx context.Context, id int64, providerID, state string) (bool, error) {
	var stored bool
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &stored, "SELECT COALESCE("+ns+".record_cancellation_refund($1,$2,$3),false)", id, providerID, state)
	}
	return stored, err
}
