package trips

import (
	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/models"
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/jmoiron/sqlx"
)

type PublishedQuestionnaire struct {
	ID              int    `json:"id" db:"id"`
	QuestionnaireID int    `json:"questionnaire_id" db:"questionnaire_id"`
	Name            string `json:"name" db:"name"`
	Version         int    `json:"version" db:"revision"`
	Retired         bool   `json:"retired" db:"retired"`
}

const questionnaireChoices = `SELECT r.id, r.questionnaire_id, q.name, r.revision, q.retired
	FROM at_questionnaire_revisions r JOIN at_questionnaires q ON q.id=r.questionnaire_id`

func (s Store) PublishedQuestionnaires(ctx context.Context, page resourcequery.Page, active bool) ([]PublishedQuestionnaire, resourcequery.PageInfo, error) {
	query := questionnaireChoices
	if active {
		query += " WHERE NOT q.retired"
	}
	return resourcequery.SelectPage[PublishedQuestionnaire](ctx, s.DB, page, "SELECT * FROM ("+query+") published")
}

func (s Store) PublishedQuestionnaire(ctx context.Context, id int) (models.Questionnaire, error) {
	return readQuestionnaire(ctx, s.DB, `SELECT id AS revision, questions
		FROM at_questionnaire_revisions WHERE id=$1`, id)
}

func BookingQuestionnaire(ctx context.Context, db sqlx.QueryerContext, booking, owner int) (models.Questionnaire, error) {
	return readQuestionnaire(ctx, db, `SELECT b.trip_id, COALESCE(r.id, 0) AS revision,
		COALESCE(r.questions, '[]'::jsonb) AS questions FROM at_bookings b
		LEFT JOIN at_questionnaire_revisions r ON r.id=b.questionnaire_revision_id
		WHERE b.id=$1 AND ($2=0 OR b.owner_id=$2)`, booking, owner)
}

func readQuestionnaire(ctx context.Context, db sqlx.QueryerContext, query string, args ...any) (models.Questionnaire, error) {
	var result models.Questionnaire
	var row struct {
		TripID    int    `db:"trip_id"`
		Revision  int    `db:"revision"`
		Questions []byte `db:"questions"`
	}
	if err := sqlx.GetContext(ctx, db, &row, query, args...); err != nil {
		return result, err
	}
	result.TripID, result.Revision = row.TripID, row.Revision
	err := json.Unmarshal(row.Questions, &result.Questions)
	return result, err
}

type PublishQuestionnaireInput struct {
	Name      string            `json:"name"`
	Version   int               `json:"version"`
	Questions []models.Question `json:"questions"`
}

func (s Store) PublishLibraryQuestionnaire(ctx context.Context, id int, input PublishQuestionnaireInput) (PublishedQuestionnaire, error) {
	result := PublishedQuestionnaire{Name: strings.TrimSpace(input.Name), QuestionnaireID: id}
	if len(result.Name) == 0 || len(result.Name) > 255 || input.Version < 0 ||
		(models.Questionnaire{Questions: input.Questions}).Validate() != nil {
		return result, models.ErrQuestionnaire
	}
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if id == 0 {
		if input.Version != 0 {
			return result, models.ErrStaleRecord
		}
		err = tx.GetContext(ctx, &result.QuestionnaireID,
			`INSERT INTO at_questionnaires(name) VALUES($1) RETURNING id`, result.Name)
	} else {
		err = tx.GetContext(ctx, &result.Retired, `SELECT retired FROM at_questionnaires WHERE id=$1 FOR UPDATE`, id)
		if err == nil && result.Retired {
			return result, sql.ErrNoRows
		}
	}
	if err != nil {
		return result, err
	}
	var latest int
	if err = tx.GetContext(ctx, &latest, `SELECT COALESCE(max(revision), 0) FROM at_questionnaire_revisions WHERE questionnaire_id=$1`, result.QuestionnaireID); err != nil {
		return result, err
	}
	if latest != input.Version {
		return result, models.ErrStaleRecord
	}
	if id != 0 {
		if _, err = tx.ExecContext(ctx, `UPDATE at_questionnaires SET name=$2 WHERE id=$1`, id, result.Name); err != nil {
			return result, err
		}
	}
	raw, err := json.Marshal(input.Questions)
	if err != nil {
		return result, err
	}
	result.Version = latest + 1
	err = tx.GetContext(ctx, &result.ID, `INSERT INTO at_questionnaire_revisions(questionnaire_id,revision,questions)
		VALUES($1,$2,$3::jsonb) RETURNING id`, result.QuestionnaireID, result.Version, string(raw))
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func (s Store) RetireQuestionnaire(ctx context.Context, id int) error {
	result, err := s.DB.ExecContext(ctx, `UPDATE at_questionnaires SET retired=true WHERE id=$1`, id)
	return changed(result, err)
}

func (s Store) TripQuestionnaire(ctx context.Context, trip, owner int) (models.Questionnaire, error) {
	return readQuestionnaire(ctx, s.DB, `SELECT t.id AS trip_id, COALESCE(r.id,0) AS revision,
		COALESCE(r.questions,'[]'::jsonb) AS questions FROM at_trips t
		LEFT JOIN at_questionnaire_revisions r ON r.id=t.questionnaire_revision_id
		WHERE t.id=$1 AND ($2=0 OR t.owner_id=$2)`, trip, owner)
}

func (s Store) AssignQuestionnaire(ctx context.Context, trip, actor int, anyScope bool, previous, revision int) error {
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.Lock(ctx, tx, trip, actor, anyScope); err != nil {
		return err
	}
	var current int
	if err := tx.GetContext(ctx, &current, `SELECT COALESCE(questionnaire_revision_id,0) FROM at_trips WHERE id=$1`, trip); err != nil {
		return err
	}
	if current != previous {
		return models.ErrStaleRecord
	}
	if revision != 0 && revision != current {
		var retired bool
		if err := tx.GetContext(ctx, &retired, `SELECT q.retired FROM at_questionnaires q
			JOIN at_questionnaire_revisions r ON r.questionnaire_id=q.id WHERE r.id=$1 FOR SHARE OF q`, revision); err != nil {
			return err
		}
		if retired {
			return models.ErrQuestionnaire
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE at_trips SET questionnaire_revision_id=NULLIF($2,0) WHERE id=$1`, trip, revision); err != nil {
		return err
	}
	return tx.Commit()
}
