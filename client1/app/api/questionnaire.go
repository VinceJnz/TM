package api

import (
	"encoding/json"
	"strconv"
)

type Question struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

type Questionnaire struct {
	TripID    int        `json:"trip_id,omitempty"`
	Revision  int        `json:"revision"`
	Questions []Question `json:"questions"`
}

type ParticipantDetails struct {
	QuestionnaireTripID   int                        `json:"questionnaire_trip_id,omitempty"`
	Name                  string                     `json:"submitted_name"`
	Mobile                string                     `json:"mobile_phone"`
	Address               string                     `json:"home_address"`
	Membership            string                     `json:"membership_category"`
	EmergencyName         string                     `json:"emergency_contact_name"`
	EmergencyPhone        string                     `json:"emergency_contact_phone"`
	Dietary               string                     `json:"dietary_requirements"`
	Notes                 string                     `json:"notes,omitempty"`
	QuestionnaireRevision int                        `json:"questionnaire_revision"`
	Answers               map[string]json.RawMessage `json:"trip_answers"`
	Questions             []Question                 `json:"answered_questions,omitempty"`
	NeedsAnswers          bool                       `json:"needs_answers,omitempty"`
}

type PublishedQuestionnaire struct {
	ID              int    `json:"id"`
	QuestionnaireID int    `json:"questionnaire_id"`
	Name            string `json:"name"`
	Version         int    `json:"version"`
	Retired         bool   `json:"retired"`
}

func (q PublishedQuestionnaire) Label() string {
	return q.Name + " · v" + strconv.Itoa(q.Version)
}
