package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/internal/site"
	"app/tests"
)

func productID(t *testing.T, c *laraveltest.Client, slug string) string {
	t.Helper()
	p, err := site.FindBy(c.Context(), "products", "slug", slug)
	if err != nil || p == nil {
		t.Fatalf("product %s: %v", slug, err)
	}
	return site.Text(p, "id")
}

func TestShopCheckout(t *testing.T) {
	client := tests.New(t, "shop")
	client.Seed("database")
	id := productID(t, client, "gopher-hoodie")
	client.Post("/cart/add", url.Values{"product_id": {id}, "quantity": {"2"}}).AssertRedirect("/cart").AssertSee("$118.00")
	client.Post("/cart/update", url.Values{"product_id": {id}, "quantity": {"50"}}).AssertRedirect("/cart").AssertSee("$472.00")
	client.Post("/cart/update", url.Values{"product_id": {id}, "quantity": {"1"}}).AssertRedirect("/cart")
	client.Get("/checkout").AssertOK().AssertSee("Place order")
	client.From("/checkout").Post("/checkout", url.Values{"customer_name": {"Ann"}}).AssertRedirectBackWithErrors("email", "address")
	res := client.Post("/checkout", url.Values{"customer_name": {"Ann"}, "email": {"Ann@Example.com"}, "address": {"1 Main St"}}).
		AssertRedirectContains("/orders/FG-").AssertSee("Thank you!")
	if !strings.Contains(res.Body, "$59.00") {
		t.Error("the order page lacks the total")
	}
	client.AssertDatabaseHas("orders", map[string]any{"email": "ann@example.com", "total_cents": 5900})
	client.AssertDatabaseHas("products", map[string]any{"id": id, "stock": 7})
	client.Get("/checkout").AssertRedirect("/cart")
	// Another visitor cannot read the order.
	numbers, err := db.Table("orders").Limit(1).Pluck[string](client.Context(), "number")
	if err != nil || len(numbers) != 1 {
		t.Fatalf("orders: %v %v", numbers, err)
	}
	client.Get("/orders/" + numbers[0]).AssertOK()
	client.NewBrowser().Get("/orders/" + numbers[0]).AssertNotFound()
}

func TestShopRefusesOverselling(t *testing.T) {
	client := tests.New(t, "shop")
	client.Seed("database")
	id := productID(t, client, "sqlite-pocket-guide")
	client.Post("/cart/add", url.Values{"product_id": {id}, "quantity": {"3"}}).AssertRedirect("/cart")
	if _, err := db.Table("products").WhereEq("id", id).Update(client.Context(), db.Values{"stock": 1}); err != nil {
		t.Fatal(err)
	}
	client.Post("/checkout", url.Values{"customer_name": {"Ann"}, "email": {"ann@example.com"}, "address": {"1 Main St"}}).
		AssertRedirect("/cart").AssertSee("Only 1 of")
	client.AssertDatabaseCount("orders", 0)
	// Two lines that each fit the stock but not together: the conditional decrement loses the
	// race, the order rolls back and the shopper gets 409.
	race := tests.New(t, "shop").Seed("database")
	rid := productID(t, race, "sqlite-pocket-guide")
	if _, err := db.Table("products").WhereEq("id", rid).Update(race.Context(), db.Values{"stock": 1}); err != nil {
		t.Fatal(err)
	}
	race.WithSession(map[string]any{"cart": []site.CartLine{{ProductID: rid, Quantity: 1}, {ProductID: rid, Quantity: 1}}}).
		WithoutRedirects().
		Post("/checkout", url.Values{"customer_name": {"Ann"}, "email": {"ann@example.com"}, "address": {"1 Main St"}}).
		AssertStatus(http.StatusConflict)
	race.AssertDatabaseCount("orders", 0)
	race.AssertDatabaseHas("products", map[string]any{"id": rid, "stock": 1})
}

func boardIDs(t *testing.T, body string) (task, column string) {
	t.Helper()
	at := func(attr string, n int) string {
		parts := strings.Split(body, attr+`="`)
		if len(parts) <= n {
			t.Fatalf("no %s #%d", attr, n)
		}
		return parts[n][:strings.Index(parts[n], `"`)]
	}
	return at("data-id", 1), at("data-column", 2)
}

func TestKanbanBoard(t *testing.T) {
	client := tests.New(t, "kanban")
	client.Seed("database")
	client.Get("/app").AssertRedirect("/admin/login")
	login(client, "admin@example.com", "password")
	client.Get("/app").AssertOK().AssertSee("Product launch")
	body := client.Get("/app/boards/product-launch").AssertOK().AssertSee("data-kanban").Body
	task, column := boardIDs(t, body)
	client.PostJSON("/app/tasks/move", map[string]any{"task": task, "column": column, "position": 0}).AssertOK()
	client.AssertDatabaseHas("tasks", map[string]any{"id": task, "column_id": column, "position": 0})
	client.PostJSON("/app/tasks/move", map[string]any{"task": "", "column": column}).AssertStatus(http.StatusUnprocessableEntity)
	client.Post("/app/boards/product-launch/tasks", url.Values{"column_id": {column}, "title": {"Write docs"}}).
		AssertRedirect("/app/boards/product-launch").AssertSee("Write docs")
}

func TestCRMPipeline(t *testing.T) {
	client := tests.New(t, "crm")
	client.Seed("database")
	client.Get("/app").AssertRedirect("/admin/login")
	login(client, "admin@example.com", "password")
	body := client.Get("/app").AssertOK().AssertSee("Deals pipeline").Body
	deal, stage := boardIDs(t, body)
	client.PostJSON("/app/deals/move", map[string]any{"task": deal, "column": stage, "position": 0}).AssertOK()
	client.AssertDatabaseHas("deals", map[string]any{"id": deal, "stage": stage})
}

func TestBlogComments(t *testing.T) {
	client := tests.New(t, "blog")
	client.Seed("database")
	client.Post("/posts/sqlite-is-enough/comments", url.Values{"author_name": {"Ann"}, "body": {"<b>Nice</b>"}}).
		AssertRedirectContains("/posts/sqlite-is-enough").AssertDontSee("<b>Nice</b>")
	client.AssertDatabaseHas("comments", map[string]any{"author_name": "Ann", "status": "pending"})
	client.Get("/posts/sqlite-is-enough").AssertDontSee("Buy now!!!")
}
