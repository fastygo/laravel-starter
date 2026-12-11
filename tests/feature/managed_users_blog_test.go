//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"strings"
	"testing"

	"app/internal/managed"
	"app/internal/site"
	"app/tests"
)

// Users and roles (ui8kit/contract user.schema.json, role.schema.json): users:read only, which a
// token without a scope list does not get; never a password hash (tests/managed.rs in Rust).
func TestManagedUsersAndRolesNeedUsersRead(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	id, err := site.Insert(client.Context(), "admin_users", site.Record{"email": "ann@example.com", "name": "Ann", "role": "editor",
		"provider": "local", "password_hash": "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA"})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/users", "/api/v1/users/" + id, "/api/v1/roles"} {
		client.Get(path).AssertUnauthorized()
	}
	agent, _ := issue(t, client, strings.Join(managed.AgentScopes, ","), 1)
	client.WithToken(agent).Get("/api/v1/users").AssertForbidden()

	secret, _ := issue(t, client, "users:read", 1)
	reader := client.WithToken(secret)
	res := reader.Get("/api/v1/users?role=editor").AssertOK()
	if body := res.Body; strings.Contains(body, "argon2") || strings.Contains(body, "hash") {
		t.Fatalf("users answer carries a hash: %s", body)
	}
	list := res.JSON[map[string]any]()
	data, _ := list["data"].([]any)
	if list["total"] != float64(1) || len(data) != 1 {
		t.Fatalf("users: %v", list)
	}
	ann := data[0].(map[string]any)
	idents, _ := ann["identities"].([]any)
	if ann["display_name"] != "Ann" || ann["email"] != "ann@example.com" || len(idents) != 1 ||
		idents[0].(map[string]any)["provider"] != "password" || ann["roles"].([]any)[0] != "editor" {
		t.Fatalf("ann: %v", ann)
	}
	reader.Get("/api/v1/users/" + id).AssertOK()
	reader.Get("/api/v1/users/nobody").AssertNotFound()
	roles := reader.Get("/api/v1/roles").AssertOK().JSON[map[string]any]()
	var ids []string
	for _, r := range roles["data"].([]any) {
		ids = append(ids, r.(map[string]any)["id"].(string))
	}
	if strings.Join(ids, ",") != "admin,editor,viewer" {
		t.Fatalf("roles: %v", ids)
	}
}
