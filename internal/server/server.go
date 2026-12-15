// Package server is the catalog's web server: the pages, the text and JSON for AI clients, and the MCP endpoint,
// from a snapshot of the addons that a background goroutine reads again from GitHub every ten minutes, joined with
// the addons authors uploaded (internal/portal: accounts, uploads and moderation, on when WOWF_DATA names a
// folder).
//
// OldHosts are the site's former addresses: their requests are sent on to the same path on the site's address
// (301; 308 for POST and the other methods, so MCP clients keep their requests).
package server

import (
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/httpx"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/mcp"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

// MaxBody is the largest MCP message.
const MaxBody = 1 << 20

// Portal is what the server needs from the accounts, uploads and moderation (internal/portal).
type Portal interface {
	// Dispatch answers the portal's requests; false for a path that is not the portal's.
	Dispatch(w http.ResponseWriter, r *http.Request, path, lang string) bool
	// MCP is the MCP server for a request to path (/mcp or /mcp/author): the write tools with the caller's
	// account; nil when it answered the request already (a 401 that sends the client to sign in).
	MCP(w http.ResponseWriter, r *http.Request, path string, snap *catalog.Snapshot) *mcp.Server
}

// Server answers the site's requests.
type Server struct {
	Store    *Store
	Portal   Portal // nil: accounts and uploads are off
	OldHosts map[string]bool
	Commit   string
	Static   fs.FS
	Quiet    bool
}

func (s *Server) logRequest(r *http.Request, status *statusWriter) {
	if s.Quiet || strings.HasPrefix(r.URL.Path, "/healthz") {
		return
	}
	log.Printf("%s %q %d %d", r.RemoteAddr, r.Method+" "+r.RequestURI, status.status, status.n)
}

type statusWriter struct {
	http.ResponseWriter
	status int
	n      int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	n, err := w.ResponseWriter.Write(b)
	w.n += n
	return n, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// ServeHTTP is the whole site.
func (s *Server) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := &statusWriter{ResponseWriter: rw}
	defer s.logRequest(r, w)
	if s.moved(w, r) {
		return
	}
	switch r.Method {
	case "GET", "HEAD":
		s.get(w, r)
	case "OPTIONS":
		s.options(w, r)
	case "POST":
		s.post(w, r)
	default:
		s.other(w, r)
	}
}

// moved sends a request for one of the site's former addresses on to the site; true when it did.
func (s *Server) moved(w http.ResponseWriter, r *http.Request) bool {
	host := strings.ToLower(strings.TrimSpace(strings.Split(r.Host, ":")[0]))
	base := s.Store.Base()
	target := r.RequestURI
	if len(s.OldHosts) == 0 || !s.OldHosts[host] || base == nil || !strings.HasPrefix(target, "/") ||
		strings.HasPrefix(target, "//") {
		return false
	}
	status := 308
	if r.Method == "GET" || r.Method == "HEAD" {
		status = 301
	}
	httpx.Redirect(w, r, status, strings.TrimRight(base.Site.URL, "/")+target, nil, "public, max-age=86400")
	return true
}

// portalPrefixes are the paths of the portal besides /account, /upload and /admin: the account, upload and
// moderation requests, and the sign-in of MCP clients.
var portalPrefixes = []string{"/api/v1", "/auth/", "/files/", "/oauth/", "/.well-known/"}

func hasPrefix(path string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// portalRoute answers the portal's requests; true when this was one.
func (s *Server) portalRoute(w http.ResponseWriter, r *http.Request, path, lang string) bool {
	if !(hasPrefix(path, portalPrefixes...) || path == "/account" || path == "/upload" || path == "/admin" ||
		hasPrefix(path, "/account/", "/admin/")) {
		return false
	}
	if s.Portal == nil {
		if strings.HasPrefix(path, "/api/v1") {
			httpx.Text(w, r, 503, `{"error": "uploads are not open on this server yet"}`+"\n", "application/json", nil, "no-store")
			return true
		}
		if (path == "/account" || path == "/upload") && (r.Method == "GET" || r.Method == "HEAD") {
			s.closed(w, r, lang, path)
			return true
		}
		httpx.NotFound(w, r)
		return true
	}
	if !s.Portal.Dispatch(w, r, path, lang) {
		httpx.NotFound(w, r)
	}
	return true
}

// closed is the account pages while accounts are off (no WOWF_DATA).
func (s *Server) closed(w http.ResponseWriter, r *http.Request, lang, path string) {
	title := texts.PT(lang, "account_title")
	body := fmt.Sprintf(`<section class="portal narrow"><h1>%s</h1><p>%s</p></section>`, markup.Esc(title), markup.Esc(texts.PT(lang, "closed")))
	page := site.Layout(s.Store.Snapshot(), lang, site.Page{Path: path, Title: title, Body: body, Description: title,
		Head: `<meta name="robots" content="noindex"><link rel="stylesheet" href="/static/portal.css?v=` + catalog.Version + `">`})
	httpx.Text(w, r, 503, page, "text/html; charset=utf-8", nil, "private, no-store")
}

func (s *Server) wantedLang(r *http.Request) string {
	return site.WantedLang(r.Header.Get("Cookie"), r.Header.Get("Accept-Language"))
}

func withQuery(p string, r *http.Request) string {
	if r.URL.RawQuery != "" {
		return p + "?" + r.URL.RawQuery
	}
	return p
}

var vary = http.Header{"Vary": {"Accept-Language, Cookie"}}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/healthz" {
		commit := s.Commit
		if commit == "" {
			commit = "local"
		}
		if len(commit) > 12 {
			commit = commit[:12]
		}
		if s.Store.Snapshot() != nil {
			httpx.Text(w, r, 200, "ok "+commit+"\n", "text/plain", nil, "no-store")
		} else {
			httpx.Text(w, r, 503, "starting "+commit+"\n", "text/plain", nil, "no-store")
		}
		return
	}
	snap := s.Store.Snapshot()
	if snap == nil {
		httpx.Text(w, r, 503, "The catalog is starting.\n", "text/plain; charset=utf-8", http.Header{"Retry-After": {"10"}}, "no-store")
		return
	}
	if strings.HasPrefix(p, "/static/") {
		s.static(w, r, p[len("/static/"):])
		return
	}
	if strings.HasPrefix(p, "/logos/") && strings.HasSuffix(p, ".png") {
		s.logo(w, r, snap, strings.TrimSuffix(p[len("/logos/"):], ".png"))
		return
	}
	if p == "/mcp" || p == "/mcp/author" {
		if p == "/mcp/author" && s.mcpServer(w, r, p, snap) == nil {
			return
		}
		httpx.Text(w, r, 405, `{"error": "POST JSON-RPC messages here (MCP Streamable HTTP)"}`, "application/json",
			http.Header{"Allow": {"POST, OPTIONS"}}, "no-store")
		return
	}
	if hasPrefix(p, portalPrefixes...) {
		s.portalRoute(w, r, p, "en")
		return
	}
	lang := "en"
	for _, l := range texts.Langs {
		if l != "en" && (p == "/"+l || strings.HasPrefix(p, "/"+l+"/")) {
			lang = l
			p = p[len(l)+1:]
			if p == "" {
				p = "/"
			}
			break
		}
	}
	if p == "/oauth/authorize" { // (the consent page in another language, from its language menu)
		s.portalRoute(w, r, p, lang)
		return
	}
	if p == "/account" || p == "/upload" || p == "/admin" {
		if want := s.wantedLang(r); lang == "en" && want != "en" {
			httpx.Redirect(w, r, 302, withQuery(texts.Prefix(want)+p, r), vary.Clone(), "no-store")
			return
		}
		s.portalRoute(w, r, p, lang)
		return
	}
	switch {
	case p == "/" || p == "/index.html":
		s.html(w, r, "index:"+lang, func(sn *catalog.Snapshot) string { return site.IndexPage(sn, lang) }, lang, "/")
		return
	case p == "/ai":
		s.html(w, r, "ai:"+lang, func(sn *catalog.Snapshot) string { return site.AIPage(sn, lang) }, lang, "/ai")
		return
	case p == "/app":
		s.html(w, r, "app:"+lang, func(sn *catalog.Snapshot) string { return site.AppPage(sn, lang) }, lang, "/app")
		return
	case strings.HasPrefix(p, "/addons/"):
		s.addon(w, r, snap, strings.Trim(p[len("/addons/"):], "/"), lang)
		return
	}
	if lang != "en" {
		httpx.NotFound(w, r)
		return
	}
	text := func(key string, make func(*catalog.Snapshot) string, ctype string) {
		httpx.Send(w, r, 200, s.Store.Get(key, func(sn *catalog.Snapshot) []byte { return []byte(make(sn)) }), ctype, nil, "public, max-age=300")
	}
	switch p {
	case "/llms.txt":
		text("llms", site.LLMSTxt, "text/plain; charset=utf-8")
	case "/llms-full.txt":
		text("llms-full", site.LLMSFullTxt, "text/plain; charset=utf-8")
	case "/catalog.json":
		s.json(w, r, "catalog", func(sn *catalog.Snapshot) any { return site.CatalogJSON(sn) })
	case "/sitemap.xml":
		text("sitemap", site.Sitemap, "application/xml; charset=utf-8")
	case "/robots.txt":
		httpx.Text(w, r, 200, site.Robots(snap), "text/plain; charset=utf-8", nil, "public, max-age=300")
	case "/favicon.ico":
		httpx.Redirect(w, r, 301, "/static/icon.svg", nil, "public, max-age=300")
	default:
		httpx.NotFound(w, r)
	}
}

func (s *Server) addon(w http.ResponseWriter, r *http.Request, snap *catalog.Snapshot, name, lang string) {
	for _, ext := range []string{".md", ".json"} {
		if !strings.HasSuffix(name, ext) {
			continue
		}
		a := snap.Find(strings.TrimSuffix(name, ext))
		if a == nil || lang != "en" {
			httpx.NotFound(w, r)
			return
		}
		if ext == ".md" {
			httpx.Send(w, r, 200, s.Store.Get("md:"+a.Name, func(sn *catalog.Snapshot) []byte {
				return []byte(site.AddonMarkdown(sn, a, true))
			}), "text/markdown; charset=utf-8", nil, "public, max-age=300")
			return
		}
		s.json(w, r, "json:"+a.Name, func(sn *catalog.Snapshot) any { return site.AddonJSON(sn, a) })
		return
	}
	a := snap.Find(name)
	if a == nil {
		httpx.NotFound(w, r)
		return
	}
	if a.Name != name {
		httpx.Redirect(w, r, 301, fmt.Sprintf("%s/addons/%s", texts.Prefix(lang), a.Name), nil, "public, max-age=300")
		return
	}
	s.html(w, r, "addon:"+a.Name+":"+lang, func(sn *catalog.Snapshot) string { return site.AddonPage(sn, a, lang) }, lang,
		"/addons/"+site.Quote(a.Name, "/"))
}

// html is a page. One without a language prefix (English) is answered with a 302 to the same page in the language
// the visitor asked for, when that is another one; the answer then depends on Accept-Language and Cookie.
func (s *Server) html(w http.ResponseWriter, r *http.Request, key string, make func(*catalog.Snapshot) string, lang, path string) {
	body := func() []byte {
		return s.Store.Get(key, func(sn *catalog.Snapshot) []byte { return []byte(make(sn)) })
	}
	if lang != "en" {
		httpx.Send(w, r, 200, body(), "text/html; charset=utf-8", nil, "public, max-age=300")
		return
	}
	if want := s.wantedLang(r); want != "en" {
		httpx.Redirect(w, r, 302, withQuery(texts.Prefix(want)+path, r), vary.Clone(), "no-store")
		return
	}
	httpx.Send(w, r, 200, body(), "text/html; charset=utf-8", vary.Clone(), "public, max-age=300")
}

func (s *Server) json(w http.ResponseWriter, r *http.Request, key string, make func(*catalog.Snapshot) any) {
	httpx.Send(w, r, 200, s.Store.Get(key, func(sn *catalog.Snapshot) []byte {
		body, _ := catalog.MarshalIndent(make(sn))
		return body
	}), "application/json; charset=utf-8", nil, "public, max-age=300")
}

var staticTypes = map[string]string{".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".svg": "image/svg+xml", ".png": "image/png"}

func (s *Server) static(w http.ResponseWriter, r *http.Request, name string) {
	ctype, ok := staticTypes[path.Ext(name)]
	if strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") || !ok || s.Static == nil {
		httpx.NotFound(w, r)
		return
	}
	f, err := s.Static.Open(name)
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	cache := "public, max-age=86400"
	if r.URL.Query().Get("v") != "" {
		cache = "public, max-age=31536000, immutable" // (a new build has a new address)
	}
	httpx.Send(w, r, 200, data, ctype, nil, cache)
}

// logo is an addon's logo, as the last read of its repository had it.
func (s *Server) logo(w http.ResponseWriter, r *http.Request, snap *catalog.Snapshot, name string) {
	a := snap.Find(name)
	if a == nil || a.Name != name || a.LogoPNG == "" {
		httpx.NotFound(w, r)
		return
	}
	data := s.Store.Get("logo:"+name, func(*catalog.Snapshot) []byte {
		png, _ := base64.StdEncoding.DecodeString(a.LogoPNG)
		return png
	})
	// (the pages ask for /logos/<name>.png?v=<hash>: a new logo has a new address)
	httpx.Send(w, r, 200, data, "image/png", http.Header{"ETag": {`"` + a.Logo + `"`}}, "public, max-age=86400")
}

// options answers the CORS preflights of browser-based MCP clients: the MCP endpoints, the OAuth metadata and
// token endpoints.
func (s *Server) options(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	methods := "POST, OPTIONS"
	switch {
	case strings.HasPrefix(p, "/.well-known/oauth-"):
		methods = "GET, OPTIONS"
	case p == "/mcp" || p == "/mcp/author" || p == "/oauth/register" || p == "/oauth/token" || p == "/oauth/revoke":
	default:
		httpx.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", methods)
	h.Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Mcp-Session-Id, Mcp-Protocol-Version, Last-Event-ID")
	h.Set("Access-Control-Max-Age", "86400")
	h.Set("Content-Length", "0")
	w.WriteHeader(204)
}

func (s *Server) other(w http.ResponseWriter, r *http.Request) {
	if s.Store.Snapshot() == nil {
		httpx.Text(w, r, 503, "{}", "application/json", http.Header{"Retry-After": {"10"}}, "no-store")
		return
	}
	if !s.portalRoute(w, r, r.URL.Path, "en") {
		httpx.NotFound(w, r)
	}
}

func (s *Server) post(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p != "/mcp" && p != "/mcp/author" {
		s.other(w, r)
		return
	}
	snap := s.Store.Snapshot()
	if snap == nil {
		httpx.Text(w, r, 503, "{}", "application/json", http.Header{"Retry-After": {"10"}}, "no-store")
		return
	}
	s.serveMCP(w, r, p, snap)
}

// mcpServer is the MCP server for a request to path (/mcp or /mcp/author); nil when it answered already:
// /mcp/author without a working token gets a 401 that sends the client to sign in (OAuth), or a 404 while accounts
// are off.
func (s *Server) mcpServer(w http.ResponseWriter, r *http.Request, path string, snap *catalog.Snapshot) *mcp.Server {
	if s.Portal != nil {
		return s.Portal.MCP(w, r, path, snap)
	}
	if path == "/mcp/author" {
		httpx.Text(w, r, 404, `{"error": "signing in is not open on this server yet"}`, "application/json", nil, "no-store")
		return nil
	}
	return &mcp.Server{Snap: snap}
}

// serveMCP answers a POST of MCP messages to path: the public server, with the write tools when the request
// carries an author's key or OAuth token.
func (s *Server) serveMCP(w http.ResponseWriter, r *http.Request, path string, snap *catalog.Snapshot) {
	if r.ContentLength > MaxBody {
		httpx.Text(w, r, 413, `{"error":"too large"}`, "application/json", nil, "no-store")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	if err != nil || len(body) > MaxBody {
		httpx.Text(w, r, 413, `{"error":"too large"}`, "application/json", nil, "no-store")
		return
	}
	srv := s.mcpServer(w, r, path, snap)
	if srv == nil {
		return
	}
	status, answer := srv.Handle(body)
	extra := http.Header{"Access-Control-Expose-Headers": {"Mcp-Session-Id"}}
	if answer == nil {
		httpx.Send(w, r, status, nil, "application/json", extra, "no-store")
		return
	}
	httpx.Send(w, r, status, httpx.Compact(answer), "application/json; charset=utf-8", extra, "no-store")
}
