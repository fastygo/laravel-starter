//go:build shop || !(crm || kanban || blog || corporate || shop)

package presets

import (
	"app/internal/presets/shop"
	"app/internal/site"
)

// The shop preset, compiled in unless the build names other presets (go build -tags shop).
func init() { register(site.Shop, Preset{shop.Panel, shop.Routes, shop.Seed}) }
