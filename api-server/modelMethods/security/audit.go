package security

import (
	"context"
	"time"
)

// AuditEntry deliberately excludes before/after data, request IDs and raw actor strings.
type AuditEntry struct {
	ID         int64     `json:"id,string" db:"id"`
	RecordedAt time.Time `json:"recorded_at" db:"recorded_at"`
	ActorID    *string   `json:"actor_id" db:"actor_id"`
	Resource   string    `json:"resource" db:"resource"`
	RecordID   int       `json:"record_id" db:"record_id"`
	Operation  string    `json:"operation" db:"operation"`
}

func (s Store) Audit(ctx context.Context, before int64, limit int) ([]AuditEntry, error) {
	rows := []AuditEntry{}
	const columns = `SELECT id,recorded_at,substring(actor from '^user:([1-9][0-9]{0,18})$') AS actor_id,
    CASE WHEN resource IN ('account','profile_email','st_group','st_group_resource','st_user_group') THEN resource ELSE 'other' END AS resource,
    record_id,CASE WHEN operation IN ('INSERT','UPDATE','DELETE') THEN operation ELSE 'OTHER' END AS operation
    FROM at_security_audit`
	var err error
	if before == 0 {
		err = s.DB.SelectContext(ctx, &rows, columns+" ORDER BY id DESC LIMIT $1", limit)
	} else {
		err = s.DB.SelectContext(ctx, &rows, columns+" WHERE id < $1 ORDER BY id DESC LIMIT $2", before, limit)
	}
	return rows, err
}
