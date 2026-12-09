package managed

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

// The REST write routes. Bodies are contract records (only the fields to change on PUT/PATCH);
// answers are the stored record with its new version (and an ETag of it).

const maxBody = 1 << 20

func body(r *web.Request) (map[string]any, error) {
	var in map[string]any
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil || in == nil {
		return nil, invalid("body", "the body must be a JSON object")
	}
	return normalizeNumbers(in).(map[string]any), nil
}

// normalizeNumbers turns json.Number into float64 (what the mapping expects).
func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()
		return f
	case map[string]any:
		for k, e := range x {
			x[k] = normalizeNumbers(e)
		}
	case []any:
		for i, e := range x {
			x[i] = normalizeNumbers(e)
		}
	}
	return v
}

// sourceHeader is who calls through a host token: X-Buildy-Source studio or agent (else api).
func sourceHeader(r *web.Request) string {
	switch s := r.Header.Get("X-Buildy-Source"); s {
	case "studio", "agent":
		return s
	}
	return "api"
}

// ifMatch reads If-Match: "3" or W/"3" (0 = none).
func ifMatch(r *web.Request) int {
	v := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("If-Match")), "W/")
	n, _ := strconv.Atoi(strings.Trim(v, `"`))
	return n
}

func (a *api) policy() string {
	if a.site.Strict {
		return "strict"
	}
	return "last-write-wins"
}

func (a *api) written(v any, version int, err error, status int) *web.Response {
	if err != nil {
		return answer(nil, err)
	}
	res := web.JSON(v).WithHeader("X-Buildy-Conflict-Policy", a.policy())
	if version > 0 {
		res = res.WithHeader("ETag", `W/"`+strconv.Itoa(version)+`"`)
	}
	return res.WithStatus(status)
}

func (a *api) storeEntry(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	e, err := a.createEntry(r, actorOf(tokenFrom(r), sourceHeader(r)), in)
	return a.written(e, e.Version, err, http.StatusCreated)
}

func (a *api) putEntry(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	e, err := a.updateEntry(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), in, ifMatch(r))
	return a.written(e, e.Version, err, http.StatusOK)
}

func (a *api) destroyEntry(r *web.Request) *web.Response {
	if err := a.deleteEntry(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), ifMatch(r)); err != nil {
		return answer(nil, err)
	}
	return web.NoContent()
}

func (a *api) storeComment(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	c, err := a.createComment(r, actorOf(tokenFrom(r), sourceHeader(r)), in)
	return a.written(c, c.Version, err, http.StatusCreated)
}

func (a *api) storeTerm(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	t, err := a.createTerm(r, actorOf(tokenFrom(r), sourceHeader(r)), in)
	return a.written(t, t.Version, err, http.StatusCreated)
}

func (a *api) putTerm(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	t, err := a.updateTerm(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), in, ifMatch(r))
	return a.written(t, t.Version, err, http.StatusOK)
}

func (a *api) destroyTerm(r *web.Request) *web.Response {
	if err := a.deleteTerm(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id")); err != nil {
		return answer(nil, err)
	}
	return web.NoContent()
}

func (a *api) putComment(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	c, err := a.updateComment(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), in)
	return a.written(c, c.Version, err, http.StatusOK)
}

func (a *api) destroyComment(r *web.Request) *web.Response {
	if err := a.deleteComment(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id")); err != nil {
		return answer(nil, err)
	}
	return web.NoContent()
}

func (a *api) putMenu(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	m, err := a.updateMenu(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), in)
	return a.written(m, 0, err, http.StatusOK)
}

func (a *api) putSettings(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	s, err := a.updateSettings(r, actorOf(tokenFrom(r), sourceHeader(r)), in)
	return a.written(s, s.Version, err, http.StatusOK)
}

func (a *api) settingKey(r *web.Request) *web.Response {
	return answer(a.setting(r, r.PathValue("key")))
}

func (a *api) putSettingKey(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	s, err := a.putSetting(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("key"), in, ifMatch(r))
	return a.written(s, s.Version, err, http.StatusOK)
}

func (a *api) contentTypes(r *web.Request) *web.Response { return answer(a.typesOf(r)) }
func (a *api) showContentType(r *web.Request) *web.Response {
	return answer(a.typeOf(r, r.PathValue("id")))
}

func (a *api) storeContentType(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	t, err := a.createType(r, actorOf(tokenFrom(r), sourceHeader(r)), in)
	return a.written(t, 0, err, http.StatusCreated)
}

func (a *api) putContentType(r *web.Request) *web.Response {
	in, err := body(r)
	if err != nil {
		return answer(nil, err)
	}
	t, err := a.updateType(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), in)
	return a.written(t, 0, err, http.StatusOK)
}

func (a *api) destroyContentType(r *web.Request) *web.Response {
	if err := a.deleteType(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id")); err != nil {
		return answer(nil, err)
	}
	return web.NoContent()
}

// restore is POST /revisions/{id}/restore (entries:write): 200 when the entry was changed back,
// 201 when it was re-created.
func (a *api) restore(r *web.Request) *web.Response {
	e, created, err := a.restoreRevision(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id"), ifMatch(r))
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return a.written(e, e.Version, err, status)
}

func (a *api) destroyMedia(r *web.Request) *web.Response {
	if err := a.deleteMedia(r, actorOf(tokenFrom(r), sourceHeader(r)), r.PathValue("id")); err != nil {
		return answer(nil, err)
	}
	return web.NoContent()
}

func (a *api) revisions(r *web.Request) *web.Response { return answer(a.listRevisions(r, queryOf(r))) }
func (a *api) revision(r *web.Request) *web.Response {
	return answer(a.getRevision(r, r.PathValue("id")))
}

func (a *api) media(r *web.Request) *web.Response { return answer(a.listMedia(r, queryOf(r))) }

// storeMedia takes multipart (file, alt) or JSON {filename, data (base64), alt}.
func (a *api) storeMedia(r *web.Request) *web.Response {
	r.Body = http.MaxBytesReader(nil, r.Body, MaxImageBytes*2)
	var data []byte
	var name, alt string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(MaxImageBytes + (1 << 20)); err != nil {
			return answer(nil, &Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "an image is at most 5 MB", Field: "file"})
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			return answer(nil, invalid("file", "send the image as the file field"))
		}
		defer f.Close()
		if data, err = io.ReadAll(io.LimitReader(f, MaxImageBytes+1)); err != nil {
			return answer(nil, err)
		}
		name, alt = hdr.Filename, r.FormValue("alt")
	} else {
		var in struct {
			Filename string `json:"filename"`
			Data     string `json:"data"`
			Alt      string `json:"alt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return answer(nil, &Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "an image is at most 5 MB", Field: "file"})
			}
			return answer(nil, invalid("body", "send multipart (file, alt) or JSON {filename, data: base64, alt}"))
		}
		var err error
		if data, err = decodeBase64(in.Data); err != nil {
			return answer(nil, err)
		}
		name, alt = in.Filename, in.Alt
	}
	m, err := a.uploadMedia(r, actorOf(tokenFrom(r), sourceHeader(r)), data, name, alt)
	return a.written(m, 0, err, http.StatusCreated)
}
