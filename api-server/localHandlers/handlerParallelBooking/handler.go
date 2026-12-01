package handlerParallelBooking

import (
	"api-server/v2/app/appCore"
	"api-server/v2/internal/bookingschema"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"api-server/v2/models"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type Handler struct {
	store parallelbooking.Store
	key   appCore.ContextKey
}

func Register(app *appCore.Config, router *mux.Router, schema string) {
	h := Handler{parallelbooking.Store{DB: app.Db, Schema: bookingschema.Name(schema)}, app.SessionIDKey}
	const base = "/booking-v2"
	const member = "bookingV2"
	const organiser = "bookingV2Organiser"
	helpers.CapabilityRoute(router, base+"/trips", member, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/trips/{id:[0-9]+}/attendance", member, h.attend).Methods(http.MethodPost, http.MethodDelete)
	helpers.CapabilityRoute(router, base+"/organiser", organiser, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/organiser", organiser, h.create).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/organiser/{id:[0-9]+}/roster", organiser, h.roster).Methods(http.MethodGet)
}

func (h Handler) session(w http.ResponseWriter, r *http.Request) *models.Session {
	session := helpers.RequiredSession(w, r, h.key)
	if session != nil && session.AccessScope != "own" && session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Booking access required")
		return nil
	}
	return session
}

func respond(w http.ResponseWriter, status int, result any, err error) {
	if errors.Is(err, parallelbooking.ErrUnavailable) {
		helpers.WriteError(w, 404, "unavailable", "Trip unavailable")
	} else if err != nil {
		log.Printf("parallel booking operation failed: %v", err)
		helpers.WriteError(w, 500, "internal_error", "Booking operation failed")
	} else if status == http.StatusNoContent {
		w.WriteHeader(status)
	} else {
		helpers.WriteJSON(w, status, result)
	}
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	trips, err := h.store.List(r.Context(), session.UserID)
	respond(w, 200, trips, err)
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Trip administration required")
		return
	}
	var input struct {
		Title        string `json:"title"`
		Date         string `json:"date"`
		EndDate      string `json:"end_date"`
		Requirements string `json:"requirements"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&input)
	input.Title = strings.TrimSpace(input.Title)
	if input.EndDate == "" {
		input.EndDate = input.Date
	}
	start, dateErr := time.Parse("2006-01-02", input.Date)
	end, endErr := time.Parse("2006-01-02", input.EndDate)
	if err != nil || decoder.Decode(new(any)) != io.EOF || len(input.Title) == 0 || len([]rune(input.Title)) > 200 ||
		len([]rune(input.Requirements)) > 4000 || dateErr != nil || endErr != nil || end.Before(start) || strings.HasPrefix(input.Date, "0000") ||
		strings.ContainsRune(input.Title, 0) || strings.ContainsRune(input.Requirements, 0) {
		helpers.WriteError(w, 400, "invalid_trip", "Enter a title, valid trip dates, and requirements within the form limits")
		return
	}
	id, err := h.store.Create(r.Context(), input.Title, input.Date, input.EndDate, input.Requirements, session.UserID)
	respond(w, 201, map[string]int{"id": id}, err)
}

func (h Handler) attend(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if r.Method == http.MethodDelete {
		respond(w, 204, nil, h.store.Cancel(r.Context(), id, session.UserID))
		return
	}
	respond(w, 204, nil, h.store.Join(r.Context(), id, session.UserID))
}

func (h Handler) roster(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	names, err := h.store.Roster(r.Context(), id, session.UserID, session.AccessScope == "any")
	respond(w, 200, names, err)
}
