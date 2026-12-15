package tests

// MCP clients that sign in with OAuth (internal/portal/oauth.go, internal/db/oauth.go), and the site owner as the
// author of the catalog.json addons.

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/portal"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
)

func TestOwnerIsTheAuthorOfTheCatalog(t *testing.T) {
	m := newMod(t)
	m.store.set(snapshot())
	equal(t, strings.Join(must[[]string](t)(m.p.ClaimCatalog(nil)), ","), "dMouseOverCasts")
	equal(t, len(must[[]string](t)(m.p.ClaimCatalog(nil))), 0) // (once)
	equal(t, len(must[[]string](t)(m.p.ClaimCatalog(m.author))), 0)
	mine := must[pyjson.Obj](t)(m.p.Me(m.owner)).Get("addons").([]any)
	if len(mine) != 1 {
		t.Fatalf("the owner's addons: %v", mine)
	}
	a := mine[0].(pyjson.Obj)
	equal(t, fmt.Sprint(a.Get("name"), " ", a.Get("source"), " ", a.Get("repo"), " ", a.Get("status")),
		"dMouseOverCasts github Danpiel/dMouseOverCasts approved")
	equal(t, a.Get("page"), any("https://example.test/addons/dMouseOverCasts"))
	equal(t, len(must[pyjson.Obj](t)(m.p.Me(m.author)).Get("addons").([]any)), 0)
	// its page follows the repository
	err := m.p.EditAddon(m.owner, "dMouseOverCasts", map[string]any{"title": "x"})
	status(t, err, 409)
	if err == nil || !strings.Contains(err.Error(), "Danpiel/dMouseOverCasts") {
		t.Errorf("the refusal names the repository: %v", err)
	}
	status(t, m.p.SetLogo(m.owner, "dMouseOverCasts", logoPNG), 409)
	// its catalog entry still comes from GitHub, and others still can't take the name
	rec := m.catalog()["dMouseOverCasts"]
	repo := ""
	if rec.Repo != nil {
		repo = *rec.Repo
	}
	equal(t, rec.Source+" "+rec.Version+" "+repo, "github 2.1.1 Danpiel/dMouseOverCasts")
	if _, err := m.up(m.other, addonZip("dMouseOverCasts", "9.0"), ""); err == nil {
		t.Error("another author took the owner's addon")
	}
	// the next start, with catalog.json's entries: a library stays a library
	cfg := m.p.Cfg
	m.p.Close()
	p := must[*portal.Portal](t)(portal.New(cfg, &fakeStore{}, []db.Entry{{Name: "dMouseOverCasts"},
		{Name: "LibForeverFactions", Kind: "library"}}))
	t.Cleanup(func() { p.Close() })
	lib := must[*db.Addon](t)(p.DB.Addon("LibForeverFactions"))
	if lib == nil {
		t.Fatal("the library was not claimed")
	}
	equal(t, fmt.Sprint(lib.Kind, " ", lib.OwnerID, " ", lib.Status), fmt.Sprint("library ", m.owner.ID, " approved"))
}

func TestSignedInClients(t *testing.T) {
	m := newMod(t)
	d := m.p.DB
	client := func(name string) *db.Client {
		t.Helper()
		return must[*db.Client](t)(d.Client(must[string](t)(d.RegisterClient(name, []string{"http://127.0.0.1/cb"}))))
	}
	tok := func(o pyjson.Obj, key string) string { return o.Get(key).(string) }
	user := func(u *db.User, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if u == nil {
			return 0
		}
		return u.ID
	}

	cc := client("Claude Code")
	first := must[pyjson.Obj](t)(d.NewGrant(m.author.ID, cc, ""))
	equal(t, user(d.GrantUser(tok(first, "access_token"))), m.author.ID)
	equal(t, user(d.GrantUser(tok(first, "refresh_token"))), 0) // (a refresh token opens nothing)
	equal(t, user(d.TokenUser(tok(first, "access_token"))), 0)
	if _, err := d.RefreshGrant(tok(first, "refresh_token"), client("Other").ID); !db.IsKind(err, db.NotFound) {
		t.Errorf("a refresh token works only for its own client: %v", err)
	}
	again := must[pyjson.Obj](t)(d.NewGrant(m.author.ID, cc, "")) // (signing in again replaces the earlier sign-in)
	equal(t, user(d.GrantUser(tok(first, "access_token"))), 0)
	grants := must[[]db.Grant](t)(d.GrantsOf(m.author.ID))
	equal(t, len(grants), 1)
	equal(t, grants[0].Name, "Claude Code")
	var stored strings.Builder
	rows := must[*sqlRows](t)(queryRows(d, "SELECT hash, grant_id, kind, expires, COALESCE(used, '') FROM grant_tokens"))
	for _, row := range rows.values {
		stored.WriteString(strings.Join(row, " ") + "\n")
	}
	for _, key := range []string{"access_token", "refresh_token"} {
		if strings.Contains(stored.String(), tok(again, key)) {
			t.Errorf("the database keeps the %s itself", key)
		}
	}
	// MaxGrants clients per account: the one unused longest goes
	var lastClient *db.Client
	var last pyjson.Obj
	for i := range db.MaxGrants {
		lastClient = client(fmt.Sprintf("c%d", i))
		last = must[pyjson.Obj](t)(d.NewGrant(m.author.ID, lastClient, ""))
	}
	grants = must[[]db.Grant](t)(d.GrantsOf(m.author.ID))
	equal(t, len(grants), db.MaxGrants)
	equal(t, user(d.GrantUser(tok(again, "access_token"))), 0)
	// blocking the author ends every sign-in, and the author's own can't be ended by others
	equal(t, must[bool](t)(d.RevokeGrant(m.other.ID, grants[0].ID)), false)
	must[pyjson.Obj](t)(m.p.Block(m.owner, "Author#2222", true))
	equal(t, len(must[[]db.Grant](t)(d.GrantsOf(m.author.ID))), 0)
	equal(t, user(d.GrantUser(tok(last, "access_token"))), 0)
	if _, err := d.RefreshGrant(tok(last, "refresh_token"), lastClient.ID); !db.IsKind(err, db.NotFound) {
		t.Errorf("a blocked author's refresh token still works: %v", err)
	}
}

type sqlRows struct{ values [][]string }

func queryRows(d *db.DB, query string) (*sqlRows, error) {
	rows, err := d.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	out := &sqlRows{}
	for rows.Next() {
		row := make([]string, len(cols))
		dest := make([]any, len(cols))
		for i := range row {
			dest[i] = &row[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out.values = append(out.values, row)
	}
	return out, rows.Err()
}

func TestOAuthAddresses(t *testing.T) {
	for _, good := range []string{"http://127.0.0.1:33418/callback", "http://localhost/cb", "http://[::1]:8080/cb",
		"https://app.example.com/oauth/cb?x=1", "com.example.app:/oauth", "cursor://anysphere/oauth"} {
		equal(t, portal.RedirectOK(good), true, good)
	}
	for _, bad := range []string{"http://evil.test/cb", "https://user@x.test/cb", "https://x.test/cb#f",
		"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "https://x.test/a b", "https://x_y.test/", "",
		"app:", "https:///x", `https://x.test\@evil.test/`, "https://x.test/\n", "http://127.0.0.1:99999/",
		"http://[127.0.0.1]/cb", "http://[::1/cb"} {
		equal(t, portal.RedirectOK(bad), false, bad)
	}
	reg := "http://127.0.0.1:33418/callback"
	equal(t, portal.RedirectMatches(reg, "http://127.0.0.1:50000/callback"), true)
	for _, other := range []string{"http://127.0.0.1:50000/other", "http://localhost:33418/callback",
		"https://127.0.0.1:33418/callback", "http://127.0.0.1:50000/callback?x=1"} {
		equal(t, portal.RedirectMatches(reg, other), false, other)
	}
	equal(t, portal.RedirectMatches("https://a.test/cb", "https://a.test:444/cb"), false)
	equal(t, portal.FormTarget("http://[::1]:8080/cb"), "http://[::1]:8080")
	equal(t, portal.FormTarget("https://a.test/cb"), "https://a.test")
	equal(t, portal.FormTarget("com.example.app:/oauth"), "com.example.app:")
	// base64url without padding, as a client's code_challenge is
	equal(t, regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(portal.S256(strings.Repeat("v", 43))), true)
	equal(t, portal.ValidChallenge(portal.S256(strings.Repeat("v", 43))), true)
	// RFC 7636's example
	equal(t, portal.S256("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"), "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM")
}

// ---------------------------------------------------------------------- the whole sign-in through the server

var jsonHeader = map[string]string{"Content-Type": "application/json"}

const whoami = `{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "whoami"}}`

// leaveOut as a field's value in ask leaves the field out.
const leaveOut = "\x00"

func decodeJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return out
}

func (s *portalSite) register(name string, uris ...string) string {
	s.t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": name, "redirect_uris": uris})
	r := s.req("POST", "/oauth/register", body, jsonHeader)
	equal(s.t, r.StatusCode, 201, r.body)
	return decodeJSON(s.t, r.body)["client_id"].(string)
}

// ask is the address the client opens in the browser; more are fields to change (leaveOut leaves one out).
func (s *portalSite) ask(cid, verifier, redirect string, more ...string) string {
	q := [][2]string{{"response_type", "code"}, {"client_id", cid}, {"redirect_uri", redirect},
		{"code_challenge", portal.S256(verifier)}, {"code_challenge_method", "S256"}, {"state", "st-1"},
		{"resource", s.srv.URL + "/mcp/author"}}
	for i := 0; i+1 < len(more); i += 2 {
		for j := range q {
			if q[j][0] == more[i] {
				q[j][1] = more[i+1]
			}
		}
	}
	var parts []string
	for _, kv := range q {
		if kv[1] != leaveOut {
			parts = append(parts, url.QueryEscape(kv[0])+"="+url.QueryEscape(kv[1]))
		}
	}
	return "/oauth/authorize?" + strings.Join(parts, "&")
}

var hiddenRe = regexp.MustCompile(`<input type="hidden" name="(\w+)" value="([^"]*)"`)

// consent is the page that asks the author, and the fields of its form.
func (s *portalSite) consent(path string) (response, map[string]string) {
	s.t.Helper()
	r := s.req("GET", path, nil, nil)
	equal(s.t, r.StatusCode, 200, r.body)
	fields := map[string]string{}
	for _, m := range hiddenRe.FindAllStringSubmatch(r.body, -1) {
		fields[m[1]] = html.UnescapeString(m[2])
	}
	return r, fields
}

func formBody(fields map[string]string, kv ...string) []byte {
	v := url.Values{}
	for k, x := range fields {
		v.Set(k, x)
	}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return []byte(v.Encode())
}

// answer posts the author's answer; where the browser goes back to.
func (s *portalSite) answer(fields map[string]string, allow string) (*url.URL, url.Values) {
	s.t.Helper()
	r := s.req("POST", "/oauth/authorize", formBody(fields, "allow", allow), form)
	equal(s.t, r.StatusCode, 303, r.body)
	back, err := url.Parse(r.Header.Get("Location"))
	if err != nil {
		s.t.Fatal(err)
	}
	return back, back.Query()
}

func (s *portalSite) token(kv ...string) (int, map[string]any) {
	s.t.Helper()
	r := s.req("POST", "/oauth/token", formBody(nil, kv...), form)
	return r.StatusCode, decodeJSON(s.t, r.body)
}

// signInClient: a signed-in browser allows the client; the client's tokens.
func (s *portalSite) signInClient(cid string) map[string]any {
	s.t.Helper()
	verifier, redirect := strings.Repeat("v", 50), "http://127.0.0.1:40001/callback"
	_, fields := s.consent(s.ask(cid, verifier, redirect))
	_, q := s.answer(fields, "1")
	status, data := s.token("grant_type", "authorization_code", "code", q.Get("code"), "client_id", cid,
		"redirect_uri", redirect, "code_verifier", verifier)
	equal(s.t, status, 200, data)
	return data
}

func (s *portalSite) mcpAs(path, token string) (response, map[string]any) {
	s.t.Helper()
	r := s.req("POST", path, []byte(whoami), map[string]string{"Content-Type": "application/json",
		"Authorization": "Bearer " + token})
	return r, decodeJSON(s.t, r.body)
}

func TestOAuthSignIn(t *testing.T) {
	s := newPortalSite(t)
	site := s.srv.URL
	str := func(v any) string { return fmt.Sprint(v) }

	// discovery: /mcp/author asks the client to sign in and says where; /mcp stays open
	r := s.req("POST", "/mcp/author", []byte(whoami), jsonHeader)
	equal(t, r.StatusCode, 401)
	equal(t, r.Header.Get("WWW-Authenticate"),
		`Bearer resource_metadata="`+site+`/.well-known/oauth-protected-resource/mcp/author"`)
	equal(t, s.req("POST", "/mcp", []byte(whoami), jsonHeader).StatusCode, 200)
	r = s.req("OPTIONS", "/oauth/token", nil, map[string]string{"Origin": "https://claude.ai"})
	equal(t, r.StatusCode, 204)
	equal(t, strings.Contains(r.Header.Get("Access-Control-Allow-Methods"), "POST"), true)
	equal(t, s.req("OPTIONS", "/.well-known/oauth-authorization-server", nil, nil).Header.Get("Access-Control-Allow-Methods"),
		"GET, OPTIONS")
	meta := decodeJSON(t, s.req("GET", "/.well-known/oauth-protected-resource/mcp/author", nil, nil).body)
	equal(t, str(meta["resource"])+" "+str(meta["authorization_servers"]), site+"/mcp/author ["+site+"]")
	r = s.req("GET", "/.well-known/oauth-authorization-server", nil, nil)
	equal(t, r.Header.Get("Cache-Control"), "public, max-age=600")
	meta = decodeJSON(t, r.body)
	equal(t, str(meta["issuer"])+" "+str(meta["registration_endpoint"])+" "+str(meta["code_challenge_methods_supported"]),
		site+" "+site+"/oauth/register [S256]")
	equal(t, s.req("POST", "/.well-known/oauth-authorization-server", nil, nil).StatusCode, 405)

	// registration: a client comes back only to https, this computer or its own scheme
	for _, bad := range []any{[]string{"http://evil.test/cb"}, []string{"https://x.test/cb#frag"},
		[]string{"javascript:alert(1)"}, []string{}, "x"} {
		body, _ := json.Marshal(map[string]any{"redirect_uris": bad})
		r := s.req("POST", "/oauth/register", body, jsonHeader)
		equal(t, fmt.Sprint(r.StatusCode, " ", decodeJSON(t, r.body)["error"]), "400 invalid_redirect_uri", bad)
	}
	cid := s.register("Claude Code", "http://127.0.0.1:33418/callback")
	verifier := strings.Repeat("v", 50)
	local := "http://127.0.0.1:40001/callback"

	// requests that can't go back to the client: a page here, no redirect
	for _, path := range []string{s.ask("nope", verifier, local), s.ask(cid, verifier, "http://127.0.0.1:40001/elsewhere"),
		s.ask(cid, verifier, "https://evil.test/callback")} {
		r := s.req("GET", path, nil, nil)
		equal(t, fmt.Sprint(r.StatusCode, " ", r.Header.Get("Location")), "400 ", path)
	}
	// the others go back with the error
	for _, c := range []struct{ field, value, err string }{
		{"code_challenge", leaveOut, "invalid_request"},
		{"code_challenge_method", "plain", "invalid_request"},
		{"response_type", "token", "unsupported_response_type"},
		{"resource", "https://evil.test/mcp", "invalid_target"},
	} {
		r := s.req("GET", s.ask(cid, verifier, local, c.field, c.value), nil, nil)
		back, _ := url.Parse(r.Header.Get("Location"))
		q := back.Query()
		equal(t, fmt.Sprint(r.StatusCode, " ", q.Get("error"), " ", q.Get("state")), "302 "+c.err+" st-1", c.field)
	}

	// the browser signs in with Battle.net first and comes back to the question
	r = s.req("GET", s.ask(cid, verifier, local), nil, nil)
	equal(t, r.StatusCode, 302)
	login := r.Header.Get("Location")
	equal(t, strings.HasPrefix(login, "/auth/battlenet/login?next=%2Foauth%2Fauthorize%3F"), true, login)
	r = s.req("GET", login, nil, nil)
	bnet, _ := url.Parse(r.Header.Get("Location"))
	r = s.req("GET", "/auth/battlenet/callback?code=good-code&state="+url.QueryEscape(bnet.Query().Get("state")), nil, nil)
	equal(t, r.StatusCode, 302)
	equal(t, strings.HasPrefix(r.Header.Get("Location"), "/oauth/authorize?"), true, r.Header.Get("Location"))
	page, fields := s.consent(r.Header.Get("Location"))
	for _, want := range []string{"Claude Code", "Author#4242", `name="allow" value="1"`} {
		equal(t, strings.Contains(page.body, want), true, want)
	}
	// (the browser checks form-action on the redirect after the POST too)
	csp := regexp.MustCompile(`;\s*`).Split(page.Header.Get("Content-Security-Policy"), -1)
	found := false
	for _, part := range csp {
		found = found || part == "form-action 'self' http://127.0.0.1:40001"
	}
	equal(t, found, true, csp)
	r = s.req("POST", "/oauth/authorize", formBody(fields, "csrf", "x", "allow", "1"), form)
	equal(t, fmt.Sprint(r.StatusCode, " ", r.Header.Get("Location")), "403 ")
	// allowed: back to the client (on another port than it registered, RFC 8252) with code, state and iss
	back, q := s.answer(fields, "1")
	equal(t, back.Host+back.Path+" "+q.Get("state")+" "+q.Get("iss"), "127.0.0.1:40001/callback st-1 "+site)
	code := q.Get("code")

	// the code: once, with the PKCE verifier, for its own client
	r = s.req("POST", "/oauth/token", formBody(nil, "grant_type", "authorization_code", "code", code,
		"client_id", "nope", "code_verifier", verifier), form)
	equal(t, r.StatusCode, 401)
	equal(t, r.body, `{"error": "invalid_client", "error_description": "unknown client_id: register the client again"}`)
	equal(t, r.Header.Get("Cache-Control")+" "+r.Header.Get("Pragma"), "no-store no-cache")
	status, first := s.token("grant_type", "authorization_code", "code", code, "client_id", cid, "redirect_uri", local,
		"code_verifier", verifier)
	equal(t, status, 200, first)
	equal(t, str(first["token_type"])+" "+str(first["expires_in"]), "Bearer 3600")
	equal(t, strings.HasPrefix(str(first["access_token"]), "fao_") && strings.HasPrefix(str(first["refresh_token"]), "far_"), true)
	status, data := s.token("grant_type", "authorization_code", "code", code, "client_id", cid, "code_verifier", verifier)
	equal(t, fmt.Sprint(status, " ", data["error"]), "400 invalid_grant")
	_, fields = s.consent(s.ask(cid, verifier, local))
	_, q = s.answer(fields, "1")
	status, data = s.token("grant_type", "authorization_code", "code", q.Get("code"), "client_id", cid,
		"code_verifier", strings.Repeat("w", 50))
	equal(t, fmt.Sprint(status, " ", data["error"]), "400 invalid_grant")

	// the token works on both MCP endpoints and the API
	var uid int64
	if err := s.p.DB.QueryRow("SELECT id FROM users WHERE battletag = 'Author#4242'").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/mcp/author", "/mcp"} {
		r, data := s.mcpAs(path, str(first["access_token"]))
		content, _ := data["result"].(map[string]any)["structuredContent"].(map[string]any)
		equal(t, fmt.Sprint(r.StatusCode, " ", content["battletag"]), "200 Author#4242", path)
	}
	r = s.req("GET", "/api/v1/me", nil, map[string]string{"Authorization": "Bearer " + str(first["access_token"])})
	equal(t, fmt.Sprint(r.StatusCode, " ", decodeJSON(t, r.body)["id"]), fmt.Sprint("200 ", uid))

	// renewal: each refresh token gives the next pair; two copies refreshing at once both get one
	status, second := s.token("grant_type", "refresh_token", "refresh_token", str(first["refresh_token"]), "client_id", cid)
	equal(t, status, 200, second)
	equal(t, second["refresh_token"] != first["refresh_token"], true)
	status, twin := s.token("grant_type", "refresh_token", "refresh_token", str(first["refresh_token"]), "client_id", cid)
	equal(t, status, 200, twin)
	r, _ = s.mcpAs("/mcp/author", str(second["access_token"]))
	equal(t, r.StatusCode, 200)
	// an expired access token: 401 invalid_token, so the client refreshes
	if _, err := s.p.DB.Exec("UPDATE grant_tokens SET expires = ? WHERE hash = ?", db.Ago(1),
		db.Digest(str(second["access_token"]))); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/mcp/author", "/mcp"} {
		r, data := s.mcpAs(path, str(second["access_token"]))
		equal(t, fmt.Sprint(r.StatusCode, " ", data["error"]), "401 invalid_token", path)
		equal(t, strings.Contains(r.Header.Get("WWW-Authenticate"),
			`/.well-known/oauth-protected-resource`+path+`", error="invalid_token"`), true, r.Header.Get("WWW-Authenticate"))
	}
	// /account lists the signed-in client and how to add one
	r = s.req("GET", "/account", nil, nil)
	equal(t, strings.Contains(r.body, "Claude Code"), true)
	equal(t, strings.Contains(r.body, "claude mcp add --transport http forever-addons-catalog "+site+"/mcp/author"), true)
	// a refresh token that comes back later was copied: the whole sign-in ends
	if _, err := s.p.DB.Exec("UPDATE grant_tokens SET used = ? WHERE hash = ?", db.Ago(db.RefreshGrace+5),
		db.Digest(str(first["refresh_token"]))); err != nil {
		t.Fatal(err)
	}
	status, data = s.token("grant_type", "refresh_token", "refresh_token", str(first["refresh_token"]), "client_id", cid)
	equal(t, fmt.Sprint(status, " ", data["error"]), "400 invalid_grant")
	equal(t, strings.Contains(str(data["error_description"]), "revoked"), true, data)
	r, _ = s.mcpAs("/mcp/author", str(twin["access_token"]))
	equal(t, r.StatusCode, 401)
	status, _ = s.token("grant_type", "refresh_token", "refresh_token", str(twin["refresh_token"]), "client_id", cid)
	equal(t, status, 400)
	equal(t, len(must[[]db.Grant](t)(s.p.DB.GrantsOf(uid))), 0)

	// the author disconnects it on /account
	tokens := s.signInClient(cid)
	gid := must[[]db.Grant](t)(s.p.DB.GrantsOf(uid))[0].ID
	r = s.req("POST", "/account/grant/revoke", formBody(nil, "id", fmt.Sprint(gid), "lang", "en", "csrf", s.csrf("/account")), form)
	equal(t, fmt.Sprint(r.StatusCode, " ", r.Header.Get("Location")), "303 /account#ai")
	r, _ = s.mcpAs("/mcp/author", str(tokens["access_token"]))
	equal(t, r.StatusCode, 401)
	// the client signs out (RFC 7009); an unknown token is no error
	tokens = s.signInClient(cid)
	r = s.req("POST", "/oauth/revoke", formBody(nil, "token", str(tokens["refresh_token"]), "client_id", cid), form)
	equal(t, fmt.Sprint(r.StatusCode, " ", r.body), "200 {}")
	r, _ = s.mcpAs("/mcp/author", str(tokens["access_token"]))
	equal(t, r.StatusCode, 401)
	equal(t, s.req("POST", "/oauth/revoke", []byte("token=far_nope"), form).StatusCode, 200)

	// the author says no: the client hears access_denied; a client's name is only text
	cid = s.register("<b>Evil</b>", "myapp://oauth")
	page, fields = s.consent(s.ask(cid, verifier, "myapp://oauth"))
	equal(t, strings.Contains(page.body, "&lt;b&gt;Evil&lt;/b&gt;"), true)
	equal(t, strings.Contains(page.body, "<b>Evil"), false)
	back, q = s.answer(fields, "0")
	equal(t, back.Scheme+" "+q.Get("error")+" "+q.Get("state"), "myapp access_denied st-1")

	// the consent page in another language, from its language menu
	r = s.req("GET", "/ru"+s.ask(cid, verifier, "myapp://oauth"), nil, nil)
	equal(t, r.StatusCode, 200)
	equal(t, strings.Contains(r.body, `<html lang="ru"`), true)
}

func TestMCPAuthorWithoutAccounts(t *testing.T) {
	srv := newSite(t)
	r := do(t, noRedirects, "POST", srv.URL+"/mcp/author", strings.NewReader(whoami), jsonHeader)
	equal(t, fmt.Sprint(r.StatusCode, " ", r.body), `404 {"error": "signing in is not open on this server yet"}`)
	equal(t, do(t, noRedirects, "GET", srv.URL+"/.well-known/oauth-authorization-server", nil, nil).StatusCode, 404)
}
