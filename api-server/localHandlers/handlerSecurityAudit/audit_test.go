package handlerSecurityAudit

import (
	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/localHandlers/handlerSecurityGroup"
	"api-server/v2/localHandlers/handlerSecurityGroupResource"
	"api-server/v2/localHandlers/handlerSecurityUserGroup"
	"api-server/v2/migrations"
	"api-server/v2/models"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/mux"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuditAndVersionedRemovals(t *testing.T) {
	db := testdb.Open(t, "")
	if err := migrations.Apply(context.Background(), db, false); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	Register(app, router)
	handlerSecurityGroup.New(app).RegisterRoutes(router, "/securityGroup")
	handlerSecurityGroupResource.New(app).RegisterRoutes(router, "/securityGroupResource")
	handlerSecurityUserGroup.New(app).RegisterRoutes(router, "/securityUserGroup")
	if router.Get("capability:securityAudit") == nil {
		t.Fatal("missing capability")
	}
	call := func(method, path, scope string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if scope != "" {
			req = req.WithContext(context.WithValue(req.Context(), app.SessionIDKey, &models.Session{UserID: 101, AccessScope: scope}))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, want)
		}
		return w
	}
	call("GET", "/securityAudit", "", 401)
	call("GET", "/securityAudit", "own", 403)
	for _, params := range []string{"?limit=101", "?before=-1", "?before=bad", "?limit=2&limit=3"} {
		call("GET", "/securityAudit"+params, "any", 400)
	}
	var granted int
	if err := db.Get(&granted, `SELECT count(*) FROM st_group_resource gr JOIN st_group g ON g.id=gr.group_id
 JOIN et_resource r ON r.id=gr.resource_id JOIN et_access_level l ON l.id=gr.access_level_id
 JOIN et_access_scope s ON s.id=gr.access_scope_id WHERE g.system_key='sysadmin'
 AND lower(r.name) IN ('securityaudit','operations') AND lower(l.name)='get' AND lower(s.name)='any'`); err != nil || granted != 2 {
		t.Fatal("incorrect grants", granted, err)
	}
	_, err := db.Exec(`INSERT INTO st_users(id,name,username,email) VALUES (101,'Only test','audit-test','test@example.invalid');
 INSERT INTO st_group(id,name) VALUES (901,'Test team');
 INSERT INTO st_user_group(id,user_id,group_id) VALUES(902,101,901);
 INSERT INTO st_group_resource(id,group_id,resource_id,access_level_id,access_scope_id)
 SELECT 903,901,r.id,l.id,s.id FROM et_resource r CROSS JOIN et_access_level l CROSS JOIN et_access_scope s
 WHERE lower(r.name)='operations' AND lower(l.name)='get' AND lower(s.name)='any';
 INSERT INTO at_security_audit(actor,resource,operation,record_id,request_id,before_data,after_data)
 VALUES('database:private','st_group','INSERT',901,'private','{"private":1}',NULL),
 ('user:101','st_user_group','UPDATE',902,'private',NULL,'{"private":2}')`)
	if err != nil {
		t.Fatal(err)
	}
	first := call("GET", "/securityAudit?limit=1", "any", 200)
	var rows []map[string]any
	if err = json.Unmarshal(first.Body.Bytes(), &rows); err != nil || len(rows) != 1 || len(rows[0]) != 6 || rows[0]["actor_id"] != "101" ||
		first.Header().Get("Cache-Control") != "no-store" || strings.Contains(first.Body.String(), "private") {
		t.Fatal("unexpected audit response", err)
	}
	cursor := first.Header().Get("X-Next-Cursor")
	if cursor == "" || rows[0]["id"] != cursor {
		t.Fatal("missing cursor")
	}
	next := call("GET", "/securityAudit?before="+cursor+"&limit=1", "any", 200)
	if strings.Contains(next.Body.String(), "private") || !strings.Contains(next.Body.String(), `"actor_id":null`) {
		t.Fatal("unsafe or repeated audit page")
	}
	for _, path := range []string{"/securityUserGroup/902", "/securityGroupResource/903", "/securityGroup/901"} {
		call("DELETE", path+"?version=1", "own", 403)
		for _, value := range []string{"", "0", "-1", "bad", "1&version=2"} {
			call("DELETE", path+"?version="+value, "any", 400)
		}
		if w := call("DELETE", path+"?version=2", "any", 409); !strings.Contains(w.Body.String(), "stale_record") {
			t.Fatal("expected stale version")
		}
		call("DELETE", path+"?version=1", "any", 200)
		call("DELETE", path+"?version=1", "any", 409)
	}
	var group int
	if err = db.Get(&group, "INSERT INTO st_group(name) VALUES('Older caller') RETURNING id"); err != nil {
		t.Fatal(err)
	}
	call("DELETE", fmt.Sprintf("/securityGroup/%d", group), "any", 200)
}
