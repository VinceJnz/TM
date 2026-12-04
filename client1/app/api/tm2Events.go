package api

type TM2EventDraft struct {
	Name                    string `json:"name"`
	Description             string `json:"description"`
	LeaderID                int    `json:"leader_user_id"`
	CommitteeID             int    `json:"committee_group_id"`
	StartsAt                string `json:"starts_at"`
	EndsAt                  string `json:"ends_at"`
	TimeZone                string `json:"time_zone"`
	BookingOpensAt          string `json:"booking_opens_at"`
	BookingClosesAt         string `json:"booking_closes_at"`
	CancellationCutoffAt    string `json:"cancellation_cutoff_at"`
	CancellationPenaltyBPS  int    `json:"cancellation_penalty_bps"`
	ResponseRetentionMonths int    `json:"response_retention_months"`
}

type TM2Event struct {
	TM2EventDraft
	ID                      int64  `json:"id"`
	State                   string `json:"state"`
	Version                 int64  `json:"version"`
	QuestionnaireRevisionID *int64 `json:"questionnaire_revision_id"`
}

type TM2EventChoices struct {
	Leaders        []TM2NamedChoice        `json:"leaders"`
	Committees     []TM2NamedChoice        `json:"committees"`
	Questionnaires []TM2NamedChoice        `json:"questionnaires"`
	Products       []TM2EventProductChoice `json:"products"`
}

type TM2EventProductChoice struct {
	ID       int              `json:"id"`
	Name     string           `json:"name"`
	Variants []TM2NamedChoice `json:"variants"`
}

type TM2EventProductAssignment struct {
	ProductID  int64   `json:"product_id"`
	VariantIDs []int64 `json:"variant_ids"`
	Required   bool    `json:"required_per_participant"`
}

type TM2EventProductSummary struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Required bool   `json:"required_per_participant"`
	Dates    int    `json:"reserved_dates"`
}
