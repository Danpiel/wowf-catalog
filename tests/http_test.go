package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/mcp"
	"github.com/Danpiel/wowf-catalog/internal/server"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
	"github.com/Danpiel/wowf-catalog/web"
)

func rpc(method string, params any, id any) map[string]any {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if id != nil {
		msg["id"] = id
	}
	if params != nil {
		msg["params"] = params
	}
	return msg
}

// call sends one MCP message (or a batch) to the public server and reads the answer back as plain JSON.
func call(t *testing.T, msg any) (int, any) {
	t.Helper()
	body, _ := json.Marshal(msg)
	status, answer := (&mcp.Server{Snap: snap}).Handle(body)
	if answer == nil {
		return status, nil
	}
	return status, generic(t, answer)
}

func result(t *testing.T, msg any) map[string]any {
	t.Helper()
	_, a := call(t, msg)
	return a.(map[string]any)["result"].(map[string]any)
}

func names(list any) string {
	var out []string
	for _, x := range list.([]any) {
		out = append(out, x.(map[string]any)["name"].(string))
	}
	return strings.Join(out, ",")
}

func TestMCPInitialize(t *testing.T) {
	status, a := call(t, rpc("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "t", "version": "1"}}, 1))
	equal(t, status, 200)
	res := a.(map[string]any)["result"].(map[string]any)
	equal(t, res["protocolVersion"], any("2025-06-18"))
	if _, ok := res["capabilities"].(map[string]any)["tools"]; !ok {
		t.Error("no tools capability")
	}
	res = result(t, rpc("initialize", map[string]any{"protocolVersion": "1999-01-01"}, 1))
	equal(t, res["protocolVersion"], any(mcp.Protocols[0]))
	status, a = call(t, rpc("notifications/initialized", nil, nil))
	equal(t, status, 202)
	equal(t, a, nil)
}

func TestMCPTools(t *testing.T) {
	equal(t, names(result(t, rpc("tools/list", nil, 1))["tools"]), "list_addons,get_addon,search_catalog")
	res := result(t, rpc("tools/call", map[string]any{"name": "list_addons", "arguments": map[string]any{"kind": "library"}}, 1))
	equal(t, names(res["structuredContent"].(map[string]any)["addons"]), "LibForeverFactions")
	res = result(t, rpc("tools/call", map[string]any{"name": "list_addons", "arguments": map[string]any{"game": "classic"}}, 1))
	equal(t, names(res["structuredContent"].(map[string]any)["addons"]), "GearSetImprover")
	res = result(t, rpc("tools/call", map[string]any{"name": "get_addon", "arguments": map[string]any{"name": "libforeverfactions"}}, 1))
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.HasPrefix(text, "# LibForeverFactions") {
		t.Errorf("get_addon: %.60s", text)
	}
	has(t, text, "## Use it in your addon")
	res = result(t, rpc("tools/call", map[string]any{"name": "get_addon", "arguments": map[string]any{"name": "nope"}}, 1))
	equal(t, res["isError"], any(true))
	res = result(t, rpc("tools/call", map[string]any{"name": "search_catalog", "arguments": map[string]any{"query": "reputation"}}, 1))
	equal(t, res["structuredContent"].(map[string]any)["addons"].([]any)[0].(map[string]any)["name"], any("LibForeverFactions"))
	_, a := call(t, rpc("tools/call", map[string]any{"name": "search_catalog", "arguments": map[string]any{"query": "?"}}, 1))
	equal(t, a.(map[string]any)["error"].(map[string]any)["code"], any(-32602.0))
}

func TestMCPResourcesAndErrors(t *testing.T) {
	res := result(t, rpc("resources/list", nil, 1))
	uris := ""
	for _, r := range res["resources"].([]any) {
		uris += r.(map[string]any)["uri"].(string) + " "
	}
	has(t, uris, "wowf://addons/dMouseOverCasts ")
	res = result(t, rpc("resources/read", map[string]any{"uri": "wowf://addons/dMouseOverCasts"}, 1))
	has(t, res["contents"].([]any)[0].(map[string]any)["text"].(string), "# dMouseOverCasts")
	code := func(msg any) any {
		_, a := call(t, msg)
		return a.(map[string]any)["error"].(map[string]any)["code"]
	}
	equal(t, code(rpc("resources/read", map[string]any{"uri": "wowf://nope"}, 1)), any(-32002.0))
	equal(t, code(rpc("no/such", nil, 1)), any(-32601.0))
	status, a := (&mcp.Server{Snap: snap}).Handle([]byte("{not json"))
	equal(t, status, 400)
	equal(t, generic(t, a).(map[string]any)["error"].(map[string]any)["code"], any(-32700.0))
	status, batch := call(t, []any{rpc("ping", nil, 1), rpc("notifications/initialized", nil, nil)})
	equal(t, status, 200)
	equal(t, len(batch.([]any)), 1)
}

// ---------------------------------------------------------------------- HTTP

func newSite(t *testing.T) *httptest.Server {
	t.Helper()
	site.SetAssetVersions(web.Versions())
	srv := httptest.NewServer(&server.Server{Store: server.NewStore(snapshot()), Static: web.Static, Quiet: true,
		OldHosts: map[string]bool{"old.example.org": true}, Commit: "test"})
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, path string, headers map[string]string) response {
	t.Helper()
	return do(t, noRedirects, "GET", srv.URL+path, nil, headers)
}

func TestRoutes(t *testing.T) {
	srv := newSite(t)
	for _, c := range [][2]string{{"/", "text/html"}, {"/ru/", "text/html"}, {"/ru", "text/html"}, {"/zh-tw/", "text/html"},
		{"/pt-br/ai", "text/html"}, {"/ai", "text/html"}, {"/addons/LibForeverFactions", "text/html"},
		{"/ru/addons/dMouseOverCasts", "text/html"}, {"/addons/dMouseOverCasts.md", "text/markdown"},
		{"/addons/dMouseOverCasts.json", "application/json"}, {"/llms.txt", "text/plain"}, {"/llms-full.txt", "text/plain"},
		{"/catalog.json", "application/json"}, {"/sitemap.xml", "application/xml"}, {"/robots.txt", "text/plain"},
		{"/static/style.css", "text/css"}, {"/static/app.js", "text/javascript"}, {"/static/icon.svg", "image/svg+xml"},
		{"/healthz", "text/plain"}, {"/app", "text/html"}, {"/ko/app", "text/html"}, {"/static/fa-icon.png", "image/png"},
		{"/static/fa-screenshot.png", "image/png"}} {
		r := get(t, srv, c[0], map[string]string{"Accept-Encoding": "gzip"})
		equal(t, r.StatusCode, 200, c[0])
		if !strings.HasPrefix(r.Header.Get("Content-Type"), c[1]) {
			t.Errorf("%s: Content-Type %s", c[0], r.Header.Get("Content-Type"))
		}
	}
	for _, lang := range texts.Langs {
		r := get(t, srv, texts.Prefix(lang)+"/app", map[string]string{"Cookie": "lang=en"})
		equal(t, r.StatusCode, 200, lang)
		has(t, r.body, `<html lang="`+texts.HTMLLang[lang]+`">`, lang)
		has(t, r.body, `<a class="download" href="`+snap.FARelease.Installer+`">`, lang)
	}
	// (the screenshot stays a small PNG: the page loads it at once)
	r := get(t, srv, "/static/fa-screenshot.png", nil)
	if n, _ := strconv.Atoi(r.Header.Get("Content-Length")); n >= 250*1024 {
		t.Errorf("the screenshot is %d bytes", n)
	}
	r = get(t, srv, "/addons/libforeverfactions", nil)
	equal(t, r.StatusCode, 301)
	equal(t, r.Header.Get("Location"), "/addons/LibForeverFactions")
	for _, path := range []string{"/nope", "/addons/nope", "/static/../server.go", "/static/x.py", "/ru/llms.txt", "/static/"} {
		equal(t, get(t, srv, path, nil).StatusCode, 404, path)
	}
	if get(t, srv, "/", nil).Header.Get("Content-Security-Policy") == "" {
		t.Error("no CSP on /")
	}
	r = get(t, srv, "/healthz", nil)
	has(t, r.body, "test")
}

func TestOldHost(t *testing.T) {
	srv := newSite(t)
	r := get(t, srv, "/addons/dMouseOverCasts?x=1", map[string]string{"Host": "old.example.org"})
	equal(t, r.StatusCode, 301)
	equal(t, r.Header.Get("Location"), "https://foreveraddons.danpiel.net/addons/dMouseOverCasts?x=1")
	r = do(t, noRedirects, "POST", srv.URL+"/mcp", strings.NewReader("{}"), map[string]string{"Host": "old.example.org"})
	equal(t, r.StatusCode, 308)
}

func TestUploadedAddonHTTP(t *testing.T) {
	srv := newSite(t)
	for _, c := range [][2]string{{"/addons/QuestPins", "text/html"}, {"/de/addons/QuestPins", "text/html"},
		{"/addons/QuestPins.md", "text/markdown"}, {"/addons/QuestPins.json", "application/json"}} {
		r := get(t, srv, c[0], map[string]string{"Cookie": "lang=en"})
		equal(t, r.StatusCode, 200, c[0])
		if !strings.HasPrefix(r.Header.Get("Content-Type"), c[1]) {
			t.Errorf("%s: Content-Type %s", c[0], r.Header.Get("Content-Type"))
		}
		hasNot(t, r.body, "None", c[0])
	}
	var cat struct{ Addons []struct{ Name string } }
	json.Unmarshal([]byte(get(t, srv, "/catalog.json", nil).body), &cat)
	found := false
	for _, a := range cat.Addons {
		found = found || a.Name == "QuestPins"
	}
	if !found {
		t.Error("QuestPins is not in catalog.json")
	}
}

func TestAcceptLanguage(t *testing.T) {
	for _, c := range [][2]string{{"", "en"}, {"ru", "ru"}, {"ru-RU,ru;q=0.9,en;q=0.8", "ru"},
		{"en-US,en;q=0.9,de;q=0.8", "en"}, {"de;q=0.5, fr;q=0.9", "fr"}, {"de;q=0.5, fr;q=0", "de"},
		{"ja,ko;q=0.5", "ko"}, {"ja, ar", "en"}, {"*", "en"}, {"de-AT", "de"}, {"fr-CA", "fr"},
		{"es-MX", "es"}, {"it-CH", "it"}, {"pt-PT", "pt-br"}, {"pt-BR", "pt-br"},
		{"zh-TW", "zh-tw"}, {"zh-HK", "zh-tw"}, {"zh-MO", "zh-tw"}, {"zh-Hant", "zh-tw"},
		{"zh-Hant-CN", "zh-tw"}, {"zh-CN", "zh-cn"}, {"zh", "zh-cn"}, {"zh-Hans-TW", "zh-cn"},
		{"zh-SG", "zh-cn"}, {"de;q=abc", "en"}, {",,;q=1", "en"}} {
		equal(t, site.AcceptLang(c[0]), c[1], c[0])
	}
	equal(t, site.CookieLang("a=b; lang=de; c=d"), "de")
	equal(t, site.CookieLang("lang=xx"), "")
	equal(t, site.CookieLang(""), "")
}

func TestLanguageRedirects(t *testing.T) {
	srv := newSite(t)
	for _, c := range [][3]string{{"/", "de-DE,de;q=0.9", "/de/"}, {"/ai", "fr", "/fr/ai"},
		{"/addons/dMouseOverCasts", "pt-BR", "/pt-br/addons/dMouseOverCasts"},
		{"/addons/dMouseOverCasts?x=1&y=2", "zh-TW", "/zh-tw/addons/dMouseOverCasts?x=1&y=2"},
		{"/index.html", "ko", "/ko/"}, {"/?q=loot", "ru", "/ru/?q=loot"}, {"/app", "it", "/it/app"}} {
		r := get(t, srv, c[0], map[string]string{"Accept-Language": c[1]})
		equal(t, r.StatusCode, 302, c[0])
		equal(t, r.Header.Get("Location"), c[2], c[0])
		equal(t, r.Header.Get("Cache-Control"), "no-store", c[0])
		equal(t, r.Header.Get("Vary"), "Accept-Language, Cookie", c[0])
	}
	// no redirect: English first, no header, no match, cookie lang=en, prefixed pages
	for _, c := range []struct {
		path    string
		headers map[string]string
	}{{"/", map[string]string{"Accept-Language": "en-GB,de;q=0.5"}}, {"/", nil}, {"/ai", map[string]string{"Accept-Language": "ja"}},
		{"/", map[string]string{"Accept-Language": "de", "Cookie": "lang=en"}},
		{"/ai", map[string]string{"Accept-Language": "de", "Cookie": "x=1; lang=en"}},
		{"/ru/", map[string]string{"Accept-Language": "de"}}, {"/de/ai", map[string]string{"Accept-Language": "fr"}},
		{"/en/", map[string]string{"Accept-Language": "de"}}} {
		r := get(t, srv, c.path, c.headers)
		want := 200
		if c.path == "/en/" {
			want = 404
		}
		equal(t, r.StatusCode, want, c.path, c.headers)
		if !strings.HasPrefix(c.path, "/en") {
			equal(t, r.Header.Get("Vary") != "", c.path == "/" || c.path == "/ai", c.path)
		}
	}
	r := get(t, srv, "/", map[string]string{"Accept-Language": "en", "Accept-Encoding": "gzip"})
	equal(t, r.Header.Get("Vary"), "Accept-Language, Cookie, Accept-Encoding")
	// the cookie wins over Accept-Language
	r = get(t, srv, "/ai", map[string]string{"Cookie": "lang=de", "Accept-Language": "fr"})
	equal(t, r.StatusCode, 302)
	equal(t, r.Header.Get("Location"), "/de/ai")
	r = get(t, srv, "/", map[string]string{"Cookie": "lang=bogus", "Accept-Language": "it"})
	equal(t, r.StatusCode, 302)
	equal(t, r.Header.Get("Location"), "/it/")
	// a page that does not exist is not redirected, and nothing but the HTML pages is
	for _, path := range []string{"/addons/nope", "/mcp", "/addons/dMouseOverCasts.md", "/addons/dMouseOverCasts.json",
		"/llms.txt", "/llms-full.txt", "/catalog.json", "/sitemap.xml", "/robots.txt", "/static/style.css",
		"/logos/dMouseOverCasts.png", "/healthz"} {
		r := get(t, srv, path, map[string]string{"Accept-Language": "de", "Cookie": "lang=de"})
		if r.StatusCode == 302 || r.Header.Get("Location") != "" {
			t.Errorf("%s was redirected", path)
		}
	}
	for _, lang := range texts.Langs {
		path := "/ai"
		if lang != "en" {
			path = "/" + lang + "/ai"
		}
		r := get(t, srv, path, map[string]string{"Cookie": "lang=en"})
		equal(t, r.StatusCode, 200, lang)
		has(t, r.body, `<html lang="`+texts.HTMLLang[lang]+`">`, lang)
	}
}

func TestLogoHTTP(t *testing.T) {
	srv := newSite(t)
	r := get(t, srv, "/logos/dMouseOverCasts.png?v=0123456789ab", map[string]string{"Accept-Encoding": "gzip"})
	equal(t, r.StatusCode, 200)
	equal(t, r.Header.Get("Content-Type"), "image/png")
	equal(t, r.Header.Get("Content-Encoding"), "")
	equal(t, r.body, string(logoPNG))
	for _, path := range []string{"/logos/GearSetImprover.png", "/logos/nope.png", "/logos/dmouseovercasts.png", "/logos/dMouseOverCasts.gif"} {
		equal(t, get(t, srv, path, nil).StatusCode, 404, path)
	}
}

func TestMCPHTTP(t *testing.T) {
	srv := newSite(t)
	body, _ := json.Marshal(rpc("tools/call", map[string]any{"name": "get_addon", "arguments": map[string]any{"name": "dMouseOverCasts", "readme": false}}, 1))
	r := do(t, noRedirects, "POST", srv.URL+"/mcp", strings.NewReader(string(body)),
		map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
	equal(t, r.StatusCode, 200)
	equal(t, r.Header.Get("Access-Control-Allow-Origin"), "*")
	var a map[string]any
	json.Unmarshal([]byte(r.body), &a)
	has(t, a["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string), "# dMouseOverCasts")
	body, _ = json.Marshal(rpc("notifications/initialized", nil, nil))
	r = do(t, noRedirects, "POST", srv.URL+"/mcp", strings.NewReader(string(body)), map[string]string{"Content-Type": "application/json"})
	equal(t, r.StatusCode, 202)
	equal(t, r.body, "")
	equal(t, get(t, srv, "/mcp", nil).StatusCode, 405)
	equal(t, do(t, noRedirects, "OPTIONS", srv.URL+"/mcp", nil, nil).StatusCode, 204)
	equal(t, do(t, noRedirects, "POST", srv.URL+"/elsewhere", strings.NewReader("{}"), nil).StatusCode, 404)
	equal(t, do(t, noRedirects, "PUT", srv.URL+"/", strings.NewReader("{}"), nil).StatusCode, 404)
}

// TestNoPortal: without WOWF_DATA the account pages say so and the API answers 503.
func TestNoPortal(t *testing.T) {
	srv := newSite(t)
	r := get(t, srv, "/account", nil)
	equal(t, r.StatusCode, 503)
	has(t, r.body, texts.PT("en", "closed"))
	r = get(t, srv, "/ru/upload", nil)
	equal(t, r.StatusCode, 503)
	has(t, r.body, `<html lang="ru">`)
	r = get(t, srv, "/api/v1/me", nil)
	equal(t, r.StatusCode, 503)
	equal(t, http.StatusNotFound, get(t, srv, "/files/x/y.zip", nil).StatusCode)
}
