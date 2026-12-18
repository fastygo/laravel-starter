package commands

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/internal/auth"
	"app/internal/entity"
	"app/internal/tokens"
)

// All registers the starter's Entity v3 CLI commands (1:1 with fastyrusty/starter).
var All = []laravel.Command{
	&FingerprintCommand{},
	&DDLCommand{},
	&BindCommand{},
	&AdminUserCommand{},
	&TokenCreateCommand{},
}

type FingerprintCommand struct{}

func (*FingerprintCommand) Name() string        { return "entity:fingerprint" }
func (*FingerprintCommand) Description() string { return "Print the canonical Entity v3 fingerprint" }
func (*FingerprintCommand) Run(_ context.Context, c *console.Console) error {
	c.Line(entity.EmbeddedModel().Fingerprint)
	return nil
}

type DDLCommand struct{}

func (*DDLCommand) Name() string        { return "entity:ddl" }
func (*DDLCommand) Description() string { return "Print the Entity v3 SQL DDL (sqlite or postgres)" }
func (*DDLCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ENGINE", Description: "sqlite or postgres"}}
}
func (*DDLCommand) Run(_ context.Context, c *console.Console) error {
	eng := entity.EngineSQLite
	if len(c.Args) > 0 {
		if arg := strings.ToLower(c.Args[0]); arg == "postgres" || arg == "postgresql" {
			eng = entity.EnginePostgres
		}
	}
	proj, err := entity.Project(&entity.EmbeddedModel().Model, eng)
	if err != nil {
		return err
	}
	c.Line(proj.ToSQL(eng))
	return nil
}

type BindCommand struct{}

func (*BindCommand) Name() string        { return "entity:bind" }
func (*BindCommand) Description() string { return "Run bind() and check live database schema drift" }
func (*BindCommand) Run(ctx context.Context, c *console.Console) error {
	rep, err := entity.Bind(ctx, entity.EmbeddedModel())
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	c.Line(string(b))
	if !rep.OK {
		return errors.New("schema drift detected")
	}
	return nil
}

type AdminUserCommand struct{}

func (*AdminUserCommand) Name() string { return "admin:user" }
func (*AdminUserCommand) Description() string {
	return "Create or update a local user in the unified users table"
}
func (*AdminUserCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "EMAIL", Description: "User email", Required: true},
		{Name: "PASSWORD", Description: "User password", Required: true},
		{Name: "ROLE", Description: "Role (admin or editor)"},
	}
}
func (*AdminUserCommand) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) < 2 {
		return console.Usagef("usage: admin:user <email> <password> [role]")
	}
	email := c.Args[0]
	password := c.Args[1]
	role := "admin"
	if len(c.Args) >= 3 && strings.TrimSpace(c.Args[2]) != "" {
		role = c.Args[2]
	}
	id, err := auth.UpsertLocalUser(ctx, email, email, password, role)
	if err != nil {
		return err
	}
	c.Line(fmt.Sprintf("User upserted: id=%s email=%s role=%s", id, email, role))
	return nil
}

type TokenCreateCommand struct {
	scopes string
}

func (*TokenCreateCommand) Name() string        { return "token:create" }
func (*TokenCreateCommand) Description() string { return "Create a Bearer API token in api_tokens" }
func (t *TokenCreateCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&t.scopes, "scopes", "", "Comma-separated scope list")
}
func (*TokenCreateCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "Token name"}}
}
func (t *TokenCreateCommand) Run(ctx context.Context, c *console.Console) error {
	name := "cli-token"
	if len(c.Args) > 0 && strings.TrimSpace(c.Args[0]) != "" {
		name = c.Args[0]
	}
	var scopes []string
	for _, s := range strings.Split(t.scopes, ",") {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			scopes = append(scopes, trimmed)
		}
	}
	tok, raw, err := tokens.CreateToken(ctx, name, scopes, nil)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]any{
		"id":     tok.ID,
		"name":   tok.Name,
		"scopes": tok.Scopes,
		"token":  raw,
	})
	c.Line(string(b))
	return nil
}
