package tm2events

import (
	"context"
	"encoding/json"
	"time"

	"api-server/v2/modelMethods/resourcequery"
)

type ResponseEvent struct {
	ID               int64     `json:"id" db:"id"`
	Name             string    `json:"name" db:"name"`
	EndsAt           time.Time `json:"ends_at" db:"ends_at"`
	RetainUntil      time.Time `json:"retain_until" db:"retain_until"`
	DisputeOpen      bool      `json:"dispute_open" db:"dispute_open"`
	CanManageDispute bool      `json:"can_manage_dispute" db:"can_manage_dispute"`
}

type ParticipantResponse struct {
	ParticipantID           int64           `json:"participant_id" db:"participant_id"`
	Name                    string          `json:"display_name" db:"display_name"`
	QuestionnaireRevisionID int64           `json:"questionnaire_revision_id" db:"questionnaire_revision_id"`
	Questions               json.RawMessage `json:"questions" db:"questions"`
	Answers                 json.RawMessage `json:"answers" db:"answers"`
}

func (s Store) ResponseEvents(ctx context.Context, actor int, page resourcequery.Page) ([]ResponseEvent, resourcequery.PageInfo, error) {
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[ResponseEvent](ctx, s.DB, page,
		"SELECT id,name,ends_at,retain_until,dispute_open,can_manage_dispute FROM "+ns+".accessible_response_events($1)", actor)
}

func (s Store) Responses(ctx context.Context, eventID, actor int, after int64, limit int) ([]ParticipantResponse, error) {
	rows := []ParticipantResponse{}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.SelectContext(ctx, &rows, `SELECT participant_id,display_name,questionnaire_revision_id,questions,answers
			FROM `+ns+`.read_event_responses($1,$2,$3,$4)`, eventID, actor, after, limit)
	}
	return rows, err
}

func (s Store) SetResponseHold(ctx context.Context, eventID, actor int, open bool) (bool, error) {
	var ok bool
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &ok, "SELECT "+ns+".set_event_response_hold($1,$2,$3)", eventID, actor, open)
	}
	return ok, err
}

func (s Store) PurgeExpiredResponses(ctx context.Context, limit int) (int, error) {
	var count int
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &count, "SELECT "+ns+".purge_expired_event_responses($1)", limit)
	}
	return count, err
}
