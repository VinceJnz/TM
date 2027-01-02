package migrations

import (
	"api-server/v2/app/authorization"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

//go:embed fresh/baseline.sql
var freshBaseline string

const freshBaselineThrough = "0039_security_admin_lockout.sql"

// ApplyFresh installs the consolidated snapshot for an empty schema only.
// Its ledger entries preserve the upgrade path shared with existing databases.
func ApplyFresh(ctx context.Context, db *sqlx.DB) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(7462026)"); err != nil {
		return err
	}
	var occupied bool
	if err := tx.GetContext(ctx, &occupied, `SELECT EXISTS (
		SELECT 1 FROM pg_class WHERE relnamespace = current_schema()::regnamespace
		UNION ALL
		SELECT 1 FROM pg_proc WHERE pronamespace = current_schema()::regnamespace
	)`); err != nil {
		return err
	}
	if occupied {
		return errors.New("the fresh baseline requires an empty schema")
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version text PRIMARY KEY, checksum text NOT NULL,
		applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, freshBaseline); err != nil {
		return fmt.Errorf("fresh baseline failed: %w", err)
	}
	for _, name := range Names() {
		data, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		checksum := sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,checksum,compatible_since)
			VALUES($1,$2,NULLIF($3,''))`, name, hex.EncodeToString(checksum[:]), compatibleSince[name]); err != nil {
			return err
		}
		if name == freshBaselineThrough {
			if err := tx.Commit(); err != nil {
				return err
			}
			return apply(ctx, db, false, true)
		}
	}
	return fmt.Errorf("fresh baseline version %s is missing from the migration chain", freshBaselineThrough)
}

// Only ApplyFresh reconciles templates. Never overwrite local policy on upgrade.
func installDefaults(ctx context.Context, tx *sqlx.Tx) error {
	defaults, _ := authorization.Defaults()
	payload, err := json.Marshal(defaults)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `
		CREATE TEMP TABLE install_defaults ON COMMIT DROP AS
		SELECT g.id AS group_id,r.id AS resource_id,l.id AS access_level_id,s.id AS access_scope_id
		FROM jsonb_to_recordset($1::jsonb) AS d("Group" text,"Resource" text,"Method" text,"Scope" text)
		JOIN st_group g ON g.system_key=d."Group"
		JOIN et_resource r ON r.system_key=d."Resource"
		JOIN et_access_level l ON l.system_key=d."Method"
		JOIN et_access_scope s ON s.system_key=d."Scope"`, string(payload)); err != nil {
		return err
	}
	var count int
	if err = tx.GetContext(ctx, &count, `SELECT count(*) FROM pg_temp.install_defaults`); err != nil {
		return err
	}
	if count != len(defaults) {
		return errors.New("incomplete permission catalogue")
	}
	_, err = tx.ExecContext(ctx, `
		DELETE FROM st_group_resource gr USING st_group g
		WHERE gr.group_id=g.id AND g.system_key IN ('sysadmin','admin','user')
		  AND NOT EXISTS (SELECT 1 FROM pg_temp.install_defaults d
		      WHERE (d.group_id,d.resource_id,d.access_level_id,d.access_scope_id)
		          =(gr.group_id,gr.resource_id,gr.access_level_id,gr.access_scope_id));
		INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
		SELECT group_id,resource_id,access_level_id,access_scope_id FROM pg_temp.install_defaults
		EXCEPT SELECT group_id,resource_id,access_level_id,access_scope_id FROM st_group_resource;`)
	return err
}
