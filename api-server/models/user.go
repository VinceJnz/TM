package models

import (
	"errors"
	"time"

	"github.com/guregu/null/v5/zero"
)

type AccountStatus int

const (
	AccountNew AccountStatus = iota
	AccountVerified
	AccountActive
	AccountDisabled
	AccountSRPResetRequired
	AccountForDeletion
	AccountWebAuthnResetResetRequired
)

type User struct {
	Version         int64       `json:"-" db:"version"`
	ID              int         `json:"id" db:"id"`
	Name            string      `json:"name" db:"name"`
	Username        string      `json:"username" db:"username"` //WebAuthn json:"displayName"
	Email           zero.String `json:"email" db:"email"`
	Address         zero.String `json:"user_address" db:"user_address"`
	MemberCode      zero.String `json:"member_code" db:"member_code"`
	BirthDate       zero.Time   `json:"user_birth_date" db:"user_birth_date"` //This can be used to calculate what age group to apply
	UserAgeGroupID  zero.Int    `json:"user_age_group_id" db:"user_age_group_id"`
	MemberStatusID  zero.Int    `json:"member_status_id" db:"member_status_id"`
	MemberStatus    zero.String `json:"member_status" db:"member_status"`
	Password        zero.String `json:"user_password" db:"user_password"` // SECURITY: Never expose password hash in API responses via models, use explicit DTOs instead
	AccountStatusID zero.Int    `json:"user_account_status_id" db:"user_account_status_id"`
	AccountHidden   zero.Bool   `json:"user_account_hidden" db:"user_account_hidden"`
	Provider        zero.String `json:"provider" db:"provider"`       // OAuth provider name (e.g., "google", "facebook")
	ProviderID      zero.String `json:"provider_id" db:"provider_id"` // OAuth provider user ID
	Created         time.Time   `json:"created" db:"created"`
	Modified        time.Time   `json:"modified" db:"modified"`
}

type LoginWithPasswordPayload struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"user_password"`
}

type UserAgeGroups struct {
	ID       int       `json:"id" db:"id"`
	AgeGroup string    `json:"age_group" db:"age_group"`
	Age      *string   `json:"age,omitempty" db:"age"`
	Created  time.Time `json:"created" db:"created"`
	Modified time.Time `json:"modified" db:"modified"`
}

type UserAccountStatus struct {
	ID          int       `json:"id" db:"id"`
	Status      string    `json:"status" db:"status"`
	Description string    `json:"description" db:"description"`
	Created     time.Time `json:"created" db:"created"`
	Modified    time.Time `json:"modified" db:"modified"`
}

type UserPayments struct {
	ID            int         `json:"id" db:"id"`
	BookingID     int         `json:"booking_id" db:"booking_id"`
	PaymentDate   zero.Time   `json:"payment_date" db:"payment_date"`
	Amount        Money       `json:"amount" db:"amount"`
	PaymentMethod zero.String `json:"payment_method" db:"payment_method"`
	StripeSession zero.String `json:"stripe_session_id" db:"stripe_session_id"`
	Created       time.Time   `json:"created" db:"created"`
	Modified      time.Time   `json:"modified" db:"modified"`
}

type PaymentRefund struct {
	ProviderRefundID zero.String `json:"provider_refund_id,omitempty" db:"provider_refund_id"`
	ID               int         `json:"id" db:"id"`
	PaymentID        int         `json:"payment_id" db:"payment_id"`
	RefundDate       zero.Time   `json:"refund_date" db:"refund_date"`
	Amount           Money       `json:"amount" db:"amount"`
	Reason           zero.String `json:"reason" db:"reason"`
	ExternalRef      zero.String `json:"external_ref" db:"external_ref"`
	Created          time.Time   `json:"created" db:"created"`
	Modified         time.Time   `json:"modified" db:"modified"`
}

var ErrWebAuthnCredentialExists = errors.New("WebAuthn credential already exists for this user")

func (u User) UserActive() bool {
	return u.AccountStatusID.Int64 == int64(AccountActive)
}

type UserDeviceRegistration struct {
	ID            int         `json:"id" db:"id"`
	Name          string      `json:"name" db:"name"`
	Username      string      `json:"username" db:"username"` //WebAuthn json:"displayName"
	Email         zero.String `json:"email" db:"email"`
	Address       zero.String `json:"user_address" db:"user_address"`
	BirthDate     zero.Time   `json:"user_birth_date" db:"user_birth_date"` //This can be used to calculate what age group to apply
	Password      zero.String `json:"user_password" db:"user_password"`     //This will probably not be used (see: salt, verifier)
	AccountHidden zero.Bool   `json:"user_account_hidden" db:"user_account_hidden"`
	DeviceName    string      `json:"device_name" db:"device_name"` // User-defined name for the device
}

func (u *UserDeviceRegistration) User() *User {
	return &User{
		ID:            u.ID,
		Username:      u.Username,
		Email:         u.Email,
		Name:          u.Name,
		Address:       u.Address,
		BirthDate:     u.BirthDate,
		Password:      u.Password,
		AccountHidden: u.AccountHidden,
	}
}

func (u *UserDeviceRegistration) IsValid() error {
	if u.Username == "" {
		return errors.New("username is required")
	}
	if u.Email.String == "" {
		return errors.New("email is required")
	}
	if u.Name == "" {
		return errors.New("name is required")
	}
	if u.DeviceName == "" {
		return errors.New("device_name is required")
	}
	return nil
}

func (u *User) Equal(other *User) bool {
	return u.ID == other.ID &&
		u.Name == other.Name &&
		u.Username == other.Username &&
		u.Email.String == other.Email.String &&
		u.Address.String == other.Address.String &&
		u.MemberCode.String == other.MemberCode.String &&
		u.BirthDate.Time.Equal(other.BirthDate.Time) &&
		u.MemberStatusID.Int64 == other.MemberStatusID.Int64 &&
		u.AccountStatusID.Int64 == other.AccountStatusID.Int64 &&
		u.AccountHidden.Bool == other.AccountHidden.Bool
}
