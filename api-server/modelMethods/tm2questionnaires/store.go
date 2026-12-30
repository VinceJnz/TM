package tm2questionnaires

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/modelMethods/tm2cycles"
	"api-server/v2/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type Published struct {
	ID              int64  `json:"id" db:"id"`
	QuestionnaireID int64  `json:"questionnaire_id" db:"questionnaire_id"`
	Name            string `json:"name" db:"name"`
	Version         int    `json:"version" db:"revision"`
	Retired         bool   `json:"retired" db:"retired"`
}

type PublishInput struct {
	Name      string            `json:"name"`
	Version   int               `json:"version"`
	Questions []models.Question `json:"questions"`
}

type Store struct{ DB *sqlx.DB }

func (s Store) namespace(ctx context.Context) (string, error) {
	var namespace string
	err := s.DB.GetContext(ctx, &namespace, tm2cycles.NamespaceQuery)
	return pq.QuoteIdentifier(namespace), err
}

func (s Store) List(ctx context.Context, page resourcequery.Page) ([]Published, resourcequery.PageInfo, error) {
	ns, err := s.namespace(ctx)
	if err != nil {
		return nil, resourcequery.PageInfo{}, err
	}
	return resourcequery.SelectPage[Published](ctx, s.DB, page,
		"SELECT r.id, r.questionnaire_id, q.name, r.revision, (q.retired_at IS NOT NULL) AS retired FROM "+
			ns+".at_tm2_questionnaire_revisions r JOIN "+ns+".at_tm2_questionnaires q ON q.id = r.questionnaire_id")
}

func (s Store) Revision(ctx context.Context, id int) (models.Questionnaire, error) {
	var row struct {
		Revision  int    `db:"revision"`
		Questions []byte `db:"questions"`
	}
	var result models.Questionnaire
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &row, "SELECT id AS revision, questions FROM "+ns+".at_tm2_questionnaire_revisions WHERE id=$1", id)
	}
	if err != nil {
		return result, err
	}
	result.Revision = row.Revision
	err = json.Unmarshal(row.Questions, &result.Questions)
	return result, err
}

func (s Store) Publish(ctx context.Context, id, actor int, input PublishInput) (Published, error) {
	var result Published
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 255 || input.Version < 0 ||
		(models.Questionnaire{Questions: input.Questions}).Validate() != nil {
		return result, models.ErrQuestionnaire
	}
	questions, err := json.Marshal(input.Questions)
	if err != nil {
		return result, err
	}
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &result, "SELECT * FROM "+ns+".publish_questionnaire($1,$2,$3,$4::jsonb,$5)",
			id, input.Version, input.Name, string(questions), actor)
	}
	if err == sql.ErrNoRows {
		err = models.ErrStaleRecord
	}
	return result, err
}

func (s Store) Retire(ctx context.Context, id int) error {
	var retired sql.NullBool
	ns, err := s.namespace(ctx)
	if err == nil {
		err = s.DB.GetContext(ctx, &retired, "SELECT "+ns+".retire_questionnaire($1)", id)
	}
	if err == nil && !retired.Bool {
		return sql.ErrNoRows
	}
	return err
}
