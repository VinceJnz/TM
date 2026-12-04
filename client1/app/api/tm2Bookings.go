package api

type TM2Booking struct {
	ID          int64  `json:"id"`
	EventID     *int64 `json:"event_id"`
	Title       string `json:"title"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	State       string `json:"state"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type TM2DirectOffer struct {
	ID          int64  `json:"id"`
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	VariantName string `json:"variant_name"`
	Description string `json:"description"`
	ChargeUnit  string `json:"charge_unit"`
	PriceMinor  int64  `json:"price_minor"`
	Currency    string `json:"currency"`
}

type TM2DirectDraft struct {
	VariantID  int64  `json:"variant_id"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	Quantity   int32  `json:"quantity"`
	PriceMinor int64  `json:"price_minor"`
	Currency   string `json:"currency"`
}
