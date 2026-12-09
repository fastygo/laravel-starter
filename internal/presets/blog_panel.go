//go:build !headless && (blog || !(crm || kanban || blog || corporate || shop))

package presets

import (
	"app/internal/presets/blog"
	"app/internal/site"
)

// The blog preset's panel resources (not in a headless build).
func init() { panels[site.Blog] = blog.Panel }
