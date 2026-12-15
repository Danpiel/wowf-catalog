package tests

// Accounts, uploads and moderation (internal/portal, db, uploads), offline: every test works in a folder of its
// own, never in WOWF_DATA (the launcher runs these tests inside the live pod).

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/portal"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/server"
	"github.com/Danpiel/wowf-catalog/internal/texts"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
	"github.com/Danpiel/wowf-catalog/web"
)

type entry struct {
	path string
	data string
}

// makeZip is a zip's bytes from the files in order; links are paths stored as symbolic links.
func makeZip(files []entry, links ...string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range files {
		w, _ := z.CreateHeader(&zip.FileHeader{Name: f.path, Method: zip.Deflate})
		io.WriteString(w, f.data)
	}
	for _, path := range links {
		w, _ := z.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Store, CreatorVersion: 3<<8 | 20,
			ExternalAttrs: 0o120777 << 16})
		io.WriteString(w, "../../etc/passwd")
	}
	z.Close()
	return buf.Bytes()
}

func toc(name, version, iface, extra string) string {
	if version == "" {
		version = "1.0.0"
	}
	if iface == "" {
		iface = "16001"
	}
	return fmt.Sprintf("## Interface: %s\n## Title: |cFFE6B85C%s|r\n## Notes: Does things.\n## Notes-ruRU: Делает дела.\n"+
		"## Author: Someone\n## Version: %s\n%s\n%s.lua\n", iface, name, version, extra, name)
}

func addonZip(name, version string, more ...entry) []byte {
	files := []entry{{name + "/" + name + ".toc", toc(name, version, "", "")}, {name + "/" + name + ".lua", "print('hi')\n"}}
	return makeZip(append(files, more...))
}

func writeFile(t *testing.T, dir string, data []byte) string {
	t.Helper()
	b := make([]byte, 4)
	rand.Read(b)
	path := filepath.Join(dir, "u-"+hex.EncodeToString(b)+".zip")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// ---------------------------------------------------------------------- checking a zip

func inspect(t *testing.T, data []byte, name string) (*uploads.Info, string, error) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "out.zip")
	info, err := uploads.Inspect(writeFile(t, dir, data), out, name, "")
	return info, out, err
}

func refused(t *testing.T, data []byte, words, name string) {
	t.Helper()
	_, _, err := inspect(t, data, name)
	if err == nil || !uploads.IsError(err) {
		t.Errorf("%q: not refused (%v)", words, err)
		return
	}
	has(t, err.Error(), words)
}

func zipNames(t *testing.T, path string) []string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var out []string
	for _, f := range z.File {
		out = append(out, f.Name)
	}
	sort.Strings(out)
	return out
}

func TestInspectGoodZip(t *testing.T) {
	info, out, err := inspect(t, addonZip("MyAddon", "1.0.0", entry{"MyAddon/.git/config", "x"},
		entry{"__MACOSX/MyAddon/._a", "x"}, entry{"MyAddon/.DS_Store", "x"},
		entry{"MyAddon/media/icon.tga", strings.Repeat("\x00", 10)}), "")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, info.Name, "MyAddon")
	equal(t, info.Version, "1.0.0")
	equal(t, info.Title, "MyAddon")
	equal(t, pyjson.Dumps(info.Notes), `{"en": "Does things.", "ru": "Делает дела."}`)
	equal(t, strings.Join(info.Flavors, ","), "forever")
	equal(t, strings.Join(info.Folders, ","), "MyAddon")
	equal(t, strings.Join(zipNames(t, out), ","), "MyAddon/MyAddon.lua,MyAddon/MyAddon.toc,MyAddon/media/icon.tga")
	st, _ := os.Stat(out)
	equal(t, info.Size, st.Size())
}

func TestInspectWrappedAndFlavored(t *testing.T) {
	info, out, err := inspect(t, makeZip([]entry{{"MyAddon-1.2/MyAddon/MyAddon_Mainline.toc", toc("MyAddon", "v1.2", "110100", "")},
		{"MyAddon-1.2/MyAddon/MyAddon_Vanilla.toc", toc("MyAddon", "1.2", "16001", "")},
		{"MyAddon-1.2/MyAddon/core.lua", "x"}}), "")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, info.Name+" "+info.Version, "MyAddon 1.2")
	equal(t, strings.Join(info.Flavors, ","), "forever,retail")
	for _, n := range zipNames(t, out) {
		if !strings.HasPrefix(n, "MyAddon/") {
			t.Errorf("still wrapped: %s", n)
		}
	}
}

func TestInspectSeveralFolders(t *testing.T) {
	data := makeZip([]entry{{"DBM/DBM.toc", toc("DBM", "2.0", "", "")}, {"DBM-GUI/DBM-GUI.toc", toc("DBM-GUI", "2.0", "", "")},
		{"Other/Other.toc", toc("Other", "", "", "")}})
	refused(t, data, "several addon folders", "")
	info, _, err := inspect(t, data, "dbm-gui")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, info.Name, "DBM-GUI")
	info, _, err = inspect(t, makeZip([]entry{{"DBM/DBM.toc", toc("DBM", "2.0", "", "")}, {"DBM-GUI/DBM-GUI.toc", toc("DBM-GUI", "", "", "")}}), "")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, info.Name, "DBM")
}

func TestInspectRefusals(t *testing.T) {
	refused(t, []byte("not a zip"), "not a zip", "")
	refused(t, makeZip([]entry{{"../evil/evil.toc", toc("evil", "", "", "")}}), "outside", "")
	refused(t, makeZip([]entry{{"/abs/abs.toc", toc("abs", "", "", "")}}), "outside", "")
	refused(t, makeZip([]entry{{"C:/x/x.toc", toc("x", "", "", "")}}), "outside", "")
	refused(t, makeZip([]entry{{"MyAddon/MyAddon.toc", toc("MyAddon", "", "", "")}}, "MyAddon/link.lua"), "link", "")
	refused(t, addonZip("MyAddon", "", entry{"MyAddon/run.exe", "MZ"}), "can't be in an addon", "")
	refused(t, addonZip("MyAddon", "", entry{"MyAddon/x.dll", "MZ"}, entry{"MyAddon/x.bat", "x"}, entry{"MyAddon/x.ps1", "x"}), "x.dll", "")
	refused(t, makeZip([]entry{{"MyAddon.toc", toc("MyAddon", "", "", "")}, {"MyAddon.lua", "x"}}), "loose files", "")
	refused(t, makeZip([]entry{{"MyAddon/Other.toc", toc("Other", "", "", "")}}), "has no MyAddon.toc", "")
	refused(t, makeZip([]entry{{"MyAddon/MyAddon.toc", "## Title: x\n"}}), "no ## Version", "")
	refused(t, makeZip([]entry{{"MyAddon/MyAddon.toc", toc("MyAddon", "@project-version@", "", "")}}), "not a version", "")
	refused(t, makeZip([]entry{{"My Addon/My Addon.toc", toc("My Addon", "", "", "")}}), "can't be an addon folder", "")
	refused(t, makeZip([]entry{{"Foo.json/Foo.json.toc", toc("Foo.json", "", "", "")}}), "can't be an addon folder", "")
	refused(t, makeZip(nil), "empty", "")
	refused(t, addonZip("MyAddon", ""), "no folder Nope", "Nope")
}

func TestReleaseURLs(t *testing.T) {
	if err := uploads.CheckReleaseURL("https://github.com/Danpiel/dLootTable/releases/download/v1.0/dLootTable-v1.0.zip"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"http://github.com/a/b/releases/download/v1/x.zip", "https://evil.com/a/b/releases/download/v1/x.zip",
		"https://github.com/a/b/archive/main.zip", "https://github.com:8443/a/b/releases/download/v1/x.zip",
		"https://user@github.com/a/b/releases/download/v1/x.zip", "file:///etc/passwd"} {
		if err := uploads.CheckReleaseURL(bad); !uploads.IsError(err) {
			t.Errorf("taken: %s", bad)
		}
	}
}

// ---------------------------------------------------------------------- moderation

type fakeStore struct {
	mu      sync.Mutex
	rebuilt int
	snap    *catalog.Snapshot // (nil: the catalog is starting)
}

func (s *fakeStore) Snapshot() *catalog.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

func (s *fakeStore) set(snap *catalog.Snapshot) {
	s.mu.Lock()
	s.snap = snap
	s.mu.Unlock()
}
func (s *fakeStore) Rebuild() {
	s.mu.Lock()
	s.rebuilt++
	s.mu.Unlock()
}

type mod struct {
	t                    *testing.T
	dir                  string
	p                    *portal.Portal
	store                *fakeStore
	owner, author, other *db.User
}

func newMod(t *testing.T) *mod {
	dir := t.TempDir()
	env := map[string]string{"WOWF_DATA": filepath.Join(dir, "data"), "WOWF_OWNERS": "Boss#1111"}
	store := &fakeStore{}
	p, err := portal.New(portal.ConfigFromEnv(func(k string) string { return env[k] }, "https://example.test"), store,
		[]db.Entry{{Name: "dMouseOverCasts"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	m := &mod{t: t, dir: dir, p: p, store: store}
	login := func(id, tag string, owner bool) *db.User {
		u, err := p.DB.Login(id, tag, owner)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	m.owner = login("1", "Boss#1111", p.IsOwner("1", "Boss#1111"))
	m.author = login("2", "Author#2222", p.IsOwner("2", "Author#2222"))
	m.other = login("3", "Other#3333", false)
	return m
}

func (m *mod) up(user *db.User, data []byte, name string) (pyjson.Obj, error) {
	return m.p.Upload(user, writeFile(m.t, m.dir, data), name, "", "")
}

func (m *mod) mustUp(user *db.User, data []byte) pyjson.Obj {
	m.t.Helper()
	out, err := m.up(user, data, "")
	if err != nil {
		m.t.Fatal(err)
	}
	return out
}

func (m *mod) catalog() map[string]*catalog.Addon {
	m.t.Helper()
	s, err := m.p.Merge(snapshot())
	if err != nil {
		m.t.Fatal(err)
	}
	out := map[string]*catalog.Addon{}
	for _, a := range s.Addons {
		out[a.Name] = a
	}
	return out
}

func status(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want %d", want)
		return
	}
	equal(t, portal.Status(err), want, err)
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestRoles(t *testing.T) {
	m := newMod(t)
	equal(t, m.owner.Role, "owner")
	equal(t, m.author.Role, "user")
	// (a BattleTag taken off WOWF_OWNERS loses the role at the next sign-in)
	equal(t, must[*db.User](t)(m.p.DB.Login("1", "Boss#1111", false)).Role, "user")
}

func TestFirstVersionWaits(t *testing.T) {
	m := newMod(t)
	r := m.mustUp(m.author, addonZip("NewOne", "1.0"))
	equal(t, fmt.Sprintf("%v %v", r.Get("status"), r.Get("addon_status")), "pending pending")
	if _, ok := m.catalog()["NewOne"]; ok {
		t.Error("a pending addon is in the catalog")
	}
	queue := must[[]pyjson.Obj](t)(m.p.Queue())
	equal(t, len(queue), 1)
	equal(t, queue[0].Get("name"), any("NewOne"))
	must[pyjson.Obj](t)(m.p.Review(m.owner, "NewOne", "1.0", "ok", "looks fine", "ai:test"))
	queue = must[[]pyjson.Obj](t)(m.p.Queue())
	equal(t, queue[0].Get("reviews").([]any)[0].(pyjson.Obj).Get("reviewer"), any("ai:test"))
	must[pyjson.Obj](t)(m.p.Moderate(m.owner, "NewOne", "approve", ""))
	rec := m.catalog()["NewOne"]
	equal(t, fmt.Sprintf("%v %v %v %v", rec.Source, rec.Version, rec.Repo, rec.GitHub), "upload 1.0 <nil> <nil>")
	equal(t, catalog.S(rec.Download), "https://example.test/files/NewOne/NewOne-1.0.zip")
	equal(t, rec.Notes["ru"], "Делает дела.")
	// an approved addon's next version goes out at once
	r = m.mustUp(m.author, addonZip("NewOne", "1.1"))
	equal(t, r.Get("status"), any("published"))
	equal(t, m.catalog()["NewOne"].Version, "1.1")
	equal(t, len(must[[]pyjson.Obj](t)(m.p.Queue())), 0)
	_, err := m.up(m.author, addonZip("NewOne", "1.1"), "")
	status(t, err, 409)
}

func TestOwnerPublishesAtOnce(t *testing.T) {
	m := newMod(t)
	r := m.mustUp(m.owner, addonZip("BossAddon", "3.0"))
	equal(t, fmt.Sprintf("%v %v", r.Get("status"), r.Get("addon_status")), "published approved")
	if _, ok := m.catalog()["BossAddon"]; !ok {
		t.Error("the owner's addon is not in the catalog")
	}
	if m.store.rebuilt == 0 {
		t.Error("the pages were not made again")
	}
}

func TestNamesBelongToTheirAuthors(t *testing.T) {
	m := newMod(t)
	m.mustUp(m.author, addonZip("Mine", "1.0"))
	for _, c := range []struct {
		data []byte
		name string
	}{{addonZip("Mine", "2.0"), ""}, {addonZip("dMouseOverCasts", "9.0"), ""},
		{makeZip([]entry{{"Sneaky/Sneaky.toc", toc("Sneaky", "", "", "")}, {"Mine/Mine.toc", toc("Mine", "5", "", "")}}), "Sneaky"}} {
		_, err := m.up(m.other, c.data, c.name)
		status(t, err, 403)
	}
	// the site owner's upload under a GitHub-tracked name gives that addon the newer version
	m.mustUp(m.owner, addonZip("dMouseOverCasts", "9.0"))
	rec := m.catalog()["dMouseOverCasts"]
	equal(t, rec.Version+" "+rec.Source, "9.0 upload")
	if catalog.S(rec.Repo) == "" {
		t.Error("the repository was lost")
	}
}

func TestPendingLimit(t *testing.T) {
	m := newMod(t)
	for i := 0; i < portal.PendingLimit; i++ {
		m.mustUp(m.other, addonZip(fmt.Sprintf("Wait%d", i), ""))
	}
	_, err := m.up(m.other, addonZip("WaitMore", ""), "")
	status(t, err, 429)
}

func TestRejectHideBlock(t *testing.T) {
	m := newMod(t)
	p := m.p
	ok := must[pyjson.Obj](t)
	m.mustUp(m.author, addonZip("Bad", "1.0"))
	ok(p.Moderate(m.owner, "Bad", "reject", "no"))
	equal(t, must[*db.Addon](t)(p.DB.Addon("Bad")).ReviewNote, "no")
	equal(t, must[[]*db.Version](t)(p.DB.Versions("Bad"))[0].Status, "rejected")
	m.mustUp(m.author, addonZip("Bad", "1.1")) // (a new version asks again)
	equal(t, must[*db.Addon](t)(p.DB.Addon("Bad")).Status, "pending")
	ok(p.Moderate(m.owner, "Bad", "approve", ""))
	inCatalog := func() bool { _, ok := m.catalog()["Bad"]; return ok }
	equal(t, inCatalog(), true)
	ok(p.VersionVisibility(m.owner, "Bad", "1.1", true))
	equal(t, inCatalog(), false) // (1.0 was rejected: nothing left to offer)
	ok(p.VersionVisibility(m.owner, "Bad", "1.1", false))
	ok(p.Moderate(m.owner, "Bad", "hide", ""))
	equal(t, inCatalog(), false)
	if _, err := m.up(m.author, addonZip("Bad", "1.2"), ""); err == nil {
		t.Error("an upload to a hidden addon")
	}
	ok(p.Moderate(m.owner, "Bad", "restore", ""))
	token, _, err := p.DB.NewAPIToken(m.author.ID, "ci")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, must[*db.User](t)(p.DB.TokenUser(token)).ID, m.author.ID)
	ok(p.Block(m.owner, "Author#2222", true))
	equal(t, inCatalog(), false)
	if u, _ := p.DB.TokenUser(token); u != nil {
		t.Error("a blocked author's key still works")
	}
	_, err = p.Block(m.author, "Boss#1111", true)
	status(t, err, 403)
	_, err = p.Block(m.owner, "Boss#1111", true)
	status(t, err, 400)
}

func TestDeleteFreesTheName(t *testing.T) {
	m := newMod(t)
	m.mustUp(m.author, addonZip("Squat", "1.0"))
	_, err := m.p.Moderate(m.author, "Squat", "delete", "")
	status(t, err, 403)
	equal(t, must[pyjson.Obj](t)(m.p.Moderate(m.owner, "squat", "delete", "")).Get("status"), any("deleted"))
	if a, _ := m.p.DB.Addon("Squat"); a != nil {
		t.Error("the addon is still there")
	}
	if _, err := os.Stat(filepath.Join(m.dir, "data", "files", "Squat")); !errors.Is(err, os.ErrNotExist) {
		t.Error("its zips are still there")
	}
	equal(t, m.mustUp(m.other, addonZip("Squat", "1.0")).Get("status"), any("pending"))
}

func TestEditAndLogo(t *testing.T) {
	m := newMod(t)
	m.mustUp(m.owner, addonZip("Pretty", ""))
	if err := m.p.EditAddon(m.owner, "Pretty", map[string]any{"title": "Pretty UI", "homepage": "https://x.test", "description": "# Hi"}); err != nil {
		t.Fatal(err)
	}
	status(t, m.p.EditAddon(m.owner, "Pretty", map[string]any{"homepage": "javascript:alert(1)"}), 400)
	status(t, m.p.EditAddon(m.other, "Pretty", map[string]any{"title": "mine now"}), 403)
	status(t, m.p.EditAddon(m.owner, "Pretty", map[string]any{"kind": "theme"}), 400)
	status(t, m.p.EditAddon(m.owner, "Nope", map[string]any{"title": "x"}), 404)
	png := append(append([]byte{}, catalog.PNGMagic...), make([]byte, 20)...)
	if err := m.p.SetLogo(m.owner, "Pretty", png); err != nil {
		t.Fatal(err)
	}
	status(t, m.p.SetLogo(m.owner, "Pretty", []byte("GIF89a")), 400)
	rec := m.catalog()["Pretty"]
	equal(t, fmt.Sprint(rec.Title, " ", catalog.S(rec.Homepage), " ", rec.Readme), "Pretty UI https://x.test # Hi")
	if rec.LogoPNG == "" {
		t.Error("no logo")
	}
}

func TestSessionsTokensSlots(t *testing.T) {
	m := newMod(t)
	d := m.p.DB
	token, err := d.NewSession(m.author.ID, 30)
	if err != nil {
		t.Fatal(err)
	}
	user, csrf, _ := d.Session(token)
	equal(t, user.ID, m.author.ID)
	if csrf == "" {
		t.Error("no CSRF token")
	}
	if u, _, _ := d.Session("nope"); u != nil {
		t.Error("a session for nothing")
	}
	d.EndSession(token)
	if u, _, _ := d.Session(token); u != nil {
		t.Error("the session outlived sign-out")
	}
	state := must[string](t)(d.NewState("/upload"))
	next, ok, _ := d.TakeState(state)
	equal(t, next+fmt.Sprint(ok), "/upload"+"true")
	if _, ok, _ := d.TakeState(state); ok {
		t.Error("a state taken twice")
	}
	slot := must[pyjson.Obj](t)(m.p.NewSlot(m.author, "X", ""))
	u := slot.Get("upload_url").(string)
	id := u[strings.LastIndex(u, "/")+1:]
	equal(t, must[*db.Slot](t)(d.TakeSlot(id)).Name, "X")
	if s, _ := d.TakeSlot(id); s != nil {
		t.Error("a slot taken twice")
	}
	for i := 0; i < db.MaxTokens; i++ {
		if _, _, err := d.NewAPIToken(m.other.ID, fmt.Sprintf("k%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err = d.NewAPIToken(m.other.ID, "one more")
	if !db.IsKind(err, db.Limit) {
		t.Errorf("an eleventh key: %v", err)
	}
	// nothing secret is stored as is
	var stored strings.Builder
	for _, q := range []string{"SELECT hash || csrf FROM sessions", "SELECT hash FROM tokens"} {
		rows, err := d.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			rows.Scan(&s)
			stored.WriteString(s)
		}
		rows.Close()
	}
	hasNot(t, stored.String(), token)
}

// ---------------------------------------------------------------------- the whole path through the server

// fakeBattleNet answers the token and userinfo calls of a sign-in with the code good-code.
func fakeBattleNet() http.Handler {
	answer := func(w http.ResponseWriter, status int, data any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(data)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			r.ParseForm()
			if r.URL.Path != "/token" || r.Header.Get("Authorization") != "Basic aWQ6c2VjcmV0" || r.PostForm.Get("code") != "good-code" {
				answer(w, 400, map[string]any{"error": "invalid_grant"})
				return
			}
			answer(w, 200, map[string]any{"access_token": "at-1", "token_type": "bearer"})
		case r.URL.Path == "/userinfo" && r.Header.Get("Authorization") == "Bearer at-1":
			answer(w, 200, map[string]any{"sub": "4242", "id": 4242, "battletag": "Author#4242"})
		default:
			answer(w, 401, map[string]any{})
		}
	})
}

type portalSite struct {
	t       *testing.T
	srv     *httptest.Server
	p       *portal.Portal
	dir     string
	cookies map[string]string
}

func newPortalSite(t *testing.T) *portalSite {
	dir := t.TempDir()
	bnet := httptest.NewServer(fakeBattleNet())
	t.Cleanup(bnet.Close)
	handler := &server.Server{Static: web.Static, Quiet: true, OldHosts: map[string]bool{"wowf.danpiel.net": true}}
	srv := httptest.NewUnstartedServer(handler)
	public := "http://" + srv.Listener.Addr().String()
	env := map[string]string{"WOWF_DATA": filepath.Join(dir, "data"), "WOWF_OWNERS": "Boss#1111,4242x",
		"WOWF_BNET_CLIENT_ID": "id", "WOWF_BNET_CLIENT_SECRET": "secret", "WOWF_BNET_OAUTH": bnet.URL,
		"WOWF_PUBLIC_URL": public}
	store := server.NewStore(nil)
	p, err := portal.New(portal.ConfigFromEnv(func(k string) string { return env[k] }, "https://example.test"), store,
		[]db.Entry{{Name: "dMouseOverCasts"}})
	if err != nil {
		t.Fatal(err)
	}
	store.Merge = p.Merge
	store.Set(snapshot())
	handler.Store, handler.Portal = store, p
	srv.Start()
	t.Cleanup(func() {
		srv.Close()
		p.Close()
	})
	return &portalSite{t: t, srv: srv, p: p, dir: dir, cookies: map[string]string{}}
}

func (s *portalSite) req(method, path string, body []byte, headers map[string]string) response {
	s.t.Helper()
	h := map[string]string{}
	for k, v := range headers {
		h[k] = v
	}
	if _, set := h["Cookie"]; !set && len(s.cookies) > 0 {
		var parts []string
		for k, v := range s.cookies {
			parts = append(parts, k+"="+v)
		}
		h["Cookie"] = strings.Join(parts, "; ")
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	r := do(s.t, noRedirects, method, s.srv.URL+path, reader, h)
	for _, value := range r.Header.Values("Set-Cookie") {
		name, rest, _ := strings.Cut(value, "=")
		val, _, _ := strings.Cut(rest, ";")
		if strings.Contains(value, "Max-Age=0") {
			delete(s.cookies, name)
		} else {
			s.cookies[name] = val
		}
	}
	return r
}

func (s *portalSite) signIn() {
	t := s.t
	t.Helper()
	r := s.req("GET", "/auth/battlenet/login?next=/upload", nil, nil)
	equal(t, r.StatusCode, 302)
	loc, _ := url.Parse(r.Header.Get("Location"))
	q := loc.Query()
	equal(t, loc.Path, "/authorize")
	equal(t, q.Get("scope"), "openid")
	equal(t, q.Get("redirect_uri"), s.srv.URL+"/auth/battlenet/callback")
	r = s.req("GET", "/auth/battlenet/callback?code=good-code&state="+url.QueryEscape(q.Get("state")), nil, nil)
	equal(t, r.StatusCode, 302)
	equal(t, r.Header.Get("Location"), "/upload")
	if _, ok := s.cookies["fa_session"]; !ok {
		t.Fatal("no session cookie")
	}
}

var csrfRe = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (s *portalSite) csrf(page string) string {
	s.t.Helper()
	r := s.req("GET", page, nil, nil)
	equal(s.t, r.StatusCode, 200, page)
	m := csrfRe.FindStringSubmatch(r.body)
	if m == nil {
		s.t.Fatal("no CSRF token on " + page)
	}
	return m[1]
}

func multipartBody(fields [][2]string, files map[string][2]string) ([]byte, string) {
	b := make([]byte, 6)
	rand.Read(b)
	boundary := "----wowftest" + hex.EncodeToString(b)
	var out bytes.Buffer
	for _, kv := range fields {
		fmt.Fprintf(&out, "--%s\r\nContent-Disposition: form-data; name=\"%s\"\r\n\r\n%s\r\n", boundary, kv[0], kv[1])
	}
	for k, f := range files {
		fmt.Fprintf(&out, "--%s\r\nContent-Disposition: form-data; name=\"%s\"; filename=\"%s\"\r\n"+
			"Content-Type: application/zip\r\n\r\n%s\r\n", boundary, k, f[0], f[1])
	}
	fmt.Fprintf(&out, "--%s--\r\n", boundary)
	return out.Bytes(), "multipart/form-data; boundary=" + boundary
}

var form = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}

func TestSignedOut(t *testing.T) {
	s := newPortalSite(t)
	r := s.req("GET", "/account", nil, nil)
	equal(t, r.StatusCode, 200)
	has(t, r.body, "/auth/battlenet/login?next=/account")
	equal(t, s.req("GET", "/api/v1/me", nil, nil).StatusCode, 401)
	equal(t, s.req("GET", "/admin", nil, nil).StatusCode, 404)
	r = s.req("GET", "/upload", nil, map[string]string{"Accept-Language": "ru"})
	equal(t, r.StatusCode, 302)
	equal(t, r.Header.Get("Location"), "/ru/upload")
	has(t, s.req("GET", "/ru/upload", nil, nil).body, "Войти через Battle.net")
	// a callback without the state cookie is refused
	equal(t, s.req("GET", "/auth/battlenet/callback?code=good-code&state=x", nil, nil).StatusCode, 400)
	// a wrong code is refused too, after a real start
	r = s.req("GET", "/auth/battlenet/login", nil, nil)
	loc, _ := url.Parse(r.Header.Get("Location"))
	equal(t, s.req("GET", "/auth/battlenet/callback?code=bad&state="+url.QueryEscape(loc.Query().Get("state")), nil, nil).StatusCode, 400)
	equal(t, s.req("GET", "/api/v1", nil, nil).StatusCode, 200)
}

func TestAuthorFlow(t *testing.T) {
	s := newPortalSite(t)
	s.signIn()
	has(t, s.req("GET", "/account", nil, nil).body, "Author#4242")
	csrf := s.csrf("/account")
	// forms need the CSRF token, and a same-site Origin
	equal(t, s.req("POST", "/account/token", []byte("name=x&lang=en"), form).StatusCode, 403)
	equal(t, s.req("POST", "/account/token", []byte("name=x&lang=en&csrf="+csrf),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "https://evil.test"}).StatusCode, 403)
	r := s.req("POST", "/account/token", []byte("name=ci&lang=en&csrf="+csrf), form)
	equal(t, r.StatusCode, 200)
	m := regexp.MustCompile(`(fa_[\w-]+)</code>`).FindStringSubmatch(r.body)
	if m == nil {
		t.Fatal("no key on the page")
	}
	key := m[1]

	// the web form
	body, ctype := multipartBody([][2]string{{"csrf", csrf}, {"lang", "en"}, {"changelog", "First!"}},
		map[string][2]string{"zip": {"Web.zip", string(addonZip("WebAddon", "0.1"))}})
	r = s.req("POST", "/upload", body, map[string]string{"Content-Type": ctype})
	equal(t, r.StatusCode, 200)
	has(t, r.body, "waits for the moderator")
	equal(t, must[[]*db.Version](t)(s.p.DB.Versions("WebAddon"))[0].Changelog, "First!")
	body, ctype = multipartBody([][2]string{{"csrf", csrf}, {"lang", "en"}}, map[string][2]string{"zip": {"bad.zip", "nope"}})
	r = s.req("POST", "/upload", body, map[string]string{"Content-Type": ctype})
	equal(t, r.StatusCode, 400)
	has(t, r.body, "not a zip file")

	// the API with the key, no cookie
	saved := s.cookies
	s.cookies = map[string]string{}
	auth := map[string]string{"Authorization": "Bearer " + key}
	r = s.req("POST", "/api/v1/upload?changelog=Hi", addonZip("ApiAddon", "2.0"), auth)
	equal(t, r.StatusCode, 201, r.body)
	var up map[string]any
	json.Unmarshal([]byte(r.body), &up)
	equal(t, up["status"], any("pending"))
	var me struct{ Addons []struct{ Name string } }
	json.Unmarshal([]byte(s.req("GET", "/api/v1/me", nil, auth).body), &me)
	var mine []string
	for _, a := range me.Addons {
		mine = append(mine, a.Name)
	}
	sort.Strings(mine)
	equal(t, strings.Join(mine, ","), "ApiAddon,WebAddon")
	equal(t, s.req("GET", "/api/v1/me", nil, map[string]string{"Authorization": "Bearer fa_wrong"}).StatusCode, 401)
	equal(t, s.req("GET", "/api/v1/admin/queue", nil, auth).StatusCode, 403)
	r = s.req("PATCH", "/api/v1/addons/ApiAddon", []byte(`{"title": "Api!"}`), auth)
	equal(t, r.StatusCode, 200)
	var info map[string]any
	json.Unmarshal([]byte(r.body), &info)
	equal(t, info["title"], any("Api!"))
	// the session's API calls that change things need the CSRF header
	s.cookies = saved
	equal(t, s.req("POST", "/api/v1/tokens", []byte(`{"name": "x"}`), nil).StatusCode, 403)
	r = s.req("POST", "/api/v1/tokens", []byte(`{"name": "x"}`), map[string]string{"X-CSRF-Token": csrf})
	equal(t, r.StatusCode, 201, r.body)
	// a pending addon's zip only for its author and the site owner
	dl := "/files/ApiAddon/ApiAddon-2.0.zip"
	s.cookies = map[string]string{}
	equal(t, s.req("GET", dl, nil, nil).StatusCode, 404)
	s.cookies = saved
	r = s.req("GET", dl, nil, nil)
	equal(t, r.StatusCode, 200)
	equal(t, r.Header.Get("Content-Type"), "application/zip")
	equal(t, r.Header.Get("Cache-Control"), "private, no-store")
	if _, err := zip.NewReader(strings.NewReader(r.body), int64(len(r.body))); err != nil {
		t.Errorf("the download is not a zip: %v", err)
	}

	// MCP: the write tools with the key
	s.cookies = map[string]string{}
	rpcCall := func(method string, params map[string]any, key string) map[string]any {
		t.Helper()
		if params == nil {
			params = map[string]any{}
		}
		msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		h := map[string]string{"Content-Type": "application/json"}
		if key != "" {
			h["Authorization"] = "Bearer " + key
		}
		r := s.req("POST", "/mcp", msg, h)
		equal(t, r.StatusCode, 200)
		var a map[string]any
		json.Unmarshal([]byte(r.body), &a)
		return a["result"].(map[string]any)
	}
	tools := names(rpcCall("tools/list", nil, key)["tools"])
	has(t, tools, "upload_addon")
	hasNot(t, tools, "moderate_addon")
	equal(t, rpcCall("tools/call", map[string]any{"name": "whoami"}, key)["structuredContent"].(map[string]any)["battletag"], any("Author#4242"))
	anon := rpcCall("tools/call", map[string]any{"name": "whoami"}, "")
	equal(t, anon["isError"], any(true))
	has(t, anon["content"].([]any)[0].(map[string]any)["text"].(string), "/account")
	slot := rpcCall("tools/call", map[string]any{"name": "upload_addon", "arguments": map[string]any{"changelog": "via MCP"}}, key)
	u, _ := url.Parse(slot["structuredContent"].(map[string]any)["upload_url"].(string))
	r = s.req("PUT", u.Path, addonZip("McpAddon", "1.0"), nil)
	equal(t, r.StatusCode, 201, r.body)
	equal(t, s.req("PUT", u.Path, addonZip("McpAddon", "1.1"), nil).StatusCode, 404) // (once only)
	mineMCP := rpcCall("tools/call", map[string]any{"name": "my_addons"}, key)["structuredContent"].(map[string]any)["addons"]
	var list []string
	for _, a := range mineMCP.([]any) {
		list = append(list, a.(map[string]any)["name"].(string))
	}
	sort.Strings(list)
	equal(t, strings.Join(list, ","), "ApiAddon,McpAddon,WebAddon")
	bad := rpcCall("tools/call", map[string]any{"name": "upload_addon_from_url", "arguments": map[string]any{"url": "https://evil.test/x.zip"}}, key)
	equal(t, bad["isError"], any(true))
}

func TestOwnerFlow(t *testing.T) {
	s := newPortalSite(t)
	p := s.p
	author := must[*db.User](t)(p.DB.Login("7", "Author#7777", false))
	if _, err := p.Upload(author, writeFile(t, s.dir, addonZip("Queued", "1.0")), "", "", ""); err != nil {
		t.Fatal(err)
	}
	owner := must[*db.User](t)(p.DB.Login("1", "Boss#1111", true))
	key, _, _ := p.DB.NewAPIToken(owner.ID, "owner")
	session := must[string](t)(p.DB.NewSession(owner.ID, 30))
	s.cookies = map[string]string{"fa_session": session}
	r := s.req("GET", "/admin", nil, nil)
	equal(t, r.StatusCode, 200)
	has(t, r.body, "Queued")
	has(t, s.req("GET", "/ru/admin", nil, nil).body, "Одобрить")
	csrf := s.csrf("/admin")
	r = s.req("POST", "/admin/action", []byte("action=approve&name=Queued&lang=ru&csrf="+csrf), form)
	equal(t, r.StatusCode, 303)
	equal(t, r.Header.Get("Location"), "/ru/admin?done=1")
	// the catalog has it now: its page, catalog.json and the public zip
	s.cookies = map[string]string{}
	equal(t, s.req("GET", "/addons/Queued", nil, nil).StatusCode, 200)
	var cat struct {
		Addons []struct{ Name, Download string }
	}
	json.Unmarshal([]byte(s.req("GET", "/catalog.json", nil, nil).body), &cat)
	dl := ""
	for _, a := range cat.Addons {
		if a.Name == "Queued" {
			u, _ := url.Parse(a.Download)
			dl = u.Path
		}
	}
	r = s.req("GET", dl, nil, nil)
	equal(t, r.StatusCode, 200, dl)
	equal(t, r.Header.Get("Cache-Control"), "public, max-age=31536000, immutable")
	etag := r.Header.Get("ETag")
	equal(t, s.req("GET", dl, nil, map[string]string{"If-None-Match": etag}).StatusCode, 304)
	// MCP: the moderation tools for the owner's key
	mcpPost := func(msg string) map[string]any {
		r := s.req("POST", "/mcp", []byte(msg), map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + key})
		var a map[string]any
		json.Unmarshal([]byte(r.body), &a)
		return a["result"].(map[string]any)
	}
	has(t, names(mcpPost(`{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}`)["tools"]), "moderate_addon")
	res := mcpPost(`{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {"name": "moderate_addon", "arguments": {"name": "Queued", "action": "hide"}}}`)
	equal(t, res["isError"], any(false))
	equal(t, s.req("GET", "/addons/Queued", nil, nil).StatusCode, 404)
	equal(t, s.req("GET", dl, nil, nil).StatusCode, 404)
}

func TestOldHostWithPortal(t *testing.T) {
	s := newPortalSite(t)
	base := strings.TrimRight(snap.Site.URL, "/")
	r := s.req("GET", "/ru/addons/x?y=1", nil, map[string]string{"Host": "wowf.danpiel.net"})
	equal(t, r.StatusCode, 301)
	equal(t, r.Header.Get("Location"), base+"/ru/addons/x?y=1")
	r = s.req("POST", "/mcp", []byte("{}"), map[string]string{"Host": "wowf.danpiel.net"})
	equal(t, r.StatusCode, 308)
	equal(t, r.Header.Get("Location"), base+"/mcp")
	equal(t, s.req("GET", "/healthz", nil, nil).StatusCode, 200)
}

func TestPortalTexts(t *testing.T) {
	for _, lang := range texts.Langs {
		equal(t, keys(texts.P[lang]), keys(texts.P["en"]), lang)
		for key, en := range texts.P["en"] {
			s, _ := en.(string)
			equal(t, sorted(placeholderRe.FindAllString(s, -1)), sorted(placeholderRe.FindAllString(texts.P[lang].Str(key), -1)), lang, key)
		}
	}
	equal(t, keys(texts.ADMIN["ru"]), keys(texts.ADMIN["en"]))
}
