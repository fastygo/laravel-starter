// Package site holds what every public page shares: the preset's name, tagline and navigation,
// the layout data, row helpers, the runtime content type pages (/c/{type}) and the /ui8kit
// showcase.
package site

import (
	"fmt"
	"slices"
	"strings"
)

// Preset names the site a binary runs, chosen at runtime by APP_PRESET (or --preset).
type Preset string

// The five presets.
const (
	Corporate Preset = "corporate"
	Blog      Preset = "blog"
	Shop      Preset = "shop"
	CRM       Preset = "crm"
	Kanban    Preset = "kanban"
)

// All lists every preset.
var All = []Preset{CRM, Kanban, Blog, Corporate, Shop}

// ParsePreset reads a preset name.
func ParsePreset(name string) (Preset, error) {
	p := Preset(strings.ToLower(strings.TrimSpace(name)))
	if !slices.Contains(All, p) {
		return "", fmt.Errorf("APP_PRESET=%q is not a preset; use crm, kanban, blog, corporate or shop", name)
	}
	return p, nil
}

// NavLink is a link in the public header.
type NavLink struct {
	Label  string
	URL    string
	Active bool
}

// DefaultName is the site name when SITE_NAME is empty.
func (p Preset) DefaultName() string {
	switch p {
	case CRM:
		return "Fasty CRM"
	case Kanban:
		return "Fasty Tasks"
	case Blog:
		return "Fasty Blog"
	case Shop:
		return "Fasty Shop"
	}
	return "Fasty Studio"
}

// Tagline is the preset's one-line description.
func (p Preset) Tagline() string {
	switch p {
	case CRM:
		return "Contacts, companies and a deals pipeline in one binary."
	case Kanban:
		return "Boards, columns and drag-and-drop tasks."
	case Blog:
		return "Notes on building fast sites with Go."
	case Shop:
		return "Small catalog, honest prices, no payment needed for the demo."
	}
	return "We design and build fast, reliable websites."
}

// Nav is the preset's header navigation.
func (p Preset) Nav() []NavLink {
	switch p {
	case CRM:
		return []NavLink{{Label: "Home", URL: "/"}, {Label: "Pipeline", URL: "/app"}}
	case Kanban:
		return []NavLink{{Label: "Home", URL: "/"}, {Label: "Boards", URL: "/app"}}
	case Blog:
		return []NavLink{{Label: "Posts", URL: "/"}, {Label: "Categories", URL: "/categories"}}
	case Shop:
		return []NavLink{{Label: "Catalog", URL: "/"}, {Label: "Cart", URL: "/cart"}}
	}
	return []NavLink{
		{Label: "Home", URL: "/"}, {Label: "Services", URL: "/services"}, {Label: "Cases", URL: "/cases"},
		{Label: "Team", URL: "/team"}, {Label: "Contact", URL: "/contact"},
	}
}

// ActiveNav marks the link for the page at active ("/" only matches the home page).
func (p Preset) ActiveNav(active string) []NavLink {
	nav := p.Nav()
	for i := range nav {
		if nav[i].URL == "/" {
			nav[i].Active = active == "/"
		} else {
			nav[i].Active = strings.HasPrefix(active, nav[i].URL)
		}
	}
	return nav
}
