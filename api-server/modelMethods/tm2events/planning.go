package tm2events

import (
	"context"
	"encoding/json"
)

type PlanResult struct {
	Status string `json:"status" db:"result"`
	ID     int64  `json:"id,omitempty" db:"trip_id"`
}

// Each row has its own atomic operation. A cancelled batch can safely be
// resubmitted because the original name and start remain reserved on edit.
func (s Store) Plan(ctx context.Context, action string, id int, version int64, draft Draft) (PlanResult, error) {
	var result PlanResult
	raw, err := json.Marshal(draft)
	if err != nil {
		return result, err
	}
	err = s.DB.GetContext(ctx, &result, `SELECT result,trip_id FROM plan_event($1,$2,$3,$4::jsonb)`, action, id, version, string(raw))
	return result, err
}
