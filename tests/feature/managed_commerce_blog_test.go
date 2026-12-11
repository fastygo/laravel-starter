//go:build blog || !(crm || kanban || blog || corporate || shop)

package feature_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/internal/managed"
	"app/tests"
)

// Commerce (build tag commerce, off by default): orders with their lines, read only, with
// orders:read; a default build has no order routes and its openapi.json lists none
// (tests/managed.rs in Rust).
func TestManagedCommerceOrders(t *testing.T) {
	client := tests.NewManaged(t, "blog")
	client.Seed("database")
	all, _ := issue(t, client, strings.Join(managed.Scopes, ","), 1)
	doc := client.Get("/api/v1/openapi.json").AssertOK().JSON[map[string]any]()
	listed := doc["paths"].(map[string]any)["/orders/{id}"] != nil
	if !slices.Contains(managed.Scopes, "orders:read") {
		client.WithToken(all).Get("/api/v1/orders").AssertNotFound()
		if listed {
			t.Fatal("a default build lists the order routes")
		}
		return
	}
	if !listed {
		t.Fatal("a commerce build leaves the order routes out of openapi.json")
	}
	ctx := client.Context()
	if err := db.Table("commerce_orders").Insert(ctx, db.Values{"id": "o1", "number": "N-1", "status": "paid", "currency": "EUR",
		"customer_email": "b@example.com", "subtotal_minor": 1500, "total_minor": 1500, "tax_display": "inclusive",
		"paid_at": "2026-12-11T10:00:00Z", "created_at": "2026-12-11T09:00:00Z", "updated_at": "2026-12-11T10:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("commerce_order_lines").Insert(ctx, db.Values{"id": "l1", "order_id": "o1", "product_id": "p1", "title": "Kit",
		"quantity": 3, "unit_price_minor": 500, "total_minor": 1500}); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/v1/orders").AssertUnauthorized()
	other, _ := issue(t, client, "entries:read", 1)
	client.WithToken(other).Get("/api/v1/orders").AssertForbidden()
	// A token created without a scope list (an agent token) never reads customer emails.
	if slices.Contains(managed.AgentScopes, "orders:read") {
		t.Fatal("AgentScopes grants orders:read")
	}
	agent, _ := issue(t, client, strings.Join(managed.AgentScopes, ","), 1)
	for _, path := range []string{"/api/v1/orders", "/api/v1/orders/N-1"} {
		client.WithToken(agent).Get(path).AssertForbidden()
	}
	tl := mcpCall(t, client.WithToken(agent), "tools/list", map[string]any{})
	if raw, _ := json.Marshal(tl.Result); strings.Contains(string(raw), "orders") {
		t.Fatalf("agent tools/list mentions orders: %s", raw)
	}
	secret, _ := issue(t, client, "orders:read", 1)
	reader := client.WithToken(secret)
	list := reader.Get("/api/v1/orders").AssertOK().JSON[map[string]any]()
	data, _ := list["data"].([]any)
	if list["total"] != float64(1) || len(data) != 1 {
		t.Fatalf("orders: %v", list)
	}
	o := data[0].(map[string]any)
	line := o["lines"].([]any)[0].(map[string]any)
	if o["total_minor"] != float64(1500) || line["quantity"] != float64(3) || line["unit_price_minor"] != float64(500) {
		t.Fatalf("order: %v", o)
	}
	if by := reader.Get("/api/v1/orders/N-1").AssertOK().JSON[map[string]any](); by["id"] != "o1" {
		t.Fatalf("by number: %v", by)
	}
	reader.Get("/api/v1/orders/none").AssertNotFound()
}
