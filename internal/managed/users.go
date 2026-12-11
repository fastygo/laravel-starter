package managed

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/admin"
)

// Users and roles, read only (ui8kit/contract user.schema.json, role.schema.json): the panel
// accounts of admin_users and the three built-in roles. Every route needs users:read, which a token
// gets only when it is asked for by name: emails and sign-in identities are personal data. A
// password, a password hash or a token secret is never part of an answer (crates: users.rs).

// Role is role.schema.json: the API scopes a role stands for and what the panel lets it do. Tokens
// are not bound to users in the starters; the scopes say which token a person of the role should get.
type Role struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Description  string   `json:"description"`
	Scopes       []string `json:"scopes"`
	Capabilities []string `json:"capabilities"`
}

// Roles are the built-in roles of the panel (admin_users.role; internal/admin policies).
func Roles() []Role {
	return []Role{
		{ID: "admin", Label: "Administrator", Description: "Everything, including deletes, content types and API tokens",
			Scopes:       slices.Clone(Scopes),
			Capabilities: []string{"panel.enter", "records.create", "records.update", "records.delete", "content_types.manage", "media.upload"}},
		{ID: "editor", Label: "Editor", Description: "Writes content and uploads media; no deletes, content types or tokens",
			Scopes:       []string{"entries:write", "terms:write", "comments:write", "menus:write", "settings:write", "media:write", "graph:read", "revisions:read", "types:read"},
			Capabilities: []string{"panel.enter", "records.create", "records.update", "media.upload"}},
		{ID: "viewer", Label: "Viewer", Description: "Reads content; cannot enter the panel",
			Scopes:       []string{"entries:read", "terms:read", "comments:read", "menus:read", "settings:read", "graph:read", "revisions:read", "types:read"},
			Capabilities: []string{}},
	}
}

// Identity is a sign-in identity: the local login, or the OIDC subject (the only claim stored).
type Identity struct {
	Provider string `json:"provider"`
	Sub      string `json:"sub"`
}

// User is user.schema.json.
type User struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"display_name"`
	Email       string     `json:"email,omitempty"`
	Roles       []string   `json:"roles"`
	Status      string     `json:"status"`
	Identities  []Identity `json:"identities"`
	CreatedAt   string     `json:"created_at"`
	UpdatedAt   string     `json:"updated_at"`
}

var roleRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)

func userOf(rec admin.Record) User {
	id, email, name := text(rec, "id"), strings.TrimSpace(text(rec, "email")), strings.TrimSpace(text(rec, "name"))
	role, external := text(rec, "role"), strings.TrimSpace(text(rec, "external_id"))
	identities := []Identity{}
	switch p := text(rec, "provider"); {
	case (p == "" || p == "local") && email != "":
		identities = append(identities, Identity{Provider: "password", Sub: email})
	case p != "" && p != "local" && external != "":
		identities = append(identities, Identity{Provider: "oidc", Sub: external})
	}
	display := name
	if display == "" {
		display = email
	}
	if display == "" {
		display = "User " + id
	}
	roles := []string{}
	if roleRe.MatchString(role) {
		roles = append(roles, role)
	}
	created, updated := stamps(rec)
	return User{ID: id, DisplayName: display, Email: email, Roles: roles, Status: "active", Identities: identities,
		CreatedAt: created, UpdatedAt: updated}
}

func allUsers(ctx context.Context) ([]User, error) {
	if !hasTable(ctx, "admin_users") {
		return nil, nil
	}
	rows, err := admin.Rows(ctx, db.Table("admin_users").
		Select("id", "email", "name", "role", "provider", "external_id", "created_at", "updated_at").
		OrderBy("created_at").OrderBy("id"))
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(rows))
	for _, r := range rows {
		out = append(out, userOf(r))
	}
	return out, nil
}

// listUsers answers the users, oldest first; role keeps one role, q a part of the name or email.
func (a *api) listUsers(ctx context.Context, q Query) (List[User], error) {
	all, err := allUsers(ctx)
	if err != nil {
		return List[User]{}, err
	}
	needle := strings.ToLower(strings.TrimSpace(q.Q))
	out := []User{}
	for _, u := range all {
		if q.Role != "" && !slices.Contains(u.Roles, q.Role) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(u.DisplayName+" "+u.Email), needle) {
			continue
		}
		out = append(out, u)
	}
	return pageOf(q, out), nil
}

func (a *api) getUser(ctx context.Context, id string) (User, error) {
	all, err := allUsers(ctx)
	if err != nil {
		return User{}, err
	}
	if i := slices.IndexFunc(all, func(u User) bool { return u.ID == id }); i >= 0 {
		return all[i], nil
	}
	return User{}, ErrNotFound
}

func (a *api) users(r *web.Request) *web.Response { return answer(a.listUsers(r, queryOf(r))) }
func (a *api) user(r *web.Request) *web.Response  { return answer(a.getUser(r, r.PathValue("id"))) }
func (a *api) roles(*web.Request) *web.Response   { return web.JSON(map[string]any{"data": Roles()}) }
