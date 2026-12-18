package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"app/internal/entity"
)

const SessionUserKey = session.UserIDKey

type User struct {
	ID           string  `json:"id"`
	Email        string  `json:"email"`
	Name         string  `json:"name"`
	Role         string  `json:"role"`
	Provider     string  `json:"provider"`
	ExternalID   *string `json:"external_id,omitempty"`
	PasswordHash string  `json:"-"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

func FindByID(ctx context.Context, id string) (*User, error) {
	conn := db.From(ctx)
	var u User
	var ext sql.NullString
	err := conn.QueryRowContext(ctx,
		rebind(ctx, "SELECT id, email, name, role, provider, external_id, password_hash, created_at, updated_at FROM users WHERE id = ?"),
		id,
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Provider, &ext, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ext.Valid {
		s := ext.String
		u.ExternalID = &s
	}
	return &u, nil
}

func FindByEmail(ctx context.Context, email string) (*User, error) {
	conn := db.From(ctx)
	var u User
	var ext sql.NullString
	err := conn.QueryRowContext(ctx,
		rebind(ctx, "SELECT id, email, name, role, provider, external_id, password_hash, created_at, updated_at FROM users WHERE LOWER(email) = LOWER(?)"),
		strings.TrimSpace(email),
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Provider, &ext, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ext.Valid {
		s := ext.String
		u.ExternalID = &s
	}
	return &u, nil
}

func ListUsers(ctx context.Context) ([]User, error) {
	conn := db.From(ctx)
	rows, err := conn.QueryContext(ctx,
		"SELECT id, email, name, role, provider, external_id, created_at, updated_at FROM users ORDER BY created_at DESC",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		var ext sql.NullString
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Provider, &ext, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		if ext.Valid {
			s := ext.String
			u.ExternalID = &s
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func CurrentUser(r *web.Request) *User {
	if !r.HasSession() {
		return nil
	}
	uid, _ := r.Session().Get(SessionUserKey).(string)
	if uid == "" {
		return nil
	}
	u, _ := FindByID(r, uid)
	return u
}

func UpsertLocalUser(ctx context.Context, email, name, password, role string) (string, error) {
	conn := db.From(ctx)
	email = strings.ToLower(strings.TrimSpace(email))
	if role == "" {
		role = "admin"
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return "", err
	}
	now := entity.NowUTC()

	existing, err := FindByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if existing != nil {
		_, err = conn.ExecContext(ctx,
			rebind(ctx, "UPDATE users SET name = ?, role = ?, password_hash = ?, updated_at = ? WHERE id = ?"),
			name, role, hashed, now, existing.ID,
		)
		return existing.ID, err
	}

	id := entity.NewULID()
	_, err = conn.ExecContext(ctx,
		rebind(ctx, "INSERT INTO users (id, email, name, role, provider, external_id, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, 'local', NULL, ?, ?, ?)"),
		id, email, name, role, hashed, now, now,
	)
	return id, err
}

func VerifyPassword(password, hashed string) bool {
	if hashed == "" {
		return false
	}
	return hash.Check(password, hashed)
}

func rebind(ctx context.Context, q string) string {
	if entity.ActiveEngine(ctx) != entity.EnginePostgres {
		return q
	}
	var b strings.Builder
	n := 1
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			b.WriteString(fmt.Sprintf("$%d", n))
			n++
		} else {
			b.WriteByte(q[i])
		}
	}
	return b.String()
}
