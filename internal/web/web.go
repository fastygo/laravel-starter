package web

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strings"

	"go.laravel.com/routing"
	laravelweb "go.laravel.com/web"

	"app/internal/entity"
)

// Funcs registers template helpers used by public and admin views.
func Funcs(_ context.Context) template.FuncMap {
	return template.FuncMap{
		"markdown": func(v any) template.HTML {
			s, _ := v.(string)
			if s == "" {
				return ""
			}
			var b strings.Builder
			for _, para := range strings.Split(s, "\n\n") {
				p := strings.TrimSpace(para)
				if p == "" {
					continue
				}
				if strings.HasPrefix(p, "## ") {
					b.WriteString("<h2>" + html.EscapeString(strings.TrimPrefix(p, "## ")) + "</h2>")
				} else if strings.HasPrefix(p, "# ") {
					b.WriteString("<h1>" + html.EscapeString(strings.TrimPrefix(p, "# ")) + "</h1>")
				} else {
					b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(p), "\n", "<br>") + "</p>")
				}
			}
			return template.HTML(b.String())
		},
		"money": func(minor any, currency any) string {
			var n int64
			switch v := minor.(type) {
			case int64:
				n = v
			case int:
				n = int64(v)
			case float64:
				n = int64(v)
			}
			cur, _ := currency.(string)
			if cur == "" {
				cur = "USD"
			}
			return fmt.Sprintf("%.2f %s", float64(n)/100.0, cur)
		},
		"tojson": func(v any) string {
			if v == nil {
				return ""
			}
			b, err := json.MarshalIndent(v, "", "  ")
			if err != nil {
				return ""
			}
			return string(b)
		},
		"fieldKey": func(f entity.Field) string {
			return f.WireName()
		},
		"fieldVal": func(rec map[string]any, f entity.Field) any {
			if rec == nil {
				return ""
			}
			if v, ok := rec[f.WireName()]; ok && v != nil {
				return v
			}
			if v, ok := rec[f.Name]; ok && v != nil {
				return v
			}
			return ""
		},
		"csrf_field": func() template.HTML {
			return ""
		},
	}
}

func Routes(r *routing.Router) {
	r.Get("/", home)
	r.Get("/blog", blogIndex)
	r.Get("/blog/{slug}", blogShow)
	r.Get("/pages/{slug}", pageShow)
	r.Get("/shop", shopIndex)
	r.Get("/shop/{slug}", shopShow)
	r.Get("/contact", contactForm)
	r.Post("/contact", contactSubmit)
}

func loadSettings(r *laravelweb.Request) map[string]any {
	lm := entity.EmbeddedModel()
	if col := lm.Collection("siteSettings"); col != nil {
		if row, err := entity.GetSingleton(r, col); err == nil && row != nil {
			return row
		}
	}
	return map[string]any{
		"siteName":    "Fasty Starter",
		"tagline":     "Powered by smarty-cab/entity v3",
		"shopEnabled": true,
	}
}

func home(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	settings := loadSettings(r)
	var posts, products []map[string]any
	if col := lm.Collection("posts"); col != nil {
		if res, err := entity.List(r, col, entity.ListParams{Limit: 6, Status: "published", OrderBy: "published_at", Desc: true}); err == nil {
			posts = res.Items
		}
	}
	if col := lm.Collection("products"); col != nil {
		if res, err := entity.List(r, col, entity.ListParams{Limit: 6, Status: "active"}); err == nil {
			products = res.Items
		}
	}
	return laravelweb.View("home", map[string]any{
		"settings":    settings,
		"fingerprint": lm.Fingerprint,
		"posts":       posts,
		"products":    products,
	})
}

func blogIndex(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	var posts []map[string]any
	if col := lm.Collection("posts"); col != nil {
		if res, err := entity.List(r, col, entity.ListParams{Limit: 50, Status: "published", OrderBy: "published_at", Desc: true}); err == nil {
			posts = res.Items
		}
	}
	return laravelweb.View("blog_index", map[string]any{
		"settings": loadSettings(r),
		"posts":    posts,
	})
}

func blogShow(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	col := lm.Collection("posts")
	if col == nil {
		return laravelweb.Text("Not found").WithStatus(http.StatusNotFound)
	}
	post, err := entity.FindBy(r, col, "slug", r.PathValue("slug"))
	if err != nil || post == nil {
		return laravelweb.Text("Post not found").WithStatus(http.StatusNotFound)
	}
	return laravelweb.View("blog_show", map[string]any{
		"settings": loadSettings(r),
		"post":     post,
	})
}

func pageShow(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	col := lm.Collection("pages")
	if col == nil {
		return laravelweb.Text("Not found").WithStatus(http.StatusNotFound)
	}
	page, err := entity.FindBy(r, col, "slug", r.PathValue("slug"))
	if err != nil || page == nil {
		return laravelweb.Text("Page not found").WithStatus(http.StatusNotFound)
	}
	return laravelweb.View("page_show", map[string]any{
		"settings": loadSettings(r),
		"page":     page,
	})
}

func shopIndex(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	var products []map[string]any
	if col := lm.Collection("products"); col != nil {
		if res, err := entity.List(r, col, entity.ListParams{Limit: 50, Status: "active"}); err == nil {
			products = res.Items
		}
	}
	return laravelweb.View("shop_index", map[string]any{
		"settings": loadSettings(r),
		"products": products,
	})
}

func shopShow(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	col := lm.Collection("products")
	if col == nil {
		return laravelweb.Text("Not found").WithStatus(http.StatusNotFound)
	}
	product, err := entity.FindBy(r, col, "slug", r.PathValue("slug"))
	if err != nil || product == nil {
		return laravelweb.Text("Product not found").WithStatus(http.StatusNotFound)
	}
	return laravelweb.View("shop_show", map[string]any{
		"settings": loadSettings(r),
		"product":  product,
	})
}

func contactForm(r *laravelweb.Request) *laravelweb.Response {
	return laravelweb.View("contact", map[string]any{
		"settings": loadSettings(r),
		"sent":     r.URL.Query().Get("sent") == "1",
	})
}

func contactSubmit(r *laravelweb.Request) *laravelweb.Response {
	lm := entity.EmbeddedModel()
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.TrimSpace(r.FormValue("email"))
	message := strings.TrimSpace(r.FormValue("message"))
	if name == "" || email == "" {
		return laravelweb.View("contact", map[string]any{
			"settings": loadSettings(r),
			"error":    "Name and email are required.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	col := lm.Collection("leads")
	if col == nil {
		return laravelweb.Text("leads collection missing").WithStatus(http.StatusInternalServerError)
	}
	_, err := entity.Create(r, lm, col, map[string]any{
		"name":    name,
		"email":   email,
		"message": message,
		"source":  "contact",
		"status":  "new",
	})
	if err != nil {
		return laravelweb.View("contact", map[string]any{
			"settings": loadSettings(r),
			"error":    fmt.Sprintf("Failed to save message: %v", err),
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	return laravelweb.Redirect("/contact?sent=1")
}
