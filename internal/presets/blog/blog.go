//go:build blog || !(crm || kanban || blog || corporate || shop)

// Package blog is the blog preset: posts, categories, tags and moderated comments.
package blog

import (
	"app/internal/text"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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
	postStatus    = admin.Choices("draft", "Draft", "published", "Published", "archived", "Archived")
	commentStatus = admin.Choices("pending", "Pending", "approved", "Approved", "spam", "Spam")
)

// PerPage is the number of posts on a list page.
const PerPage = 10

// PostInput is saved by the admin "Posts" resource.
type PostInput struct {
	Title       string   `json:"title"`
	Slug        string   `json:"slug"`
	Excerpt     string   `json:"excerpt"`
	BodyMD      string   `json:"body_md"`
	CoverImage  string   `json:"cover_image"`
	CategoryID  string   `json:"category_id"`
	TagIDs      []string `json:"tag_ids"`
	Author      string   `json:"author"`
	Status      string   `json:"status"`
	Featured    bool     `json:"featured"`
	PublishedAt string   `json:"published_at"`
}

// Rules validates a post.
func (f *PostInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Slug, rule.Max(200)),
		rule.Field(&f.Excerpt, rule.Max(500)),
		rule.Field(&f.Author, rule.Max(120)),
		rule.Field(&f.Status, rule.Required, rule.In("draft", "published", "archived")),
	)
}

// CommentInput is the public comment form.
type CommentInput struct {
	AuthorName  string `json:"author_name"`
	AuthorEmail string `json:"author_email"`
	Body        string `json:"body"`
}

// Rules validates a comment.
func (f *CommentInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AuthorName, rule.Required, rule.Max(80)),
		rule.Field(&f.AuthorEmail, rule.Email, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Min(2), rule.Max(2000)),
	)
}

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

// Routes registers the public pages.
func Routes(route *routing.Router) {
	route.Get("/", index).Name("home")
	route.Get("/posts/{slug}", show).Name("posts.show")
	route.Post("/posts/{slug}/comments", comment).Middleware(middleware.ThrottlePerMinute(5).WithBucket("comments")).Name("comments.store")
	route.Get("/categories", categories).Name("categories")
	route.Get("/categories/{slug}", category).Name("categories.show")
	route.Get("/tags/{slug}", tag).Name("tags.show")
}

func pageNumber(r *web.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// Index is the data of blog.index.
type Index struct {
	Posts   []site.Record
	Page    int
	Pages   int
	Heading string
	Base    string
	Prev    int
	Next    int
}

func posts(r *web.Request, filter func(q *db.Query) *db.Query, page int, heading, base string) (Index, error) {
	q := func() *db.Query {
		q := db.Table("posts").WhereEq("status", "published")
		if filter != nil {
			q = filter(q)
		}
		return q
	}
	total, err := q().Count(r)
	if err != nil {
		return Index{}, err
	}
	rows, err := site.Rows(r, q().OrderByRaw("coalesce(published_at, created_at) desc, id desc").Limit(PerPage).Offset((page-1)*PerPage))
	if err != nil {
		return Index{}, err
	}
	cats, err := site.Rows(r, db.Table("categories"))
	if err != nil {
		return Index{}, err
	}
	byID := map[string]site.Record{}
	for _, c := range cats {
		byID[site.Text(c, "id")] = c
	}
	for _, p := range rows {
		if c, ok := byID[site.Text(p, "category_id")]; ok {
			p["category"] = c
		} else {
			p["category"] = nil
		}
	}
	pages := max(1, (int(total)+PerPage-1)/PerPage)
	idx := Index{Posts: rows, Page: page, Pages: pages, Heading: heading, Base: base}
	if page > 1 {
		idx.Prev = page - 1
	}
	if page < pages {
		idx.Next = page + 1
	}
	return idx, nil
}

func index(r *web.Request) *web.Response {
	idx, err := posts(r, nil, pageNumber(r), "", "/")
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "blog.index", "/", "", idx)
}

func publishedPost(r *web.Request) (site.Record, *web.Response) {
	post, err := site.FindBy(r, "posts", "slug", r.PathValue("slug"))
	if err != nil {
		return nil, web.Fail(err)
	}
	if post == nil || site.Text(post, "status") != "published" {
		return nil, web.Abort(http.StatusNotFound)
	}
	return post, nil
}

// Show is the data of blog.show.
type Show struct {
	Post     site.Record
	Comments []site.Record
	Tags     []site.Record
	Category site.Record
}

func show(r *web.Request) *web.Response {
	post, fail := publishedPost(r)
	if fail != nil {
		return fail
	}
	comments, err := site.Rows(r, db.Table("comments").WhereEq("post_id", site.Text(post, "id")).WhereEq("status", "approved").OrderBy("created_at").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	var tags []site.Record
	if ids := admin.ListOf(post["tag_ids"]); len(ids) > 0 {
		if tags, err = site.Rows(r, db.Table("tags").WhereIn("id", ids).OrderBy("name").OrderBy("id")); err != nil {
			return web.Fail(err)
		}
	}
	var cat site.Record
	if id := site.Text(post, "category_id"); id != "" {
		if cat, err = site.FindBy(r, "categories", "id", id); err != nil {
			return web.Fail(err)
		}
	}
	return site.View(r, "blog.show", "/", site.Text(post, "title"), Show{Post: post, Comments: comments, Tags: tags, Category: cat})
}

func comment(r *web.Request) *web.Response {
	post, fail := publishedPost(r)
	if fail != nil {
		return fail
	}
	in, err := r.Validate[CommentInput]()
	if err != nil {
		return web.Fail(err)
	}
	var email any
	if e := strings.TrimSpace(in.AuthorEmail); e != "" {
		email = e
	}
	if _, err := site.Insert(r, "comments", site.Record{
		"post_id": site.Text(post, "id"), "author_name": strings.TrimSpace(in.AuthorName),
		"author_email": email, "body": strings.TrimSpace(in.Body), "status": "pending",
	}); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/posts/"+site.Text(post, "slug")+"#comments").With("status", text.T("blog.comment_received"))
}

// Categories is the data of blog.categories.
type Categories struct{ Categories, Tags []site.Record }

func categories(r *web.Request) *web.Response {
	cats, err := site.Rows(r, db.Table("categories").OrderBy("name").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	tags, err := site.Rows(r, db.Table("tags").OrderBy("name").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "blog.categories", "/categories", text.T("common.categories"), Categories{Categories: cats, Tags: tags})
}

func category(r *web.Request) *web.Response {
	cat, err := site.FindBy(r, "categories", "slug", r.PathValue("slug"))
	if err != nil {
		return web.Fail(err)
	}
	if cat == nil {
		return web.Abort(http.StatusNotFound)
	}
	idx, err := posts(r, func(q *db.Query) *db.Query { return q.WhereEq("category_id", site.Text(cat, "id")) },
		pageNumber(r), text.T("blog.category_heading", site.Text(cat, "name")), "/categories/"+site.Text(cat, "slug"))
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "blog.index", "/categories", idx.Heading, idx)
}

func tag(r *web.Request) *web.Response {
	t, err := site.FindBy(r, "tags", "slug", r.PathValue("slug"))
	if err != nil {
		return web.Fail(err)
	}
	if t == nil {
		return web.Abort(http.StatusNotFound)
	}
	needle := `"` + site.Text(t, "id") + `"`
	idx, err := posts(r, func(q *db.Query) *db.Query { return q.WhereLike("tag_ids", "%"+needle+"%", true) },
		pageNumber(r), text.T("blog.tag_heading", site.Text(t, "name")), "/tags/"+site.Text(t, "slug"))
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "blog.index", "/categories", idx.Heading, idx)
}

// Seed adds the demo content once.
func Seed(ctx context.Context) error {
	if has, err := site.HasRows(ctx, "posts"); err != nil || has {
		return err
	}
	var cats, tags []string
	for _, c := range [][2]string{{"Engineering", "engineering"}, {"Design", "design"}, {"Notes", "notes"}} {
		id, err := site.Insert(ctx, "categories", site.Record{"name": c[0], "slug": c[1], "description": "Posts about " + c[0] + "."})
		if err != nil {
			return err
		}
		cats = append(cats, id)
	}
	for _, t := range [][2]string{{"Go", "go"}, {"SQLite", "sqlite"}, {"CSS", "css"}, {"Deploy", "deploy"}} {
		id, err := site.Insert(ctx, "tags", site.Record{"name": t[0], "slug": t[1]})
		if err != nil {
			return err
		}
		tags = append(tags, id)
	}
	first := ""
	for _, p := range []struct {
		title, slug string
		category    int
		tags        []int
		date        string
		featured    bool
	}{
		{"One binary, zero drama", "one-binary", 0, []int{0, 3}, "2026-11-02T09:00:00Z", true},
		{"SQLite is enough", "sqlite-is-enough", 0, []int{1}, "2026-11-12T09:00:00Z", false},
		{"An 8px spacing system", "8px-spacing", 1, []int{2}, "2026-11-20T09:00:00Z", false},
		{"Shipping notes", "shipping-notes", 2, []int{3}, "2026-11-28T09:00:00Z", false},
	} {
		ids := make([]string, 0, len(p.tags))
		for _, i := range p.tags {
			ids = append(ids, tags[i])
		}
		raw, _ := json.Marshal(ids)
		featured := 0
		if p.featured {
			featured = 1
		}
		id, err := site.Insert(ctx, "posts", site.Record{
			"title": p.title, "slug": p.slug, "author": "Admin", "excerpt": p.title + ": a short read.",
			"body_md":     "## " + p.title + "\n\nThis post is demo content. Edit it in **/admin**.\n\n```go\nfunc main() { fmt.Println(\"hello\") }\n```\n\n- Fast\n- Simple",
			"category_id": cats[p.category], "tag_ids": string(raw), "status": "published", "featured": featured, "published_at": p.date,
		})
		if err != nil {
			return err
		}
		if first == "" {
			first = id
		}
	}
	if _, err := site.Insert(ctx, "comments", site.Record{"post_id": first, "author_name": "Riley", "body": "Great write-up, thanks!", "status": "approved"}); err != nil {
		return err
	}
	_, err := site.Insert(ctx, "comments", site.Record{"post_id": first, "author_name": "Spammy", "body": "Buy now!!!", "status": "pending"})
	return err
}
