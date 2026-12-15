package tests

import (
	"encoding/json"
	"net/url"
	"regexp"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

// The islands (web/src) read their data from JSON in the pages: these tests hold the server to what they read.

var islandRe = regexp.MustCompile(`<script type="application/json" id="([a-z-]+)">(.*?)</script>`)

func islandJSON(t *testing.T, page, id string) map[string]any {
	t.Helper()
	for _, m := range islandRe.FindAllStringSubmatch(page, -1) {
		if m[1] != id {
			continue
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(m[2]), &out); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return out
	}
	t.Fatalf("the page has no %s island", id)
	return nil
}

func filled(t *testing.T, where string, data map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if s, ok := data[k].(string); !ok || s == "" {
			t.Errorf("%s: %s is %#v", where, k, data[k])
		}
	}
}

func TestCatalogIsland(t *testing.T) {
	snap := snapshot()
	for _, lang := range texts.Langs {
		page := site.IndexPage(snap, lang)
		ui := islandJSON(t, page, "catalog-ui")
		filled(t, lang, ui, "lang", "filter", "nothing", "all", "addons", "libraries", "game", "any_game", "sort_name",
			"sort_new")
		games, _ := ui["games"].(map[string]any)
		equal(t, len(games), 3, lang)
		filled(t, lang, games, "forever", "retail", "classic")
		// the island's place, shown once it runs, and the search box it reads
		has(t, page, `<div id="catalog-tools" class="tools" hidden></div>`, lang)
		has(t, page, `<input id="filter" type="search"`, lang)
	}
	// every card carries what the island filters and orders by
	has(t, site.IndexPage(snap, "en"), `data-name="dMouseOverCasts" data-kind="addon" data-flavors="forever retail" `+
		`data-released="2026-12-03T13:03:57Z">`)
}

func TestPortalIsland(t *testing.T) {
	s := newPortalSite(t)
	s.signIn()
	r := s.req("GET", "/ru/account", nil, nil)
	equal(t, r.StatusCode, 200)
	ui := islandJSON(t, r.body, "portal-ui")
	filled(t, "account", ui, "page", "lang", "prefix", "csrf", "date")
	equal(t, ui["page"], any("account"))
	equal(t, ui["prefix"], any("/ru"))
	equal(t, ui["csrf"], any(s.csrf("/ru/account")))
	months, _ := ui["months"].([]any)
	equal(t, len(months), 12)
	tl, _ := ui["texts"].(map[string]any)
	filled(t, "account texts", tl, "result_published", "result_pending", "result_failed", "open_page", "saved",
		"token_new", "token_never", "token_used", "token_revoke", "token_none", "token_name", "token_create",
		"uploading", "checking", "copy", "copied", "error_csrf")
	has(t, r.body, `<div id="keys-island" data-island="keys">`)

	// the upload island: a one-time address from the API (the session and the CSRF header), then the zip PUT there
	csrf := ui["csrf"].(string)
	api := map[string]string{"Content-Type": "application/json", "X-CSRF-Token": csrf, "Origin": s.srv.URL}
	r = s.req("POST", "/api/v1/slots", []byte(`{"name": "", "changelog": "From the island"}`), api)
	equal(t, r.StatusCode, 201, r.body)
	var slot struct {
		UploadURL string `json:"upload_url"`
	}
	json.Unmarshal([]byte(r.body), &slot)
	u, err := url.Parse(slot.UploadURL)
	if err != nil {
		t.Fatal(err)
	}
	r = s.req("PUT", u.Path, addonZip("IslandAddon", "1.0.0"), map[string]string{"Content-Type": "application/zip"})
	equal(t, r.StatusCode, 201, r.body)
	var out map[string]any
	json.Unmarshal([]byte(r.body), &out)
	equal(t, out["addon"], any("IslandAddon"))
	equal(t, out["version"], any("1.0.0"))
	equal(t, out["status"], any("pending")) // an author's first version waits; the island shows result_pending
	if _, ok := out["page"]; ok {
		t.Error("a waiting upload has no page")
	}
	// the address works once
	r = s.req("PUT", u.Path, addonZip("IslandAddon", "1.0.1"), map[string]string{"Content-Type": "application/zip"})
	equal(t, r.StatusCode, 404, r.body)
	// without the CSRF header the session cannot write
	r = s.req("POST", "/api/v1/slots", []byte(`{}`), map[string]string{"Content-Type": "application/json"})
	equal(t, r.StatusCode, 403, r.body)

	// the keys island starts from the account's keys
	r = s.req("POST", "/api/v1/tokens", []byte(`{"name": "island"}`), api)
	equal(t, r.StatusCode, 201, r.body)
	r = s.req("GET", "/ru/account", nil, nil)
	tokens, _ := islandJSON(t, r.body, "portal-ui")["tokens"].([]any)
	equal(t, len(tokens), 1)
	key, _ := tokens[0].(map[string]any)
	filled(t, "key", key, "name", "hint", "created")
	equal(t, key["name"], any("island"))
	equal(t, key["last_used"], any(nil))

	// the upload page and the edit forms carry the islands' hooks
	r = s.req("GET", "/ru/upload", nil, nil)
	equal(t, islandJSON(t, r.body, "portal-ui")["page"], any("upload"))
	has(t, r.body, `<div id="upload-result">`)
	has(t, r.body, `data-island="upload"`)
	r = s.req("GET", "/ru/account", nil, nil)
	has(t, r.body, `data-island="addon-edit"`)
}
