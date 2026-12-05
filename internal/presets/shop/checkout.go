package shop

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/site"
)

// DefaultCurrency is the currency of an empty cart.
const DefaultCurrency = "USD"

// CartItem is a cart line with its product.
type CartItem struct {
	Product  site.Record
	Quantity int64
}

// UnitCents is the product's price.
func (i CartItem) UnitCents() int64 { return site.Int(i.Product, "price_cents") }

// LineCents is price times quantity.
func (i CartItem) LineCents() int64 { return i.UnitCents() * i.Quantity }

// Currency is the product's currency.
func (i CartItem) Currency() string { return site.Text(i.Product, "currency") }

// Stock is the product's stock.
func (i CartItem) Stock() int64 { return site.Int(i.Product, "stock") }

// Total sums the lines.
func Total(items []CartItem) int64 {
	var t int64
	for _, i := range items {
		t += i.LineCents()
	}
	return t
}

// Currency is the cart's currency (the first product's).
func Currency(items []CartItem) string {
	if len(items) == 0 {
		return DefaultCurrency
	}
	return items[0].Currency()
}

// Problem explains why the cart cannot be ordered, or "".
func Problem(items []CartItem) string {
	for _, i := range items {
		if i.Currency() != Currency(items) {
			return "Products in different currencies cannot be ordered together. Please order them separately."
		}
	}
	for _, i := range items {
		if i.Quantity > i.Stock() {
			name := site.Text(i.Product, "name")
			if name == "" {
				name = "A product"
			}
			if i.Stock() > 0 {
				return fmt.Sprintf("Only %d of \u201c%s\u201d left. Please update your cart.", i.Stock(), name)
			}
			return fmt.Sprintf("\u201c%s\u201d is out of stock. Please remove it from your cart.", name)
		}
	}
	return ""
}

// Load reads the cart's active products.
func Load(ctx context.Context, lines []site.CartLine) ([]CartItem, error) {
	var items []CartItem
	for _, l := range lines {
		p, err := site.FindBy(ctx, "products", "id", l.ProductID)
		if err != nil {
			return nil, err
		}
		if p == nil || site.Text(p, "status") != "active" {
			continue
		}
		items = append(items, CartItem{Product: p, Quantity: l.Quantity})
	}
	return items, nil
}

// ErrSoldOut is returned when another order took the last items between the check and the
// decrement; the whole order rolls back and the shopper gets 409.
var ErrSoldOut = errors.New("another order just took the last items")

// problemError is a cart problem the shopper can fix (shown on the cart page).
type problemError struct{ msg string }

func (e problemError) Error() string { return e.msg }

// PlaceOrder stores the order and its items and takes the stock, inside the caller's
// transaction. The stock decrement is conditional (stock >= quantity), so two checkouts
// racing for the last item cannot both win.
func PlaceOrder(ctx context.Context, lines []site.CartLine, id, number string, in CheckoutInput) error {
	items, err := Load(ctx, lines)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return problemError{"Your cart is empty."}
	}
	if p := Problem(items); p != "" {
		return problemError{p}
	}
	var phone, note any
	if s := strings.TrimSpace(in.Phone); s != "" {
		phone = s
	}
	if s := strings.TrimSpace(in.Note); s != "" {
		note = s
	}
	if _, err := site.Insert(ctx, "orders", site.Record{
		"id": id, "number": number, "customer_name": strings.TrimSpace(in.CustomerName), "email": strings.ToLower(strings.TrimSpace(in.Email)),
		"phone": phone, "address": strings.TrimSpace(in.Address), "note": note,
		"status": "new", "total_cents": Total(items), "currency": Currency(items),
	}); err != nil {
		return err
	}
	for _, item := range items {
		pid := site.Text(item.Product, "id")
		if _, err := site.Insert(ctx, "order_items", site.Record{
			"order_id": id, "product_id": pid, "name": site.Text(item.Product, "name"),
			"unit_price_cents": item.UnitCents(), "quantity": item.Quantity,
		}); err != nil {
			return err
		}
		n, err := db.Table("products").WhereEq("id", pid).WhereGe("stock", item.Quantity).Decrement(ctx, "stock", item.Quantity)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrSoldOut
		}
	}
	return nil
}

func checkoutFailed(err error) *web.Response {
	var p problemError
	if errors.As(err, &p) {
		return web.Redirect("/cart").With("status", p.msg)
	}
	if errors.Is(err, ErrSoldOut) {
		return web.Abortf(http.StatusConflict, "Another order just took the last items. Please review your cart and try again.")
	}
	return web.Fail(err)
}
