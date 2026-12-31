package handlerSecurityAudit

import (
	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/security"
	"github.com/gorilla/mux"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func Register(app *appCore.Config, r *mux.Router) {
	helpers.CapabilityRoute(r, "/securityAudit", "securityAudit", read(app)).Methods(http.MethodGet)
}

func read(app *appCore.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		session := helpers.RequiredSession(w, r, app.SessionIDKey)
		if session == nil {
			return
		}
		if !strings.EqualFold(session.AccessScope, "any") {
			helpers.WriteError(w, 403, "forbidden", "Audit access requires any scope")
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		var before int64
		limit := 25
		if err == nil && q.Has("before") {
			before, err = strconv.ParseInt(q.Get("before"), 10, 64)
		}
		if err == nil && q.Has("limit") {
			limit, err = strconv.Atoi(q.Get("limit"))
		}
		if err != nil || len(q["before"]) > 1 || len(q["limit"]) > 1 || before < 0 || limit < 1 || limit > 100 {
			helpers.WriteError(w, 400, "invalid_pagination", "Expected a nonnegative cursor and 1 to 100 items")
			return
		}
		rows, err := (security.Store{DB: app.Db}).Audit(r.Context(), before, limit+1)
		if err != nil {
			helpers.WriteDataError(w, err)
			return
		}
		if len(rows) > limit {
			rows = rows[:limit]
			w.Header().Set("X-Next-Cursor", strconv.FormatInt(rows[limit-1].ID, 10))
		}
		helpers.WriteJSON(w, 200, rows)
	}
}
