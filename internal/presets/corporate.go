//go:build corporate || !(crm || kanban || blog || corporate || shop)

package presets

import (
	"app/internal/presets/corporate"
	"app/internal/site"
)

// The corporate preset, compiled in unless the build names other presets (go build -tags shop).
func init() { register(site.Corporate, Preset{corporate.Panel, corporate.Routes, corporate.Seed}) }
