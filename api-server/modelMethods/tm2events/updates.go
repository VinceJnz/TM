package tm2events

import (
	"context"
	"encoding/json"
	"time"

	"api-server/v2/modelMethods/resourcequery"
)

type Leading struct {
	ID      int64     `db:"id" json:"id"`
	Name    string    `db:"name" json:"name"`
	Starts  time.Time `db:"starts_at" json:"starts_at"`
	Zone    string    `db:"time_zone" json:"time_zone"`
	Version int64     `db:"version" json:"version"`
	Details string    `db:"details" json:"details"`
}
type Update struct {
	Leading
	Event       int64           `db:"event_id" json:"event_id"`
	Sent        time.Time       `db:"sent_at" json:"sent_at"`
	Leader      bool            `db:"leader" json:"leader"`
	Recipient   bool            `db:"recipient" json:"recipient"`
	Response    *string         `db:"response" json:"response"`
	Awaiting    int             `db:"awaiting" json:"awaiting"`
	Withdrawals json.RawMessage `db:"withdrawals" json:"withdrawals"`
}

func (s Store) Leading(ctx context.Context, actor int, page resourcequery.Page) ([]Leading, resourcequery.PageInfo, error) {
	return resourcequery.SelectPage[Leading](ctx, s.DB, page, `
 SELECT id,name,starts_at,time_zone,version,description AS details FROM at_tm2_events
 WHERE state='published' AND leader_user_id=$1 AND ends_at>statement_timestamp() AND event_has_bookings(id)`, actor)
}
func (s Store) Updates(ctx context.Context, actor int, page resourcequery.Page) ([]Update, resourcequery.PageInfo, error) {
	return resourcequery.SelectPage[Update](ctx, s.DB, page, `
 SELECT id,event_id,name,starts_at,time_zone,version,details,sent_at,leader,recipient,response,awaiting,withdrawals
 FROM trip_updates_for($1)`, actor)
}

type Reply struct {
	Version  int64  `json:"version"`
	UpdateID int64  `json:"update_id"`
	Action   string `json:"action"`
	Details  string `json:"details"`
}

func (s Store) Respond(ctx context.Context, actor, id int, input Reply) (string, error) {
	var out string
	err := s.DB.GetContext(ctx, &out, "SELECT respond_to_trip($1,$2,$3,$4,$5,$6)", id, actor, input.Version, input.UpdateID, input.Action, input.Details)
	return out, err
}
