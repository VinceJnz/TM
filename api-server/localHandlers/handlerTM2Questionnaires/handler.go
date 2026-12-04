package handlerTM2Questionnaires

import (
	"errors"
	"net/http"
	"strings"

	"api-server/v2/app/appCore"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2questionnaires"
	"api-server/v2/models"
	"github.com/gorilla/mux"
)

const resource = "tm2Questionnaires"

type handler struct {
	app   *appCore.Config
	store tm2questionnaires.Store
}

func Register(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2questionnaires.Store{DB: app.Db}}
	const base = "/tm2/questionnaires"
	helpers.CapabilityRoute(router, base, resource, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base, resource, h.publish).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, base+"/revisions/{id:[0-9]+}", resource, h.revision).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}", resource, h.publish).Methods(http.MethodPut)
	helpers.CapabilityRoute(router, base+"/{id:[0-9]+}", resource, h.retire).Methods(http.MethodDelete)
}

func (h handler) authorize(w http.ResponseWriter, r *http.Request) *models.Session {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session != nil && !strings.EqualFold(session.AccessScope, "any") {
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Questionnaire administration requires any scope.")
		return nil
	}
	return session
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	if h.authorize(w, r) == nil {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.List(r.Context(), page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, items, info)
}

func (h handler) revision(w http.ResponseWriter, r *http.Request) {
	if h.authorize(w, r) == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	result, err := h.store.Revision(r.Context(), id)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, result)
}

func (h handler) publish(w http.ResponseWriter, r *http.Request) {
	session := h.authorize(w, r)
	if session == nil {
		return
	}
	id := 0
	if r.Method == http.MethodPut {
		id = helpers.RouteID(w, r)
		if id == 0 {
			return
		}
	}
	var input tm2questionnaires.PublishInput
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid questionnaire request.")
		return
	}
	result, err := h.store.Publish(r.Context(), id, session.UserID, input)
	if errors.Is(err, models.ErrQuestionnaire) {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_questionnaire", "Check the name, question labels, keys and choices.")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, result)
}

func (h handler) retire(w http.ResponseWriter, r *http.Request) {
	if h.authorize(w, r) == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if err := h.store.Retire(r.Context(), id); err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
