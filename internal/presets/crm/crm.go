//go:build crm || !(crm || kanban || blog || corporate || shop)

// Package crm is the CRM preset: companies, contacts and a deals pipeline (drag deals between stages).
package crm

import (
	"app/internal/text"
	"context"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/admin"
	"app/internal/presets/board"
	"app/internal/site"
)

// Stages are the pipeline columns, in order.
var Stages = admin.Choices("lead", "Lead", "qualified", "Qualified", "proposal", "Proposal", "won", "Won", "lost", "Lost")

var (
	contactStatus = admin.Choices("lead", "Lead", "customer", "Customer", "churned", "Churned")
	industries    = admin.Choices("software", "Software", "retail", "Retail", "finance", "Finance", "health", "Health", "other", "Other")
	currencies    = admin.Choices("USD", "USD", "EUR", "EUR", "GBP", "GBP", "RUB", "RUB")
)

// CompanyInput is saved by the admin "Companies" resource.
type CompanyInput struct {
	Name     string `json:"name"`
	Website  string `json:"website"`
	Industry string `json:"industry"`
	Notes    string `json:"notes"`
}

// Rules validates a company.
func (f *CompanyInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(160)),
		rule.Field(&f.Website, rule.URL, rule.Max(255)),
		rule.Field(&f.Industry, rule.In("software", "retail", "finance", "health", "other")),
		rule.Field(&f.Notes, rule.Max(5000)),
	)
}

// ContactInput is saved by the admin "Contacts" resource.
type ContactInput struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	CompanyID string `json:"company_id"`
	Status    string `json:"status"`
	Notes     string `json:"notes"`
}

// Rules validates a contact.
func (f *ContactInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FirstName, rule.Required, rule.Max(80)),
		rule.Field(&f.LastName, rule.Max(80)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(40)),
		rule.Field(&f.Status, rule.Required, rule.In("lead", "customer", "churned")),
	)
}

// DealInput is saved by the admin "Deals" resource; amount_cents arrives as text like 1,250.00.
type DealInput struct {
	Title         string `json:"title"`
	CompanyID     string `json:"company_id"`
	ContactID     string `json:"contact_id"`
	AmountCents   string `json:"amount_cents"`
	Currency      string `json:"currency"`
	Stage         string `json:"stage"`
	ExpectedClose string `json:"expected_close"`
}

// Rules validates a deal.
func (f *DealInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.AmountCents, rule.Required, rule.Max(20)),
		rule.Field(&f.Currency, rule.Required, rule.In("USD", "EUR", "GBP", "RUB")),
		rule.Field(&f.Stage, rule.Required, rule.In("lead", "qualified", "proposal", "won", "lost")),
	)
}

// Panel adds the preset's resources and widgets.
func Panel(p *admin.Panel) {
	p.Link("Open pipeline", "/app", "kanban")
	p.Widget(
		admin.CountWidget("Companies", "companies"),
		admin.CountWidget("Contacts", "contacts"),
		admin.StatWidget("Open deals", func(ctx context.Context) (string, error) {
			n, err := db.Table("deals").WhereIn("stage", []string{"lead", "qualified", "proposal"}).Count(ctx)
			return fmt.Sprint(n), err
		}),
		admin.StatWidget("Won (USD)", func(ctx context.Context) (string, error) {
			rows, err := site.Rows(ctx, db.Table("deals").WhereEq("stage", "won").WhereEq("currency", "USD"))
			var total int64
			for _, r := range rows {
				total += site.Int(r, "amount_cents")
			}
			return admin.Currency(total, "USD"), err
		}),
	)
	p.Add(
		admin.NewResource("companies").Labels("Company", "Companies").WithIcon("building").InGroup("CRM").Order(1).Title("name").
			WithInput(admin.TypedInput[CompanyInput]()).
			Fields(
				admin.NewField("name", admin.Text).Req(),
				admin.NewField("website", admin.URL),
				admin.SelectField("industry", industries),
				admin.NewField("notes", admin.Textarea).Full(),
			).
			List(admin.NewTable(
				admin.TextColumn("name").Sort().Search(),
				admin.BadgeColumn("industry"),
				admin.TextColumn("website").Search(),
				admin.DateColumn("created_at").Sort(),
			).WithFilters(admin.SelectFilter("industry", industries)).SortBy("name", false)),
		admin.NewResource("contacts").WithIcon("user").InGroup("CRM").Order(2).Title("first_name").
			WithInput(admin.TypedInput[ContactInput]()).
			Fields(
				admin.NewField("first_name", admin.Text).Req(),
				admin.NewField("last_name", admin.Text),
				admin.NewField("email", admin.Email),
				admin.NewField("phone", admin.Text),
				admin.RelationField("company_id", "companies", "name").WithLabel("Company"),
				admin.SelectField("status", contactStatus).Req().WithDefault("lead"),
				admin.NewField("notes", admin.Textarea).Full(),
			).
			List(admin.NewTable(
				admin.TextColumn("first_name").WithLabel("First").Sort().Search(),
				admin.TextColumn("last_name").WithLabel("Last").Sort().Search(),
				admin.TextColumn("email").Search(),
				admin.RelationColumn("company_id", "companies", "name").WithLabel("Company"),
				admin.BadgeColumn("status").WithTones("customer", "success", "churned", "danger"),
			).WithFilters(admin.SelectFilter("status", contactStatus)).
				WithBulk(admin.SetAction("customer", "Mark customer", "status", "customer"))),
		admin.NewResource("deals").WithIcon("dollar").InGroup("CRM").Order(3).Title("title").
			WithInput(admin.TypedInput[DealInput]()).
			Fields(
				admin.NewField("title", admin.Text).Req().Full(),
				admin.RelationField("company_id", "companies", "name").WithLabel("Company"),
				admin.RelationField("contact_id", "contacts", "first_name").WithLabel("Contact"),
				admin.NewField("amount_cents", admin.Money).WithLabel("Amount").Req(),
				admin.SelectField("currency", currencies).Req().WithDefault("USD"),
				admin.SelectField("stage", Stages).Req().WithDefault("lead"),
				admin.NewField("expected_close", admin.Date),
			).
			List(admin.NewTable(
				admin.TextColumn("title").Sort().Search(),
				admin.RelationColumn("company_id", "companies", "name").WithLabel("Company"),
				admin.MoneyColumn("amount_cents").WithLabel("Amount").Sort(),
				admin.BadgeColumn("stage").WithTones("won", "success", "lost", "danger", "proposal", "info"),
				admin.DateColumn("expected_close").Sort(),
			).WithFilters(admin.SelectFilter("stage", Stages)).
				WithBulk(admin.SetAction("won", "Mark won", "stage", "won"), admin.SetAction("lost", "Mark lost", "stage", "lost")).
				WithRowActions(admin.SetAction("won", "Mark won", "stage", "won"))),
	)
}

// Routes registers the public landing and the signed-in pipeline.
func Routes(route *routing.Router) {
	route.Get("/", home).Name("home")
	app := route.Prefix("/app").Name("app.").Middleware(admin.Signed()...)
	app.Get("/", pipeline).Name("pipeline")
	app.Post("/deals/move", moveDeal).Name("deals.move")
}

func home(r *web.Request) *web.Response {
	return site.View(r, "app.landing", "/", "", board.Landing{
		Features: []board.Feature{
			{Icon: "building", Title: text.T("crm.feature_accounts"), Text: text.T("crm.feature_accounts_text")},
			{Icon: "dollar", Title: text.T("crm.pipeline"), Text: text.T("crm.feature_pipeline_text")},
			{Icon: "database", Title: text.T("crm.feature_data"), Text: text.T("crm.feature_data_text")},
		},
		CTALabel: text.T("crm.open_pipeline"), CTAURL: "/app",
	})
}

func pipeline(r *web.Request) *web.Response {
	deals, err := site.Rows(r, db.Table("deals").OrderBy("position").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	companies, err := site.Rows(r, db.Table("companies"))
	if err != nil {
		return web.Fail(err)
	}
	names := map[string]string{}
	for _, c := range companies {
		names[site.Text(c, "id")] = site.Text(c, "name")
	}
	var cols []board.BoardColumn
	for _, stage := range Stages {
		col := board.BoardColumn{ID: stage.Value, Name: stage.Label}
		for _, d := range deals {
			if site.Text(d, "stage") != stage.Value {
				continue
			}
			col.Cards = append(col.Cards, board.Card{
				ID: site.Text(d, "id"), Title: site.Text(d, "title"), Meta: names[site.Text(d, "company_id")],
				Badge: admin.Currency(site.Int(d, "amount_cents"), site.Text(d, "currency")), Tone: "outline",
				URL: "/admin/r/deals/" + site.Text(d, "id") + "/edit",
			})
		}
		cols = append(cols, col)
	}
	return site.View(r, "app.board", "/app", text.T("crm.pipeline"), board.BoardPage{
		Board:   board.BoardHead{Name: text.T("crm.pipeline"), Description: text.T("crm.pipeline_lead")},
		Columns: cols, MoveURL: "/app/deals/move",
	})
}

func moveDeal(r *web.Request) *web.Response {
	in, err := r.Validate[board.MoveInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !slices.ContainsFunc(Stages, func(c admin.Choice) bool { return c.Value == in.Column }) {
		return web.Abortf(http.StatusUnprocessableEntity, "%s", text.T("crm.unknown_stage"))
	}
	d, err := site.FindBy(r, "deals", "id", in.Task)
	if err != nil {
		return web.Fail(err)
	}
	if d == nil {
		return web.Abortf(http.StatusNotFound, "%s", text.T("crm.no_deal"))
	}
	if err := site.MoveTo(r, "deals", in.Task, "stage", in.Column, in.Position); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"ok": true})
}

// Seed adds the demo content once.
func Seed(ctx context.Context) error {
	if has, err := site.HasRows(ctx, "companies"); err != nil || has {
		return err
	}
	var ids, contacts []string
	for _, c := range [][3]string{{"Acme Corp", "https://acme.example", "software"}, {"Globex", "https://globex.example", "finance"}, {"Initech", "", "retail"}} {
		var website any
		if c[1] != "" {
			website = c[1]
		}
		id, err := site.Insert(ctx, "companies", site.Record{"name": c[0], "website": website, "industry": c[2]})
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	for _, c := range []struct {
		first, last, email string
		company            int
		status             string
	}{
		{"Ada", "Lovelace", "ada@acme.example", 0, "customer"},
		{"Grace", "Hopper", "grace@globex.example", 1, "lead"},
		{"Linus", "T", "linus@initech.example", 2, "lead"},
	} {
		id, err := site.Insert(ctx, "contacts", site.Record{"first_name": c.first, "last_name": c.last, "email": c.email, "company_id": ids[c.company], "status": c.status})
		if err != nil {
			return err
		}
		contacts = append(contacts, id)
	}
	for i, d := range []struct {
		title   string
		company int
		amount  int64
		stage   string
	}{
		{"Website redesign", 0, 1_200_000, "proposal"},
		{"Annual support", 0, 480_000, "won"},
		{"Data migration", 1, 2_500_000, "qualified"},
		{"POS integration", 2, 900_000, "lead"},
		{"Mobile app", 1, 3_000_000, "lead"},
	} {
		if _, err := site.Insert(ctx, "deals", site.Record{
			"title": d.title, "company_id": ids[d.company], "contact_id": contacts[d.company], "amount_cents": d.amount,
			"currency": "USD", "stage": d.stage, "position": i, "expected_close": "2027-01-31",
		}); err != nil {
			return err
		}
	}
	return nil
}
