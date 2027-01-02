package authentication

import (
	"api-server/v2/app/services/profiles"
	store "api-server/v2/modelMethods/authentication"
	"api-server/v2/models"
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/guregu/null/v5/zero"
)

var ErrToken = errors.New("invalid verification token")
var ErrRegistration = errors.New("invalid registration")
var ErrUsernameTaken = errors.New("username already taken")
var ErrEmailTaken = errors.New("email already taken")

const registrationPurpose = "registration-verification"

// Both signup methods require a calendar date. Age ranges are applied when a
// service is used, so a missing rate or a gap in the catalogue cannot block signup.
func registrationBirthDate(value zero.Time) (zero.Time, error) {
	if !value.Valid {
		return zero.Time{}, ErrRegistration
	}
	day, err := profiles.CalendarBirthDate(value.Time, time.Now())
	if errors.Is(err, profiles.ErrValidation) {
		return zero.Time{}, ErrRegistration
	}
	return zero.NewTime(day, true), err
}

func (s Service) StageRegistration(ctx context.Context, host string, request RegistrationRequest) (string, error) {
	day, err := registrationBirthDate(request.BirthDate)
	if err != nil {
		return "", err
	}
	request.BirthDate = day
	if _, err := s.Store.Username(ctx, request.Username); err == nil {
		return "", ErrUsernameTaken
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if _, err := s.Store.Email(ctx, request.Email.String); err == nil {
		return "", ErrEmailTaken
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	data, err := EncodePendingRegistration(request)
	if err != nil {
		return "", err
	}
	return s.Issue(ctx, 0, host, registrationPurpose, time.Now().Add(24*time.Hour), string(data))
}

func (s Service) DiscardRegistration(ctx context.Context, proof string) error {
	return s.DiscardProof(ctx, 0, registrationPurpose, proof)
}

// Register atomically consumes the proof and inserts the account. Transient
// database failures roll back the proof too, so the same browser can retry.
func (s Service) Register(ctx context.Context, proof, expectedEmail string) (int, error) {
	tx, err := s.Store.DB.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	token, err := store.Consume(ctx, tx, registrationPurpose, proof)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrToken
	}
	if err != nil {
		return 0, err
	}
	if token.UserID != 0 {
		return 0, ErrToken
	}
	user, err := DecodePendingRegistration(token.SessionData.String)
	if err != nil {
		return 0, ErrRegistration
	}
	if expectedEmail != "" && !strings.EqualFold(user.Email.String, expectedEmail) {
		return 0, ErrToken
	}
	address, err := mail.ParseAddress(user.Email.String)
	if err != nil || address.Address != user.Email.String || len(user.Email.String) > 254 || strings.TrimSpace(user.Name) == "" {
		return 0, ErrRegistration
	}
	user.BirthDate, err = registrationBirthDate(user.BirthDate)
	if err != nil {
		return 0, err
	}
	user.AccountStatusID.SetValid(int64(models.AccountVerified))
	id, err := s.Store.InsertUser(ctx, tx, user)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
