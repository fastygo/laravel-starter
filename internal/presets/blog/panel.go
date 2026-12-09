//go:build !headless && (blog || !(crm || kanban || blog || corporate || shop))

package blog

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	"app/internal/admin"
)

// The panel's option lists.
var (
	postStatus    = admin.Choices("draft", "Draft", "published", "Published", "archived", "Archived")
	commentStatus = admin.Choices("pending", "Pending", "approved", "Approved", "spam", "Spam")
)

// Panel adds the preset's resources and widgets.
func Panel(p *admin.Panel) {
	p.Widget(
		admin.CountWidget("Posts", "posts"),
		admin.StatWidget("Pending comments", func(ctx context.Context) (string, error) {
			n, err := db.Table("comments").WhereEq("status", "pending").Count(ctx)
			return fmt.Sprint(n), err
		}),
		admin.CountWidget("Categories", "categories"),
		admin.CountWidget("Tags", "tags"),
	)
	p.Add(
		admin.NewResource("posts").WithIcon("file").InGroup("Blog").Order(1).Title("title").Public("/posts/{slug}").
			WithInput(admin.TypedInput[PostInput]()).
			Fields(
				admin.NewField("title", admin.Text).Req().MaxLen(200).Full(),
				admin.SlugField("slug", "title"),
				admin.NewField("author", admin.Text),
				admin.NewField("excerpt", admin.Textarea).MaxLen(500).Full(),
				admin.NewField("body_md", admin.Markdown).WithLabel("Body").Full(),
				admin.NewField("cover_image", admin.Image),
				admin.RelationField("category_id", "categories", "name").WithLabel("Category"),
				admin.RelationManyField("tag_ids", "tags", "name").WithLabel("Tags"),
				admin.SelectField("status", postStatus).Req().WithDefault("draft"),
				admin.NewField("published_at", admin.Datetime),
				admin.NewField("featured", admin.Boolean),
			).
			List(admin.NewTable(
				admin.ImageColumn("cover_image").WithLabel(""),
				admin.TextColumn("title").Sort().Search(),
				admin.RelationColumn("category_id", "categories", "name").WithLabel("Category"),
				admin.BadgeColumn("status").WithTones("published", "success", "archived", "warning"),
				admin.BooleanColumn("featured"),
				admin.DateColumn("published_at").Sort(),
			).WithFilters(admin.SelectFilter("status", postStatus), admin.BooleanFilter("featured")).
				WithBulk(admin.SetAction("publish", "Publish", "status", "published"), admin.SetAction("archive", "Archive", "status", "archived")).
				SortBy("published_at", true)),
		admin.NewResource("categories").Labels("Category", "Categories").WithIcon("folder").InGroup("Blog").Order(2).Title("name").Public("/categories/{slug}").
			Fields(
				admin.NewField("name", admin.Text).Req(),
				admin.SlugField("slug", "name"),
				admin.NewField("description", admin.Textarea).Full(),
			).
			List(admin.NewTable(admin.TextColumn("name").Sort().Search(), admin.TextColumn("slug")).SortBy("name", false)),
		admin.NewResource("tags").WithIcon("tag").InGroup("Blog").Order(3).Title("name").Public("/tags/{slug}").
			Fields(admin.NewField("name", admin.Text).Req(), admin.SlugField("slug", "name")).
			List(admin.NewTable(admin.TextColumn("name").Sort().Search(), admin.TextColumn("slug")).SortBy("name", false)),
		admin.NewResource("comments").WithIcon("message").InGroup("Blog").Order(4).Title("author_name").
			Fields(
				admin.RelationField("post_id", "posts", "title").WithLabel("Post").Req(),
				admin.NewField("author_name", admin.Text).Req(),
				admin.NewField("author_email", admin.Email),
				admin.NewField("body", admin.Textarea).Req().Full(),
				admin.SelectField("status", commentStatus).Req().WithDefault("pending"),
			).
			List(admin.NewTable(
				admin.TextColumn("author_name").WithLabel("Author").Search(),
				admin.TextColumn("body").Search(),
				admin.RelationColumn("post_id", "posts", "title").WithLabel("Post"),
				admin.BadgeColumn("status").WithTones("approved", "success", "pending", "warning", "spam", "danger"),
				admin.DateColumn("created_at").Sort(),
			).WithFilters(admin.SelectFilter("status", commentStatus)).
				WithBulk(admin.SetAction("approve", "Approve", "status", "approved"), admin.SetAction("spam", "Mark as spam", "status", "spam")).
				WithRowActions(admin.SetAction("approve", "Approve", "status", "approved"))),
	)
}
