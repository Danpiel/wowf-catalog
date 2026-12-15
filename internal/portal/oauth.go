package portal

// Signing in MCP clients (Claude Code and other AI assistants) with OAuth 2.1, the way the MCP specification asks
// for it (2025-06-18, 2025-11-25), instead of an API key: an author adds https://<site>/mcp/author to the
// assistant, the assistant opens this site in the browser, the author signs in with Battle.net and allows it, and
// from then on the assistant renews its access by itself.
//
//   - /mcp/author answers 401 with "WWW-Authenticate: Bearer resource_metadata=..." until the client sends a
//     token; /mcp stays open for reading (and takes the same tokens).
//   - /.well-known/oauth-protected-resource[/mcp[/author]] (RFC 9728) names this site as the authorization server,
//     and /.well-known/oauth-authorization-server (RFC 8414) lists the endpoints below.
//   - POST /oauth/register (RFC 7591): any client registers itself. Clients are public (no secret), so PKCE with
//     S256 is required. They may come back to https addresses, to http://localhost or 127.0.0.1 on any port
//     (RFC 8252 7.3) or to an app's own scheme (RFC 8252 7.1).
//   - GET /oauth/authorize signs in with Battle.net when needed (the session cookie of the site), then asks the
//     author to allow the client by name, showing where the browser goes next; POST /oauth/authorize is the answer
//     (with the session's CSRF token).
//   - POST /oauth/token: authorization_code (with the PKCE verifier) and refresh_token. An access token (fao_)
//     works for an hour, a refresh token (far_) once: each refresh gives the next pair (db.RefreshGrant), so a
//     client in use stays signed in, and a copied refresh token is noticed.
//   - POST /oauth/revoke (RFC 7009) ends the sign-in a token belongs to.
//
// The signed-in clients are on /account, where the author disconnects them.

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/httpx"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

var (
	oauthParams   = []string{"response_type", "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "state", "resource", "scope"}
	loopback      = []string{"localhost", "127.0.0.1", "::1"}
	notAppSchemes = map[string]bool{"http": true, "https": true, "javascript": true, "data": true, "file": true,
		"vbscript": true, "blob": true, "about": true, "ftp": true, "ws": true, "wss": true}
	verifierRe  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
	challengeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43,128}$`)
	httpsHostRe = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*$`)
	appSchemeRe = regexp.MustCompile(`^[a-z][a-z0-9+.-]{1,60}$`)
	controlRe   = regexp.MustCompile(`[\x00-\x1f\x7f]+`)
)

// MaxOAuthBody is the largest registration, token or revocation request.
const MaxOAuthBody = 64 << 10

// ------------------------------------------------------------------ addresses a client comes back to

// splitURL is Python's urllib.parse.urlsplit (scheme, netloc, path, query; the callers refuse fragments); ok false
// where urlsplit raises ValueError (a broken [IPv6] host).
func splitURL(uri string) (scheme, netloc, path, rawQuery string, ok bool) {
	if i := strings.IndexByte(uri, ':'); i > 0 && isASCIILetter(uri[0]) &&
		strings.Trim(uri[:i], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+-.") == "" {
		scheme, uri = strings.ToLower(uri[:i]), uri[i+1:]
	}
	if strings.HasPrefix(uri, "//") {
		rest := uri[2:]
		end := strings.IndexAny(rest, "/?#")
		if end < 0 {
			end = len(rest)
		}
		netloc, uri = rest[:end], rest[end:]
		open, closed := strings.Contains(netloc, "["), strings.Contains(netloc, "]")
		if open != closed {
			return "", "", "", "", false
		}
		if open && !bracketedOK(netloc) {
			return "", "", "", "", false
		}
	}
	path, rawQuery, _ = strings.Cut(uri, "?")
	return scheme, netloc, path, rawQuery, true
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// bracketedOK is urlsplit's check of a netloc with an [IPv6] host.
func bracketedOK(netloc string) bool {
	hostPort := netloc[strings.LastIndexByte(netloc, '@')+1:]
	before, bracketed, found := strings.Cut(hostPort, "[")
	if !found {
		return true
	}
	if before != "" {
		return false
	}
	host, port, _ := strings.Cut(bracketed, "]")
	if port != "" && !strings.HasPrefix(port, ":") {
		return false
	}
	if strings.HasPrefix(host, "v") {
		return regexp.MustCompile(`^v[a-fA-F0-9]+\..+$`).MatchString(host)
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Is6()
}

// hostInfo is urlsplit's hostname (lowercased, "" for none), port (-1 for none) and whether the netloc has a user
// name; ok false where Python raises ValueError (a port that is not a number from 0 to 65535).
func hostInfo(netloc string) (host string, port int, user bool, ok bool) {
	at := strings.LastIndexByte(netloc, '@')
	user = at >= 0
	info := netloc[at+1:]
	var portText string
	if _, bracketed, found := strings.Cut(info, "["); found {
		var rest string
		host, rest, _ = strings.Cut(bracketed, "]")
		_, portText, _ = strings.Cut(rest, ":")
	} else {
		host, portText, _ = strings.Cut(info, ":")
	}
	if name, zone, found := strings.Cut(host, "%"); found {
		host = strings.ToLower(name) + "%" + zone
	} else {
		host = strings.ToLower(host)
	}
	if portText == "" {
		return host, -1, user, true
	}
	n, err := strconv.Atoi(portText)
	if err != nil || strings.Trim(portText, "0123456789") != "" || n < 0 || n > 65535 {
		return "", 0, false, false
	}
	return host, n, user, true
}

// redirectParts is the scheme, host and port (-1 for none) of an address a client may come back to; ok false for
// another: https with a plain host name, http on this computer, or an app's own scheme (host "", port -1). No user
// name, fragment, spaces or control characters.
func redirectParts(uri string) (scheme, host string, port int, ok bool) {
	if uri == "" || len([]rune(uri)) > 500 || strings.ContainsAny(uri, "#\\") {
		return "", "", 0, false
	}
	for _, r := range uri {
		if r <= 32 || r == 127 {
			return "", "", 0, false
		}
	}
	scheme, netloc, _, _, ok := splitURL(uri)
	if !ok {
		return "", "", 0, false
	}
	host, port, user, ok := hostInfo(netloc)
	if !ok {
		return "", "", 0, false
	}
	if scheme == "http" || scheme == "https" {
		if user || host == "" {
			return "", "", 0, false
		}
		if scheme == "http" && !slices.Contains(loopback, host) {
			return "", "", 0, false
		}
		if scheme == "https" && !httpsHostRe.MatchString(host) {
			return "", "", 0, false
		}
		return scheme, host, port, true
	}
	if appSchemeRe.MatchString(scheme) && !notAppSchemes[scheme] && len(uri) > len(scheme)+1 {
		return scheme, "", -1, true
	}
	return "", "", 0, false
}

// RedirectOK reports whether a client may register uri as an address to come back to.
func RedirectOK(uri string) bool {
	_, _, _, ok := redirectParts(uri)
	return ok
}

// RedirectMatches reports whether given is the registered address; one on this computer may come back on another
// port (RFC 8252 7.3: the client listens on whichever port is free).
func RedirectMatches(registered, given string) bool {
	if registered == given {
		return true
	}
	sa, ha, _, okA := redirectParts(registered)
	sb, hb, _, okB := redirectParts(given)
	if !okA || !okB || sa != "http" || sb != "http" || ha != hb {
		return false
	}
	_, _, pa, qa, _ := splitURL(registered)
	_, _, pb, qb, _ := splitURL(given)
	return or(pa, "/") == or(pb, "/") && qa == qb
}

// FormTarget is the CSP source of the address the consent form's answer is sent on to (the browser checks
// form-action on the redirect too).
func FormTarget(uri string) string {
	scheme, host, port, _ := redirectParts(uri)
	if host == "" {
		return scheme + ":"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port > 0 {
		return fmt.Sprintf("%s://%s:%d", scheme, host, port)
	}
	return scheme + "://" + host
}

// S256 is the PKCE code_challenge of a verifier: SHA-256, base64url without padding.
func S256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ValidChallenge reports whether s has the form of a PKCE S256 code_challenge.
func ValidChallenge(s string) bool { return challengeRe.MatchString(s) }

func cleanName(value any) string {
	s, _ := value.(string)
	name := db.Cut(strings.TrimSpace(controlRe.ReplaceAllString(s, " ")), 80)
	return or(name, "MCP client")
}

// ------------------------------------------------------------------ metadata

func (p *Portal) issuer() string { return p.Cfg.PublicURL }

func (p *Portal) serverMetadata() pyjson.Obj {
	u := p.issuer()
	return obj("issuer", u, "authorization_endpoint", u+"/oauth/authorize", "token_endpoint", u+"/oauth/token",
		"registration_endpoint", u+"/oauth/register", "revocation_endpoint", u+"/oauth/revoke",
		"response_types_supported", []any{"code"}, "response_modes_supported", []any{"query"},
		"grant_types_supported", []any{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported", []any{"S256"}, "token_endpoint_auth_methods_supported", []any{"none"},
		"revocation_endpoint_auth_methods_supported", []any{"none"},
		"authorization_response_iss_parameter_supported", true, "service_documentation", u+"/ai")
}

func (p *Portal) resourceMetadata(path string) pyjson.Obj {
	return obj("resource", p.issuer()+or(path, "/mcp/author"), "authorization_servers", []any{p.issuer()},
		"bearer_methods_supported", []any{"header"}, "resource_name", "Forever Addons",
		"resource_documentation", p.issuer()+"/ai")
}

// unauthorized is the 401 of an MCP endpoint for a request without a working token: it points the client to the
// sign-in.
func (p *Portal) unauthorized(w http.ResponseWriter, r *http.Request, path string, tokenGiven bool) {
	value := fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource%s"`, p.issuer(), path)
	var data pyjson.Obj
	if tokenGiven {
		value += `, error="invalid_token", error_description="The access token is expired or revoked"`
		data = obj("error", "invalid_token", "error_description", "the access token is expired or revoked")
	} else {
		data = obj("error", "unauthorized", "error_description", "sign in: this MCP server uses OAuth (your "+
			"assistant opens the site to sign in with Battle.net)")
	}
	httpx.Text(w, r, 401, pyjson.Dumps(data), "application/json", http.Header{"WWW-Authenticate": {value},
		"Access-Control-Expose-Headers": {"WWW-Authenticate, Mcp-Session-Id"}}, "no-store")
}

// ------------------------------------------------------------------ routing

func (p *Portal) oauth(w http.ResponseWriter, r *http.Request, path, lang string) error {
	m := r.Method
	if strings.HasPrefix(path, "/.well-known/") {
		if m != "GET" && m != "HEAD" {
			return fail(405, "GET only")
		}
		if path == "/.well-known/oauth-authorization-server" {
			p.metadata(w, r, p.serverMetadata())
			return nil
		}
		for _, suffix := range []string{"", "/mcp", "/mcp/author"} {
			if path == "/.well-known/oauth-protected-resource"+suffix {
				p.metadata(w, r, p.resourceMetadata(suffix))
				return nil
			}
		}
		return fail(404, "Not found")
	}
	switch {
	case path == "/oauth/authorize" && (m == "GET" || m == "HEAD" || m == "POST"):
		return p.authorize(w, r, lang)
	case path == "/oauth/register" && m == "POST":
		p.register(w, r)
		return nil
	case path == "/oauth/token" && m == "POST":
		p.token(w, r)
		return nil
	case path == "/oauth/revoke" && m == "POST":
		p.revoke(w, r)
		return nil
	}
	return fail(404, "Not found")
}

func (p *Portal) metadata(w http.ResponseWriter, r *http.Request, data pyjson.Obj) {
	httpx.Text(w, r, 200, pyjson.DumpsIndent(data, 1), "application/json; charset=utf-8", nil, "public, max-age=600")
}

func (p *Portal) oauthAnswer(w http.ResponseWriter, r *http.Request, status int, data any) {
	httpx.Text(w, r, status, pyjson.Dumps(data), "application/json; charset=utf-8",
		http.Header{"Pragma": {"no-cache"}}, "no-store")
}

func (p *Portal) oauthError(w http.ResponseWriter, r *http.Request, status int, code, description string) {
	p.oauthAnswer(w, r, status, obj("error", code, "error_description", description))
}

// oauthFields are a token or revocation request's fields: a form (as OAuth has it), or JSON from a lenient
// client.
func (p *Portal) oauthFields(r *http.Request) (map[string]string, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		body, err := readBody(r, MaxOAuthBody)
		if err != nil {
			return nil, err
		}
		if len(body) == 0 {
			body = []byte("{}")
		}
		var data any
		if json.Unmarshal(body, &data) != nil {
			return nil, fail(400, "the body is not JSON")
		}
		m, ok := data.(map[string]any)
		if !ok {
			return nil, fail(400, "the body must be an object")
		}
		out := map[string]string{}
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
		return out, nil
	}
	fields, _, err := parseForm(r, MaxOAuthBody)
	return fields, err
}

// ------------------------------------------------------------------ registration

func (p *Portal) register(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r, MaxOAuthBody)
	if err != nil {
		he := asHTTPError(err)
		p.oauthError(w, r, he.Status, "invalid_client_metadata", he.Msg)
		return
	}
	if len(body) == 0 {
		body = []byte("{}")
	}
	var raw any
	if json.Unmarshal(body, &raw) != nil {
		p.oauthError(w, r, 400, "invalid_client_metadata", "the body must be JSON")
		return
	}
	data, isObj := raw.(map[string]any)
	if !isObj {
		p.oauthError(w, r, 400, "invalid_client_metadata", "the body must be a JSON object")
		return
	}
	list, isList := data["redirect_uris"].([]any)
	uris := make([]string, 0, len(list))
	for _, u := range list {
		if s, isStr := u.(string); isStr && RedirectOK(s) {
			uris = append(uris, s)
		}
	}
	if !isList || len(list) < 1 || len(list) > 10 || len(uris) != len(list) {
		p.oauthError(w, r, 400, "invalid_redirect_uri", "redirect_uris: https addresses, http://localhost or "+
			"http://127.0.0.1 (any port), or an app's own scheme; without a fragment")
		return
	}
	name := cleanName(data["client_name"])
	cid, err := p.DB.RegisterClient(name, uris)
	if db.IsKind(err, db.Limit) {
		p.oauthError(w, r, 503, "temporarily_unavailable", "too many clients are registered; try again later")
		return
	} else if err != nil {
		p.answerError(w, r, "/oauth/register", err)
		return
	}
	// (every client is public: whatever token_endpoint_auth_method it asked for, it gets "none")
	echo := make([]any, len(uris))
	for i, u := range uris {
		echo[i] = u
	}
	p.oauthAnswer(w, r, 201, obj("client_id", cid, "client_id_issued_at", time.Now().Unix(), "client_name", name,
		"redirect_uris", echo, "grant_types", []any{"authorization_code", "refresh_token"},
		"response_types", []any{"code"}, "token_endpoint_auth_method", "none"))
}

// ------------------------------------------------------------------ the author allows the client

func (p *Portal) authorize(w http.ResponseWriter, r *http.Request, lang string) error {
	post := r.Method == "POST"
	var params map[string]string
	if post {
		fields, _, err := parseForm(r, MaxForm)
		if err != nil {
			return err
		}
		params = fields
		lang = formLang(params["lang"])
	} else {
		params = query(r)
		if strings.HasPrefix(r.URL.Path, "/oauth/") { // (no language prefix: the visitor's language)
			lang = p.wantedLang(r)
		}
	}
	client, err := p.DB.Client(params["client_id"])
	if err != nil {
		return err
	}
	if client == nil {
		p.oauthProblem(w, r, lang, "oauth_unknown_client", 400)
		return nil
	}
	redirectURI := params["redirect_uri"]
	if redirectURI == "" && len(client.RedirectURIs) == 1 {
		redirectURI = client.RedirectURIs[0]
	}
	if !RedirectOK(redirectURI) || !slices.ContainsFunc(client.RedirectURIs, func(reg string) bool {
		return RedirectMatches(reg, redirectURI)
	}) {
		p.oauthProblem(w, r, lang, "oauth_bad_redirect", 400)
		return nil
	}
	// From here on, a problem goes back to the client.
	state, status := params["state"], 302
	if post {
		status = 303
	}
	if params["response_type"] != "code" {
		p.back(w, r, redirectURI, state, status, "error", "unsupported_response_type",
			"error_description", "only response_type=code")
		return nil
	}
	challenge := params["code_challenge"]
	if params["code_challenge_method"] != "S256" || !challengeRe.MatchString(challenge) {
		p.back(w, r, redirectURI, state, status, "error", "invalid_request",
			"error_description", "PKCE is required: code_challenge with code_challenge_method=S256")
		return nil
	}
	resource := strings.TrimRight(params["resource"], "/")
	if resource != "" && resource != p.issuer()+"/mcp" && resource != p.issuer()+"/mcp/author" {
		p.back(w, r, redirectURI, state, status, "error", "invalid_target",
			"error_description", "resource is "+p.issuer()+"/mcp/author")
		return nil
	}
	if !p.loginOpen() {
		p.back(w, r, redirectURI, state, status, "error", "temporarily_unavailable",
			"error_description", "signing in is not open on this server yet")
		return nil
	}
	user, csrf := p.viewer(r)
	if user == nil {
		// Sign in with Battle.net first, then back here (the request is in the path the sign-in returns to).
		var kv []string
		for _, k := range oauthParams {
			if params[k] != "" {
				kv = append(kv, k, params[k])
			}
		}
		next := "/oauth/authorize?" + formEncode(kv...)
		redirect(w, r, status, "/auth/battlenet/login?next="+site.Quote(next, ""))
		return nil
	}
	if !post {
		p.consent(w, r, lang, user, csrf, client, redirectURI, params)
		return nil
	}
	if p.checkCSRF(r, csrf, params["csrf"]) != nil {
		p.oauthProblem(w, r, lang, "error_csrf", 403)
		return nil
	}
	if params["allow"] != "1" {
		p.back(w, r, redirectURI, state, 303, "error", "access_denied",
			"error_description", "the author did not allow it")
		return nil
	}
	code, err := p.DB.NewCode(user.ID, client.ID, redirectURI, challenge, resource)
	if err != nil {
		return err
	}
	p.back(w, r, redirectURI, state, 303, "code", code)
	return nil
}

// back sends the browser back to the client with its answer (code=... or error=...), state and iss (RFC 9207).
func (p *Portal) back(w http.ResponseWriter, r *http.Request, redirectURI, state string, status int, answer ...string) {
	if state != "" {
		answer = append(answer, "state", state)
	}
	answer = append(answer, "iss", p.issuer())
	sep := "?"
	if strings.Contains(redirectURI, "?") {
		sep = "&"
	}
	redirect(w, r, status, redirectURI+sep+formEncode(answer...))
}

func (p *Portal) consent(w http.ResponseWriter, r *http.Request, lang string, user *db.User, csrf string,
	client *db.Client, redirectURI string, params map[string]string) {
	app := client.Name
	scheme, host, _, _ := redirectParts(redirectURI)
	where := texts.PT(lang, "oauth_back_local")
	if scheme == "https" {
		where = texts.PT(lang, "oauth_back", "where", host)
	}
	// the request's fields in their order, the address it comes back to among them
	var kv []string
	hasRedirect := false
	for _, k := range oauthParams {
		if k == "redirect_uri" && params[k] != "" {
			kv, hasRedirect = append(kv, k, redirectURI), true
		} else if params[k] != "" {
			kv = append(kv, k, params[k])
		}
	}
	if !hasRedirect {
		kv = append(kv, "redirect_uri", redirectURI)
	}
	var hidden strings.Builder
	for i := 0; i < len(kv); i += 2 {
		fmt.Fprintf(&hidden, `<input type="hidden" name="%s" value="%s">`, kv[i], esc(kv[i+1]))
	}
	fmt.Fprintf(&hidden, `<input type="hidden" name="csrf" value="%s"><input type="hidden" name="lang" value="%s">`,
		esc(csrf), esc(lang))
	owner := ""
	if user.Role == "owner" {
		owner = "<p>" + esc(texts.PT(lang, "oauth_owner")) + "</p>"
	}
	body := fmt.Sprintf(`<section class="portal narrow consent"><h1>%s</h1><p class="who">%s</p><p class="lead">%s</p>%s`+
		`<p>%s</p><p class="small muted">%s</p><form method="post" action="/oauth/authorize" class="answer">%s`+
		`<button class="btn primary" type="submit" name="allow" value="1">%s</button>`+
		`<button class="btn ghost" type="submit" name="allow" value="0">%s</button></form></section>`,
		esc(texts.PT(lang, "oauth_title", "app", app)), esc(texts.PT(lang, "signed_in_as", "tag", user.BattleTag)),
		esc(texts.PT(lang, "oauth_lead", "app", app, "tag", user.BattleTag)), owner, esc(texts.PT(lang, "oauth_renew")),
		esc(where), hidden.String(), esc(texts.PT(lang, "oauth_allow")), esc(texts.PT(lang, "oauth_deny")))
	csp := strings.Replace(httpx.CSP, "form-action 'self'", "form-action 'self' "+FormTarget(redirectURI), 1)
	page := "/oauth/authorize?" + formEncode(kv...)
	p.render(w, r, lang, page, texts.PT(lang, "oauth_title", "app", app), body, 200,
		http.Header{"Content-Security-Policy": {csp}})
}

func (p *Portal) oauthProblem(w http.ResponseWriter, r *http.Request, lang, key string, status int) {
	body := fmt.Sprintf(`<section class="portal narrow"><h1>%s</h1><p class="flash bad">%s</p></section>`,
		esc(texts.PT(lang, "oauth_failed")), esc(texts.PT(lang, key)))
	p.render(w, r, lang, "/account", texts.PT(lang, "oauth_failed"), body, status, nil)
}

// ------------------------------------------------------------------ tokens

// clientID is the request's client_id: a field, or the user name of HTTP Basic (a client that sends its id that
// way, with no secret).
func clientID(r *http.Request, fields map[string]string) string {
	cid := fields["client_id"]
	auth := r.Header.Get("Authorization")
	if cid == "" && len(auth) >= 6 && strings.EqualFold(auth[:6], "basic ") {
		// (Python's b64decode drops what is not in the alphabet, then wants the padding right)
		clean := strings.Map(func(c rune) rune {
			if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=' {
				return c
			}
			return -1
		}, auth[6:])
		raw, err := base64.StdEncoding.DecodeString(clean)
		if err != nil || !utf8.Valid(raw) {
			return ""
		}
		user, _, _ := strings.Cut(string(raw), ":")
		if u, err := url.PathUnescape(user); err == nil {
			user = u
		}
		cid = user
	}
	return cid
}

func (p *Portal) token(w http.ResponseWriter, r *http.Request) {
	fields, err := p.oauthFields(r)
	if err != nil {
		he := asHTTPError(err)
		status := 400
		if he.Status == 413 {
			status = 413
		}
		p.oauthError(w, r, status, "invalid_request", he.Msg)
		return
	}
	client, err := p.DB.Client(clientID(r, fields))
	if err != nil {
		p.answerError(w, r, "/oauth/token", err)
		return
	}
	if client == nil {
		p.oauthError(w, r, 401, "invalid_client", "unknown client_id: register the client again")
		return
	}
	switch fields["grant_type"] {
	case "authorization_code":
		row, err := p.DB.TakeCode(fields["code"])
		if err != nil {
			p.answerError(w, r, "/oauth/token", err)
			return
		}
		if row == nil || row.ClientID != client.ID {
			p.oauthError(w, r, 400, "invalid_grant", "the code is unknown, used or expired")
			return
		}
		if fields["redirect_uri"] != "" && fields["redirect_uri"] != row.RedirectURI {
			p.oauthError(w, r, 400, "invalid_grant", "redirect_uri is not the one of the authorization request")
			return
		}
		verifier := fields["code_verifier"]
		if !verifierRe.MatchString(verifier) || subtle.ConstantTimeCompare([]byte(S256(verifier)), []byte(row.Challenge)) != 1 {
			p.oauthError(w, r, 400, "invalid_grant", "code_verifier does not match the code_challenge")
			return
		}
		user, err := p.DB.User(row.UserID)
		if err != nil {
			p.answerError(w, r, "/oauth/token", err)
			return
		}
		if user == nil || user.Blocked {
			p.oauthError(w, r, 400, "invalid_grant", "this account is blocked")
			return
		}
		tokens, err := p.DB.NewGrant(user.ID, client, row.Resource)
		if err != nil {
			p.answerError(w, r, "/oauth/token", err)
			return
		}
		p.oauthAnswer(w, r, 200, tokens)
	case "refresh_token":
		tokens, err := p.DB.RefreshGrant(fields["refresh_token"], client.ID)
		if db.IsKind(err, db.NotFound) {
			p.oauthError(w, r, 400, "invalid_grant", asHTTPError(err).Msg)
			return
		} else if err != nil {
			p.answerError(w, r, "/oauth/token", err)
			return
		}
		p.oauthAnswer(w, r, 200, tokens)
	default:
		p.oauthError(w, r, 400, "unsupported_grant_type", "grant_type is authorization_code or refresh_token")
	}
}

func (p *Portal) revoke(w http.ResponseWriter, r *http.Request) {
	fields, err := p.oauthFields(r)
	if err != nil {
		p.oauthError(w, r, 400, "invalid_request", asHTTPError(err).Msg)
		return
	}
	if _, err := p.DB.RevokeByToken(fields["token"], clientID(r, fields)); err != nil {
		p.answerError(w, r, "/oauth/revoke", err)
		return
	}
	p.oauthAnswer(w, r, 200, pyjson.Obj{})
}
