package handlerTM2Catalogue

import (
	"errors"
	"net/http"
	"strings"

	"api-server/v2/app/appCore"
	service "api-server/v2/app/services/tm2catalogue"
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/tm2catalogue"
	"github.com/gorilla/mux"
	"github.com/lib/pq"
)

const resource = "tm2Catalogue"

type handler struct {
	app   *appCore.Config
	store tm2catalogue.Store
}

func Register(app *appCore.Config, router *mux.Router) {
	h := handler{app: app, store: tm2catalogue.Store{DB: app.Db}}
	helpers.CapabilityRoute(router, "/tm2/catalogue/admin", resource, h.list).Methods(http.MethodGet)
	helpers.CapabilityRoute(router, "/tm2/catalogue/admin", resource, h.create).Methods(http.MethodPost)
	helpers.CapabilityRoute(router, "/tm2/catalogue/admin/choices", resource, h.choices).Methods(http.MethodGet)
}

func (h handler) choices(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	choices, err := h.store.Choices(r.Context())
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, choices)
}

func (h handler) authorize(w http.ResponseWriter, r *http.Request) bool {
	session := helpers.RequiredSession(w, r, h.app.SessionIDKey)
	if session == nil {
		return false
	}
	if !strings.EqualFold(session.AccessScope, "any") {
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "Catalogue administration requires any scope.")
		return false
	}
	return true
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	page, ok := helpers.ReadResourcePage(w, r)
	if !ok {
		return
	}
	products, info, err := h.store.List(r.Context(), page)
	if err != nil {
		helpers.WriteDataError(w, err)
		return
	}
	helpers.WriteResourcePage(w, products, info)
}

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	var input tm2catalogue.CreateProduct
	if err := helpers.DecodeJSONBody(r, &input); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid product request.")
		return
	}
	id, err := (service.Service{Store: h.store}).Create(r.Context(), input)
	var pg *pq.Error
	switch {
	case errors.Is(err, service.ErrInvalidProduct):
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_product", err.Error())
	case errors.As(err, &pg) && pg.Code == "23505":
		helpers.WriteError(w, http.StatusConflict, "duplicate_catalogue_choice", "A group or age-and-membership rate was selected more than once.")
	case errors.As(err, &pg) && pg.Code == "23503":
		helpers.WriteError(w, http.StatusUnprocessableEntity, "invalid_catalogue_choice", "Select existing security groups and age groups.")
	case err != nil:
		helpers.WriteDataError(w, err)
	default:
		helpers.WriteJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}
