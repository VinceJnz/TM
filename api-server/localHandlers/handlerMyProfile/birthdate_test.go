package handlerMyProfile

import (
	"api-server/v2/app/appCore"
	"api-server/v2/internal/testdb"
	"api-server/v2/migrations"
	"api-server/v2/models"
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
)

func TestProfileBirthDateWithOldAgeGroup(t *testing.T) {
	db := testdb.Open(t, "")
	if err := migrations.Apply(context.Background(), db, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO st_users(id,name,username,email,user_age_group_id,user_account_hidden)
		VALUES (1,'Test Walker','walker','walker@example.test',
		(SELECT id FROM et_user_age_groups WHERE lower(age_group)='infant'),true),
		(2,'Other Walker','other','other@example.test',NULL,false)`); err != nil {
		t.Fatal(err)
	}
	app := appCore.New(false)
	app.Db = db
	router := mux.NewRouter()
	New(app).RegisterRoutes(router, "/myProfile")
	call := func(method string, body []byte, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/myProfile", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(context.WithValue(r.Context(), app.SessionIDKey, &models.Session{UserID: 1, AccessScope: "own"}))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s /myProfile returned %d, want %d", method, w.Code, status)
		}
		return w
	}
	read := func() models.ProfileDTO {
		t.Helper()
		var profile models.ProfileDTO
		if err := json.Unmarshal(call("GET", nil, 200).Body.Bytes(), &profile); err != nil {
			t.Fatal(err)
		}
		return profile
	}
	save := func(p models.ProfileDTO, day string, status int) {
		t.Helper()
		body, err := json.Marshal(models.ProfileWrite{Version: p.Version, Name: p.Name, Email: p.Email,
			BirthDate: day, AccountHidden: p.AccountHidden})
		if err != nil {
			t.Fatal(err)
		}
		call("PUT", body, status)
	}
	before := read()
	if !before.BirthDate.IsZero() {
		t.Fatal("expected a missing birth date")
	}
	for _, invalid := range []string{"", "1899-12-31", "1991-02-29", "2999-01-01"} {
		save(before, invalid, 422)
	}
	save(before, "1992-02-29", 200)
	save(before, "1990-05-06", 409)
	saved := read()
	if saved.BirthDate.Format(time.DateOnly) != "1992-02-29" || !saved.AccountHidden || saved.Version <= before.Version {
		t.Fatal("profile did not retain the calendar date, privacy setting and new version")
	}
	save(saved, "1948-02-29T00:00:00+12:00", 200)
	if read().BirthDate.Format(time.DateOnly) != "1948-02-29" {
		t.Fatal("the birth date moved across a time zone boundary")
	}
	var unchanged bool
	if err := db.Get(&unchanged, `SELECT EXISTS(SELECT 1 FROM st_users u JOIN et_user_age_groups a ON a.id=u.user_age_group_id
		WHERE u.id=1 AND lower(a.age_group)='infant') AND EXISTS(SELECT 1 FROM st_users WHERE id=2 AND user_birth_date IS NULL)`); err != nil || !unchanged {
		t.Fatal("profile edit affected an administrative field or another account", err)
	}
}
