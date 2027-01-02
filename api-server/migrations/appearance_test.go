package migrations

import (
	"api-server/v2/internal/testdb"
	"testing"
)

func TestAppearanceUpgradeGrantsAdoptedLowercaseMethods(t *testing.T) {
	// Exercise the actual historical upgrade. Later migrations protect these keys.
	db := testdb.Open(t, "CREATE TABLE schema_migrations(version text PRIMARY KEY,checksum text NOT NULL,applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP)")
	for _, name := range Names() {
		if name > "0038_builtin_group_keys.sql" {
			break
		}
		if name == "0037_site_appearance.sql" {
			if _, err := db.Exec("UPDATE et_access_level SET name=lower(name)"); err != nil {
				t.Fatal(err)
			}
		}
		ddl, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(ddl)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var grants []struct {
		Group  string `db:"system_key"`
		Method string `db:"method"`
	}
	err := db.Select(&grants, `
 SELECT g.system_key, lower(method.name) AS method
 FROM st_group_resource gr
 JOIN st_group g ON g.id=gr.group_id
 JOIN et_resource resource ON resource.id=gr.resource_id
 JOIN et_access_level method ON method.id=gr.access_level_id
 JOIN et_access_scope scope ON scope.id=gr.access_scope_id
 WHERE lower(resource.name)='siteappearance' AND lower(scope.name)='any'
 ORDER BY gr.group_id, method`)
	if err != nil {
		t.Fatal(err)
	}
	if len(grants) != 2 || grants[0].Group != "sysadmin" || grants[0].Method != "get" || grants[1].Group != "sysadmin" || grants[1].Method != "put" {
		t.Fatalf("expected only the security administrator's read and write grants, got %+v", grants)
	}
}
