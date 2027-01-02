package tm2events

import (
	"api-server/v2/modelMethods/resourcequery"
	"context"
	"time"
)

type Notice struct {
	Location    string    `json:"location" db:"location"`
	Type        string    `json:"trip_type" db:"trip_type"`
	ID          int64     `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	StartsAt    time.Time `json:"starts_at" db:"starts_at"`
	EndsAt      time.Time `json:"ends_at" db:"ends_at"`
	Zone        string    `json:"time_zone" db:"time_zone"`
	Contact     string    `json:"contact" db:"contact"`
	NeedsLeader bool      `json:"needs_leader" db:"needs_leader"`
	Interested  bool      `json:"interested" db:"interested"`
}

func (s Store) Notices(ctx context.Context, actor int, page resourcequery.Page) ([]Notice, resourcequery.PageInfo, error) {
	return resourcequery.SelectPage[Notice](ctx, s.DB, page, `
 SELECT e.id,e.name,e.description,e.location,t.type AS trip_type,e.starts_at,e.ends_at,e.time_zone,coalesce(g.name,'') AS contact,
 e.leader_user_id IS NULL AS needs_leader, v.user_id IS NOT NULL AS interested
 FROM at_tm2_events e JOIN et_trip_type t ON t.id=e.trip_type_id LEFT JOIN st_group g ON g.id=e.planning_group_id
 LEFT JOIN at_tm2_trip_volunteers v ON v.event_id=e.id AND v.user_id=$1
 WHERE e.advertised AND e.starts_at>statement_timestamp()
 AND (e.state='draft' OR (e.state='published' AND e.booking_opens_at>statement_timestamp()))`, actor)
}

type Volunteer struct {
	ID   int    `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
}

func (s Store) Volunteers(ctx context.Context, id int, page resourcequery.Page) ([]Volunteer, resourcequery.PageInfo, error) {
	return resourcequery.SelectPage[Volunteer](ctx, s.DB, page, `
 SELECT u.id,u.name FROM at_tm2_trip_volunteers v JOIN st_users u ON v.user_id=u.id
 JOIN at_tm2_events e ON e.id=v.event_id WHERE v.event_id=$1 AND e.state='draft'`, id)
}

func (s Store) Volunteer(ctx context.Context, id, actor int, interested bool) (bool, error) {
	var changed bool
	err := s.DB.GetContext(ctx, &changed, "SELECT volunteer_for_trip($1,$2,$3)", id, actor, interested)
	return changed, err
}
