package site

import (
	"context"
	"html/template"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"

	"app/internal/admin"
	"app/internal/text"
	"app/internal/ui8kit/compose"
	"app/internal/ui8kit/icons"
	"app/services"
)

// Info is the site part of the layout data.
type Info struct {
	Name      string
	Preset    Preset
	Tagline   string
	Nav       []NavLink
	AdminURL  string
	Year      int
	CartCount int64
	Shop      bool
}

// Page is the data of every public view: the layout reads Site, Active, Title, Description and
// Status; the page reads D.
type Page struct {
	Site        Info
	Active      string
	Title       string
	Description string
	Status      string
	D           any
}

// Current returns the running preset (corporate when APP_PRESET is unknown; boot refuses that).
func Current(ctx context.Context) Preset {
	p, err := ParsePreset(services.From(ctx).Preset)
	if err != nil {
		return Corporate
	}
	return p
}

// Name is SITE_NAME or the preset's default name.
func Name(ctx context.Context) string {
	if n := services.From(ctx).SiteName; n != "" {
		return n
	}
	return Current(ctx).DefaultName()
}

// CartLine is one shop cart line kept in the session.
type CartLine struct {
	ProductID string `json:"product_id"`
	Quantity  int64  `json:"quantity"`
}

// Cart returns the session's cart.
func Cart(r *web.Request) []CartLine {
	if !r.HasSession() {
		return nil
	}
	lines, _ := r.Session().Value[[]CartLine]("cart")
	return lines
}

// View renders a public page with the layout data.
func View(r *web.Request, name, active, title string, data any) *web.Response {
	p := Current(r)
	var count int64
	for _, l := range Cart(r) {
		count += l.Quantity
	}
	status := ""
	if r.HasSession() {
		status, _ = r.Session().Get("status").(string)
	}
	return web.View(name, Page{
		Site: Info{
			Name: Name(r), Preset: p, Tagline: p.Tagline(), Nav: p.ActiveNav(active),
			AdminURL: adminURL(r), Year: time.Now().Year(), CartCount: count, Shop: p == Shop,
		},
		Active: active, Title: title, Description: p.Tagline(), Status: status, D: data,
	})
}

// adminURL is the panel link in the public header: empty (no button) in a headless build or with
// ADMIN_ENABLED=false.
func adminURL(r *web.Request) string {
	if s := services.From(r.Context()); admin.Headless || s != nil && !s.AdminEnabled {
		return ""
	}
	return "/admin"
}

var iconAliases = map[string]string{
	"chart": "chart-column", "message": "message-square", "cart": "shopping-cart", "dollar": "dollar-sign",
	"kanban": "square-kanban", "file": "file-text", "dashboard": "layout-dashboard", "logout": "log-out",
	"external": "external-link", "trash-2": "trash", "building-2": "building",
}

// Icon renders a Lucide icon by name (the starter's short names are aliased).
func Icon(name string, size ...int) (template.HTML, error) {
	if alias, ok := iconAliases[name]; ok {
		name = alias
	}
	s := 16
	if len(size) > 0 {
		s = size[0]
	}
	// An unknown name (content type icons are typed by editors) draws an empty icon frame.
	return icons.LucideIcon(icons.LucideIconProps{Name: name, Size: s})
}

// Field builds one panel form control for admin.field outside a resource (the content type
// editor): name, label, value, required, help, placeholder, then an optional kind and slug source.
func Field(name, label string, value any, required bool, help, placeholder string, extra ...string) admin.FieldView {
	f := admin.FieldView{Name: name, ID: "field-" + name, Label: label, Kind: "text", Required: required,
		Help: help, Placeholder: placeholder, Value: admin.Display(value)}
	if len(extra) > 0 && extra[0] != "" {
		f.Kind = extra[0]
	}
	if len(extra) > 1 {
		f.Source = extra[1]
	}
	return f
}

// InputType is the <input type> of a panel field kind.
func InputType(kind string) string {
	switch kind {
	case "email", "url", "number", "date", "color":
		return kind
	case "datetime":
		return "datetime-local"
	}
	return "text"
}

// Funcs are the app's view functions (added next to blocks.Funcs through Registrar.ViewFuncs):
// icon, rc (a kit recipe's classes), themeToggle, money, date, markdown, plus small helpers.
func Funcs(ctx context.Context) template.FuncMap {
	return template.FuncMap{
		// t is the ui dictionary (resources/lang/en.json): {{t "shop.total_of" (money .Total)}}.
		"t": text.T,
		// locale is the dictionary's locale, the document's lang.
		"locale": func() string { return text.Locale },
		// hasText reports whether the dictionary has a key (optional messages, such as error hints).
		"hasText": text.Has,
		"icon":    Icon,
		"rc": func(id string, kv ...string) string {
			values := map[string]string{}
			for i := 0; i+1 < len(kv); i += 2 {
				values[kv[i]] = kv[i+1]
			}
			return compose.Rc(id, values)
		},
		"themeToggle": func() (template.HTML, error) {
			return compose.ThemeToggle(compose.ThemeToggleProps{Variant: "ghost", AriaLabel: text.T("site.dark_theme")})
		},
		// badgeClass maps a table tone (success, info, warning, danger, outline) to the kit's badge recipe.
		"badgeClass": BadgeClass,
		"money": func(cents any, currency ...string) string {
			n, _ := admin.ToInt(cents)
			cur := "USD"
			if len(currency) > 0 && currency[0] != "" {
				cur = currency[0]
			}
			return admin.Currency(n, cur)
		},
		"day": func(v any) string {
			s := admin.Display(v)
			if len(s) >= 10 {
				return s[:10]
			}
			return s
		},
		// markdown renders sanitized HTML (goldmark + bluemonday; raw HTML is shown as text):
		// the one documented template.HTML of the starter.
		"markdown": func(v any) template.HTML { return admin.RenderMarkdown(admin.Display(v)) },
		"text":     admin.Display,
		"str":      func(v any) string { return admin.Display(v) },
		"int": func(v any) int64 {
			n, _ := admin.ToInt(v)
			return n
		},
		"itoa": func(v int64) string { return strconv.FormatInt(v, 10) },
		"add":  func(a, b int) int { return a + b },
		"mul": func(a, b any) int64 {
			x, _ := admin.ToInt(a)
			y, _ := admin.ToInt(b)
			return x * y
		},
		"sub":       func(a, b int) int { return a - b },
		"title":     admin.Humanize,
		"upper":     strings.ToUpper,
		"hasPrefix": strings.HasPrefix,
		"lower":     strings.ToLower,
		"trim":      strings.TrimSpace,
		"replace":   strings.ReplaceAll,
		"inputType": InputType,
		"field":     Field,
		// minInt is min(n, limit), or empty when n is 0 (a multi-select's size).
		"minInt": func(n, limit, empty int) int {
			if n == 0 {
				return empty
			}
			return min(n, limit)
		},
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		"initial": func(v any) string {
			s := []rune(strings.TrimSpace(admin.Display(v)))
			if len(s) == 0 {
				return "?"
			}
			return strings.ToUpper(string(s[0]))
		},
	}
}

// BadgeClass maps a tone to the classes of the kit's badge recipe: success is the filled
// badge, info the muted one, warning and outline the outlined one, danger the destructive one.
func BadgeClass(tone string) string {
	variant := map[string]string{"success": "default", "info": "secondary", "warning": "outline", "outline": "outline", "danger": "destructive"}[tone]
	if variant == "" {
		variant = "secondary"
	}
	return compose.Rc("badge", map[string]string{"variant": variant})
}
