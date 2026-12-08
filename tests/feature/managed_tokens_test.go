package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/internal/admin"
	"app/internal/managed"
	"app/tests"
)

// issue runs `managed:token-create` (as the host does) and answers the secret and the record id.
func issue(t *testing.T, client *laraveltest.Client, scopes string, days int) (string, string) {
	t.Helper()
	res := client.CommandArgs([]string{"managed:token-create", "--name", "test", "--scopes", scopes, "--days", itoa(days)}).AssertSuccessful()
	var out managed.IssuedToken
	if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil {
		t.Fatalf("token-create output: %v", err)
	}
	if !strings.HasPrefix(out.Token, managed.TokenPrefix) || out.Record.ID == "" {
		t.Fatalf("issued: %+v", out.Record)
	}
	return out.Token, out.Record.ID
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestManagedTokensAreHashedScopedRevocableAndExpire(t *testing.T) {
	client := tests.NewManaged(t, "")
	client.Seed("database")
	ctx := client.Context()

	secret, id := issue(t, client, "entries:read,tokens:write", 90)
	// Only the hash is stored.
	rows, err := admin.Rows(ctx, db.Table("api_tokens").WhereEq("id", id))
	if err != nil || len(rows) != 1 {
		t.Fatalf("api_tokens row: %v %v", rows, err)
	}
	for k, v := range rows[0] {
		if s, ok := v.(string); ok && strings.Contains(s, secret[len(managed.TokenPrefix)+11:]) {
			t.Fatalf("the secret is stored in api_tokens.%s", k)
		}
	}

	authed := client.WithToken(secret)
	authed.Get("/api/v1/entries").AssertOK()
	// A wrong, malformed or non-Bearer token is 401, not the public surface.
	wrong := "x"
	if strings.HasSuffix(secret, "x") {
		wrong = "y"
	}
	client.WithToken(secret[:len(secret)-1] + wrong).Get("/api/v1/entries").AssertUnauthorized()
	client.WithToken("nope").Get("/api/v1/entries").AssertUnauthorized()
	client.WithHeader("Authorization", "Basic "+secret).Get("/api/v1/entries").AssertUnauthorized()
	// Tokens in the query string are not read.
	client.Get("/api/v1/tokens?token=" + secret).AssertUnauthorized()

	// tokens:write manages tokens; the list never carries a secret or a hash.
	list := authed.Get("/api/v1/tokens").AssertOK()
	if strings.Contains(list.Body, secret) || strings.Contains(list.Body, "token_hash") {
		t.Fatal("the token list leaks a secret or a hash")
	}
	created := authed.PostJSON("/api/v1/tokens", map[string]any{"name": "reader", "scopes": []string{"entries:read"}, "days": 7}).AssertCreated().JSON[managed.IssuedToken]()
	authed.PostJSON("/api/v1/tokens", map[string]any{"name": "bad", "scopes": []string{"root"}}).AssertStatus(422)
	reader := client.WithToken(created.Token)
	reader.Get("/api/v1/entries").AssertOK()
	reader.Get("/api/v1/tokens").AssertForbidden()
	client.Get("/api/v1/tokens").AssertUnauthorized()

	// Revoke is immediate.
	authed.Delete("/api/v1/tokens/" + created.Record.ID).AssertNoContent()
	reader.Get("/api/v1/entries").AssertUnauthorized()
	authed.Delete("/api/v1/tokens/" + created.Record.ID).AssertNotFound()

	// Expired tokens are 401.
	if _, err := db.Table("api_tokens").WhereEq("id", id).Update(ctx, db.Values{"expires_at": "2000-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	authed.Get("/api/v1/entries").AssertUnauthorized()

	client.CommandArgs([]string{"managed:token-create", "--scopes", "root"}).AssertFailed()
	client.CommandArgs([]string{"managed:token-create", "--days", "9999"}).AssertFailed()
	client.CommandArgs([]string{"managed:token-revoke", created.Record.ID}).AssertFailed()
	listed := client.CommandArgs([]string{"managed:token-list"}).AssertSuccessful()
	if strings.Contains(listed.Stdout, secret) {
		t.Fatal("token-list prints a secret")
	}
}

func TestManagedTokenCommandsAreAbsentOnAnUnmanagedProject(t *testing.T) {
	client := tests.New(t, "")
	client.CommandArgs([]string{"managed:token-create"}).AssertFailed()
}
