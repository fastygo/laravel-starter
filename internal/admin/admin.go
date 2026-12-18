//go:build !headless

package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	laravelweb "go.laravel.com/web"

	"app/internal/auth"
	"app/internal/entity"
)

func Routes(r *routing.Router) {
	r.Get("/admin/login", loginForm)
	r.Post("/admin/login", loginSubmit)
	r.Post("/admin/logout", logout)

	r.Get("/admin", dashboard)
	r.Get("/admin/collections/{collection}", listCollection)
	r.Get("/admin/collections/{collection}/new", newRecordForm)
	r.Post("/admin/collections/{collection}", createRecord)
	r.Get("/admin/collections/{collection}/{id}/edit", editRecordForm)
	r.Post("/admin/collections/{collection}/{id}", updateRecord)
	r.Post("/admin/collections/{collection}/{id}/delete", deleteRecord)
}

func requireAdmin(r *laravelweb.Request) (*auth.User, *laravelweb.Response) {
	u := auth.CurrentUser(r)
	if u == nil {
		return nil, laravelweb.Redirect("/admin/login")
	}
	return u, nil
}

func loginForm(r *laravelweb.Request) *laravelweb.Response {
	return laravelweb.View("admin.login", map[string]any{})
}

func loginSubmit(r *laravelweb.Request) *laravelweb.Response {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	u, err := auth.FindByEmail(r, email)
	if err != nil || u == nil || !auth.VerifyPassword(password, u.PasswordHash) {
		return laravelweb.View("admin.login", map[string]any{
			"error": "Invalid email or password",
		}).WithStatus(http.StatusUnauthorized)
	}
	if r.HasSession() {
		r.Session().Put(auth.SessionUserKey, u.ID)
	}
	return laravelweb.Redirect("/admin")
}

func logout(r *laravelweb.Request) *laravelweb.Response {
	if r.HasSession() {
		r.Session().Invalidate()
	}
	return laravelweb.Redirect("/admin/login")
}

func dashboard(r *laravelweb.Request) *laravelweb.Response {
	u, redir := requireAdmin(r)
	if redir != nil {
		return redir
	}
	lm := entity.EmbeddedModel()
	rep, _ := entity.Bind(r, lm)
	cols := make([]map[string]any, 0, len(lm.Model.Collections))
	for i := range lm.Model.Collections {
		c := &lm.Model.Collections[i]
		cnt, _ := entity.Count(r, c)
		cols = append(cols, map[string]any{
			"name":   c.Name,
			"title":  c.DisplayTitle(),
			"table":  c.TableName(),
			"fields": len(c.Fields),
			"count":  cnt,
		})
	}
	return laravelweb.View("admin.dashboard", map[string]any{
		"user":        u,
		"report":      rep,
		"collections": cols,
	})
}

func listCollection(r *laravelweb.Request) *laravelweb.Response {
	u, redir := requireAdmin(r)
	if redir != nil {
		return redir
	}
	lm := entity.EmbeddedModel()
	col := lm.Collection(r.PathValue("collection"))
	if col == nil {
		return laravelweb.Text("unknown collection").WithStatus(http.StatusNotFound)
	}
	res, err := entity.List(r, col, entity.ListParams{Limit: 100})
	if err != nil {
		return laravelweb.Text(err.Error()).WithStatus(http.StatusInternalServerError)
	}
	var summaryFields []map[string]string
	for _, f := range col.Fields {
		if f.Type == "manyToMany" || f.Type == "text" || f.Type == "json" {
			continue
		}
		summaryFields = append(summaryFields, map[string]string{
			"name":  f.WireName(),
			"title": f.DisplayTitle(),
		})
		if len(summaryFields) >= 4 {
			break
		}
	}
	return laravelweb.View("admin.collection_index", map[string]any{
		"user":           u,
		"collection":     col,
		"records":        res.Items,
		"total":          res.Total,
		"summary_fields": summaryFields,
	})
}

func newRecordForm(r *laravelweb.Request) *laravelweb.Response {
	u, redir := requireAdmin(r)
	if redir != nil {
		return redir
	}
	col := entity.EmbeddedModel().Collection(r.PathValue("collection"))
	if col == nil {
		return laravelweb.Text("unknown collection").WithStatus(http.StatusNotFound)
	}
	return laravelweb.View("admin.collection_form", map[string]any{
		"user":       u,
		"collection": col,
		"record":     nil,
		"action":     "/admin/collections/" + col.Name,
	})
}

func createRecord(r *laravelweb.Request) *laravelweb.Response {
	u, redir := requireAdmin(r)
	if redir != nil {
		return redir
	}
	lm := entity.EmbeddedModel()
	col := lm.Collection(r.PathValue("collection"))
	if col == nil {
		return laravelweb.Text("unknown collection").WithStatus(http.StatusNotFound)
	}
	payload := parseFormPayload(r, col)
	if _, err := entity.Create(r, lm, col, payload); err != nil {
		return laravelweb.View("admin.collection_form", map[string]any{
			"user":       u,
			"collection": col,
			"record":     payload,
			"action":     "/admin/collections/" + col.Name,
			"error":      err.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	return laravelweb.Redirect("/admin/collections/" + col.Name)
}

func editRecordForm(r *laravelweb.Request) *laravelweb.Response {
	u, redir := requireAdmin(r)
	if redir != nil {
		return redir
	}
	col := entity.EmbeddedModel().Collection(r.PathValue("collection"))
	if col == nil {
		return laravelweb.Text("unknown collection").WithStatus(http.StatusNotFound)
	}
	id := r.PathValue("id")
	rec, err := entity.Get(r, col, id)
	if err != nil || rec == nil {
		return laravelweb.Text("record not found").WithStatus(http.StatusNotFound)
	}
	return laravelweb.View("admin.collection_form", map[string]any{
		"user":       u,
		"collection": col,
		"record":     rec,
		"action":     fmt.Sprintf("/admin/collections/%s/%s", col.Name, id),
	})
}

func updateRecord(r *laravelweb.Request) *laravelweb.Response {
	u, redir := requireAdmin(r)
	if redir != nil {
		return redir
	}
	lm := entity.EmbeddedModel()
	col := lm.Collection(r.PathValue("collection"))
	if col == nil {
		return laravelweb.Text("unknown collection").WithStatus(http.StatusNotFound)
	}
	id := r.PathValue("id")
	payload := parseFormPayload(r, col)
	var expectedVersion *int64
	if rawVer := strings.TrimSpace(r.FormValue("_version")); rawVer != "" {
		if v, err := strconv.ParseInt(rawVer, 10, 64); err == nil {
			expectedVersion = &v
		}
	}
	if _, err := entity.Patch(r, lm, col, id, payload, expectedVersion); err != nil {
		return laravelweb.View("admin.collection_form", map[string]any{
			"user":       u,
			"collection": col,
			"record":     payload,
			"action":     fmt.Sprintf("/admin/collections/%s/%s", col.Name, id),
			"error":      err.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	return laravelweb.Redirect("/admin/collections/" + col.Name)
}

func deleteRecord(r *laravelweb.Request) *laravelweb.Response {
	if _, redir := requireAdmin(r); redir != nil {
		return redir
	}
	col := entity.EmbeddedModel().Collection(r.PathValue("collection"))
	if col == nil {
		return laravelweb.Text("unknown collection").WithStatus(http.StatusNotFound)
	}
	_, _ = entity.Delete(r, col, r.PathValue("id"))
	return laravelweb.Redirect("/admin/collections/" + col.Name)
}

func parseFormPayload(r *laravelweb.Request, col *entity.Collection) map[string]any {
	_ = r.ParseForm()
	out := map[string]any{}
	for _, f := range col.Fields {
		if f.Type == "manyToMany" {
			continue
		}
		key := f.WireName()
		raw := r.FormValue(key)
		if f.Type == "boolean" {
			out[key] = raw == "1" || raw == "true" || raw == "on"
			continue
		}
		if raw == "" {
			continue
		}
		switch f.Type {
		case "integer", "money":
			if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
				out[key] = i
			} else {
				out[key] = raw
			}
		case "float":
			if v, err := strconv.ParseFloat(raw, 64); err == nil {
				out[key] = v
			} else {
				out[key] = raw
			}
		case "json":
			var parsed any
			if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
				out[key] = parsed
			} else {
				out[key] = raw
			}
		default:
			out[key] = raw
		}
	}
	return out
}
