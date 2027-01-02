// Package permissions compares the installed catalogue to the compiled policy.
// Reports contain only counts and flags. Access decisions still use individual grants.
package permissions

import (
	"api-server/v2/app/authorization"
	"api-server/v2/models"
	"context"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

type Report struct {
	Resources         int  `json:"resources"`
	MissingReferences int  `json:"missing_references"`
	Required          int  `json:"required"`
	MissingRequired   int  `json:"missing_required"`
	MissingDefaults   int  `json:"missing_defaults"`
	ExtraGrants       int  `json:"extra_grants"`
	Unsupported       int  `json:"unsupported"`
	PolicyMatches     bool `json:"policy_matches"`
	ActiveSysAdmin    bool `json:"active_sysadmin"`
	EffectiveAdmin    bool `json:"effective_admin"`
}

func (r Report) Validate() error {
	// First boot must support registration before the named administrator is assigned.
	if !r.PolicyMatches || r.MissingRequired != 0 || r.MissingReferences != 0 || (r.ActiveSysAdmin && !r.EffectiveAdmin) {
		return fmt.Errorf("permission integrity check failed: missing references=%d, missing required grants=%d, matching policy=%t, effective administrator=%t", r.MissingReferences, r.MissingRequired, r.PolicyMatches, r.EffectiveAdmin)
	}
	return nil
}

func Inspect(ctx context.Context, db sqlx.QueryerContext) (Report, error) {
	var report Report
	var keys []string
	// Legacy account-status enums are still used by authentication. Verify the
	// mapping before accepting requests, without deriving authority from labels.
	if err := sqlx.SelectContext(ctx, db, &keys, `
        SELECT 'resource:'||system_key FROM et_resource WHERE system_key IS NOT NULL
        UNION ALL SELECT 'method:'||system_key FROM et_access_level WHERE system_key IS NOT NULL
        UNION ALL SELECT 'scope:'||system_key FROM et_access_scope WHERE system_key IS NOT NULL
        UNION ALL SELECT 'group:'||system_key FROM st_group WHERE system_key IS NOT NULL
        UNION ALL SELECT 'status:'||system_key FROM et_user_account_status
            WHERE (system_key='active' AND id=$1) OR (system_key='verified' AND id=$2)`, models.AccountActive, models.AccountVerified); err != nil {
		return report, err
	}
	expected := map[string]bool{"status:active": true, "status:verified": true}
	for _, p := range authorization.Policies() {
		expected["resource:"+p.Resource] = true
		expected["scope:"+p.Scope] = true
		for _, m := range strings.Fields(p.Methods) {
			expected["method:"+m] = true
		}
	}
	defaults, required := authorization.Defaults()
	wanted := map[authorization.Grant]bool{}
	for _, g := range defaults {
		expected["group:"+g.Group] = true
		wanted[g] = true
	}
	for _, k := range keys {
		if expected[k] && strings.HasPrefix(k, "resource:") {
			report.Resources++
		}
		delete(expected, k)
	}
	report.MissingReferences = len(expected)
	var protected []authorization.Grant
	if err := sqlx.SelectContext(ctx, db, &protected, `SELECT 'sysadmin' AS "group", resource,method,scope FROM required_sysadmin_grants()`); err != nil {
		return report, err
	}
	database := map[authorization.Grant]bool{}
	for _, g := range protected {
		database[g] = true
	}
	report.Required = len(required)
	report.PolicyMatches = len(database) == len(required)
	for _, g := range required {
		report.PolicyMatches = report.PolicyMatches && database[g]
	}

	var rows []struct {
		Group    string
		Resource string
		Method   string
		Scope    string
		Total    int
	}
	// Bound by the catalogue, independently of how many custom groups exist.
	if err := sqlx.SelectContext(ctx, db, &rows, `
        SELECT COALESCE(g.system_key,'') AS "group", COALESCE(r.system_key,'') AS resource,
            COALESCE(l.system_key,'') AS method, COALESCE(s.system_key,'') AS scope, count(*) AS total
        FROM st_group_resource gr JOIN st_group g ON g.id=gr.group_id
        JOIN et_resource r ON r.id=gr.resource_id JOIN et_access_level l ON l.id=gr.access_level_id
        JOIN et_access_scope s ON s.id=gr.access_scope_id
        GROUP BY 1,2,3,4`); err != nil {
		return report, err
	}
	actual := map[authorization.Grant]bool{}
	for _, row := range rows {
		g := authorization.Grant{Group: row.Group, Resource: row.Resource, Method: row.Method, Scope: row.Scope}
		if !authorization.SupportsScope(g.Resource, g.Method, g.Scope) {
			report.Unsupported += row.Total
			continue
		}
		if g.Group != "sysadmin" && g.Group != "admin" && g.Group != "user" {
			continue
		}
		if !wanted[g] {
			report.ExtraGrants++
		}
		actual[g] = true
	}
	for _, g := range required {
		if !actual[g] {
			report.MissingRequired++
		}
	}
	for _, g := range defaults {
		if !actual[g] {
			report.MissingDefaults++
		}
	}
	report.MissingDefaults -= report.MissingRequired
	err := db.QueryRowxContext(ctx, `SELECT has_active_sysadmin(),has_effective_security_admin()`).Scan(&report.ActiveSysAdmin, &report.EffectiveAdmin)
	return report, err
}

func Check(ctx context.Context, db sqlx.QueryerContext) error {
	r, err := Inspect(ctx, db)
	if err != nil {
		return fmt.Errorf("checking permission registry: %w", err)
	}
	return r.Validate()
}
