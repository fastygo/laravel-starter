//go:build kanban || !(crm || kanban || blog || corporate || shop)

package presets

import (
	"app/internal/presets/kanban"
	"app/internal/site"
)

// The kanban preset, compiled in unless the build names other presets (go build -tags shop).
func init() {
	register(site.Kanban, Preset{kanban.Routes, kanban.Seed})
	panels[site.Kanban] = kanban.Panel
}
