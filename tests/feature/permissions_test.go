//go:build !headless

package feature_test

// Permission matrix: role × action → allowed, checked over HTTP against the real policies
// (internal/admin/policy.go). The table is the spec; `docs/auth.md` shows the same one. Change a
// policy → change this table, in the same commit.
//
// Uses the `settings` resource, which every preset has.

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"app/internal/admin"
	"app/internal/site"
	"app/models"
	"app/tests"
)

type act string

const (
	enter        act = "Enter"        // enter the panel (EnterPanel)
	list         act = "List"         // list records (ViewAny)
	create       act = "Create"       // create a record (Create)
	update       act = "Update"       // update a record (Update)
	remove       act = "Delete"       // delete a record (Delete)
	contentTypes act = "ContentTypes" // content types screen (ManageContentTypes)
)

// matrix is (role, action, allowed). A role the panel does not know gets nothing.
var matrix = []struct {
	role    string
	act     act
	allowed bool
}{
	{"admin", enter, true},
	{"admin", list, true},
	{"admin", create, true},
	{"admin", update, true},
	{"admin", remove, true},
	{"admin", contentTypes, true},
	{"editor", enter, true},
	{"editor", list, true},
	{"editor", create, true},
	{"editor", update, true},
	{"editor", remove, false},
	{"editor", contentTypes, false},
	{"viewer", enter, false},
	{"viewer", list, false},
	{"viewer", create, false},
	{"viewer", update, false},
	{"viewer", remove, false},
	{"viewer", contentTypes, false},
}

func permissionStatus(c *laraveltest.Client, user string, a act, record string) int {
	c = c.WithoutRedirects()
	switch a {
	case enter:
		return c.Get("/admin").Status
	case list:
		return c.Get("/admin/r/settings").Status
	case contentTypes:
		return c.Get("/admin/types").Status
	case create:
		return c.Post("/admin/r/settings", url.Values{"name": {"new_" + user}, "value": {"1"}}).Status
	case update:
		return c.Post("/admin/r/settings/"+record, url.Values{"name": {"upd_" + record}, "value": {"2"}}).Status
	default:
		return c.Post("/admin/r/settings/"+record+"/delete", nil).Status
	}
}

func TestRolesMatchThePermissionMatrix(t *testing.T) {
	client := tests.New(t, "")
	ctx := client.Context()
	find := func(column, value string) bool {
		rec, err := site.FindBy(ctx, "settings", column, value)
		if err != nil {
			t.Fatal(err)
		}
		return rec != nil
	}
	var wrong []string
	for _, row := range matrix {
		user, err := admin.UpsertLocalUser(ctx, row.role+"@example.com", row.role, "password", row.role)
		if err != nil {
			t.Fatal(err)
		}
		record, err := site.Insert(ctx, "settings", site.Record{"name": "key_" + admin.NewID(), "value": "0"})
		if err != nil {
			t.Fatal(err)
		}
		as := client.NewBrowser().ActingAs(&models.AdminUser{ID: user, Email: row.role + "@example.com", Role: row.role})
		code := permissionStatus(as, user, row.act, record)
		// Allowed: the page renders (200) or the action redirects (302). Denied: 403.
		ok := code == 403
		if row.allowed {
			ok = code == 200 || code == 302
		}
		if !ok {
			wrong = append(wrong, fmt.Sprintf("%s %s: got %d, allowed = %v", row.role, row.act, code, row.allowed))
		}
		// A redirect is not proof: check the write really happened (or really did not).
		happened := row.allowed
		switch row.act {
		case create:
			happened = find("name", "new_"+user)
		case update:
			happened = find("name", "upd_"+record)
		case remove:
			happened = !find("id", record)
		}
		if happened != row.allowed {
			wrong = append(wrong, fmt.Sprintf("%s %s: write happened = %v", row.role, row.act, happened))
		}
	}
	if len(wrong) > 0 {
		t.Fatalf("permission matrix mismatch:\n%v", wrong)
	}
}
