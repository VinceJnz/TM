package catalog

import (
	"api-server/v2/models"
	"github.com/jmoiron/sqlx"
)

const (
	UserAgeGroupsQryGetAll = `SELECT id, age_group, age::text AS age, created, modified FROM et_user_age_groups`
	UserAgeGroupsQryGet    = UserAgeGroupsQryGetAll + ` WHERE id = $1`
	UserAgeGroupsQryCreate = `INSERT INTO et_user_age_groups (age_group, age)
					VALUES ($1, NULLIF(btrim($2), '')::int4range)
					RETURNING id`
	UserAgeGroupsQryUpdate = `UPDATE et_user_age_groups 
					SET age_group = $1,
					    age = CASE WHEN $2::text IS NULL THEN age ELSE NULLIF(btrim($2), '')::int4range END
					WHERE id = $3`
	UserAgeGroupsQryDelete = `DELETE FROM et_user_age_groups WHERE id = $1`
)

func NewUserAgeGroups(db *sqlx.DB) Store[models.UserAgeGroups] {
	return Store[models.UserAgeGroups]{DB: db, Definition: Definition[models.UserAgeGroups]{
		Queries: Queries{
			List: UserAgeGroupsQryGetAll, Get: UserAgeGroupsQryGet,
			Create: UserAgeGroupsQryCreate, Update: UserAgeGroupsQryUpdate, Delete: UserAgeGroupsQryDelete,
		},
		CreateArgs: func(record *models.UserAgeGroups) []any { return []any{record.AgeGroup, record.Age} },
		UpdateArgs: func(id int, record *models.UserAgeGroups) []any { return []any{record.AgeGroup, record.Age, id} },
		Limits:     []int{255},
	}}
}
