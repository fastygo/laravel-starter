// Package presets wires the five presets: each adds admin resources (Panel), public routes
// (Routes) and demo data (Seed). The running preset comes from APP_PRESET (or --preset); every
// preset is compiled into every binary and chosen at runtime.
package presets

import (
	"app/internal/text"
	"context"
	"fmt"

	"go.laravel.com/routing"

	"app/internal/admin"
	"app/internal/presets/blog"
	"app/internal/presets/corporate"
	"app/internal/presets/crm"
	"app/internal/presets/kanban"
	"app/internal/presets/shop"
	"app/internal/site"
)

// Preset is one preset's parts.
type Preset struct {
	Panel  func(p *admin.Panel)
	Routes func(route *routing.Router)
	Seed   func(ctx context.Context) error
}

// All maps every preset to its parts.
var All = map[site.Preset]Preset{
	site.Corporate: {corporate.Panel, corporate.Routes, corporate.Seed},
	site.Blog:      {blog.Panel, blog.Routes, blog.Seed},
	site.Shop:      {shop.Panel, shop.Routes, shop.Seed},
	site.CRM:       {crm.Panel, crm.Routes, crm.Seed},
	site.Kanban:    {kanban.Panel, kanban.Routes, kanban.Seed},
}

// Get returns the parts of p.
func Get(p site.Preset) (Preset, error) {
	parts, ok := All[p]
	if !ok {
		return Preset{}, fmt.Errorf("no preset %q", p)
	}
	return parts, nil
}

// NewPanel builds the admin panel of preset p named brand.
func NewPanel(p site.Preset, brand string) *admin.Panel {
	panel := admin.NewPanel(brand).Link(text.T("admin.view_on_site"), "/", "globe")
	All[p].Panel(panel)
	panel.Add(Settings())
	return panel
}

// Settings is the key/value "Settings" resource every preset has.
func Settings() admin.Resource {
	return admin.NewResource("settings").WithIcon("settings").InGroup("System").Order(100).Title("name").
		Fields(
			admin.NewField("name", admin.Text).Req().Uniq().MaxLen(80).WithHelp("Key, e.g. contact_email"),
			admin.NewField("value", admin.Textarea).Full(),
		).
		List(admin.NewTable(admin.TextColumn("name").Sort().Search(), admin.TextColumn("value").Search()).SortBy("name", false))
}

// Routes registers the shared pages and preset p's pages.
func Routes(route *routing.Router, p site.Preset) {
	site.Routes(route)
	All[p].Routes(route)
}
