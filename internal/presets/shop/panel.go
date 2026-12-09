//go:build !headless && (shop || !(crm || kanban || blog || corporate || shop))

package shop

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	"app/internal/admin"
	"app/internal/site"
)

// The panel's option lists.
var (
	productStatus = admin.Choices("draft", "Draft", "active", "Active", "archived", "Archived")
	orderStatus   = admin.Choices("new", "New", "paid", "Paid", "shipped", "Shipped", "completed", "Completed", "cancelled", "Cancelled")
	currencies    = admin.Choices("USD", "USD", "EUR", "EUR", "GBP", "GBP", "RUB", "RUB")
)

// Panel adds the preset's resources and widgets.
func Panel(p *admin.Panel) {
	p.Widget(
		admin.CountWidget("Products", "products"),
		admin.StatWidget("New orders", func(ctx context.Context) (string, error) {
			n, err := db.Table("orders").WhereEq("status", "new").Count(ctx)
			return fmt.Sprint(n), err
		}),
		admin.StatWidget("Revenue (USD)", func(ctx context.Context) (string, error) {
			rows, err := site.Rows(ctx, db.Table("orders").WhereNe("status", "cancelled").WhereEq("currency", "USD"))
			var total int64
			for _, r := range rows {
				total += site.Int(r, "total_cents")
			}
			return admin.Currency(total, "USD"), err
		}),
		admin.StatWidget("Low stock", func(ctx context.Context) (string, error) {
			n, err := db.Table("products").WhereEq("status", "active").WhereLt("stock", 5).Count(ctx)
			return fmt.Sprint(n), err
		}),
	)
	p.Add(
		admin.NewResource("products").WithIcon("package").InGroup("Shop").Order(1).Title("name").Public("/products/{slug}").
			WithInput(admin.TypedInput[ProductInput]()).
			Fields(
				admin.NewField("name", admin.Text).Req().Full(),
				admin.SlugField("slug", "name"),
				admin.NewField("price_cents", admin.Money).WithLabel("Price").Req(),
				admin.SelectField("currency", currencies).Req().WithDefault("USD"),
				admin.NewField("stock", admin.Number).AtLeast(0).WithDefault("0"),
				admin.RelationField("category_id", "product_categories", "name").WithLabel("Category"),
				admin.NewField("image", admin.Image),
				admin.SelectField("status", productStatus).Req().WithDefault("draft"),
				admin.NewField("description_md", admin.Markdown).WithLabel("Description").Full(),
				admin.NewField("attributes_json", admin.JSON).WithLabel("Attributes (JSON)").WithHelp(`e.g. {"color": "black"}`).WithDefault("{}").Full(),
			).
			List(admin.NewTable(
				admin.ImageColumn("image").WithLabel(""),
				admin.TextColumn("name").Sort().Search(),
				admin.RelationColumn("category_id", "product_categories", "name").WithLabel("Category"),
				admin.MoneyColumn("price_cents").WithLabel("Price").Sort(),
				admin.NumberColumn("stock").Sort(),
				admin.BadgeColumn("status").WithTones("active", "success", "archived", "warning"),
			).WithFilters(admin.SelectFilter("status", productStatus)).
				WithBulk(admin.SetAction("activate", "Activate", "status", "active"), admin.SetAction("archive", "Archive", "status", "archived"))),
		admin.NewResource("product_categories").Labels("Category", "Categories").WithSlug("categories").WithIcon("folder").InGroup("Shop").Order(2).Title("name").
			Fields(admin.NewField("name", admin.Text).Req(), admin.SlugField("slug", "name")).
			List(admin.NewTable(admin.TextColumn("name").Sort().Search(), admin.TextColumn("slug")).SortBy("name", false)),
		admin.NewResource("orders").WithIcon("cart").InGroup("Shop").Order(3).Title("number").
			Fields(
				admin.NewField("number", admin.Text).Req().WithHelp("Generated at checkout"),
				admin.SelectField("status", orderStatus).Req().WithDefault("new"),
				admin.NewField("customer_name", admin.Text).Req(),
				admin.NewField("email", admin.Email).Req(),
				admin.NewField("phone", admin.Text),
				admin.NewField("address", admin.Textarea).Req().Full(),
				admin.NewField("note", admin.Textarea).Full(),
				admin.NewField("total_cents", admin.Money).WithLabel("Total"),
			).
			List(admin.NewTable(
				admin.TextColumn("number").Search(),
				admin.TextColumn("customer_name").WithLabel("Customer").Search(),
				admin.TextColumn("email").Search(),
				admin.MoneyColumn("total_cents").WithLabel("Total").Sort(),
				admin.BadgeColumn("status").WithTones("paid", "info", "completed", "success", "cancelled", "danger"),
				admin.DateColumn("created_at").Sort(),
			).WithFilters(admin.SelectFilter("status", orderStatus)).
				WithBulk(admin.SetAction("shipped", "Mark shipped", "status", "shipped")).
				WithRowActions(admin.SetAction("paid", "Mark paid", "status", "paid"))),
		admin.NewResource("order_items").Labels("Order item", "Order items").WithIcon("list").InGroup("Shop").Order(4).Title("name").ReadOnlyResource().
			Fields(
				admin.RelationField("order_id", "orders", "number").WithLabel("Order"),
				admin.NewField("name", admin.Text),
				admin.NewField("unit_price_cents", admin.Money).WithLabel("Unit price"),
				admin.NewField("quantity", admin.Number),
			).
			List(admin.NewTable(
				admin.RelationColumn("order_id", "orders", "number").WithLabel("Order"),
				admin.TextColumn("name").Search(),
				admin.MoneyColumn("unit_price_cents").WithLabel("Unit price"),
				admin.NumberColumn("quantity"),
				admin.DateColumn("created_at").Sort(),
			)),
	)
}
