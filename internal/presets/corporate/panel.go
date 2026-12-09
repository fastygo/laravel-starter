//go:build !headless && (corporate || !(crm || kanban || blog || corporate || shop))

package corporate

import (
	"app/internal/admin"
)

// The panel's option lists.
var (
	publish    = admin.Choices("draft", "Draft", "published", "Published")
	leadStatus = admin.Choices("new", "New", "contacted", "Contacted", "won", "Won", "lost", "Lost")
)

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
