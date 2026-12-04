package tm2cycles

import (
	"context"
	"time"

	"api-server/v2/modelMethods/resourcequery"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

const NamespaceQuery = `SELECT CASE current_schema()
	WHEN 'public' THEN 'tm2' ELSE 'tm2_' || md5(current_schema()) END`

type Cycle struct {
	ID       int64  `json:"id" db:"id"`
	StartsOn string `json:"starts_on" db:"starts_on"`
	EndsOn   string `json:"ends_on" db:"ends_on"`
}

type Store struct{ DB *sqlx.DB }

func (s Store) table(ctx context.Context) (string, error) {
	var namespace string
	if err := s.DB.GetContext(ctx, &namespace, NamespaceQuery); err != nil {
		return "", err
	}
	return pq.QuoteIdentifier(namespace) + ".membership_cycles", nil
}

const columns = "id, to_char(starts_on, 'YYYY-MM-DD') AS starts_on, to_char(ends_on, 'YYYY-MM-DD') AS ends_on"

func (s Store) List(ctx context.Context, page resourcequery.Page) ([]Cycle, resourcequery.PageInfo, error) {
	table, err := s.table(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[Cycle](ctx, s.DB, page, "SELECT "+columns+" FROM "+table)
}

func (s Store) Create(ctx context.Context, start, end time.Time) (Cycle, error) {
	var cycle Cycle
	table, err := s.table(ctx)
	if err != nil {
		return cycle, err
	}
	err = s.DB.GetContext(ctx, &cycle, "INSERT INTO "+table+
		" (starts_on, ends_on) VALUES ($1::date, $2::date) RETURNING "+columns,
		start.Format(time.DateOnly), end.Format(time.DateOnly))
	return cycle, err
}
