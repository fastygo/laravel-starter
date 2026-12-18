//go:build headless

package resources

import "embed"

//go:embed views/*.html
var views embed.FS
