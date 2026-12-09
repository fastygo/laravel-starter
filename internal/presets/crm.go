//go:build crm || !(crm || kanban || blog || corporate || shop)

package presets

import (
	"app/internal/presets/crm"
	"app/internal/site"
)

// The crm preset, compiled in unless the build names other presets (go build -tags shop).
func init() {
	register(site.CRM, Preset{crm.Routes, crm.Seed})
	panels[site.CRM] = crm.Panel
}
