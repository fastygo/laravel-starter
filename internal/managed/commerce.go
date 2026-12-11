//go:build commerce

package managed

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"app/internal/admin"
)

// The commerce records, build tag commerce only (off by default): the orders of ui8kit/contract
// order.schema.json with their lines, read only, behind orders:read (customer emails are personal
// data). The tables also hold payments, refunds and entitlements per their schemas; no route writes
// or lists those yet. Money is in integer minor units, one currency per order (crates: commerce.rs).

const (
	ordersTable = "commerce_orders"
	linesTable  = "commerce_order_lines"
)

// commerceScopes are the scopes only a commerce build has.
var commerceScopes = []string{"orders:read"}

// commercePaths are the contract routes a build without the commerce tag leaves out of openapi.json.
var commercePaths = []string{}

var commerceMigrations = []db.Migration{
	{Name: "2026_12_11_100004_managed_create_commerce_tables", Run: createCommerceTables},
}

func (a *api) commerceRoutes(route *routing.Router) {
	route.Get("/orders", require("orders:read", a.orders)).Name("api.orders")
	route.Get("/orders/{id}", require("orders:read", a.order)).Name("api.orders.show")
}

func zero(t *schema.Blueprint, cols ...string) {
	for _, c := range cols {
		t.BigInteger(c).Default(db.Raw("0"))
	}
}

func commerceStamps(t *schema.Blueprint) {
	t.BigInteger("version").Default(db.Raw("1"))
	t.Text("created_at")
	t.Text("updated_at")
}

// createCommerceTables is crates/managed/database/commerce (the same columns).
func createCommerceTables(ctx context.Context) error {
	if err := schema.Create(ctx, ordersTable, func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("number").Unique()
		t.Text("status").Default("pending")
		t.Text("currency")
		t.Text("customer_id").Nullable()
		t.Text("customer_email").Default("")
		t.Text("storefront").Default("")
		t.Text("region").Default("")
		t.Text("customer_country").Nullable()
		zero(t, "subtotal_minor", "discount_minor", "tax_minor", "total_minor")
		t.Text("tax_display").Default("inclusive")
		t.Text("idempotency_key").Nullable().Unique()
		t.Text("terms_version").Default("")
		t.Text("paid_at").Nullable()
		t.Text("cancelled_at").Nullable()
		t.Text("cancel_reason").Nullable()
		commerceStamps(t)
		t.Index("status", "created_at")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, linesTable, func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("order_id").References(ordersTable).CascadeOnDelete()
		zero(t, "position")
		t.Text("product_id")
		t.Text("offer_id").Nullable()
		t.Text("seller_id").Nullable()
		t.Text("title")
		t.Text("product_slug").Default("")
		t.Text("license_type").Nullable()
		t.Text("license_title").Default("")
		t.BigInteger("quantity").Default(db.Raw("1"))
		zero(t, "unit_price_minor", "unit_discount_minor", "total_minor")
		t.Text("tax_category").Default("")
		zero(t, "tax_rate_bp")
		t.Text("tax_mode").Nullable()
		zero(t, "tax_minor")
		t.Text("sale_model").Nullable()
		zero(t, "commission_minor", "support_months")
		t.Index("order_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "commerce_payments", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("order_id").References(ordersTable).CascadeOnDelete()
		t.Text("provider")
		t.Text("method")
		t.Text("provider_payment_id").Nullable()
		t.Text("status").Default("created")
		zero(t, "amount_minor")
		t.Text("currency")
		t.BigInteger("attempt").Default(db.Raw("1"))
		t.Text("confirmation_url").Nullable()
		t.Text("idempotency_key").Nullable().Unique()
		commerceStamps(t)
		t.Index("order_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "commerce_refunds", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("payment_id").References("commerce_payments").CascadeOnDelete()
		t.Text("order_id").References(ordersTable).CascadeOnDelete()
		t.Text("provider")
		t.Text("provider_refund_id").Nullable()
		t.Text("status").Default("pending")
		t.Text("reason")
		t.Text("note").Default("")
		t.BigInteger("amount_minor")
		t.Text("currency")
		t.Text("requested_by").Default("")
		t.Text("idempotency_key").Nullable().Unique()
		commerceStamps(t)
		t.Index("order_id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "commerce_entitlements", func(t *schema.Blueprint) {
		t.Text("id").Primary()
		t.Text("customer_id")
		t.Text("order_id").References(ordersTable).CascadeOnDelete()
		t.Text("order_line_id").References(linesTable).CascadeOnDelete()
		t.Text("product_id")
		t.Text("offer_id").Nullable()
		t.Text("license_type").Nullable()
		t.Text("code").Unique()
		t.Text("status").Default("active")
		t.Text("support_until").Nullable()
		t.Text("granted_at")
		commerceStamps(t)
		t.Index("customer_id")
	})
}

var (
	orderStatuses = []string{"pending", "awaiting_payment", "paid", "fulfilled", "cancelled", "refund_pending", "refunded", "disputed"}
	cancelReasons = []string{"timeout_requested", "provider_canceled", "buyer", "operator"}
	taxModes      = []string{"inclusive", "exclusive", "exempt", "reverse_charge", "none"}
	saleModels    = []string{"principal", "agent"}
	countryRe     = regexp.MustCompile(`^[A-Z]{2}$`)
	codeRe        = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)
)

// OrderLine is order.schema.json $defs/Line: a snapshot taken when the order was placed.
type OrderLine struct {
	ID                string `json:"id"`
	ProductID         string `json:"product_id"`
	OfferID           string `json:"offer_id,omitempty"`
	SellerID          string `json:"seller_id,omitempty"`
	Title             string `json:"title"`
	ProductSlug       string `json:"product_slug,omitempty"`
	LicenseType       string `json:"license_type,omitempty"`
	LicenseTitle      string `json:"license_title,omitempty"`
	Quantity          int64  `json:"quantity"`
	UnitPriceMinor    int64  `json:"unit_price_minor"`
	UnitDiscountMinor int64  `json:"unit_discount_minor"`
	TotalMinor        int64  `json:"total_minor"`
	TaxCategory       string `json:"tax_category,omitempty"`
	TaxRateBP         int64  `json:"tax_rate_bp"`
	TaxMode           string `json:"tax_mode,omitempty"`
	TaxMinor          int64  `json:"tax_minor"`
	SaleModel         string `json:"sale_model,omitempty"`
	CommissionMinor   int64  `json:"commission_minor"`
	SupportMonths     int64  `json:"support_months"`
}

// Order is order.schema.json.
type Order struct {
	ID              string      `json:"id"`
	Number          string      `json:"number"`
	Status          string      `json:"status"`
	Currency        string      `json:"currency"`
	CustomerID      string      `json:"customer_id,omitempty"`
	CustomerEmail   string      `json:"customer_email,omitempty"`
	Storefront      string      `json:"storefront,omitempty"`
	Region          string      `json:"region,omitempty"`
	CustomerCountry string      `json:"customer_country,omitempty"`
	Lines           []OrderLine `json:"lines"`
	SubtotalMinor   int64       `json:"subtotal_minor"`
	DiscountMinor   int64       `json:"discount_minor"`
	TaxMinor        int64       `json:"tax_minor"`
	TotalMinor      int64       `json:"total_minor"`
	TaxDisplay      string      `json:"tax_display"`
	TermsVersion    string      `json:"terms_version,omitempty"`
	PaidAt          string      `json:"paid_at,omitempty"`
	CancelledAt     string      `json:"cancelled_at,omitempty"`
	CancelReason    string      `json:"cancel_reason,omitempty"`
	Version         int64       `json:"version"`
	CreatedAt       string      `json:"created_at"`
	UpdatedAt       string      `json:"updated_at"`
}

func num(rec admin.Record, key string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(text(rec, key)), 10, 64)
	return n
}

func pos(rec admin.Record, key string) int64 { return max(num(rec, key), 0) }

func trimmed(rec admin.Record, key string) string { return strings.TrimSpace(text(rec, key)) }

func oneOf(v string, known []string) string {
	if slices.Contains(known, v) {
		return v
	}
	return ""
}

func matching(v string, re *regexp.Regexp) string {
	if re.MatchString(v) {
		return v
	}
	return ""
}

func lineOf(rec admin.Record) OrderLine {
	return OrderLine{ID: text(rec, "id"), ProductID: text(rec, "product_id"), OfferID: trimmed(rec, "offer_id"),
		SellerID: trimmed(rec, "seller_id"), Title: cmp.Or(trimmed(rec, "title"), text(rec, "product_slug")),
		ProductSlug: trimmed(rec, "product_slug"), LicenseType: matching(text(rec, "license_type"), codeRe),
		LicenseTitle: trimmed(rec, "license_title"), Quantity: max(num(rec, "quantity"), 1),
		UnitPriceMinor: pos(rec, "unit_price_minor"), UnitDiscountMinor: pos(rec, "unit_discount_minor"),
		TotalMinor: num(rec, "total_minor"), TaxCategory: trimmed(rec, "tax_category"), TaxRateBP: pos(rec, "tax_rate_bp"),
		TaxMode: oneOf(text(rec, "tax_mode"), taxModes), TaxMinor: pos(rec, "tax_minor"),
		SaleModel: oneOf(text(rec, "sale_model"), saleModels), CommissionMinor: pos(rec, "commission_minor"),
		SupportMonths: pos(rec, "support_months")}
}

func orderOf(rec admin.Record, lines []OrderLine) Order {
	id := text(rec, "id")
	created, updated := stamps(rec)
	return Order{ID: id, Number: cmp.Or(trimmed(rec, "number"), id), Status: cmp.Or(oneOf(text(rec, "status"), orderStatuses), "pending"),
		Currency: strings.ToUpper(trimmed(rec, "currency")), CustomerID: trimmed(rec, "customer_id"),
		CustomerEmail: trimmed(rec, "customer_email"), Storefront: trimmed(rec, "storefront"), Region: trimmed(rec, "region"),
		CustomerCountry: matching(text(rec, "customer_country"), countryRe), Lines: lines,
		SubtotalMinor: num(rec, "subtotal_minor"), DiscountMinor: pos(rec, "discount_minor"), TaxMinor: pos(rec, "tax_minor"),
		TotalMinor: num(rec, "total_minor"), TaxDisplay: cmp.Or(oneOf(text(rec, "tax_display"), []string{"inclusive", "exclusive"}), "inclusive"),
		TermsVersion: trimmed(rec, "terms_version"), PaidAt: stamp(text(rec, "paid_at")), CancelledAt: stamp(text(rec, "cancelled_at")),
		CancelReason: oneOf(text(rec, "cancel_reason"), cancelReasons), Version: max(num(rec, "version"), 1),
		CreatedAt: created, UpdatedAt: updated}
}

func ordersWhere(ctx context.Context, id string) ([]Order, error) {
	q := db.Table(ordersTable)
	if id != "" {
		q = q.WhereGroup(func(w *db.Query) *db.Query { return w.WhereEq("id", id).OrWhereEq("number", id) })
	}
	rows, err := admin.Rows(ctx, q.OrderByDesc("created_at").OrderBy("id"))
	if err != nil {
		return nil, err
	}
	out := make([]Order, 0, len(rows))
	for _, r := range rows {
		lr, err := admin.Rows(ctx, db.Table(linesTable).WhereEq("order_id", text(r, "id")).OrderBy("position").OrderBy("id"))
		if err != nil {
			return nil, err
		}
		lines := make([]OrderLine, 0, len(lr))
		for _, l := range lr {
			lines = append(lines, lineOf(l))
		}
		out = append(out, orderOf(r, lines))
	}
	return out, nil
}

// listOrders answers the orders, newest first: status keeps one status, customer_email one
// customer (case-insensitive), q a part of the number.
func (a *api) listOrders(ctx context.Context, q Query) (List[Order], error) {
	all, err := ordersWhere(ctx, "")
	if err != nil {
		return List[Order]{}, err
	}
	email, needle := strings.ToLower(q.CustomerEmail), strings.ToLower(q.Q)
	out := []Order{}
	for _, o := range all {
		if (q.Status != "" && o.Status != q.Status) || (email != "" && strings.ToLower(o.CustomerEmail) != email) ||
			(needle != "" && !strings.Contains(strings.ToLower(o.Number), needle)) {
			continue
		}
		out = append(out, o)
	}
	return pageOf(q, out), nil
}

func (a *api) getOrder(ctx context.Context, id string) (Order, error) {
	all, err := ordersWhere(ctx, id)
	if err != nil || len(all) == 0 {
		if err == nil {
			err = ErrNotFound
		}
		return Order{}, err
	}
	return all[0], nil
}

func (a *api) orders(r *web.Request) *web.Response { return answer(a.listOrders(r, queryOf(r))) }
func (a *api) order(r *web.Request) *web.Response  { return answer(a.getOrder(r, r.PathValue("id"))) }
