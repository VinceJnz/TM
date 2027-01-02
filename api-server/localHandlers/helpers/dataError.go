package helpers

import (
	"api-server/v2/modelMethods/paymentLedger"
	"api-server/v2/models"
	"context"
	"database/sql"
	"errors"
	"github.com/lib/pq"
	"net/http"
)

func IsUsernameConflict(err error) bool {
	var databaseError *pq.Error
	return errors.As(err, &databaseError) && databaseError.Code == "23505" &&
		(databaseError.Constraint == "users_username_unique" ||
			databaseError.Constraint == "users_username_case_insensitive_unique")
}

func WriteDataError(w http.ResponseWriter, err error) {
	code, kind, message := 500, "internal_error", "Internal server error"
	var databaseError *pq.Error
	switch {
	case IsUsernameConflict(err):
		code, kind, message = 409, "username_taken", "That username is already taken."
	case errors.Is(err, models.ErrStaleRecord):
		code, kind, message = 409, "stale_record", "This record changed. Reload it before saving your edits."
	case errors.Is(err, sql.ErrNoRows):
		code, kind, message = 404, "not_found", "Record not found"
	case errors.Is(err, paymentLedger.ErrVoucherUnavailable):
		code, kind, message = 409, "invalid_voucher", "Voucher was unavailable on the payment date"
	case errors.Is(err, paymentLedger.ErrValidation):
		code, kind, message = 422, "invalid_input", "Invalid financial input"
	case errors.Is(err, paymentLedger.ErrCapacity), errors.Is(err, paymentLedger.ErrConcurrentChange), errors.Is(err, paymentLedger.ErrLedgerConflict):
		code, kind, message = 409, "conflict", "Operation conflicts with booking capacity, concurrent changes or the ledger balance"
	case errors.As(err, &databaseError) && databaseError.Constraint == "protected_permission_key":
		code, kind, message = 409, "protected_permission_key", "This system reference cannot be removed."
	case errors.As(err, &databaseError) && databaseError.Constraint == "required_sysadmin_grant":
		code, kind, message = 409, "required_sysadmin_grant", "SysAdmin must retain this permission."
	case errors.As(err, &databaseError) && databaseError.Constraint == "effective_security_admin_required":
		code, kind, message = 409, "security_admin_required", "At least one active account must retain security administration permissions."
	case errors.As(err, &databaseError) && databaseError.Constraint == "et_user_age_groups_age_no_overlap":
		code, kind, message = 409, "age_range_overlap", "This range overlaps another age group."
	case errors.As(err, &databaseError) && databaseError.Constraint == "et_user_age_groups_age_valid":
		code, kind, message = 422, "invalid_age_range", "Enter a non-empty range starting at age zero or older."
	case errors.As(err, &databaseError) && (databaseError.Code == "23503" || databaseError.Code == "23514" || databaseError.Code == "23505"):
		code, kind, message = 409, "conflict", "Operation conflicts with existing data"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		code, kind, message = 503, "unavailable", "Operation timed out or was cancelled"
	}
	WriteError(w, code, kind, message)
}
