package handlerParallelBooking

import (
	"api-server/v2/localHandlers/helpers"
	"api-server/v2/modelMethods/parallelbooking"
	"encoding/json"
	"errors"
	"github.com/gorilla/mux"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (h Handler) inventory(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.store.ListInventory(r.Context())
		respond(w, 200, items, err)
		return
	}
	var item parallelbooking.Inventory
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&item)
	item.Name = strings.TrimSpace(item.Name)
	item.Location = strings.TrimSpace(item.Location)
	if err != nil || decoder.Decode(new(any)) != io.EOF || item.ID != 0 || item.Version != 0 || item.Retired || len([]rune(item.Name)) < 1 || len([]rune(item.Name)) > 200 ||
		strings.ContainsRune(item.Name, 0) || (item.Kind != "lodge" && item.Kind != "equipment") || item.Units < 1 || item.Units > 10000 ||
		item.CategoryID < 0 || !validInventoryLocation(item.Location) || (item.Kind == "equipment" && item.Location != "") {
		helpers.WriteError(w, 400, "invalid_inventory", "Enter a name, inventory type and number of units")
		return
	}
	item, err = h.store.RegisterInventory(r.Context(), item)
	if errors.Is(err, parallelbooking.ErrInventoryName) {
		helpers.WriteError(w, 409, "inventory_name_taken", "That inventory name is already in use")
		return
	}
	respond(w, 201, item, err)
}

func validInventoryLocation(location string) bool {
	return len([]rune(location)) <= 300 && !strings.ContainsRune(location, 0)
}

func (h Handler) inventoryCategories(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return
	}
	if r.Method == http.MethodGet {
		h.writeInventoryCategories(w, r)
		return
	}
	var item parallelbooking.InventoryCategory
	valid := decodeMembership(w, r, &item)
	item.Name = strings.TrimSpace(item.Name)
	if !valid || item.ID != 0 || item.Name == "" || len([]rune(item.Name)) > 100 || strings.ContainsRune(item.Name, 0) ||
		strings.EqualFold(item.Name, "Trip") || strings.EqualFold(item.Name, "Membership") || (item.Kind != "lodge" && item.Kind != "equipment") {
		helpers.WriteError(w, 400, "invalid_category", "Enter a category name and choose its booking rules")
		return
	}
	item, err := h.store.RegisterInventoryCategory(r.Context(), item)
	if errors.Is(err, parallelbooking.ErrInventoryName) {
		helpers.WriteError(w, 409, "category_name_taken", "That category name is already in use")
		return
	}
	respond(w, 201, item, err)
}

func (h Handler) writeInventoryCategories(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.InventoryCategories(r.Context())
	respond(w, 200, items, err)
}

func (h Handler) editInventory(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	var input parallelbooking.InventoryEdit
	valid := decodeMembership(w, r, &input)
	input.Name = strings.TrimSpace(input.Name)
	input.Location = strings.TrimSpace(input.Location)
	if !valid || input.Name == "" || len([]rune(input.Name)) > 200 || strings.ContainsRune(input.Name, 0) || !validInventoryLocation(input.Location) {
		helpers.WriteError(w, 400, "invalid_inventory", "Enter a name and a valid location for accommodation")
		return
	}
	err := h.store.UpdateInventory(r.Context(), id, input)
	if errors.Is(err, parallelbooking.ErrStaleInventory) {
		helpers.WriteError(w, 409, "stale_record", "This offering changed. Reload inventory before saving.")
		return
	}
	if errors.Is(err, parallelbooking.ErrInventoryName) {
		helpers.WriteError(w, 409, "inventory_name_taken", "That inventory name is already in use")
		return
	}
	respond(w, 204, nil, err)
}

func (h Handler) lodgeAllocations(w http.ResponseWriter, r *http.Request) {
	session := h.session(w, r)
	if session == nil {
		return
	}
	if session.AccessScope != "any" {
		helpers.WriteError(w, 403, "forbidden", "Inventory administration required")
		return
	}
	id := helpers.RouteID(w, r)
	if id == 0 {
		return
	}
	if r.Method == http.MethodGet {
		allocations, err := h.store.LodgeAllocations(r.Context(), id)
		respond(w, 200, allocations, err)
		return
	}
	var item parallelbooking.Allocation
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&item)
	arrival, arrivalErr := time.Parse("2006-01-02", item.Arrival)
	departure, departureErr := time.Parse("2006-01-02", item.Departure)
	if err != nil || decoder.Decode(new(any)) != io.EOF || item.ID != 0 || item.InventoryID != 0 || item.TripID <= 0 ||
		arrivalErr != nil || departureErr != nil || arrival.Year() < 1 || !departure.After(arrival) || departure.Sub(arrival) > 366*24*time.Hour || item.Beds < 1 || item.Beds > 10000 {
		helpers.WriteError(w, 400, "invalid_allocation", "Choose a trip, valid stay dates, and a number of beds")
		return
	}
	item.InventoryID = id
	item, err = h.store.AllocateLodge(r.Context(), item)
	switch {
	case errors.Is(err, parallelbooking.ErrLodgeCapacity):
		helpers.WriteError(w, 409, "lodge_capacity", "Insufficient lodge beds or an allocation already exists")
	case errors.Is(err, parallelbooking.ErrAllocationDates):
		helpers.WriteError(w, 400, "allocation_dates", "Lodge allocation must fall within the trip dates")
	default:
		respond(w, 201, item, err)
	}
}

func (h Handler) releaseAllocation(w http.ResponseWriter, r *http.Request) {
	id := h.inventoryID(w, r)
	if id == 0 {
		return
	}
	allocation, err := strconv.Atoi(mux.Vars(r)["allocation"])
	if err != nil || allocation <= 0 {
		helpers.WriteError(w, 400, "invalid_allocation", "Choose a lodge allocation")
		return
	}
	respond(w, 204, nil, h.store.ReleaseLodgeAllocation(r.Context(), id, allocation))
}
