package portal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/httpx"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
)

// HTTPError is an answer other than 200, with its message.
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string { return e.Msg }

// Status is the HTTP status an error of the portal answers with (500 for one that is not the caller's).
func Status(err error) int { return asHTTPError(err).Status }

func fail(status int, format string, a ...any) error {
	if len(a) == 0 {
		return &HTTPError{status, format}
	}
	return &HTTPError{status, fmt.Sprintf(format, a...)}
}

// asHTTPError is err as an answer: an upload's or the database's refusal keeps its message.
func asHTTPError(err error) *HTTPError {
	var he *HTTPError
	if errors.As(err, &he) {
		return he
	}
	var ue *uploads.Error
	if errors.As(err, &ue) {
		return &HTTPError{400, ue.Msg}
	}
	var de *db.Error
	if errors.As(err, &de) {
		status := map[db.Kind]int{db.NotFound: 404, db.Forbidden: 403, db.Conflict: 409, db.Limit: 429}[de.Kind]
		return &HTTPError{status, de.Msg}
	}
	return &HTTPError{500, "the server failed; try again later"}
}

// dbError turns the database's refusals into answers and keeps other errors as they are.
func dbError(err error) error {
	var de *db.Error
	if errors.As(err, &de) {
		return asHTTPError(err)
	}
	return err
}

// obj is an ordered JSON object of key, value pairs.
func obj(kv ...any) pyjson.Obj {
	o := make(pyjson.Obj, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		o = append(o, pyjson.KV{K: kv[i].(string), V: kv[i+1]})
	}
	return o
}

func cookie(r *http.Request, name string) string {
	header := strings.Join(r.Header.Values("Cookie"), "; ")
	if len(header) > 8000 {
		header = header[:8000]
	}
	for _, item := range strings.Split(header, ";") {
		key, value, _ := strings.Cut(strings.TrimSpace(item), "=")
		if key == name {
			return value
		}
	}
	return ""
}

// query is the request's query, the last value of each key.
func query(r *http.Request) map[string]string {
	values, _ := url.ParseQuery(r.URL.RawQuery)
	out := map[string]string{}
	for k, v := range values {
		out[k] = v[len(v)-1]
	}
	return out
}

func contentLength(r *http.Request, limit int64) (int64, error) {
	if len(r.TransferEncoding) > 0 {
		return 0, fail(411, "send the body with a Content-Length")
	}
	n := r.ContentLength
	if n < 0 {
		return 0, fail(400, "bad Content-Length")
	}
	if n > limit {
		return 0, fail(413, "the body is larger than %d MB", max(1, limit>>20))
	}
	return n, nil
}

func readBody(r *http.Request, limit int64) ([]byte, error) {
	n, err := contentLength(r, limit)
	if err != nil {
		return nil, err
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r.Body, data); err != nil {
		return nil, fail(400, "the body ended early")
	}
	return data, nil
}

func bodyToFile(r *http.Request, path string, limit int64) error {
	n, err := contentLength(r, limit)
	if err != nil {
		return err
	}
	if n == 0 {
		return fail(400, "send the addon's zip as the body")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	got, err := io.Copy(f, io.LimitReader(r.Body, n))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if got < n {
		return fail(400, "the body ended early")
	}
	return err
}

// decode is bytes as Python's decode("utf-8", "replace") gives them.
func decode(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var s strings.Builder
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		s.WriteRune(r)
		b = b[n:]
	}
	return s.String()
}

type file struct {
	name string
	data []byte
}

func parseMultipart(body []byte, ctype string) (map[string]string, map[string]file, error) {
	_, params, err := mime.ParseMediaType(ctype)
	if err != nil || params["boundary"] == "" {
		return nil, nil, fail(400, "bad form")
	}
	fields, files := map[string]string{}, map[string]file{}
	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := mr.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fail(400, "bad form")
		}
		_, disp, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		name, ok := disp["name"]
		if !ok {
			continue
		}
		content, err := io.ReadAll(part)
		if err != nil {
			return nil, nil, fail(400, "bad form")
		}
		if filename, isFile := disp["filename"]; isFile {
			files[name] = file{filename, content}
		} else {
			fields[name] = decode(content)
		}
	}
	return fields, files, nil
}

func parseForm(r *http.Request, limit int64) (map[string]string, map[string]file, error) {
	ctype := r.Header.Get("Content-Type")
	body, err := readBody(r, limit)
	if err != nil {
		return nil, nil, err
	}
	if strings.HasPrefix(ctype, "multipart/form-data") {
		return parseMultipart(body, ctype)
	}
	values, _ := url.ParseQuery(decode(body))
	fields := map[string]string{}
	for k, v := range values {
		fields[k] = v[len(v)-1]
	}
	return fields, map[string]file{}, nil
}

// safeNext is a path on this site to go back to after signing in; "/account" for anything else. (An MCP client's
// sign-in comes back to /oauth/authorize with the whole request in the query, so it may be long.)
func safeNext(path string) string {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "\\") ||
		utf8.RuneCountInString(path) > 3000 {
		return "/account"
	}
	for _, r := range path {
		if r < 32 {
			return "/account"
		}
	}
	return path
}

func formLang(value string) string {
	if texts.Known(value) {
		return value
	}
	return "en"
}

func sizeText(n int64) string {
	if n >= 1048576 {
		return fmt.Sprintf("%.1f MB", float64(n)/1048576)
	}
	return fmt.Sprintf("%d KB", max(1, int64(math.RoundToEven(float64(n)/1024))))
}

func jsonAnswer(w http.ResponseWriter, r *http.Request, status int, data any) {
	httpx.JSON(w, r, status, data)
}

func textAnswer(w http.ResponseWriter, r *http.Request, status int, text string) {
	httpx.Text(w, r, status, text, "text/plain; charset=utf-8", nil, "no-store")
}

func redirect(w http.ResponseWriter, r *http.Request, status int, location string, cookies ...string) {
	extra := http.Header{}
	if len(cookies) > 0 {
		extra["Set-Cookie"] = cookies
	}
	httpx.Redirect(w, r, status, location, extra, "no-store")
}

// render is a portal page: not for search engines, not cached.
func (p *Portal) render(w http.ResponseWriter, r *http.Request, lang, path, title, body string, status int, extra http.Header) {
	head := `<meta name="robots" content="noindex"><link rel="stylesheet" href="/static/portal.css?v=` +
		site.AssetVersion("portal.css") + `">`
	snap := p.snapshot()
	page := site.Layout(snap, lang, site.Page{Path: path, Title: title, Body: body, Description: title, Head: head})
	httpx.Text(w, r, status, page, "text/html; charset=utf-8", extra, "private, no-store")
}

func (p *Portal) snapshot() *catalog.Snapshot {
	if p.store != nil {
		if snap := p.store.Snapshot(); snap != nil {
			return snap
		}
	}
	return &catalog.Snapshot{Site: p.Cfg.Site}
}

// cookieHeader is a Set-Cookie value for one of the portal's cookies.
func (p *Portal) cookieHeader(name, value string, maxAge int) string {
	parts := []string{name + "=" + value, "Path=/", "HttpOnly", "SameSite=Lax", fmt.Sprintf("Max-Age=%d", maxAge)}
	if p.Cfg.Secure {
		parts = append(parts, "Secure")
	}
	return strings.Join(parts, "; ")
}

// str is a JSON value as Python's str(value or "") gives it.
func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return ""
	}
	s := fmt.Sprint(v)
	if s == "0" {
		return ""
	}
	return s
}

// truthy is Python's bool(value).
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
