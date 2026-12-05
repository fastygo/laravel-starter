//go:build corporate || !(crm || kanban || blog || corporate || shop)

// Package corporate is the corporate preset: pages, services, team, cases and contact-form leads.
package corporate

import (
	"app/internal/text"
	"context"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/admin"
	"app/internal/site"
)

var (
	publish    = admin.Choices("draft", "Draft", "published", "Published")
	leadStatus = admin.Choices("new", "New", "contacted", "Contacted", "won", "Won", "lost", "Lost")
)

// PageInput is saved by the admin "Pages" resource.
type PageInput struct {
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	BodyMD    string `json:"body_md"`
	Status    string `json:"status"`
	ShowInNav bool   `json:"show_in_nav"`
	Position  string `json:"position"`
}

// Rules validates a page.
func (f *PageInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(160)),
		rule.Field(&f.Slug, rule.Max(160)),
		rule.Field(&f.Status, rule.Required, rule.In("draft", "published")),
	)
}

// ServiceInput is saved by the admin "Services" resource.
type ServiceInput struct {
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	BodyMD         string `json:"body_md"`
	Icon           string `json:"icon"`
	PriceFromCents string `json:"price_from_cents"`
	Position       string `json:"position"`
	Status         string `json:"status"`
}

// Rules validates a service.
func (f *ServiceInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(160)),
		rule.Field(&f.Slug, rule.Max(160)),
		rule.Field(&f.Summary, rule.Max(300)),
		rule.Field(&f.Icon, rule.Max(40)),
		rule.Field(&f.Status, rule.Required, rule.In("draft", "published")),
	)
}

// LeadInput is the public contact form.
type LeadInput struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Company string `json:"company"`
	Message string `json:"message"`
}

// Rules validates the contact form.
func (f *LeadInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(40)),
		rule.Field(&f.Company, rule.Max(160)),
		rule.Field(&f.Message, rule.Required, rule.Min(10), rule.Max(5000)),
	)
}

// LeadAdminInput is the admin "Leads" form: the contact form plus a status.
type LeadAdminInput struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Company string `json:"company"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

// Rules validates a lead in the panel.
func (f *LeadAdminInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(40)),
		rule.Field(&f.Company, rule.Max(160)),
		rule.Field(&f.Message, rule.Required, rule.Max(5000)),
		rule.Field(&f.Status, rule.Required, rule.In("new", "contacted", "won", "lost")),
	)
}

// Panel adds the preset's resources and widgets.
func Panel(p *admin.Panel) {
	p.Widget(
		admin.CountWidget("New leads", "leads"),
		admin.CountWidget("Services", "services"),
		admin.CountWidget("Cases", "cases"),
		admin.CountWidget("Team", "team-members"),
	)
	p.Add(
		admin.NewResource("pages").WithIcon("file").InGroup("Site").Order(1).Public("/p/{slug}").
			WithInput(admin.TypedInput[PageInput]()).
			Fields(
				admin.NewField("title", admin.Text).Req().MaxLen(160),
				admin.SlugField("slug", "title"),
				admin.NewField("body_md", admin.Markdown).WithLabel("Body").Full(),
				admin.SelectField("status", publish).Req().WithDefault("draft"),
				admin.NewField("show_in_nav", admin.Boolean).WithLabel("Show in navigation"),
				admin.NewField("position", admin.Number).WithDefault("0"),
			).
			List(admin.NewTable(
				admin.TextColumn("title").Sort().Search(),
				admin.TextColumn("slug"),
				admin.BadgeColumn("status").WithTones("published", "success"),
				admin.BooleanColumn("show_in_nav").WithLabel("In nav"),
				admin.DateColumn("updated_at").Sort(),
			).WithFilters(admin.SelectFilter("status", publish)).
				WithBulk(admin.SetAction("publish", "Publish", "status", "published"), admin.SetAction("unpublish", "Unpublish", "status", "draft")).
				SortBy("position", false)),
		admin.NewResource("services").WithIcon("zap").InGroup("Site").Order(2).Public("/services/{slug}").
			WithInput(admin.TypedInput[ServiceInput]()).
			Fields(
				admin.NewField("title", admin.Text).Req(),
				admin.SlugField("slug", "title"),
				admin.NewField("summary", admin.Textarea).MaxLen(300).Full(),
				admin.NewField("body_md", admin.Markdown).WithLabel("Body").Full(),
				admin.NewField("icon", admin.Text).WithHelp("Icon name, e.g. zap, globe, shield, chart"),
				admin.NewField("price_from_cents", admin.Money).WithLabel("Price from"),
				admin.NewField("position", admin.Number).WithDefault("0"),
				admin.SelectField("status", publish).Req().WithDefault("published"),
			).
			List(admin.NewTable(
				admin.TextColumn("title").Sort().Search(),
				admin.MoneyColumn("price_from_cents").WithLabel("From"),
				admin.BadgeColumn("status").WithTones("published", "success"),
				admin.NumberColumn("position").Sort(),
			).SortBy("position", false)),
		admin.NewResource("cases").Labels("Case", "Cases").WithIcon("briefcase").InGroup("Site").Order(3).Public("/cases/{slug}").
			Fields(
				admin.NewField("title", admin.Text).Req(),
				admin.SlugField("slug", "title"),
				admin.NewField("client", admin.Text),
				admin.RelationField("service_id", "services", "title").WithLabel("Service"),
				admin.NewField("summary", admin.Textarea).Full(),
				admin.NewField("body_md", admin.Markdown).WithLabel("Story").Full(),
				admin.NewField("cover_image", admin.Image),
				admin.NewField("completed_on", admin.Date),
				admin.SelectField("status", publish).Req().WithDefault("draft"),
			).
			List(admin.NewTable(
				admin.ImageColumn("cover_image").WithLabel(""),
				admin.TextColumn("title").Sort().Search(),
				admin.TextColumn("client").Search(),
				admin.RelationColumn("service_id", "services", "title").WithLabel("Service"),
				admin.BadgeColumn("status").WithTones("published", "success"),
				admin.DateColumn("completed_on").Sort(),
			).WithFilters(admin.SelectFilter("status", publish))),
		admin.NewResource("team_members").Labels("Team member", "Team").WithIcon("users").InGroup("Site").Order(4).Title("name").
			Fields(
				admin.NewField("name", admin.Text).Req(),
				admin.NewField("role", admin.Text),
				admin.NewField("email", admin.Email),
				admin.NewField("photo", admin.Image),
				admin.NewField("bio", admin.Textarea).Full(),
				admin.NewField("position", admin.Number).WithDefault("0"),
			).
			List(admin.NewTable(
				admin.ImageColumn("photo").WithLabel(""),
				admin.TextColumn("name").Sort().Search(),
				admin.TextColumn("role").Search(),
				admin.NumberColumn("position").Sort(),
			).SortBy("position", false)),
		admin.NewResource("leads").WithIcon("mail").InGroup("Sales").Order(10).Title("name").
			WithInput(admin.TypedInput[LeadAdminInput]()).
			Fields(
				admin.NewField("name", admin.Text).Req(),
				admin.NewField("email", admin.Email).Req(),
				admin.NewField("phone", admin.Text),
				admin.NewField("company", admin.Text),
				admin.NewField("message", admin.Textarea).Req().Full(),
				admin.SelectField("status", leadStatus).Req().WithDefault("new"),
			).
			List(admin.NewTable(
				admin.TextColumn("name").Sort().Search(),
				admin.TextColumn("email").Search(),
				admin.TextColumn("company").Search(),
				admin.BadgeColumn("status").WithTones("new", "info", "won", "success", "lost", "danger"),
				admin.DateColumn("created_at").Sort().WithLabel("Received"),
			).WithFilters(admin.SelectFilter("status", leadStatus)).
				WithBulk(admin.SetAction("contacted", "Mark contacted", "status", "contacted")).
				WithRowActions(admin.SetAction("won", "Mark won", "status", "won"))),
	)
}

// Routes registers the public pages.
func Routes(route *routing.Router) {
	route.Get("/", home).Name("home")
	route.Get("/services", services).Name("services")
	route.Get("/services/{slug}", service).Name("services.show")
	route.Get("/cases", cases).Name("cases")
	route.Get("/cases/{slug}", caseShow).Name("cases.show")
	route.Get("/team", team).Name("team")
	route.Get("/contact", contact).Name("contact")
	route.Post("/contact", contactStore).Middleware(middleware.ThrottlePerMinute(5).WithBucket("contact")).Name("contact.store")
	route.Get("/p/{slug}", page).Name("pages.show")
}

func published(ctx context.Context, table, order string, desc bool) ([]site.Record, error) {
	q := db.Table(table).WhereEq("status", "published")
	if desc {
		q = q.OrderByDesc(order)
	} else {
		q = q.OrderBy(order)
	}
	return site.Rows(ctx, q.OrderBy("id"))
}

func publishedBySlug(r *web.Request, table string) (site.Record, *web.Response) {
	rec, err := site.FindBy(r, table, "slug", r.PathValue("slug"))
	if err != nil {
		return nil, web.Fail(err)
	}
	if rec == nil || site.Text(rec, "status") != "published" {
		return nil, web.Abort(http.StatusNotFound)
	}
	return rec, nil
}

// Home is the data of corporate.home: the props of its UI8Kit blocks.
type Home struct {
	Hero, Services, Cases, Team, CTA site.Props
	Pages                            []site.Record
}

func serviceItems(rows []site.Record) []any {
	return site.Each(rows, func(r site.Record) site.Props {
		price := ""
		if v := site.Int(r, "price_from_cents"); v > 0 {
			price = "from " + admin.Currency(v, "USD")
		}
		return site.Props{"id": "service-" + site.Text(r, "slug"), "title": site.Text(r, "title"), "description": site.Text(r, "summary"), "price": price, "href": "/services/" + site.Text(r, "slug")}
	})
}

func caseItems(rows []site.Record) []any {
	return site.Each(rows, func(r site.Record) site.Props {
		return site.Props{"id": "case-" + site.Text(r, "slug"), "client": site.Text(r, "client"), "title": site.Text(r, "title"), "result": site.Text(r, "summary"), "href": "/cases/" + site.Text(r, "slug"), "image": site.Text(r, "cover_image")}
	})
}

func teamMembers(rows []site.Record) []any {
	return site.Each(rows, func(r site.Record) site.Props {
		return site.Props{"id": "member-" + site.Text(r, "id"), "title": site.Text(r, "name"), "description": site.Text(r, "role"), "image": site.Text(r, "photo")}
	})
}

func home(r *web.Request) *web.Response {
	svc, err := published(r, "services", "position", false)
	if err != nil {
		return web.Fail(err)
	}
	cs, err := published(r, "cases", "completed_on", true)
	if err != nil {
		return web.Fail(err)
	}
	cs = cs[:min(len(cs), 3)]
	tm, err := site.Rows(r, db.Table("team_members").OrderBy("position").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	pages, err := site.Rows(r, db.Table("pages").WhereEq("status", "published").WhereEq("show_in_nav", 1).OrderBy("position").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	name := site.Name(r)
	return site.View(r, "corporate.home", "/", "", Home{
		Hero: site.Props{"id": "home-hero", "title": name, "description": site.Current(r).Tagline(), "level": 1,
			"actionLabel": text.T("corporate.hero_action"), "actionHref": "/contact", "secondaryActionLabel": text.T("corporate.hero_secondary"), "secondaryActionHref": "/services", "media": "none"},
		Services: site.Props{"id": "home-services", "title": text.T("corporate.services"), "description": text.T("corporate.home_services_lead"), "items": serviceItems(svc), "layout": "cards", "cols": "2"},
		Cases:    site.Props{"id": "home-cases", "title": text.T("corporate.home_cases_title"), "description": text.T("corporate.home_cases_lead"), "items": caseItems(cs), "layout": "cards", "cols": "3"},
		Team:     site.Props{"id": "home-team", "title": text.T("corporate.team"), "description": text.T("corporate.home_team_lead"), "members": teamMembers(tm), "layout": "byline", "cols": "3"},
		CTA:      site.Props{"id": "home-cta", "title": text.T("corporate.cta_title"), "description": text.T("corporate.cta_lead"), "actionLabel": text.T("corporate.cta_action"), "actionHref": "/contact", "surface": "muted"},
		Pages:    pages,
	})
}

// List is the data of the list pages: the rows and the props of the list's block.
type List struct {
	Rows  []site.Record
	Block site.Props
}

func services(r *web.Request) *web.Response {
	rows, err := published(r, "services", "position", false)
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "corporate.services", "/services", text.T("corporate.services"), List{Rows: rows, Block: site.Props{
		"id": "services", "title": text.T("corporate.services"), "description": text.T("corporate.services_lead"), "items": serviceItems(rows), "layout": "rows", "level": 1}})
}

// Detail is the data of a detail page with related rows.
type Detail struct {
	Record  site.Record
	Related []site.Record
	Block   site.Props
}

func service(r *web.Request) *web.Response {
	svc, fail := publishedBySlug(r, "services")
	if fail != nil {
		return fail
	}
	rows, err := site.Rows(r, db.Table("cases").WhereEq("status", "published").WhereEq("service_id", site.Text(svc, "id")))
	if err != nil {
		return web.Fail(err)
	}
	var block site.Props
	if len(rows) > 0 {
		block = site.Props{"id": "service-cases", "title": "Cases", "items": caseItems(rows), "layout": "rows"}
	}
	return site.View(r, "corporate.service", "/services", site.Text(svc, "title"), Detail{Record: svc, Related: rows, Block: block})
}

func cases(r *web.Request) *web.Response {
	rows, err := published(r, "cases", "completed_on", true)
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "corporate.cases", "/cases", text.T("corporate.cases"), List{Rows: rows, Block: site.Props{
		"id": "cases", "title": text.T("corporate.cases"), "description": text.T("corporate.cases_lead"), "items": caseItems(rows), "layout": "cards", "cols": "3", "level": 1}})
}

func caseShow(r *web.Request) *web.Response {
	c, fail := publishedBySlug(r, "cases")
	if fail != nil {
		return fail
	}
	return site.View(r, "corporate.case", "/cases", site.Text(c, "title"), Detail{Record: c})
}

func team(r *web.Request) *web.Response {
	rows, err := site.Rows(r, db.Table("team_members").OrderBy("position").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "corporate.team", "/team", text.T("corporate.team"), List{Rows: rows, Block: site.Props{
		"id": "team", "title": text.T("corporate.team"), "description": text.T("corporate.team_lead"), "members": teamMembers(rows), "layout": "grid", "cols": "3", "level": 1}})
}

func page(r *web.Request) *web.Response {
	p, fail := publishedBySlug(r, "pages")
	if fail != nil {
		return fail
	}
	return site.View(r, "corporate.page", "/p/"+site.Text(p, "slug"), site.Text(p, "title"), Detail{Record: p})
}

func contact(r *web.Request) *web.Response {
	return site.View(r, "corporate.contact", "/contact", text.T("corporate.contact"), nil)
}

func contactStore(r *web.Request) *web.Response {
	in, err := r.Validate[LeadInput]()
	if err != nil {
		return web.Fail(err)
	}
	_, err = site.Insert(r, "leads", site.Record{
		"name": strings.TrimSpace(in.Name), "email": strings.ToLower(strings.TrimSpace(in.Email)),
		"phone": nullable(in.Phone), "company": nullable(in.Company), "message": strings.TrimSpace(in.Message), "status": "new",
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/contact").With("status", text.T("corporate.contact_received"))
}

func nullable(s string) any {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return s
}

// Seed adds the demo content once.
func Seed(ctx context.Context) error {
	if has, err := site.HasRows(ctx, "services"); err != nil || has {
		return err
	}
	type svc struct {
		title, slug, icon, summary string
		price                      int64
	}
	list := []svc{
		{"Web design", "web-design", "globe", "Clear, fast interfaces built on a design system.", 150_000},
		{"Development", "development", "zap", "Go backends, single-binary deploys.", 300_000},
		{"Security audit", "security-audit", "shield", "Headers, auth flows, dependencies and privacy.", 90_000},
		{"Analytics", "analytics", "chart", "Privacy-friendly metrics that answer real questions.", 60_000},
	}
	var ids []string
	for i, s := range list {
		id, err := site.Insert(ctx, "services", site.Record{
			"title": s.title, "slug": s.slug, "icon": s.icon, "summary": s.summary,
			"body_md":          fmt.Sprintf("## %s\n\n%s\n\n- Discovery workshop\n- Fixed scope and price\n- Handover with docs", s.title, s.summary),
			"price_from_cents": s.price, "position": i, "status": "published",
		})
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	for _, c := range []struct {
		title, slug, client string
		service             int
		date                string
	}{
		{"Northwind relaunch", "northwind-relaunch", "Northwind", 0, "2026-03-14"},
		{"Acme checkout rebuild", "acme-checkout", "Acme Corp", 1, "2026-06-02"},
		{"Globex privacy review", "globex-privacy", "Globex", 2, "2026-09-20"},
	} {
		if _, err := site.Insert(ctx, "cases", site.Record{
			"title": c.title, "slug": c.slug, "client": c.client, "service_id": ids[c.service],
			"summary": fmt.Sprintf("How we helped %s ship faster.", c.client),
			"body_md": fmt.Sprintf("## The challenge\n\n%s needed a faster site.\n\n## The result\n\n- 3x faster pages\n- One binary to deploy", c.client),
			"status":  "published", "completed_on": c.date,
		}); err != nil {
			return err
		}
	}
	for i, m := range [][2]string{{"Alex Morgan", "Founder, engineering"}, {"Sam Lee", "Design lead"}, {"Kim Novak", "Project manager"}} {
		if _, err := site.Insert(ctx, "team_members", site.Record{"name": m[0], "role": m[1], "bio": fmt.Sprintf("%s works on %s.", m[0], m[1]), "position": i}); err != nil {
			return err
		}
	}
	for _, p := range []site.Record{
		{"title": "About", "slug": "about", "status": "published", "show_in_nav": 1, "position": 1,
			"body_md": "## About us\n\nA small studio that builds **fast** websites.\n\nWe ship single binaries with SQLite inside."},
		{"title": "Privacy", "slug": "privacy", "status": "published", "show_in_nav": 0, "position": 2,
			"body_md": "## Privacy\n\nThis site sets one session cookie and no trackers. Contact-form messages are stored only to answer you."},
	} {
		if _, err := site.Insert(ctx, "pages", p); err != nil {
			return err
		}
	}
	_, err := site.Insert(ctx, "leads", site.Record{"name": "Jane Doe", "email": "jane@example.com", "company": "Initech", "message": "We would like a quote for a new website.", "status": "new"})
	return err
}
