package tm2catalogue

import (
	"context"
	"encoding/json"

	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/modelMethods/tm2cycles"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type Product struct {
	ID          int64           `json:"id" db:"id"`
	Name        string          `json:"name" db:"name"`
	Description string          `json:"description" db:"description"`
	Visibility  string          `json:"visibility" db:"visibility"`
	State       string          `json:"state" db:"state"`
	Data        json.RawMessage `json:"data" db:"data"`
	GroupIDs    json.RawMessage `json:"group_ids" db:"group_ids"`
	StockPools  json.RawMessage `json:"stock_pools" db:"stock_pools"`
	Variants    json.RawMessage `json:"variants" db:"variants"`
}

type CreateProduct struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Visibility  string          `json:"visibility"`
	Data        json.RawMessage `json:"data"`
	GroupIDs    []int32         `json:"group_ids"`
	StockPools  []StockPool     `json:"stock_pools"`
	Variants    []Variant       `json:"variants"`
}

type StockPool struct {
	Name     string `json:"name"`
	Unit     string `json:"stock_unit"`
	Quantity int32  `json:"quantity"`
}

type Variant struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Data        json.RawMessage `json:"data"`
	PriceMinor  int64           `json:"price_minor"`
	Currency    string          `json:"currency"`
	ChargeUnit  string          `json:"charge_unit"`
	StockCode   string          `json:"stock_code"`
	PoolNumber  int             `json:"pool_number"`
	Rates       []Rate          `json:"rates"`
}

type Rate struct {
	AgeGroupID int32 `json:"age_group_id"`
	IsMember   *bool `json:"is_member"`
}

type Store struct{ DB *sqlx.DB }

type Choices struct {
	Groups    json.RawMessage `json:"groups" db:"groups"`
	AgeGroups json.RawMessage `json:"age_groups" db:"age_groups"`
}

func (s Store) Choices(ctx context.Context) (Choices, error) {
	var choices Choices
	err := s.DB.GetContext(ctx, &choices, `SELECT
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id', id, 'name', name) ORDER BY lower(name), id)
			FROM st_group), '[]') AS groups,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id', id, 'name', age_group) ORDER BY lower(age_group), id)
			FROM et_user_age_groups WHERE age IS NOT NULL), '[]') AS age_groups`)
	return choices, err
}

func (s Store) namespace(ctx context.Context) (string, error) {
	var namespace string
	err := s.DB.GetContext(ctx, &namespace, tm2cycles.NamespaceQuery)
	return pq.QuoteIdentifier(namespace), err
}

func (s Store) Create(ctx context.Context, input CreateProduct) (int64, error) {
	var id int64
	data, err := json.Marshal(input)
	if err != nil {
		return id, err
	}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &id, "SELECT "+ns+".create_catalogue_product($1::jsonb)", string(data))
	}
	return id, err
}

func (s Store) List(ctx context.Context, page resourcequery.Page) ([]Product, resourcequery.PageInfo, error) {
	info := resourcequery.PageInfo{Limit: page.Limit, NextOffset: -1, Cursor: page.Cursor}
	products := []Product{}
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, info, err
	}
	offset := page.Offset
	if page.Cursor {
		offset = 0
	}
	err = s.DB.SelectContext(ctx, &products, "SELECT * FROM "+ns+".list_catalogue_products($1,$2,$3)",
		page.After, offset, page.Limit+1)
	if err != nil {
		return nil, info, err
	}
	if len(products) > page.Limit {
		products = products[:page.Limit]
		info.NextOffset = page.Offset + page.Limit
		info.NextCursor = products[len(products)-1].ID
	}
	return products, info, nil
}
