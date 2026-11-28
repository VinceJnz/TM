package handlerTrip

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/trips"
	"api-server/v2/models"
	"errors"
	"net/http"
	"strings"

	"github.com/gorilla/mux"
)

func (h *Handler) RegisterQuestionnaireRoutes(r *mux.Router) {
	const base = "/questionnaires"
	helpers.CapabilityRoute(r, base, "questionnaires", h.questionnaireList).Methods(http.MethodGet)
	helpers.CapabilityRoute(r, base, "questionnaires", h.publishLibraryQuestionnaire).Methods(http.MethodPost)
	helpers.CapabilityRoute(r, base+"/revisions/{id:[0-9]+}", "questionnaires", h.questionnaireRevision).Methods(http.MethodGet)
	helpers.CapabilityRoute(r, base+"/{id:[0-9]+}", "questionnaires", h.publishLibraryQuestionnaire).Methods(http.MethodPut)
	helpers.CapabilityRoute(r, base+"/{id:[0-9]+}", "questionnaires", h.retireQuestionnaire).Methods(http.MethodDelete)
}

func (h *Handler) questionnaireAdmin(w http.ResponseWriter, r *http.Request) bool {
	session := helpers.RequiredSession(w, r, h.appConf.SessionIDKey)
	if session == nil {
		return false
	}
	if !strings.EqualFold(session.AccessScope, "any") {
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Questionnaire administration requires any-scope access")
		return false
	}
	return true
}

func (h *Handler) questionnaireList(w http.ResponseWriter, r *http.Request) {
	if h.questionnaireAdmin(w, r) {
		h.listPublished(w, r, false)
	}
}

func (h *Handler) questionnaireChoices(w http.ResponseWriter, r *http.Request) {
	if helpers.RequiredSession(w, r, h.appConf.SessionIDKey) != nil {
		h.listPublished(w, r, true)
	}
}

func (h *Handler) listPublished(w http.ResponseWriter, r *http.Request, active bool) {
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	items, info, err := h.store.PublishedQuestionnaires(r.Context(), page, active)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, items, info)
}

func (h *Handler) questionnaireRevision(w http.ResponseWriter, r *http.Request) {
	if !h.questionnaireAdmin(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id <= 0 {
		return
	}
	result, err := h.store.PublishedQuestionnaire(r.Context(), id)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) publishLibraryQuestionnaire(w http.ResponseWriter, r *http.Request) {
	if !h.questionnaireAdmin(w, r) {
		return
	}
	var id int
	if r.Method != http.MethodPost {
		id = helpers.RouteID(w, r)
		if id <= 0 {
			return
		}
	}
	var input trips.PublishQuestionnaireInput
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_questionnaire", "Check the questionnaire fields")
		return
	}
	result, err := h.store.PublishLibraryQuestionnaire(r.Context(), id, input)
	if errors.Is(err, models.ErrQuestionnaire) {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_questionnaire", "Check the name, question labels, keys and choices")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) retireQuestionnaire(w http.ResponseWriter, r *http.Request) {
	if !h.questionnaireAdmin(w, r) {
		return
	}
	id := helpers.RouteID(w, r)
	if id <= 0 {
		return
	}
	if err := h.store.RetireQuestionnaire(r.Context(), id); err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getQuestionnaire(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.appConf.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id <= 0 {
		return
	}
	owner := session.UserID
	switch session.AccessScope {
	case "any":
		owner = 0
	case "own":
	default:
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Trip access required")
		return
	}
	result, err := h.store.TripQuestionnaire(r.Context(), id, owner)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) assignQuestionnaire(w http.ResponseWriter, r *http.Request) {
	session := helpers.RequiredSession(w, r, h.appConf.SessionIDKey)
	if session == nil {
		return
	}
	id := helpers.RouteID(w, r)
	if id <= 0 {
		return
	}
	if session.AccessScope != "own" && session.AccessScope != "any" {
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Trip editing permission required")
		return
	}
	var input struct {
		Previous *int `json:"previous_revision_id"`
		Revision *int `json:"revision_id"`
	}
	if err := helpers.DecodeJSONBody(r, &input); err != nil || input.Previous == nil || input.Revision == nil ||
		*input.Previous < 0 || *input.Revision < 0 {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_questionnaire", "Select a published questionnaire version")
		return
	}
	err := h.store.AssignQuestionnaire(r.Context(), id, session.UserID, session.AccessScope == "any", *input.Previous, *input.Revision)
	if errors.Is(err, models.ErrQuestionnaire) {
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_questionnaire", "Select an active questionnaire")
		return
	}
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
