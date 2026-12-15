package catalog

// Reading the catalog's GitHub-tracked addons without GitHub's API, so no rate limit applies: each repository's toc,
// README.md, AGENTS.md and logo (.github/logo.png) from raw.githubusercontent.com, its newest release from the
// releases' Atom feed, and the release's zip from the release.json the BigWigs packager uploads with it. Also the
// newest release of the Forever Addons program from its download site (latest.json), for the /app page.

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Danpiel/wowf-catalog/internal/markup"
)

const (
	rawURL         = "https://raw.githubusercontent.com/%s/%s/%s"
	atomURL        = "https://github.com/%s/releases.atom"
	releaseJSONURL = "https://github.com/%s/releases/latest/download/release.json"
	// FALatest is the program's newest release; FAReleases the folder of its installers (the program takes an
	// update only from there).
	FALatest   = "https://addons.danpiel.net/latest.json"
	FAReleases = "https://addons.danpiel.net/releases/"
	faChanges  = 3 // the newest versions of its changelog the snapshot keeps
	// DefaultLogo is where a repository keeps its logo, unless catalog.json names another ("logo").
	DefaultLogo = ".github/logo.png"
	MaxLogo     = 1 << 20
)

// Version is the server's version, in its User-Agent and pages.
var Version = "3.0.0"

// UserAgent is what the catalog says it is when it reads GitHub.
func UserAgent() string {
	return "wowf-catalog/" + Version + " (+https://foreveraddons.danpiel.net)"
}

// PNGMagic starts every PNG file.
var PNGMagic = []byte("\x89PNG\r\n\x1a\n")

// flavor is a game flavour by a toc's Interface number.
type flavor struct {
	low, high int
	key       string
}

var flavors = []flavor{
	{16000, 16999, "forever"},
	{11300, 11999, "classic"},
	{100000, 999999, "retail"},
	{50000, 59999, "mists"},
	{40000, 49999, "cata"},
	{30000, 39999, "wrath"},
	{20000, 29999, "tbc"},
}

// Locales are the toc's Notes-xxXX suffixes and the keys of an addon's notes.
var Locales = map[string]string{"enUS": "en", "ruRU": "ru", "deDE": "de", "esES": "es", "esMX": "mx", "frFR": "fr",
	"itIT": "it", "koKR": "ko", "ptBR": "pt", "zhCN": "zh", "zhTW": "tw"}

// FetchError is a file that could not be read (not a 404).
type FetchError struct{ Msg string }

func (e *FetchError) Error() string { return e.Msg }

// Getter reads files over HTTPS; nil bytes and no error for a 404.
type Getter interface {
	Get(url string) ([]byte, error)
}

// Fetcher GETs files over HTTPS, keeping each answer's ETag so an unchanged file costs a 304.
type Fetcher struct {
	Client *http.Client
	mu     sync.Mutex
	etags  map[string]etagged
}

type etagged struct {
	etag string
	data []byte
}

// NewFetcher is a Fetcher with a 20 s timeout.
func NewFetcher() *Fetcher {
	return &Fetcher{Client: &http.Client{Timeout: 20 * time.Second}, etags: map[string]etagged{}}
}

// Get is the bytes at url; nil for a 404.
func (f *Fetcher) Get(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, &FetchError{fmt.Sprintf("%s: %v", url, err)}
	}
	req.Header.Set("User-Agent", UserAgent())
	req.Header.Set("Accept-Encoding", "identity")
	f.mu.Lock()
	known, haveKnown := f.etags[url]
	f.mu.Unlock()
	if haveKnown {
		req.Header.Set("If-None-Match", known.etag)
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, &FetchError{fmt.Sprintf("%s: %v", url, err)}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 304 && haveKnown:
		return known.data, nil
	case resp.StatusCode == 404:
		return nil, nil
	case resp.StatusCode >= 300:
		return nil, &FetchError{fmt.Sprintf("%s: HTTP %d", url, resp.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, &FetchError{fmt.Sprintf("%s: %v", url, err)}
	}
	if etag := resp.Header.Get("ETag"); etag != "" {
		f.mu.Lock()
		f.etags[url] = etagged{etag, data}
		f.mu.Unlock()
	}
	return data, nil
}

func getText(g Getter, url string) (string, bool, error) {
	data, err := g.Get(url)
	if err != nil || data == nil {
		return "", false, err
	}
	return markup.ValidUTF8(data), true, nil
}

var colorRe = regexp.MustCompile(`\|c[0-9A-Fa-f]{8}|\|r`)

// StripColors is a toc's Title without its color codes (|cFFE6B85CLootTable|r).
func StripColors(text string) string {
	return strings.TrimSpace(colorRe.ReplaceAllString(text, ""))
}

var tocLine = regexp.MustCompile(`^##\s*([^:]+?)\s*:\s*(.*?)\s*$`)

// Lines splits text into lines as Python's str.splitlines does for \n, \r\n and \r.
func Lines(text string) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Toc is a toc's ## fields in the order they come (a later one replaces an earlier one).
type Toc struct {
	Keys   []string
	Fields map[string]string
}

// Get is a field's value, "" for none.
func (t Toc) Get(key string) string { return t.Fields[key] }

// Has reports whether the toc has the field.
func (t Toc) Has(key string) bool {
	_, ok := t.Fields[key]
	return ok
}

// ParseToc is a toc's ## fields.
func ParseToc(text string) Toc {
	t := Toc{Fields: map[string]string{}}
	for _, line := range Lines(text) {
		if m := tocLine.FindStringSubmatch(line); m != nil {
			if _, ok := t.Fields[m[1]]; !ok {
				t.Keys = append(t.Keys, m[1])
			}
			t.Fields[m[1]] = m[2]
		}
	}
	return t
}

var splitNums = regexp.MustCompile(`[,\s]+`)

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

// Interfaces are the numbers of a toc's Interface field.
func Interfaces(interface_ string) []int {
	out := []int{}
	for _, part := range splitNums.Split(interface_, -1) {
		if isDigits(part) {
			if n, err := strconv.Atoi(part); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

// FlavorsOf are the game flavours a toc's Interface field names, in the catalog's order, without repeats.
func FlavorsOf(interface_ string) []string {
	seen := map[string]bool{}
	for _, n := range Interfaces(interface_) {
		for _, f := range flavors {
			if f.low <= n && n <= f.high {
				seen[f.key] = true
			}
		}
	}
	out := []string{}
	for _, f := range flavors {
		if seen[f.key] {
			out = append(out, f.key)
		}
	}
	return out
}

// Release is the newest release of a releases.atom feed.
type Release struct {
	Tag, Title, Date, URL, NotesHTML string
}

type atomFeed struct {
	Entries []struct {
		Links []struct {
			Href string `xml:"href,attr"`
		} `xml:"http://www.w3.org/2005/Atom link"`
		Title   string `xml:"http://www.w3.org/2005/Atom title"`
		Updated string `xml:"http://www.w3.org/2005/Atom updated"`
		Content string `xml:"http://www.w3.org/2005/Atom content"`
	} `xml:"http://www.w3.org/2005/Atom entry"`
}

// ParseAtom is the newest release in a releases.atom feed, or nil.
func ParseAtom(text string) *Release {
	if text == "" {
		return nil
	}
	var feed atomFeed
	if err := xml.Unmarshal([]byte(text), &feed); err != nil || len(feed.Entries) == 0 {
		return nil
	}
	e := feed.Entries[0]
	r := &Release{Title: strings.TrimSpace(e.Title), Date: strings.TrimSpace(e.Updated),
		NotesHTML: markup.CleanHTML(e.Content)}
	if len(e.Links) > 0 {
		r.URL = e.Links[0].Href
		r.Tag = r.URL[strings.LastIndex(r.URL, "/")+1:]
	}
	return r
}

var (
	notesKey = regexp.MustCompile(`^Notes-(\w{4})$`)
	leadingV = regexp.MustCompile(`^v(\d)`)
)

// Notes are a toc's Notes in every language it has, each cut to limit characters (0: no limit).
func Notes(toc Toc, limit int) map[string]string {
	cut := func(s string) string {
		if limit > 0 {
			if r := []rune(s); len(r) > limit {
				return string(r[:limit])
			}
		}
		return s
	}
	notes := map[string]string{}
	if v := toc.Get("Notes"); v != "" {
		notes["en"] = cut(v)
	}
	for _, key := range toc.Keys {
		if m := notesKey.FindStringSubmatch(key); m != nil {
			if loc, ok := Locales[m[1]]; ok && toc.Get(key) != "" {
				notes[loc] = cut(toc.Get(key))
			}
		}
	}
	return notes
}

// Deps splits a toc's dependency list.
func Deps(value string) []string {
	out := []string{}
	for _, d := range strings.Split(value, ",") {
		if d = strings.TrimSpace(d); d != "" {
			out = append(out, d)
		}
	}
	return out
}

// CleanVersion is a release title's or toc's version: its last word, without a "v" before a digit.
func CleanVersion(v string) string {
	fields := strings.Fields(v)
	if len(fields) == 0 {
		return ""
	}
	return leadingV.ReplaceAllString(fields[len(fields)-1], "$1")
}

// ReadAddon is one addon's record, read from its repository.
func ReadAddon(g Getter, spec *Spec, site Site) (*Addon, error) {
	repo, name := spec.Repo, spec.Name
	branch := spec.Branch
	if branch == "" {
		branch = "main"
	}
	raw := func(path string) (string, bool, error) {
		return getText(g, fmt.Sprintf(rawURL, repo, branch, path))
	}
	tocPath := spec.Toc
	if tocPath == "" {
		tocPath = name + ".toc"
	}
	tocText, ok, err := raw(tocPath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &FetchError{fmt.Sprintf("%s: no %s.toc on %s", repo, name, branch)}
	}
	toc := ParseToc(tocText)
	atom, _, err := getText(g, fmt.Sprintf(atomURL, repo))
	if err != nil {
		return nil, err
	}
	release := ParseAtom(atom)
	var download *string
	if release != nil {
		meta, ok, err := getText(g, fmt.Sprintf(releaseJSONURL, repo))
		if err != nil {
			return nil, err
		}
		if ok {
			var rj struct {
				Releases []struct {
					Filename string `json:"filename"`
					Version  string `json:"version"`
				} `json:"releases"`
			}
			if json.Unmarshal([]byte(meta), &rj) == nil && len(rj.Releases) > 0 && rj.Releases[0].Filename != "" {
				tag := rj.Releases[0].Version
				if tag == "" {
					tag = release.Tag
				}
				download = P(fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, tag, rj.Releases[0].Filename))
			}
		}
	}
	version := ""
	if release != nil {
		version = release.Title
	}
	if version == "" {
		version = toc.Get("Version")
	}
	version = CleanVersion(version)
	if version == "" {
		version = toc.Get("Version")
	}
	title := StripColors(toc.Get("Title"))
	if title == "" {
		title = name
	}
	kind := spec.Kind
	if kind == "" {
		kind = "addon"
	}
	author := toc.Get("Author")
	if author == "" {
		author = site.Author
	}
	license := spec.License
	if license == "" {
		license = toc.Get("X-License")
	}
	if license == "" {
		text, _, err := raw("LICENSE")
		if err != nil {
			return nil, err
		}
		license = LicenceOf(text)
	}
	deps := toc.Get("Dependencies")
	if deps == "" {
		deps = toc.Get("RequiredDeps")
	}
	readme, _, err := raw("README.md")
	if err != nil {
		return nil, err
	}
	agents, haveAgents, err := raw("AGENTS.md")
	if err != nil {
		return nil, err
	}
	rec := &Addon{
		Name: name, Source: "github", Kind: kind, Title: title, Notes: Notes(toc, 0),
		Version: version, TocVersion: toc.Get("Version"),
		Flavors: FlavorsOf(toc.Get("Interface")), Interface: Interfaces(toc.Get("Interface")),
		Author: P(author), License: P(license), Repo: Ptr(repo), Branch: Ptr(branch),
		GitHub: Ptr("https://github.com/" + repo), Download: download,
		Dependencies: Deps(deps), OptionalDependencies: Deps(toc.Get("OptionalDeps")),
		Readme: readme,
	}
	if haveAgents {
		rec.Agents = &agents
	}
	if release != nil {
		rec.Released = &release.Date
		rec.ReleaseURL = P(release.URL)
		rec.ReleaseNotesHTML = release.NotesHTML
	}
	if curse := toc.Get("X-Curse-Project-ID"); curse != "" && (spec.CurseForge == nil || *spec.CurseForge) {
		rec.CurseForge = Ptr("https://www.curseforge.com/projects/" + curse)
	}
	if spec.ForkOf != "" {
		rec.ForkOf = Ptr(spec.ForkOf)
	}
	logoPath := DefaultLogo
	if len(spec.Logo) > 0 {
		var s string
		if json.Unmarshal(spec.Logo, &s) == nil {
			logoPath = s
		} else {
			logoPath = "" // false: none
		}
	}
	if logoPath != "" {
		png, err := g.Get(fmt.Sprintf(rawURL, repo, branch, logoPath))
		if err != nil {
			return nil, err
		}
		if png != nil && bytes.HasPrefix(png, PNGMagic) && len(png) <= MaxLogo {
			// (the pages link to /logos/<name>.png?v=<logo>, so a new picture is fetched at once)
			sum := sha256.Sum256(png)
			rec.Logo = hex.EncodeToString(sum[:])[:12]
			rec.LogoPNG = base64.StdEncoding.EncodeToString(png)
		}
	}
	if kind == "library" {
		rec.LibStub = P(spec.LibStub)
		if spec.Dataset != "" {
			rec.Dataset = fmt.Sprintf(rawURL, repo, branch, spec.Dataset)
		}
		if rec.License == nil {
			rec.License = Ptr("MIT")
		}
	}
	return rec, nil
}

// LicenceOf is the licence a LICENSE file is, by its first lines (MIT, GPL-3.0...), or "".
func LicenceOf(text string) string {
	words := strings.Fields(text)
	if len(words) > 40 {
		words = words[:40]
	}
	head := strings.ToLower(strings.Join(words, " "))
	for _, l := range [][2]string{{"mit license", "MIT"}, {"gnu general public license version 3", "GPL-3.0"},
		{"gnu general public license version 2", "GPL-2.0"}, {"apache license", "Apache-2.0"},
		{"mozilla public license", "MPL-2.0"}, {"bsd 3-clause", "BSD-3-Clause"}, {"the unlicense", "Unlicense"},
		{"all rights reserved", "All rights reserved"}} {
		if strings.Contains(head, l[0]) {
			return l[1]
		}
	}
	return ""
}

// NowISO is the time now in UTC, to the second, as 2026-12-14T10:00:00Z.
func NowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }

var (
	isoDay      = regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
	faVersionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,39}$`)
	faPathRe    = regexp.MustCompile(`^[\w./:+-]+$`)
	sha256Re    = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

func dayOf(v any) *string {
	if s, ok := v.(string); ok && isoDay.MatchString(s) {
		return &s
	}
	return nil
}

// ParseFARelease is the program's newest release from its latest.json, or nil when the file is not one. The
// installer must be one of FAReleases; a field that is not what it should be becomes null.
func ParseFARelease(text string) *FARelease {
	if text == "" {
		return nil
	}
	var data map[string]any
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	if dec.Decode(&data) != nil || data == nil {
		return nil
	}
	version, _ := data["version"].(string)
	installer, _ := data["installer"].(string)
	if !faVersionRe.MatchString(version) {
		return nil
	}
	if !strings.HasPrefix(installer, FAReleases) || !faPathRe.MatchString(installer) {
		return nil
	}
	out := &FARelease{Version: version, Date: dayOf(data["date"]), Installer: installer, Changes: []Change{}}
	if n, ok := data["installer_size"].(json.Number); ok {
		if i, err := n.Int64(); err == nil && i > 0 {
			out.InstallerSize = &i
		}
	}
	if s, ok := data["installer_sha256"].(string); ok && sha256Re.MatchString(s) {
		out.InstallerSHA256 = Ptr(strings.ToLower(s))
	}
	changes, _ := data["changes"].([]any)
	for _, c := range changes {
		if len(out.Changes) == faChanges {
			break
		}
		m, ok := c.(map[string]any)
		if !ok {
			continue
		}
		v, ok1 := m["version"].(string)
		items, ok2 := m["items"].([]any)
		if !ok1 || !ok2 {
			continue
		}
		var kept []string
		for _, it := range items {
			if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
				kept = append(kept, s)
			}
		}
		if len(kept) > 0 {
			if r := []rune(v); len(r) > 40 {
				v = string(r[:40])
			}
			out.Changes = append(out.Changes, Change{Version: v, Date: dayOf(m["date"]), Items: kept})
		}
	}
	return out
}

// Build is the catalog snapshot. An addon whose repository can't be read now keeps its record from the previous
// snapshot, and so does the program's release when latest.json can't be read.
func Build(cfg *Config, g Getter, previous *Snapshot, logf func(string, ...any)) *Snapshot {
	if logf == nil {
		logf = log.Printf
	}
	old := map[string]*Addon{}
	if previous != nil {
		for _, a := range previous.Addons {
			old[a.Name] = a
		}
	}
	addons := make([]*Addon, len(cfg.Addons))
	var fa *FARelease
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	wg.Add(1)
	go func() {
		defer wg.Done()
		sem <- struct{}{}
		defer func() { <-sem }()
		text, _, err := getText(g, FALatest)
		if err != nil {
			logf("wowf: %v", err)
		} else {
			fa = ParseFARelease(text)
		}
		if fa == nil && previous != nil {
			fa = previous.FARelease
		}
	}()
	for i, spec := range cfg.Addons {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rec, err := ReadAddon(g, spec, cfg.Site)
			if err != nil {
				logf("wowf: %v", err)
				rec = old[spec.Name]
			}
			addons[i] = rec
		}()
	}
	wg.Wait()
	snap := &Snapshot{Site: cfg.Site, Generated: NowISO(), Addons: []*Addon{}, FARelease: fa}
	for _, a := range addons {
		if a != nil {
			snap.Addons = append(snap.Addons, a)
		}
	}
	return snap
}

// SortedKeys is a map's keys in order.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
