//go:build shop || !(crm || kanban || blog || corporate || shop)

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

func init() {
	pages["shop"] = [][2]string{{"/", "Gopher T-shirt"}, {"/products/gopher-tshirt", "Add to cart"}, {"/cart", "Your cart is empty."}}
}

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
	// race, the order rolls back and the shopper gets 409. (One client: on PostgreSQL a second
	// client would seed the same unique rows inside its own uncommitted transaction and block.)
	client.WithSession(map[string]any{"cart": []site.CartLine{{ProductID: id, Quantity: 1}, {ProductID: id, Quantity: 1}}}).
		WithoutRedirects().
		Post("/checkout", url.Values{"customer_name": {"Ann"}, "email": {"ann@example.com"}, "address": {"1 Main St"}}).
		AssertStatus(http.StatusConflict)
	client.AssertDatabaseCount("orders", 0)
	client.AssertDatabaseHas("products", map[string]any{"id": id, "stock": 1})
}

func TestUnpublishedContentIsHidden(t *testing.T) {
	client := tests.New(t, "shop")
	client.Seed("database")
	client.Get("/products/nope").AssertNotFound()
	client.Get("/orders/FG-UNKNOWN").AssertNotFound()
}

func TestSnapshotsShop(t *testing.T) {
	client := tests.New(t, "shop")
	client.Seed("database")
	snapshot(t, client, "shop_catalog", "/")
	snapshot(t, client, "shop_product", "/products/sticker-pack")
	snapshot(t, client, "shop_cart_empty", "/cart")
}
