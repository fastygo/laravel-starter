// Package presets wires the five presets: each adds admin resources (Panel, not in a headless build), public routes
// (Routes) and demo data (Seed). The running preset comes from APP_PRESET (or --preset).
//
// Each preset is a build tag (crm, kanban, blog, corporate, shop), the Go form of the Rust twin's
// Cargo features: with no tag every preset is compiled in; `go build -tags shop` compiles only
// the shop (`make check PRESET=shop`). The registry files (crm.go, kanban.go, ...) add a preset
// when its tag is on; scripts/export-preset.sh deletes the other presets entirely.
package presets

import (
	"context"
	"fmt"

	"go.laravel.com/routing"

	"app/internal/site"
)

// Preset is one preset's parts (its panel resources are registered apart, in the <preset>_panel.go
// files, so a headless build leaves them out).
type Preset struct {
	Routes func(route *routing.Router)
	Seed   func(ctx context.Context) error
}

// All maps every compiled preset to its parts.
var All = map[site.Preset]Preset{}

func register(p site.Preset, parts Preset) { All[p] = parts }

// Compiled reports whether preset p is compiled into this binary.
func Compiled(p site.Preset) bool {
	_, ok := All[p]
	return ok
}

// First is the first compiled preset in site.All order (the tests' default preset).
func First() site.Preset {
	for _, p := range site.All {
		if Compiled(p) {
			return p
		}
	}
	return site.Corporate
}

// Get returns the parts of p.
func Get(p site.Preset) (Preset, error) {
	parts, ok := All[p]
	if !ok {
		return Preset{}, fmt.Errorf("the `%s` preset is not compiled into this binary", p)
	}
	return parts, nil
}

// Routes registers the shared pages and preset p's pages.
func Routes(route *routing.Router, p site.Preset) {
	site.Routes(route)
	All[p].Routes(route)
}
