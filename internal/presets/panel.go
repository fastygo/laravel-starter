//go:build !headless

package presets

import (
	"app/internal/admin"
	"app/internal/site"
	"app/internal/text"
)

// panels maps every compiled preset to its admin resources and widgets.
var panels = map[site.Preset]func(p *admin.Panel){}

// NewPanel builds the admin panel of preset p named brand.
func NewPanel(p site.Preset, brand string) *admin.Panel {
	panel := admin.NewPanel(brand).Link(text.T("admin.view_on_site"), "/", "globe")
	panels[p](panel)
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
