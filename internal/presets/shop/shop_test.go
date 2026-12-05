//go:build shop || !(crm || kanban || blog || corporate || shop)

package shop

import (
	"testing"

	"app/internal/site"
)

func TestSetQuantity(t *testing.T) {
	lines := []site.CartLine{{ProductID: "a", Quantity: 2}}
	if got := SetQuantity(lines, "a", 1, 10, true); got[0].Quantity != 3 {
		t.Errorf("add: %v", got)
	}
	if got := SetQuantity(lines, "a", 0, 10, true); got[0].Quantity != 3 {
		t.Errorf("add adds at least one: %v", got)
	}
	if got := SetQuantity(lines, "a", 50, 4, false); got[0].Quantity != 4 {
		t.Errorf("update is clamped to the stock: %v", got)
	}
	if got := SetQuantity(lines, "a", 0, 10, false); len(got) != 0 {
		t.Errorf("0 removes the line: %v", got)
	}
	if got := SetQuantity(lines, "b", 1, 0, true); len(got) != 1 {
		t.Errorf("an out-of-stock product is not added: %v", got)
	}
	if got := SetQuantity(nil, "a", 1000, 1000, false); got[0].Quantity != MaxQuantity {
		t.Errorf("quantity is capped at %d: %v", MaxQuantity, got)
	}
	if lines[0].Quantity != 2 {
		t.Error("SetQuantity changed its input")
	}
}

func TestProblem(t *testing.T) {
	item := func(name, currency string, stock, qty int64) CartItem {
		return CartItem{Product: site.Record{"name": name, "currency": currency, "stock": stock, "price_cents": int64(100)}, Quantity: qty}
	}
	if p := Problem([]CartItem{item("Tee", "USD", 5, 2)}); p != "" {
		t.Errorf("a fine cart has a problem: %q", p)
	}
	if p := Problem([]CartItem{item("Tee", "USD", 1, 2)}); p == "" {
		t.Error("too many items passed")
	}
	if p := Problem([]CartItem{item("Tee", "USD", 0, 1)}); p == "" {
		t.Error("an out-of-stock item passed")
	}
	if p := Problem([]CartItem{item("Tee", "USD", 5, 1), item("Mug", "EUR", 5, 1)}); p == "" {
		t.Error("mixed currencies passed")
	}
	if got := Total([]CartItem{item("Tee", "USD", 5, 3)}); got != 300 {
		t.Errorf("Total = %d", got)
	}
}
