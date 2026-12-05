//go:build kanban || !(crm || kanban || blog || corporate || shop)

// Package kanban is the kanban preset: boards, columns and drag-and-drop tasks.
package kanban

import (
	"app/internal/text"
	"context"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/admin"
	"app/internal/presets/board"
	"app/internal/site"
)

var priority = admin.Choices("low", "Low", "normal", "Normal", "high", "High", "urgent", "Urgent")

// TaskInput is saved by the admin "Tasks" resource.
type TaskInput struct {
	BoardID     string `json:"board_id"`
	ColumnID    string `json:"column_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	Assignee    string `json:"assignee"`
	DueDate     string `json:"due_date"`
	Position    string `json:"position"`
}

// Rules validates a task.
func (f *TaskInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.BoardID, rule.Required, rule.Max(26)),
		rule.Field(&f.ColumnID, rule.Required, rule.Max(26)),
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Priority, rule.Required, rule.In("low", "normal", "high", "urgent")),
		rule.Field(&f.Assignee, rule.Max(120)),
	)
}

// QuickTask is the board's "add a card" form.
type QuickTask struct {
	ColumnID string `json:"column_id"`
	Title    string `json:"title"`
}

// Rules validates a quick card.
func (f *QuickTask) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ColumnID, rule.Required, rule.Max(26)),
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
	)
}

// Panel adds the preset's resources and widgets.
func Panel(p *admin.Panel) {
	p.Link("Open boards", "/app", "kanban")
	p.Widget(
		admin.CountWidget("Boards", "boards"),
		admin.CountWidget("Tasks", "tasks"),
		admin.StatWidget("Urgent", func(ctx context.Context) (string, error) {
			n, err := db.Table("tasks").WhereEq("priority", "urgent").Count(ctx)
			return fmt.Sprint(n), err
		}),
	)
	p.Add(
		admin.NewResource("boards").WithIcon("kanban").InGroup("Work").Order(1).Title("name").Public("/app/boards/{slug}").
			Fields(
				admin.NewField("name", admin.Text).Req(),
				admin.SlugField("slug", "name"),
				admin.NewField("description", admin.Textarea).Full(),
			).
			List(admin.NewTable(admin.TextColumn("name").Sort().Search(), admin.TextColumn("slug"), admin.DateColumn("created_at").Sort())),
		admin.NewResource("board_columns").Labels("Column", "Columns").WithIcon("layers").InGroup("Work").Order(2).Title("name").
			Fields(
				admin.RelationField("board_id", "boards", "name").WithLabel("Board").Req(),
				admin.NewField("name", admin.Text).Req(),
				admin.NewField("position", admin.Number).WithDefault("0"),
			).
			List(admin.NewTable(
				admin.TextColumn("name").Sort().Search(),
				admin.RelationColumn("board_id", "boards", "name").WithLabel("Board"),
				admin.NumberColumn("position").Sort(),
			).SortBy("position", false)),
		admin.NewResource("tasks").WithIcon("check").InGroup("Work").Order(3).Title("title").
			WithInput(admin.TypedInput[TaskInput]()).
			Fields(
				admin.NewField("title", admin.Text).Req().Full(),
				admin.RelationField("board_id", "boards", "name").WithLabel("Board").Req(),
				admin.RelationField("column_id", "board_columns", "name").WithLabel("Column").Req(),
				admin.NewField("description", admin.Markdown).Full(),
				admin.SelectField("priority", priority).Req().WithDefault("normal"),
				admin.NewField("assignee", admin.Text),
				admin.NewField("due_date", admin.Date),
				admin.NewField("position", admin.Number).WithDefault("0"),
			).
			List(admin.NewTable(
				admin.TextColumn("title").Sort().Search(),
				admin.RelationColumn("column_id", "board_columns", "name").WithLabel("Column"),
				admin.BadgeColumn("priority").WithTones("high", "warning", "urgent", "danger", "low", "outline"),
				admin.TextColumn("assignee").Search(),
				admin.DateColumn("due_date").Sort(),
			).WithFilters(admin.SelectFilter("priority", priority)).
				WithBulk(admin.SetAction("urgent", "Mark urgent", "priority", "urgent"))),
	)
}

// Routes registers the public landing and the signed-in boards.
func Routes(route *routing.Router) {
	route.Get("/", home).Name("home")
	app := route.Prefix("/app").Name("app.").Middleware(admin.Signed()...)
	app.Get("/", boards).Name("boards")
	app.Get("/boards/{slug}", showBoard).Name("boards.show")
	app.Post("/boards/{slug}/tasks", quickAdd).Name("tasks.store")
	app.Post("/tasks/move", moveTask).Name("tasks.move")
}

func home(r *web.Request) *web.Response {
	return site.View(r, "app.landing", "/", "", board.Landing{
		Features: []board.Feature{
			{Icon: "kanban", Title: text.T("app.boards"), Text: text.T("kanban.feature_boards_text")},
			{Icon: "check", Title: text.T("kanban.feature_drag"), Text: text.T("kanban.feature_drag_text")},
			{Icon: "shield", Title: text.T("kanban.feature_private"), Text: text.T("kanban.feature_private_text")},
		},
		CTALabel: text.T("kanban.open_boards"), CTAURL: "/app",
	})
}

// Boards is the data of app.boards.
type Boards struct{ Boards []site.Record }

func boards(r *web.Request) *web.Response {
	rows, err := site.Rows(r, db.Table("boards").OrderBy("name").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	for _, b := range rows {
		n, err := db.Table("tasks").WhereEq("board_id", site.Text(b, "id")).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		b["tasks"] = n
	}
	return site.View(r, "app.boards", "/app", text.T("app.boards"), Boards{Boards: rows})
}

func findBoard(r *web.Request) (site.Record, *web.Response) {
	b, err := site.FindBy(r, "boards", "slug", r.PathValue("slug"))
	if err != nil {
		return nil, web.Fail(err)
	}
	if b == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	return b, nil
}

func showBoard(r *web.Request) *web.Response {
	b, fail := findBoard(r)
	if fail != nil {
		return fail
	}
	id := site.Text(b, "id")
	columns, err := site.Rows(r, db.Table("board_columns").WhereEq("board_id", id).OrderBy("position").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	tasks, err := site.Rows(r, db.Table("tasks").WhereEq("board_id", id).OrderBy("position").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	var cols []board.BoardColumn
	for _, c := range columns {
		col := board.BoardColumn{ID: site.Text(c, "id"), Name: site.Text(c, "name")}
		for _, t := range tasks {
			if site.Text(t, "column_id") != col.ID {
				continue
			}
			var meta []string
			for _, k := range []string{"assignee", "due_date"} {
				if v := site.Text(t, k); v != "" {
					meta = append(meta, v)
				}
			}
			p := site.Text(t, "priority")
			tone := "outline"
			switch p {
			case "urgent":
				tone = "danger"
			case "high":
				tone = "warning"
			}
			col.Cards = append(col.Cards, board.Card{
				ID: site.Text(t, "id"), Title: site.Text(t, "title"), Meta: strings.Join(meta, " · "),
				Badge: p, Tone: tone, URL: "/admin/r/tasks/" + site.Text(t, "id") + "/edit",
			})
		}
		cols = append(cols, col)
	}
	slug := site.Text(b, "slug")
	return site.View(r, "app.board", "/app", site.Text(b, "name"), board.BoardPage{
		Board:   board.BoardHead{Name: site.Text(b, "name"), Description: site.Text(b, "description")},
		Columns: cols, MoveURL: "/app/tasks/move", AddURL: "/app/boards/" + slug + "/tasks",
	})
}

func quickAdd(r *web.Request) *web.Response {
	b, fail := findBoard(r)
	if fail != nil {
		return fail
	}
	in, err := r.Validate[QuickTask]()
	if err != nil {
		return web.Fail(err)
	}
	col, err := site.FindBy(r, "board_columns", "id", in.ColumnID)
	if err != nil {
		return web.Fail(err)
	}
	if col == nil || site.Text(col, "board_id") != site.Text(b, "id") {
		return web.Abortf(http.StatusUnprocessableEntity, "%s", text.T("kanban.column_not_on_board"))
	}
	n, err := db.Table("tasks").WhereEq("column_id", in.ColumnID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := site.Insert(r, "tasks", site.Record{
		"board_id": site.Text(b, "id"), "column_id": site.Text(col, "id"), "title": strings.TrimSpace(in.Title), "priority": "normal", "position": n,
	}); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/app/boards/"+site.Text(b, "slug")).With("status", text.T("kanban.card_added"))
}

func moveTask(r *web.Request) *web.Response {
	in, err := r.Validate[board.MoveInput]()
	if err != nil {
		return web.Fail(err)
	}
	t, err := site.FindBy(r, "tasks", "id", in.Task)
	if err != nil {
		return web.Fail(err)
	}
	if t == nil {
		return web.Abortf(http.StatusNotFound, "%s", text.T("kanban.no_task"))
	}
	col, err := site.FindBy(r, "board_columns", "id", in.Column)
	if err != nil {
		return web.Fail(err)
	}
	if col == nil || site.Text(col, "board_id") != site.Text(t, "board_id") {
		return web.Abortf(http.StatusUnprocessableEntity, "%s", text.T("kanban.column_not_on_task_board"))
	}
	if err := site.MoveTo(r, "tasks", in.Task, "column_id", site.Text(col, "id"), in.Position); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"ok": true})
}

// Seed adds the demo content once.
func Seed(ctx context.Context) error {
	if has, err := site.HasRows(ctx, "boards"); err != nil || has {
		return err
	}
	b, err := site.Insert(ctx, "boards", site.Record{"name": "Product launch", "slug": "product-launch", "description": "Everything for the v1 launch."})
	if err != nil {
		return err
	}
	var cols []string
	for i, name := range []string{"Backlog", "In progress", "Review", "Done"} {
		id, err := site.Insert(ctx, "board_columns", site.Record{"board_id": b, "name": name, "position": i})
		if err != nil {
			return err
		}
		cols = append(cols, id)
	}
	for i, t := range []struct {
		title    string
		column   int
		priority string
		assignee string
	}{
		{"Write landing copy", 0, "normal", "Sam"},
		{"Pick a domain", 0, "low", ""},
		{"Set up Caddy and TLS", 1, "high", "Alex"},
		{"SQLite backups", 1, "urgent", "Alex"},
		{"Review admin roles", 2, "normal", "Kim"},
		{"Create repository", 3, "normal", "Alex"},
	} {
		var assignee any
		if t.assignee != "" {
			assignee = t.assignee
		}
		if _, err := site.Insert(ctx, "tasks", site.Record{"board_id": b, "column_id": cols[t.column], "title": t.title, "priority": t.priority, "assignee": assignee, "position": i}); err != nil {
			return err
		}
	}
	personal, err := site.Insert(ctx, "boards", site.Record{"name": "Personal", "slug": "personal", "description": "Small things."})
	if err != nil {
		return err
	}
	for i, name := range []string{"To do", "Done"} {
		if _, err := site.Insert(ctx, "board_columns", site.Record{"board_id": personal, "name": name, "position": i}); err != nil {
			return err
		}
	}
	return nil
}
