package participants

import (
	"api-server/v2/modelMethods/trips"
	"api-server/v2/models"
	"context"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"
)

func (s Store) Questionnaire(ctx context.Context, booking, actor int, scope string) (models.Questionnaire, error) {
	if scope == "any" {
		actor = 0
	}
	return trips.BookingQuestionnaire(ctx, s.DB, booking, actor)
}

func (s Store) Details(ctx context.Context, participant, actor int, scope string, leader bool) (models.ParticipantDetails, error) {
	var row struct {
		models.ParticipantDetails
		Answers          []byte `db:"trip_answers"`
		Questions        []byte `db:"questions"`
		CurrentRevision  int    `db:"current_revision"`
		CurrentQuestions []byte `db:"current_questions"`
	}
	err := s.DB.GetContext(ctx, &row, `
		SELECT COALESCE(bp.submitted_name, '') AS submitted_name,
			COALESCE(bp.mobile_phone, '') AS mobile_phone,
			COALESCE(bp.home_address, '') AS home_address,
			COALESCE(bp.membership_category, '') AS membership_category,
			COALESCE(bp.emergency_contact_name, '') AS emergency_contact_name,
			COALESCE(bp.emergency_contact_phone, '') AS emergency_contact_phone,
			COALESCE(bp.dietary_requirements, '') AS dietary_requirements,
			COALESCE(bp.notes, '') AS notes,
			COALESCE(bp.questionnaire_revision_id, 0) AS questionnaire_revision, bp.trip_answers,
			COALESCE(q.questions, '[]'::jsonb) AS questions,
			COALESCE(current_form.id,0) AS current_revision,
			COALESCE(current_form.questions,'[]'::jsonb) AS current_questions
		FROM at_booking_people bp
		JOIN at_bookings b ON b.id=bp.booking_id
		JOIN at_trips t ON t.id=b.trip_id
		LEFT JOIN at_questionnaire_revisions q ON q.id=bp.questionnaire_revision_id
		LEFT JOIN at_questionnaire_revisions current_form ON current_form.id=b.questionnaire_revision_id
		WHERE bp.id=$1 AND
			(($4 AND t.owner_id=$2) OR (NOT $4 AND (b.owner_id=$2 OR $3='any')))`,
		participant, actor, scope, leader)
	if err != nil {
		return models.ParticipantDetails{}, err
	}
	if err := json.Unmarshal(row.Answers, &row.ParticipantDetails.Answers); err != nil {
		return models.ParticipantDetails{}, err
	}
	if err := json.Unmarshal(row.Questions, &row.ParticipantDetails.Questions); err != nil {
		return models.ParticipantDetails{}, err
	}
	current := models.Questionnaire{Revision: row.CurrentRevision}
	if err := json.Unmarshal(row.CurrentQuestions, &current.Questions); err != nil {
		return models.ParticipantDetails{}, err
	}
	row.ParticipantDetails.NeedsAnswers = current.Revision != row.ParticipantDetails.QuestionnaireRevision ||
		current.NeedsAnswers(row.ParticipantDetails.Answers)
	return row.ParticipantDetails, nil
}

var ErrReplacementDetails = errors.New("replacement requires fresh participant details")

// PrepareReplacement clears answers before saving a replacement's details.
func (s Store) PrepareReplacement(ctx context.Context, tx *sqlx.Tx, participant, person int, hasDetails bool) error {
	var row struct {
		Person     int  `db:"person_id"`
		HasDetails bool `db:"has_details"`
	}
	if err := tx.GetContext(ctx, &row, `SELECT person_id, submitted_name IS NOT NULL AS has_details
		FROM at_booking_people WHERE id=$1 FOR UPDATE`, participant); err != nil {
		return err
	}
	if row.Person == person || (!row.HasDetails && !hasDetails) {
		return nil
	}
	if !hasDetails {
		return ErrReplacementDetails
	}
	_, err := tx.ExecContext(ctx, `UPDATE at_booking_people
		SET questionnaire_revision_id=NULL, trip_answers='{}'::jsonb, trip_answer_history='{}'::jsonb
		WHERE id=$1`, participant)
	return err
}

func (s Store) SaveDetails(ctx context.Context, tx *sqlx.Tx, participant, trip int, input models.ParticipantDetails) error {
	if input.Answers == nil {
		input.Answers = map[string]json.RawMessage{}
	}
	raw, err := json.Marshal(input.Answers)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE at_booking_people
		SET submitted_name=$2, mobile_phone=$3, home_address=$4, membership_category=$5,
			emergency_contact_name=$6, emergency_contact_phone=$7, dietary_requirements=$8,
			trip_answer_history=CASE WHEN questionnaire_revision_id IS NOT NULL AND questionnaire_revision_id<>$9
				THEN trip_answer_history || jsonb_build_object($11::text || ':published:' || questionnaire_revision_id::text,
					COALESCE(trip_answer_history->($11::text || ':published:' || questionnaire_revision_id::text), '[]'::jsonb)
					|| jsonb_build_array(trip_answers))
				ELSE trip_answer_history END,
			questionnaire_revision_id=NULLIF($9, 0), trip_answers=$10::jsonb
		WHERE id=$1`, participant, input.Name, input.Mobile, input.Address, input.Membership,
		input.EmergencyName, input.EmergencyPhone, input.Dietary, input.QuestionnaireRevision, string(raw), trip)
	return changed(result, err)
}
