// Package httpx writes the server's answers the one way they all go out: the security headers, CORS for
// everything but HTML, the CSP for HTML, gzip for larger text, and the caching the caller asks for.
package httpx

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
)

// CSP is the pages' Content-Security-Policy: scripts and styles only from the site itself, no inline code.
const CSP = "default-src 'self'; img-src 'self' https: data:; script-src 'self'; style-src 'self'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// Remove as a header's value in Send's extra headers drops that header.
var Remove = []string(nil)

// Send writes an answer. extra headers replace the defaults (a nil value removes one); Vary in them is joined
// with Accept-Encoding when the body is gzipped.
func Send(w http.ResponseWriter, r *http.Request, status int, body []byte, ctype string, extra http.Header, cache string) {
	h := w.Header()
	h.Set("Server", "wowf-catalog/"+catalog.Version)
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", cache)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if strings.HasPrefix(ctype, "text/html") {
		h.Set("Content-Security-Policy", CSP)
	} else {
		h.Set("Access-Control-Allow-Origin", "*")
	}
	vary := ""
	for k, v := range extra {
		k = http.CanonicalHeaderKey(k)
		switch {
		case v == nil:
			h.Del(k)
		case k == "Vary":
			vary = strings.Join(v, ", ")
		default:
			h[k] = v
		}
	}
	packed := strings.HasPrefix(ctype, "image/") && ctype != "image/svg+xml" // (PNGs don't get smaller)
	if len(body) > 1024 && !packed && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, 6)
		zw.Write(body)
		zw.Close()
		body = buf.Bytes()
		h.Set("Content-Encoding", "gzip")
		if vary != "" {
			vary += ", "
		}
		vary += "Accept-Encoding"
	}
	if vary != "" {
		h.Set("Vary", vary)
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != "HEAD" && len(body) > 0 {
		w.Write(body)
	}
}

// Text is Send for a string.
func Text(w http.ResponseWriter, r *http.Request, status int, body, ctype string, extra http.Header, cache string) {
	Send(w, r, status, []byte(body), ctype, extra, cache)
}

// NotFound is the plain 404.
func NotFound(w http.ResponseWriter, r *http.Request) {
	Text(w, r, 404, "Not found\n", "text/plain; charset=utf-8", nil, "no-store")
}

// Redirect sends status (301, 302, 303, 308) to location.
func Redirect(w http.ResponseWriter, r *http.Request, status int, location string, extra http.Header, cache string) {
	if extra == nil {
		extra = http.Header{}
	}
	extra.Set("Location", location)
	Text(w, r, status, "", "text/plain", extra, cache)
}

// JSON is an API answer: indented JSON, not cached, not for other sites (no CORS: it may carry a session).
func JSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	body, err := catalog.MarshalIndent(data)
	if err != nil {
		body = []byte(`{"error": "` + err.Error() + `"}`)
	}
	Send(w, r, status, body, "application/json; charset=utf-8", http.Header{"Access-Control-Allow-Origin": Remove}, "no-store")
}

// Compact is JSON without spaces, the way MCP answers go out.
func Compact(data any) []byte {
	body, _ := pyjson.Marshal(data)
	return body
}
