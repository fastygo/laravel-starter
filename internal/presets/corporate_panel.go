//go:build !headless && (corporate || !(crm || kanban || blog || corporate || shop))

package presets

import (
	"app/internal/presets/corporate"
	"app/internal/site"
)

// The corporate preset's panel resources (not in a headless build).
func init() { panels[site.Corporate] = corporate.Panel }
