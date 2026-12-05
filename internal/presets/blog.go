//go:build blog || !(crm || kanban || blog || corporate || shop)

package presets

import (
	"app/internal/presets/blog"
	"app/internal/site"
)

// The blog preset, compiled in unless the build names other presets (go build -tags shop).
func init() { register(site.Blog, Preset{blog.Panel, blog.Routes, blog.Seed}) }
