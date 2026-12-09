//go:build !headless && (shop || !(crm || kanban || blog || corporate || shop))

package presets

import (
	"app/internal/presets/shop"
	"app/internal/site"
)

// The shop preset's panel resources (not in a headless build).
func init() { panels[site.Shop] = shop.Panel }
