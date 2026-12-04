package tm2eventbookings

import (
	"context"
	"errors"
	"strings"
	"time"

	"api-server/v2/modelMethods/tm2bookings"
	"api-server/v2/models"
)

var ErrInvalidParticipant = errors.New("invalid participant")

type Service struct{ Store tm2bookings.Store }

func ValidPerson(person tm2bookings.EventPerson) bool {
	if person.AccountID != nil {
		return *person.AccountID > 0 && person.BirthDate == nil
	}
	if person.BirthDate == nil {
		return false
	}
	birth, err := time.Parse(time.DateOnly, *person.BirthDate)
	return err == nil && birth.Year() > 0
}

func (s Service) Create(ctx context.Context, eventID, owner int, input tm2bookings.EventDraft) (tm2bookings.Quote, error) {
	var empty tm2bookings.Quote
	form, err := s.Store.EventForm(ctx, eventID)
	if err != nil {
		return empty, err
	}
	if input.QuestionnaireRevisionID != form.QuestionnaireRevisionID {
		return empty, models.ErrStaleRecord
	}
	questionnaire, err := form.Questionnaire()
	if err != nil {
		return empty, err
	}
	if len(input.People) == 0 {
		return empty, ErrInvalidParticipant
	}
	accounts := make(map[int32]bool)
	for i := range input.People {
		person := &input.People[i]
		if err := validateParticipant(person, form, questionnaire); err != nil {
			return empty, err
		}
		if person.AccountID != nil {
			if accounts[*person.AccountID] {
				return empty, ErrInvalidParticipant
			}
			accounts[*person.AccountID] = true
		}
	}
	return s.Store.CreateEventDraft(ctx, eventID, owner, input)
}

func validateParticipant(person *tm2bookings.EventParticipant, form tm2bookings.EventForm, questionnaire models.Questionnaire) error {
	if !ValidPerson(person.EventPerson) {
		return ErrInvalidParticipant
	}
	person.DisplayName = strings.TrimSpace(person.DisplayName)
	start, startErr := time.Parse(time.DateOnly, person.StartDate)
	end, endErr := time.Parse(time.DateOnly, person.EndDate)
	if (person.AccountID == nil && (person.DisplayName == "" || len(person.DisplayName) > 255)) ||
		startErr != nil || endErr != nil || !end.After(start) ||
		person.StartDate < form.StartsOn || person.EndDate > form.EndsOn || len(person.Choices) == 0 {
		return ErrInvalidParticipant
	}
	for _, choice := range person.Choices {
		if choice.VariantID <= 0 || choice.PriceMinor == nil || *choice.PriceMinor < 0 {
			return ErrInvalidParticipant
		}
	}
	if person.Answers == nil {
		return models.ErrQuestionnaire
	}
	return questionnaire.ValidateAnswers(person.Answers, true)
}
