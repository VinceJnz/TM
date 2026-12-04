package api

import "encoding/json"

type TM2CatalogueProduct struct {
	ID          int64                 `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Visibility  string                `json:"visibility"`
	State       string                `json:"state"`
	Data        json.RawMessage       `json:"data"`
	GroupIDs    []int                 `json:"group_ids"`
	StockPools  []TM2StockPool        `json:"stock_pools"`
	Variants    []TM2CatalogueVariant `json:"variants"`
}

type TM2StockPool struct {
	ID       int64  `json:"id,omitempty"`
	Name     string `json:"name"`
	Unit     string `json:"stock_unit"`
	Quantity int32  `json:"quantity"`
}

type TM2CatalogueVariant struct {
	ID          int64              `json:"id,omitempty"`
	PoolID      int64              `json:"stock_pool_id,omitempty"`
	PoolNumber  int                `json:"pool_number,omitempty"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	ChargeUnit  string             `json:"charge_unit"`
	Currency    string             `json:"currency"`
	PriceMinor  int64              `json:"price_minor"`
	StockCode   string             `json:"stock_code"`
	Data        json.RawMessage    `json:"data,omitempty"`
	Rates       []TM2CatalogueRate `json:"rates"`
	Retired     bool               `json:"retired,omitempty"`
}

type TM2CatalogueRate struct {
	AgeGroupID int  `json:"age_group_id"`
	IsMember   bool `json:"is_member"`
}

type TM2NamedChoice struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type TM2CatalogueChoices struct {
	Groups    []TM2NamedChoice `json:"groups"`
	AgeGroups []TM2NamedChoice `json:"age_groups"`
}
