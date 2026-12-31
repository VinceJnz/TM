package main

func addSecurityContracts(paths map[string]any) {
	for _, name := range []string{"securityGroup", "securityGroupResource", "securityUserGroup"} {
		op := paths["/"+name+"/{id}"].(map[string]any)["delete"].(map[string]any)
		op["parameters"] = []any{map[string]any{
			"name": "version", "in": "query", "required": false, "description": "Version displayed by Client2. Omit only for legacy callers.",
			"schema": map[string]any{"type": "integer", "format": "int64", "minimum": 1},
		}}
		op["responses"].(map[string]any)["409"] = map[string]any{"description": "Stale edit version or protected security record",
			"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ErrorResponse"}}}}
	}
	entry := map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"id", "recorded_at", "actor_id", "resource", "record_id", "operation"},
		"properties": map[string]any{
			"id":          map[string]any{"type": "string", "pattern": "^[0-9]+$"},
			"recorded_at": map[string]any{"type": "string", "format": "date-time"},
			"actor_id":    map[string]any{"type": []string{"string", "null"}, "pattern": "^[0-9]+$"},
			"resource":    map[string]any{"type": "string"},
			"record_id":   map[string]any{"type": "integer"},
			"operation":   map[string]any{"type": "string"},
		},
	}
	paths["/securityAudit"] = map[string]any{"get": map[string]any{
		"parameters": []any{
			map[string]any{"name": "before", "in": "query", "schema": map[string]any{"type": "integer", "format": "int64", "minimum": 0, "default": 0}},
			map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "default": 25}},
		},
		"responses": map[string]any{"200": map[string]any{
			"description": "Newest first, without raw audit data. Use the cursor as before on the next request.",
			"headers":     map[string]any{"X-Next-Cursor": map[string]any{"schema": map[string]any{"type": "string"}}},
			"content":     map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "array", "items": entry}}},
		}},
	}}
}
