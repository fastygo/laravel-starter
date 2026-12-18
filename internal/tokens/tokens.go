package tokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/db"

	"app/internal/entity"
)

// DefaultAgentScopes are granted to tokens with an empty scope list (never includes PII scopes).
var DefaultAgentScopes = []string{"collections:read", "collections:write"}

// ExplicitScopes are PII / privileged scopes that must be named explicitly on the token.
var ExplicitScopes = []string{"orders:read", "users:read", "tokens:write"}

// RequiredScopeForCollection returns the required scope for reading or writing a collection.
func RequiredScopeForCollection(collection string, write bool) string {
	switch collection {
	case "orders", "orderItems", "order_items":
		if write {
			return "orders:write"
		}
		return "orders:read"
	case "leads":
		if write {
			return "leads:write"
		}
		return "leads:read"
	default:
		if write {
			return "collections:write"
		}
		return "collections:read"
	}
}

// APIToken represents an authenticated bearer token from api_tokens.
type APIToken struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	UserID    *string  `json:"user_id"`
	CreatedAt string   `json:"created_at"`
}

// HasScope checks whether the token grants needed. Explicit-only PII scopes are never implied.
func (t *APIToken) HasScope(needed string) bool {
	if len(t.Scopes) == 0 {
		return slices.Contains(DefaultAgentScopes, needed)
	}
	return slices.Contains(t.Scopes, needed)
}

// HashToken hashes a raw bearer secret with SHA-256 hex.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomToken() (string, error) {
	var buf [24]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "ent_" + hex.EncodeToString(buf[:]), nil
}

// CreateToken inserts a new token into api_tokens and returns (metadata, rawPlaintext).
func CreateToken(ctx context.Context, name string, scopes []string, userID *string) (*APIToken, string, error) {
	raw, err := randomToken()
	if err != nil {
		return nil, "", err
	}
	id := entity.NewULID()
	now := entity.NowUTC()
	cleaned := make([]string, 0, len(scopes))
	for _, s := range scopes {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	vals := db.Values{
		"id":         id,
		"name":       name,
		"token_hash": HashToken(raw),
		"scopes":     strings.Join(cleaned, ","),
		"created_at": now,
	}
	if userID != nil {
		vals["user_id"] = *userID
	}
	if err := db.Table("api_tokens").Insert(ctx, vals); err != nil {
		return nil, "", err
	}
	return &APIToken{
		ID:        id,
		Name:      name,
		Scopes:    cleaned,
		UserID:    userID,
		CreatedAt: now,
	}, raw, nil
}

// DeleteToken deletes a token by ID.
func DeleteToken(ctx context.Context, id string) (bool, error) {
	n, err := db.Table("api_tokens").Where("id", "=", id).Delete(ctx)
	return n > 0, err
}

type tokenRow struct {
	ID        string  `db:"id"`
	Name      string  `db:"name"`
	Scopes    string  `db:"scopes"`
	UserID    *string `db:"user_id"`
	CreatedAt string  `db:"created_at"`
}

// AuthenticateBearer validates Authorization: Bearer <token>.
func AuthenticateBearer(ctx context.Context, r *http.Request) (*APIToken, error) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if hdr == "" {
		return nil, nil
	}
	scheme, raw, ok := strings.Cut(hdr, " ")
	if !ok || !strings.EqualFold(scheme, "bearer") || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	rows, err := db.Table("api_tokens").
		Select("id", "name", "scopes", "user_id", "created_at").
		Where("token_hash", "=", HashToken(strings.TrimSpace(raw))).
		Limit(1).
		Get[tokenRow](ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	var scopes []string
	for _, s := range strings.Split(row.Scopes, ",") {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			scopes = append(scopes, trimmed)
		}
	}
	_, _ = db.Table("api_tokens").Where("id", "=", row.ID).Update(ctx, db.Values{"last_used_at": entity.NowUTC()})
	return &APIToken{
		ID:        row.ID,
		Name:      row.Name,
		Scopes:    scopes,
		UserID:    row.UserID,
		CreatedAt: row.CreatedAt,
	}, nil
}
