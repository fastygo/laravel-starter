//go:build shop || !(crm || kanban || blog || corporate || shop)

// Package shop is the shop preset: a catalog, a session cart and a checkout without payment.
package shop

import (
	"app/internal/text"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/admin"
	"app/internal/site"
)

// MaxQuantity is the most of one product a cart holds.
const MaxQuantity = 99

// ProductInput is saved by the admin "Products" resource.
type ProductInput struct {
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	DescriptionMD  string `json:"description_md"`
	PriceCents     string `json:"price_cents"`
	Currency       string `json:"currency"`
	Stock          string `json:"stock"`
	Image          string `json:"image"`
	CategoryID     string `json:"category_id"`
	Status         string `json:"status"`
	AttributesJSON string `json:"attributes_json"`
}

// Rules validates a product.
func (f *ProductInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(200)),
		rule.Field(&f.Slug, rule.Max(200)),
		rule.Field(&f.PriceCents, rule.Required, rule.Max(20)),
		rule.Field(&f.Currency, rule.Required, rule.In("USD", "EUR", "GBP", "RUB")),
		rule.Field(&f.Status, rule.Required, rule.In("draft", "active", "archived")),
	)
}

// CartInput is the add-to-cart and update form.
type CartInput struct {
	ProductID string `json:"product_id"`
	Quantity  int64  `json:"quantity"`
}

// Rules validates a cart change.
func (f *CartInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ProductID, rule.Required, rule.Max(26)),
		rule.Field(&f.Quantity, rule.Min(0), rule.Max(MaxQuantity)),
	)
}

// CheckoutInput is the checkout form.
type CheckoutInput struct {
	CustomerName string `json:"customer_name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	Address      string `json:"address"`
	Note         string `json:"note"`
}

// Rules validates the checkout form.
func (f *CheckoutInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CustomerName, rule.Required, rule.Max(120)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(40)),
		rule.Field(&f.Address, rule.Required, rule.Min(5), rule.Max(500)),
		rule.Field(&f.Note, rule.Max(1000)),
	)
}

// Routes registers the public pages.
func Routes(route *routing.Router) {
	route.Get("/", catalog).Name("home")
	route.Get("/products/{slug}", product).Name("products.show")
	route.Get("/cart", cart).Name("cart")
	route.Post("/cart/add", cartAdd).Middleware(middleware.ThrottlePerMinute(60).WithBucket("cart")).Name("cart.add")
	route.Post("/cart/update", cartUpdate).Middleware(middleware.ThrottlePerMinute(60).WithBucket("cart")).Name("cart.update")
	route.Get("/checkout", checkout).Name("checkout")
	route.Post("/checkout", checkoutStore).Middleware(middleware.ThrottlePerMinute(10).WithBucket("checkout")).Name("checkout.store")
	route.Get("/orders/{number}", order).Name("orders.show")
}

// Catalog is the data of shop.catalog.
type Catalog struct {
	Products, Categories []site.Record
	Selected             string
}

func catalog(r *web.Request) *web.Response {
	selected := r.URL.Query().Get("category")
	cats, err := site.Rows(r, db.Table("product_categories").OrderBy("name").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	q := db.Table("products").WhereEq("status", "active")
	if selected != "" {
		id := ""
		if i := slices.IndexFunc(cats, func(c site.Record) bool { return site.Text(c, "slug") == selected }); i >= 0 {
			id = site.Text(cats[i], "id")
		}
		q = q.WhereEq("category_id", id)
	}
	products, err := site.Rows(r, q.OrderBy("name").OrderBy("id"))
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "shop.catalog", "/", "", Catalog{Products: products, Categories: cats, Selected: selected})
}

// Spec is one product attribute.
type Spec struct {
	Name  string
	Value string
}

// Product is the data of shop.product.
type Product struct {
	Product site.Record
	Specs   []Spec
}

func product(r *web.Request) *web.Response {
	p, err := site.FindBy(r, "products", "slug", r.PathValue("slug"))
	if err != nil {
		return web.Fail(err)
	}
	if p == nil || site.Text(p, "status") != "active" {
		return web.Abort(http.StatusNotFound)
	}
	var attrs map[string]any
	var specs []Spec
	if json.Unmarshal([]byte(site.Text(p, "attributes_json")), &attrs) == nil {
		for _, k := range slices.Sorted(maps.Keys(attrs)) {
			v := attrs[k]
			text := admin.Display(v)
			if list, ok := v.([]any); ok {
				text = ""
				for i, x := range list {
					if i > 0 {
						text += ", "
					}
					text += admin.Display(x)
				}
			}
			specs = append(specs, Spec{Name: admin.Humanize(k), Value: text})
		}
	}
	return site.View(r, "shop.product", "/", site.Text(p, "name"), Product{Product: p, Specs: specs})
}

// CartLineView is one line of the cart page.
type CartLineView struct {
	Product   site.Record
	Quantity  int64
	LineCents int64
}

// CartPage is the data of shop.cart and shop.checkout.
type CartPage struct {
	Items    []CartLineView
	Total    int64
	Currency string
}

func cartPage(r *web.Request) (CartPage, error) {
	items, err := Load(r, site.Cart(r))
	if err != nil {
		return CartPage{}, err
	}
	page := CartPage{Total: Total(items), Currency: Currency(items)}
	for _, i := range items {
		page.Items = append(page.Items, CartLineView{Product: i.Product, Quantity: i.Quantity, LineCents: i.LineCents()})
	}
	return page, nil
}

func cart(r *web.Request) *web.Response {
	page, err := cartPage(r)
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "shop.cart", "/cart", text.T("shop.cart"), page)
}

// SetQuantity is the cart rule: adding adds at least one, updating sets the quantity; the
// result is clamped to 0..min(MaxQuantity, stock), and 0 removes the line.
func SetQuantity(lines []site.CartLine, productID string, quantity, stock int64, add bool) []site.CartLine {
	var current int64
	for _, l := range lines {
		if l.ProductID == productID {
			current = l.Quantity
		}
	}
	wanted := quantity
	if add {
		wanted = current + max(quantity, 1)
	}
	wanted = min(max(wanted, 0), min(MaxQuantity, stock))
	out := slices.DeleteFunc(slices.Clone(lines), func(l site.CartLine) bool { return l.ProductID == productID })
	if wanted > 0 {
		out = append(out, site.CartLine{ProductID: productID, Quantity: wanted})
	}
	return out
}

func setQuantity(r *web.Request, add bool) *web.Response {
	in, err := r.Validate[CartInput]()
	if err != nil {
		return web.Fail(err)
	}
	p, err := site.FindBy(r, "products", "id", in.ProductID)
	if err != nil {
		return web.Fail(err)
	}
	if p == nil || site.Text(p, "status") != "active" {
		return web.Abortf(http.StatusNotFound, "%s", text.T("shop.no_product"))
	}
	r.Session().Put("cart", SetQuantity(site.Cart(r), in.ProductID, in.Quantity, site.Int(p, "stock"), add))
	return nil
}

func cartAdd(r *web.Request) *web.Response {
	if fail := setQuantity(r, true); fail != nil {
		return fail
	}
	return web.Redirect("/cart").With("status", text.T("shop.added"))
}

func cartUpdate(r *web.Request) *web.Response {
	if fail := setQuantity(r, false); fail != nil {
		return fail
	}
	return web.Redirect("/cart").With("status", text.T("shop.updated"))
}

func checkout(r *web.Request) *web.Response {
	page, err := cartPage(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(page.Items) == 0 {
		return web.Redirect("/cart").With("status", text.T("shop.your_cart_is_empty"))
	}
	return site.View(r, "shop.checkout", "/cart", text.T("shop.checkout"), page)
}

func checkoutStore(r *web.Request) *web.Response {
	in, err := r.Validate[CheckoutInput]()
	if err != nil {
		return web.Fail(err)
	}
	lines := site.Cart(r)
	id := admin.NewID()
	number := "FG-" + id[len(id)-8:]
	if err := db.Transaction(r, func(ctx context.Context) error { return PlaceOrder(ctx, lines, id, number, in) }); err != nil {
		return checkoutFailed(err)
	}
	placed, _ := r.Session().Value[[]string]("orders")
	r.Session().Put("orders", append(placed, number))
	r.Session().Put("cart", []site.CartLine{})
	return web.Redirect("/orders/"+number).With("status", text.T("shop.order_placed"))
}

// Order is the data of shop.order.
type Order struct {
	Order site.Record
	Items []site.Record
}

func order(r *web.Request) *web.Response {
	number := r.PathValue("number")
	placed, _ := r.Session().Value[[]string]("orders")
	if !slices.Contains(placed, number) {
		return web.Abort(http.StatusNotFound)
	}
	o, err := site.FindBy(r, "orders", "number", number)
	if err != nil {
		return web.Fail(err)
	}
	if o == nil {
		return web.Abort(http.StatusNotFound)
	}
	items, err := site.Rows(r, db.Table("order_items").WhereEq("order_id", site.Text(o, "id")))
	if err != nil {
		return web.Fail(err)
	}
	return site.View(r, "shop.order", "/cart", text.T("shop.order_title", number), Order{Order: o, Items: items})
}

// Seed adds the demo content once.
func Seed(ctx context.Context) error {
	if has, err := site.HasRows(ctx, "products"); err != nil || has {
		return err
	}
	var cats []string
	for _, c := range [][2]string{{"Apparel", "apparel"}, {"Stickers", "stickers"}, {"Books", "books"}} {
		id, err := site.Insert(ctx, "product_categories", site.Record{"name": c[0], "slug": c[1]})
		if err != nil {
			return err
		}
		cats = append(cats, id)
	}
	for _, p := range []struct {
		name, slug   string
		category     int
		price, stock int64
		attributes   string
	}{
		{"Gopher T-shirt", "gopher-tshirt", 0, 2_500, 20, `{"sizes": ["S", "M", "L"], "color": "blue"}`},
		{"Gopher hoodie", "gopher-hoodie", 0, 5_900, 8, `{"sizes": ["M", "L"], "color": "black"}`},
		{"Sticker pack", "sticker-pack", 1, 600, 100, `{"count": 12}`},
		{"SQLite pocket guide", "sqlite-pocket-guide", 2, 1_900, 3, `{"pages": 120}`},
	} {
		if _, err := site.Insert(ctx, "products", site.Record{
			"name": p.name, "slug": p.slug, "category_id": cats[p.category], "price_cents": p.price, "currency": "USD",
			"stock": p.stock, "status": "active", "attributes_json": p.attributes,
			"description_md": "**" + p.name + "**. Demo product, edit it in the admin panel.",
		}); err != nil {
			return err
		}
	}
	return nil
}
