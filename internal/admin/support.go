package admin

import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// The part of the admin package every build keeps, with or without the panel (the headless build
// tag): the uploaded files' route, the media folder and the money format of the public pages.

// SupportRoutes registers /media/{file}: the uploads (from the panel or the managed API) are served
// in every build.
func SupportRoutes(route *routing.Router, dataDir string) {
	route.Get("/media/{file}", func(r *web.Request) *web.Response {
		file := r.PathValue("file")
		if !validMediaName(file) {
			return web.Abort(http.StatusNotFound)
		}
		path, err := filepath.Abs(filepath.Join(MediaDir(dataDir), file))
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		if _, err := os.Stat(path); err != nil {
			return web.Abort(http.StatusNotFound)
		}
		return web.File(path).WithHeader("X-Content-Type-Options", "nosniff")
	}).Name("media.show")
}

// MediaDir is $APP_DATA_DIR/media (storage/app/media when the data folder is unset).
func MediaDir(dataDir string) string {
	return filepath.Join(cmp.Or(dataDir, filepath.Join("storage", "app")), "media")
}

func validMediaName(file string) bool {
	if file == "" || len(file) >= 64 || strings.HasPrefix(file, ".") {
		return false
	}
	for _, c := range file {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

// Currency formats minor units with thousands separators, like "$1,250.50" or "12.50 CHF"
// (the same as ui::money in the Rust starter).
func Currency(cents int64, currency string) string {
	sign := ""
	abs := uint64(cents)
	if cents < 0 {
		sign, abs = "-", uint64(-cents)
	}
	units := strconv.FormatUint(abs/100, 10)
	var grouped strings.Builder
	for i, ch := range units {
		if i > 0 && (len(units)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(ch)
	}
	symbol := map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "RUB": "₽"}[currency]
	if symbol == "" {
		return fmt.Sprintf("%s%s.%02d %s", sign, grouped.String(), abs%100, currency)
	}
	return fmt.Sprintf("%s%s%s.%02d", sign, symbol, grouped.String(), abs%100)
}

// FieldView is one form input.
type FieldView struct {
	Name        string
	ID          string
	Label       string
	Kind        string
	Required    bool
	Help        string
	Placeholder string
	Options     []OptionView
	Value       string
	Checked     bool
	Wide        bool
	Source      string
}

// OptionView is one select option.
type OptionView struct {
	Value    string
	Label    string
	Selected bool
}

// ImageSize is the pixel size of a PNG, JPEG or WebP image, read from its header (no decoding);
// ok is false for anything else or a header that is cut short. Uploads store it as the media
// row's width and height (ui8kit/contract media.schema.json). The Rust twin is
// `admin::support::image_size`.
func ImageSize(b []byte) (width, height int, ok bool) {
	at := func(i, n int) bool { return i >= 0 && i+n <= len(b) }
	be16 := func(i int) int { return int(b[i])<<8 | int(b[i+1]) }
	le16 := func(i int) int { return int(b[i]) | int(b[i+1])<<8 }
	le24 := func(i int) int { return int(b[i]) | int(b[i+1])<<8 | int(b[i+2])<<16 }
	switch {
	case len(b) >= 24 && string(b[:8]) == "\x89PNG\r\n\x1a\n" && string(b[12:16]) == "IHDR":
		width = int(b[16])<<24 | int(b[17])<<16 | int(b[18])<<8 | int(b[19])
		height = int(b[20])<<24 | int(b[21])<<16 | int(b[22])<<8 | int(b[23])
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xD8:
		i := 2
		for i+3 < len(b) {
			if b[i] != 0xFF {
				return 0, 0, false
			}
			marker := b[i+1]
			if marker == 0xFF {
				i++
				continue
			}
			if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD9) {
				i += 2
				continue
			}
			if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
				if !at(i+5, 4) {
					return 0, 0, false
				}
				width, height = be16(i+7), be16(i+5)
				break
			}
			i += 2 + be16(i+2)
		}
	case len(b) >= 30 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		switch string(b[12:16]) {
		case "VP8 ":
			if b[23] != 0x9D || b[24] != 0x01 || b[25] != 0x2A {
				return 0, 0, false
			}
			width, height = le16(26)&0x3FFF, le16(28)&0x3FFF
		case "VP8L":
			if b[20] != 0x2F {
				return 0, 0, false
			}
			bits := int(b[21]) | int(b[22])<<8 | int(b[23])<<16 | int(b[24])<<24
			width, height = bits&0x3FFF+1, (bits>>14)&0x3FFF+1
		case "VP8X":
			width, height = le24(24)+1, le24(27)+1
		default:
			return 0, 0, false
		}
	default:
		return 0, 0, false
	}
	return width, height, width > 0 && height > 0
}

// mediaSize answers the width and height columns of an upload (nil when not an image).
func mediaSize(b []byte) (any, any) {
	if w, h, ok := ImageSize(b); ok {
		return w, h
	}
	return nil, nil
}
