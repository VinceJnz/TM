package helpers

import (
	"net/http"
	"net/url"
	"strconv"
)

// Existing clients omit version. Never interpret a malformed precondition as an unconditional delete.
func SecurityDeleteVersion(w http.ResponseWriter, r *http.Request) (*int64, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	values, supplied := query["version"]
	if err == nil && !supplied {
		return nil, true
	}
	if err == nil && len(values) == 1 {
		v, parseErr := strconv.ParseInt(values[0], 10, 64)
		if parseErr == nil && v > 0 {
			return &v, true
		}
	}
	WriteError(w, http.StatusBadRequest, "invalid_version", "Expected one positive edit version")
	return nil, false
}
