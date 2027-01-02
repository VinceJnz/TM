package migrations

import (
	"api-server/v2/internal/testdb"
	"api-server/v2/modelMethods/authentication"
	"api-server/v2/modelMethods/permissions"
	"context"
	"errors"
	"github.com/lib/pq"
	"testing"
)

func TestPermissionKeysAndUpgrade(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t, "")
	if err := ApplyFresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
        INSERT INTO st_users(id,name,username,email,user_account_status_id)
        SELECT 101,'Synthetic','synthetic','synthetic@example.test',id FROM et_user_account_status WHERE system_key='active';
        INSERT INTO st_user_group(user_id,group_id) SELECT 101,id FROM st_group WHERE system_key='sysadmin';
        UPDATE st_group SET name='System operators' WHERE system_key='sysadmin';
        UPDATE et_resource SET name='System checks' WHERE system_key='operations';
        UPDATE et_access_level SET name='View' WHERE system_key='GET';
        UPDATE et_access_scope SET name='All records' WHERE system_key='any';
        INSERT INTO et_resource(name) VALUES ('operations');
    `); err != nil {
		t.Fatal(err)
	}
	store := authentication.Store{DB: db}
	grant, err := store.Capability(ctx, 101, "operations", "GET")
	if err != nil || grant.AccessScope != "any" {
		t.Fatal(grant, err)
	}
	menu, err := store.MenuCapabilities(ctx, 101)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range menu {
		if item.Name == "operations" && item.AccessLevel == "GET" && item.AccessScope == "any" {
			found = true
		}
	}
	if !found {
		t.Fatal("renaming a display label removed menu access")
	}
	for _, query := range []string{
		"UPDATE et_resource SET system_key='operations' WHERE name='operations'",
		"UPDATE et_access_level SET system_key=NULL WHERE system_key='GET'",
		"DELETE FROM et_access_scope WHERE system_key='any'",
		"DELETE FROM st_group_resource WHERE resource_id=(SELECT id FROM et_resource WHERE system_key='operations')",
	} {
		_, err = db.Exec(query)
		var e *pq.Error
		if !errors.As(err, &e) || (e.Constraint != "protected_permission_key" && e.Constraint != "required_sysadmin_grant") {
			t.Fatalf("unprotected: %s: %v", query, err)
		}
	}
	if _, err = db.Exec(`DELETE FROM st_group_resource WHERE resource_id=(SELECT id FROM et_resource WHERE system_key='gmailcert')`); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, db, false); err != nil {
		t.Fatal(err)
	}
	r, err := permissions.Inspect(ctx, db)
	if err != nil || r.Validate() != nil || r.MissingDefaults != 2 || !r.ActiveSysAdmin || !r.EffectiveAdmin {
		t.Fatal(r, err)
	}
	// Simulate a policy mismatch as the migration owner. Verification must
	// reject it without changing the database to match the running binary.
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`CREATE OR REPLACE FUNCTION required_sysadmin_grants()
		RETURNS TABLE(resource text,method text,scope text)
		LANGUAGE sql IMMUTABLE AS $$ SELECT 'users'::text,'GET'::text,'any'::text $$`); err != nil {
		t.Fatal(err)
	}
	if err = permissions.Check(ctx, tx); err == nil {
		t.Fatal("altered mandatory policy passed preflight")
	}
}
