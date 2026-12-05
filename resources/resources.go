// Package resources embeds the views, the ui dictionary and the public assets (CSS and JS) into
// the binary.
package resources

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
)

//go:embed views
var views embed.FS

//go:embed public
var public embed.FS

// Lang holds the ui dictionaries (resources/lang/<locale>.json, DictionaryV04 of @ui8kit/contract).
//
//go:embed lang
var Lang embed.FS

// Views are the html/template views (resources/views).
var Views, _ = fs.Sub(views, "views")

// Public are the static assets, served at /vendor/site/ (resources/public).
var Public, _ = fs.Sub(public, "public")

var versions = map[string]string{}

func init() {
	_ = fs.WalkDir(Public, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Public, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		versions[path] = hex.EncodeToString(sum[:])[:12]
		return nil
	})
}

// Asset returns the root-relative URL of a public asset with a content hash for caching:
// /vendor/site/site.css?v=0123abcd4567.
func Asset(name string) string {
	url := "/vendor/site/" + name
	if v, ok := versions[name]; ok {
		url += "?v=" + v
	}
	return url
}
