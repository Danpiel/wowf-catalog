// Package portal is accounts, uploads and moderation: Battle.net sign-in, the pages /account, /upload and /admin,
// the JSON API under /api/v1/, the uploaded zips under /files/, and the MCP tools that change things.
//
// Who may do what:
//   - anyone: read the catalog, download published addons;
//   - a signed-in author (a session cookie; an MCP client signed in with OAuth, oauth.go, sending "Authorization:
//     Bearer fao_..."; or an API key as "Authorization: Bearer fa_..."): upload addons, edit their own addons'
//     texts and logo, make and revoke their keys, disconnect their clients;
//   - the site owner (WOWF_OWNERS names their BattleTag or Battle.net account number): their uploads publish at
//     once; they approve, reject, take down and put back addons, hide versions and block authors.
//
// An addon's first version from another author waits in the review queue; once the site owner approves the addon,
// its next versions go out at once. The addons of catalog.json are the site owner's, and the owner's account is
// their author (Portal.ClaimCatalog); their pages follow their GitHub repositories.
//
// Settings come from the environment: WOWF_DATA (the folder for the database and the zips; without it uploads and
// accounts are off), WOWF_BNET_CLIENT_ID and WOWF_BNET_CLIENT_SECRET (a Battle.net OAuth client), WOWF_OWNERS,
// WOWF_PUBLIC_URL (the site's address, default the site url in catalog.json) and, for local tests only,
// WOWF_DEV_LOGIN=1 (signing in without Battle.net, from this computer only).
package portal

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/mcp"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
)

const (
	MaxForm      = 1 << 20
	MaxMultipart = uploads.MaxZip + 1<<20 // a form with the zip and the other fields
	SessionDays  = 30
	PendingLimit = 3  // an author's addons waiting for review at a time
	DailyUploads = 30 // an author's uploads in 24 hours (the site owner has no limit)
)

// Config is the settings, from the environment (the pod's Deployment and Secret).
type Config struct {
	Data                   string
	ClientID, ClientSecret string
	OAuth                  string // Battle.net's OAuth server
	Owners                 map[string]bool
	PublicURL              string
	DevLogin               bool
	Secure                 bool
	Origin                 string
	SessionCookie          string
	OAuthCookie            string
	Site                   catalog.Site // (for the pages before the first snapshot)
}

// ConfigFromEnv reads the settings with getenv; siteURL is the default public address.
func ConfigFromEnv(getenv func(string) string, siteURL string) *Config {
	c := &Config{
		Data:         getenv("WOWF_DATA"),
		ClientID:     getenv("WOWF_BNET_CLIENT_ID"),
		ClientSecret: getenv("WOWF_BNET_CLIENT_SECRET"),
		OAuth:        strings.TrimRight(or(getenv("WOWF_BNET_OAUTH"), "https://oauth.battle.net"), "/"),
		Owners:       map[string]bool{},
		PublicURL:    strings.TrimRight(or(getenv("WOWF_PUBLIC_URL"), siteURL), "/"),
		DevLogin:     getenv("WOWF_DEV_LOGIN") == "1",
	}
	for _, o := range strings.Split(getenv("WOWF_OWNERS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.Owners[strings.ToLower(o)] = true
		}
	}
	c.Secure = strings.HasPrefix(c.PublicURL, "https://")
	if u, err := url.Parse(c.PublicURL); err == nil && u.Host != "" {
		c.Origin = u.Scheme + "://" + u.Host
	}
	// (__Host- cookies only go back to this host, over HTTPS, for the whole site)
	prefix := ""
	if c.Secure {
		prefix = "__Host-"
	}
	c.SessionCookie = prefix + "fa_session"
	c.OAuthCookie = prefix + "fa_oauth"
	return c
}

func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// Store is what the portal needs of the server's snapshot store.
type Store interface {
	Snapshot() *catalog.Snapshot
	Rebuild()
}

// Portal is the accounts, uploads and moderation of one server process.
type Portal struct {
	Cfg        *Config
	DB         *db.DB
	files      string
	incoming   string
	store      Store
	entries    []db.Entry      // the addons of catalog.json
	ownerNames map[string]bool // their names, lowercased
	mu         sync.Mutex      // (moving a zip into place and recording it)
	genMu      sync.Mutex
	generation int64
	// HTTP is the client that talks to Battle.net (tests replace it).
	HTTP *http.Client
}

// New opens the portal's database and folders. entries are the addons of catalog.json, which belong to the site
// owner.
func New(cfg *Config, store Store, entries []db.Entry) (*Portal, error) {
	d, err := db.Open(filepath.Join(cfg.Data, "wowf.sqlite3"))
	if err != nil {
		return nil, err
	}
	p := &Portal{Cfg: cfg, DB: d, files: filepath.Join(cfg.Data, "files"), incoming: filepath.Join(cfg.Data, "incoming"),
		store: store, ownerNames: map[string]bool{}, HTTP: &http.Client{Timeout: 15 * time.Second}}
	for _, dir := range []string{p.files, p.incoming} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			d.Close()
			return nil, err
		}
	}
	for _, e := range entries {
		if e.Kind == "" {
			e.Kind = "addon"
		}
		p.entries = append(p.entries, e)
		p.ownerNames[strings.ToLower(e.Name)] = true
	}
	p.generation, _ = d.Generation()
	p.cleanIncoming(time.Hour)
	if _, err := p.ClaimCatalog(nil); err != nil {
		d.Close()
		return nil, err
	}
	return p, nil
}

// Close closes the database.
func (p *Portal) Close() error { return p.DB.Close() }

func (p *Portal) redirectURI() string { return p.Cfg.PublicURL + "/auth/battlenet/callback" }

func (p *Portal) loginOpen() bool {
	return (p.Cfg.ClientID != "" && p.Cfg.ClientSecret != "") || p.Cfg.DevLogin
}

func (p *Portal) cleanIncoming(age time.Duration) {
	entries, err := os.ReadDir(p.incoming)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > age {
			os.Remove(filepath.Join(p.incoming, e.Name()))
		}
	}
}

// ------------------------------------------------------------------ the catalog's snapshot

// Merge is the GitHub snapshot with the published uploads in it (the Store calls this).
func (p *Portal) Merge(base *catalog.Snapshot) (*catalog.Snapshot, error) {
	if base == nil {
		return nil, nil
	}
	published, err := p.DB.Published()
	if err != nil {
		return nil, err
	}
	records := make([]*catalog.Addon, len(published))
	for i, pub := range published {
		records[i] = uploads.Record(pub.Addon, pub.Version, p.Cfg.PublicURL)
	}
	return uploads.Merge(base, records), nil
}

func (p *Portal) changed() {
	g, _ := p.DB.Generation()
	p.genMu.Lock()
	p.generation = g
	p.genMu.Unlock()
	if p.store != nil {
		p.store.Rebuild()
	}
}

// Watch makes the pages again when another server process changed the catalog (a code switch runs two), until ctx
// ends.
func (p *Portal) Watch(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		g, err := p.DB.Generation()
		if err != nil {
			log.Printf("wowf: watch failed: %v", err) // (a busy database must not stop the watch)
			continue
		}
		p.genMu.Lock()
		moved := g != p.generation
		p.generation = g
		p.genMu.Unlock()
		if moved && p.store != nil {
			p.store.Rebuild()
		}
		if time.Since(last) > 10*time.Minute {
			last = time.Now()
			p.cleanIncoming(time.Hour)
		}
	}
}

// ------------------------------------------------------------------ who is asking

// viewer is the user and CSRF token of the session cookie, or nil.
func (p *Portal) viewer(r *http.Request) (*db.User, string) {
	u, csrf, err := p.DB.Session(cookie(r, p.Cfg.SessionCookie))
	if err != nil {
		log.Printf("wowf: session: %v", err)
		return nil, ""
	}
	return u, csrf
}

// Bearer is the user of an "Authorization: Bearer" header with an API key or an OAuth access token (nil when it is
// wrong, revoked or expired) and whether there was one.
func (p *Portal) Bearer(r *http.Request) (*db.User, bool) {
	auth := r.Header.Get("Authorization")
	if len(auth) < 7 || !strings.EqualFold(auth[:7], "bearer ") {
		return nil, false
	}
	token := strings.TrimSpace(auth[7:])
	var u *db.User
	var err error
	if strings.HasPrefix(token, "fao_") {
		u, err = p.DB.GrantUser(token)
	} else {
		u, err = p.DB.TokenUser(token)
	}
	if err != nil {
		log.Printf("wowf: API key: %v", err)
	}
	return u, true
}

func (p *Portal) sameOrigin(r *http.Request) bool {
	origin, ok := r.Header["Origin"]
	return !ok || (len(origin) > 0 && origin[0] == p.Cfg.Origin)
}

func (p *Portal) checkCSRF(r *http.Request, csrf, sent string) error {
	if csrf == "" || sent == "" || subtle.ConstantTimeCompare([]byte(csrf), []byte(sent)) != 1 || !p.sameOrigin(r) {
		return fail(403, "csrf")
	}
	return nil
}

func (p *Portal) apiUser(r *http.Request, unsafe bool) (*db.User, error) {
	user, byKey := p.Bearer(r)
	if byKey {
		if user == nil {
			return nil, fail(401, "the API key is wrong or was revoked")
		}
		return user, nil
	}
	user, csrf := p.viewer(r)
	if user == nil {
		return nil, fail(401, "sign in at %s/account, create an API key there and send it as the header "+
			"Authorization: Bearer <key>", p.Cfg.PublicURL)
	}
	if unsafe {
		if err := p.checkCSRF(r, csrf, r.Header.Get("X-CSRF-Token")); err != nil {
			return nil, err
		}
	}
	return user, nil
}

func (p *Portal) IsOwner(bnetID, battletag string) bool {
	return p.Cfg.Owners[strings.ToLower(bnetID)] || p.Cfg.Owners[strings.ToLower(battletag)]
}

// ClaimCatalog makes the site owner (user, or the first owner account that has signed in) the author of the
// catalog.json addons that have no record yet (db.Claim). Runs at start and at each sign-in of the owner.
func (p *Portal) ClaimCatalog(user *db.User) ([]string, error) {
	if user == nil {
		owners, err := p.DB.Owners()
		if err != nil {
			return nil, err
		}
		for _, u := range owners {
			if p.IsOwner(u.BnetID, u.BattleTag) {
				user = u
				break
			}
		}
	}
	if user == nil || user.Role != "owner" || len(p.entries) == 0 {
		return nil, nil
	}
	return p.DB.Claim(user.ID, p.entries)
}

// catalogEntry is an addon's record in the catalog as it is shown now (nil when it is not in the catalog).
func (p *Portal) catalogEntry(name string) *catalog.Addon {
	if p.store == nil {
		return nil
	}
	snap := p.store.Snapshot()
	if snap == nil {
		return nil
	}
	for _, a := range snap.Addons {
		if strings.EqualFold(a.Name, name) {
			return a
		}
	}
	return nil
}

func (p *Portal) githubTracked(name string) bool { return p.ownerNames[strings.ToLower(name)] }

// ------------------------------------------------------------------ routing

// Dispatch answers the portal's requests; false for a path that is not the portal's. path has no language prefix;
// lang is the page's language.
func (p *Portal) Dispatch(w http.ResponseWriter, r *http.Request, path, lang string) bool {
	m := r.Method
	get := m == "GET" || m == "HEAD"
	var err error
	switch {
	case strings.HasPrefix(path, "/api/v1/") || path == "/api/v1":
		err = p.api(w, r)
	case strings.HasPrefix(path, "/auth/"):
		err = p.auth(w, r, path)
	case strings.HasPrefix(path, "/oauth/") || strings.HasPrefix(path, "/.well-known/"):
		err = p.oauth(w, r, path, lang)
	case strings.HasPrefix(path, "/files/") && get:
		err = p.serveFile(w, r, path)
	case (path == "/account" || path == "/upload" || path == "/admin") && get:
		user, csrf := p.viewer(r)
		err = p.page(w, r, path, lang, user, csrf, pageExtra{})
	case m == "POST" && (path == "/account/token" || path == "/account/token/revoke" ||
		path == "/account/grant/revoke" || path == "/account/addon" || path == "/upload" || path == "/admin/action"):
		err = p.form(w, r, path)
	default:
		return false
	}
	if err != nil {
		p.answerError(w, r, path, err)
	}
	return true
}

func (p *Portal) answerError(w http.ResponseWriter, r *http.Request, path string, err error) {
	he := asHTTPError(err)
	if he.Status >= 500 {
		log.Printf("wowf: %s %s: %v", r.Method, path, err)
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Connection", "close") // (the body may be unread)
	}
	if strings.HasPrefix(path, "/api/v1") {
		jsonAnswer(w, r, he.Status, obj("error", he.Msg))
		return
	}
	textAnswer(w, r, he.Status, he.Msg+"\n")
}

// ------------------------------------------------------------------ MCP

// MCP is the MCP server for a request to path (/mcp or /mcp/author): the write tools with the caller's account.
// nil when it answered already: /mcp/author without a working token, and an expired or revoked OAuth token on
// /mcp, get a 401 that sends the client to sign in (OAuth).
func (p *Portal) MCP(w http.ResponseWriter, r *http.Request, path string, snap *catalog.Snapshot) *mcp.Server {
	user, keyGiven := p.Bearer(r)
	auth := r.Header.Get("Authorization")
	oauthToken := len(auth) > 7 && strings.HasPrefix(strings.TrimSpace(auth[7:]), "fao_")
	if user == nil && (path == "/mcp/author" || (keyGiven && oauthToken)) {
		p.unauthorized(w, r, path, keyGiven)
		return nil
	}
	srv := &mcp.Server{Snap: snap, Writer: p, KeyGiven: keyGiven}
	if user != nil {
		srv.User = user
	}
	return srv
}
