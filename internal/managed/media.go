package managed

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/internal/admin"
)

// upload_media: PNG, JPEG or WebP (sniffed from the bytes, not trusted from the name), at most
// MaxImageBytes, stored as-is in the site's media folder (the admin's /media/<file>, served
// publicly) and recorded in the media table. No conversion, no outside storage.

// MaxImageBytes is the upload limit of upload_media (5 MB).
const MaxImageBytes = 5 << 20

// Media is an uploaded image (ui8kit/contract media.schema.json).
type Media struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Mime string `json:"mime"`
	Size int    `json:"size"`
	Alt  string `json:"alt,omitempty"`
	// Width and Height are pixels, read from the file header on upload (absent for older uploads).
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Markdown  string `json:"markdown"`
	CreatedAt string `json:"created_at,omitempty"`
}

// imageType sniffs PNG, JPEG and WebP: its extension and MIME type ("" = not one of them).
func imageType(b []byte) (string, string) {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png", "image/png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg", "image/jpeg"
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp", "image/webp"
	}
	return "", ""
}

func (a *api) mediaDir() string { return filepath.Join(a.site.DataDir, "media") }

// uploadMedia stores one image and answers its public URL and a Markdown snippet.
func (a *api) uploadMedia(ctx context.Context, who Actor, data []byte, name, alt string) (Media, error) {
	if len(data) == 0 {
		return Media{}, invalid("file", "the image is empty")
	}
	if len(data) > MaxImageBytes {
		return Media{}, &Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "an image is at most 5 MB", Field: "file"}
	}
	ext, mime := imageType(data)
	if ext == "" {
		return Media{}, &Problem{Status: http.StatusUnsupportedMediaType, Code: "unsupported", Message: "upload_media takes PNG, JPEG or WebP", Field: "file"}
	}
	alt = strings.TrimSpace(alt)
	if len(alt) > 255 {
		return Media{}, invalid("alt", "alt is at most 255 characters")
	}
	if a.site.DataDir == "" {
		return Media{}, errors.New("the site has no data folder")
	}
	id := admin.NewID()
	file := strings.ToLower(id) + "." + ext
	if err := os.MkdirAll(a.mediaDir(), 0o755); err != nil {
		return Media{}, err
	}
	path := filepath.Join(a.mediaDir(), file)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Media{}, err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return Media{}, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return Media{}, err
	}
	url := "/media/" + file
	name = strings.TrimSpace(filepath.Base(name))
	if name == "" || name == "." || len(name) > 200 {
		name = file
	}
	m := Media{ID: id, URL: url, Mime: mime, Size: len(data), Alt: alt, Markdown: "![" + strings.ReplaceAll(alt, "]", "") + "](" + url + ")",
		CreatedAt: stampAt(time.Now())}
	var width, height any
	if w, h, ok := admin.ImageSize(data); ok {
		m.Width, m.Height, width, height = w, h, w, h
	}
	err = db.Table("media").Insert(ctx, db.Values{"id": id, "path": url, "original_name": name, "mime": mime, "size": len(data), "alt": alt,
		"width": width, "height": height, "created_at": m.CreatedAt})
	if err != nil {
		_ = os.Remove(path)
		return Media{}, err
	}
	_ = who
	return m, nil
}

// decodeBase64 accepts standard or URL base64, with or without a data: prefix.
func decodeBase64(s string) ([]byte, error) {
	if i := strings.Index(s, ";base64,"); strings.HasPrefix(s, "data:") && i > 0 {
		s = s[i+len(";base64,"):]
	}
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, invalid("data", "data must be base64")
}

// listMedia answers the uploaded images, newest first (filter q: file name or alt contains).
func (a *api) listMedia(ctx context.Context, q Query) (List[Media], error) {
	rows, err := admin.Rows(ctx, db.Table("media").OrderByDesc("created_at").OrderByDesc("id"))
	if err != nil {
		return List[Media]{}, err
	}
	needle := strings.ToLower(strings.TrimSpace(q.Q))
	out := make([]Media, 0, len(rows))
	for _, r := range rows {
		url := text(r, "path")
		if !strings.HasPrefix(url, "/media/") {
			continue
		}
		alt, name, mime := text(r, "alt"), text(r, "original_name"), text(r, "mime")
		size, _ := strconv.Atoi(text(r, "size"))
		if needle != "" && !strings.Contains(strings.ToLower(name+" "+alt), needle) {
			continue
		}
		width, _ := strconv.Atoi(text(r, "width"))
		height, _ := strconv.Atoi(text(r, "height"))
		out = append(out, Media{ID: text(r, "id"), URL: url, Mime: mime, Size: size, Alt: alt,
			Width: max(width, 0), Height: max(height, 0), Markdown: "![" + strings.ReplaceAll(alt, "]", "") + "](" + url + ")",
			CreatedAt: stamp(text(r, "created_at"))})
	}
	return pageOf(q, out), nil
}

// deleteMedia is DELETE /media/{id}: it removes the file from the media folder and its row. Entries
// that still link to /media/<file> are not changed (the link then answers 404).
func (a *api) deleteMedia(ctx context.Context, _ Actor, id string) error {
	if !hasTable(ctx, "media") {
		return ErrNotFound
	}
	rec, err := rowOf(ctx, "media", id)
	if err != nil {
		return err
	}
	if rec == nil {
		return ErrNotFound
	}
	if file, ok := strings.CutPrefix(text(rec, "path"), "/media/"); ok && file != "" && !strings.ContainsAny(file, `/\`) && !strings.HasPrefix(file, ".") {
		if err := os.Remove(filepath.Join(a.mediaDir(), file)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, err = db.Table("media").WhereEq("id", id).Delete(ctx)
	return err
}
