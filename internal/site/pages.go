// Package site makes the catalog's pages: HTML in every language of the game client (internal/texts), the page of
// the Forever Addons program (/app), and the text and JSON versions AI clients read (llms.txt, llms-full.txt,
// catalog.json, an addon's .md and .json).
package site

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

var (
	esc = markup.Esc
	S   = catalog.S
)

// noteKeys are the keys of an addon's notes to try for each language; the first that has a text wins.
var noteKeys = map[string][]string{"en": {"en"}, "ru": {"ru"}, "de": {"de"}, "fr": {"fr"}, "es": {"es", "mx"},
	"it": {"it"}, "pt-br": {"pt"}, "ko": {"ko"}, "zh-cn": {"zh"}, "zh-tw": {"tw"}}

// Quote percent-encodes s as Python's urllib.parse.quote(s, safe) does.
func Quote(s, safe string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~", c) >= 0 ||
			strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// DateText is an ISO date in a language: 14 December 2026, 14. Dezember 2026, 2026년 12월 14일; "" for none.
func DateText(iso, lang string) string {
	if len(iso) < 10 {
		return ""
	}
	m, err1 := strconv.Atoi(iso[5:7])
	d, err2 := strconv.Atoi(iso[8:10])
	t := texts.Lang(lang)
	months := t.List("months")
	if err1 != nil || err2 != nil || m < 1 || m > len(months) {
		return ""
	}
	return texts.Format(t.Str("date"), "d", d, "m", months[m-1], "y", iso[:4])
}

// NotesOf is an addon's short description in a language, English when it has none there.
func NotesOf(a *catalog.Addon, lang string) string {
	for _, key := range append(append([]string{}, noteKeys[lang]...), "en") {
		if v := a.Notes[key]; v != "" {
			return v
		}
	}
	return ""
}

// Sentence is the text with a full stop, for joining with the next sentence.
func Sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text[len(text)-1:], ".!?") || strings.HasSuffix(text, "…") {
		return text
	}
	return text + "."
}

// LogoURL is where the catalog serves the addon's logo (its hash in the query, so a new one is fetched at once);
// "" for an addon without one.
func LogoURL(a *catalog.Addon, base string) string {
	if a.Logo == "" {
		return ""
	}
	return fmt.Sprintf("%s/logos/%s.png?v=%s", strings.TrimRight(base, "/"), a.Name, a.Logo)
}

func logo(a *catalog.Addon, size int, cls string) string {
	if u := LogoURL(a, ""); u != "" {
		return fmt.Sprintf(`<img class="%s" src="%s" alt="" width="%d" height="%d" loading="lazy" decoding="async">`,
			cls, esc(u), size, size)
	}
	initial := ""
	for _, r := range a.Name {
		if unicode.IsUpper(r) {
			initial = string(r)
			break
		}
	}
	if initial == "" && a.Name != "" {
		initial = strings.ToUpper(string([]rune(a.Name)[:1]))
	}
	return fmt.Sprintf(`<span class="%s none" aria-hidden="true">%s</span>`, cls, esc(strings.ToUpper(initial)))
}

func tags(a *catalog.Addon, lang string) string {
	t := texts.Lang(lang)
	kinds, fl := t.Map("kind"), t.Map("flavors")
	var b strings.Builder
	fmt.Fprintf(&b, `<li class="tag kind-%s">%s</li>`, esc(a.Kind), esc(texts.Get(kinds, a.Kind)))
	for _, f := range a.Flavors {
		fmt.Fprintf(&b, `<li class="tag flavor-%s">%s</li>`, esc(f), esc(texts.Get(fl, f)))
	}
	return `<ul class="tags">` + b.String() + "</ul>"
}

// Uploaded reports whether the addon's newest version was uploaded to the site ("source": "upload"; an addon
// without a repository counts too). Forever Addons installs such an addon by its name in this catalog. (The site
// owner's upload under a GitHub-tracked name keeps that addon's repository, GitHub link and README.)
func Uploaded(a *catalog.Addon) bool {
	return a.Source == "upload" || S(a.Repo) == ""
}

// Homepage is the website its author gave for an addon (http or https only), or "".
func Homepage(a *catalog.Addon) string {
	u := S(a.Homepage)
	l := strings.ToLower(u)
	if strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
		return u
	}
	return ""
}

// FAInstallURL is the link that opens Forever Addons on this addon: by its GitHub repository (the form every
// released version knows), or by its name in this catalog for an uploaded one.
func FAInstallURL(a *catalog.Addon) string {
	if Uploaded(a) {
		return "foreveraddons://install?source=wowf&id=" + Quote(a.Name, "")
	}
	return "foreveraddons://install?source=github&id=" + Quote(S(a.Repo), "")
}

func actions(a *catalog.Addon, lang string, details bool) string {
	t := texts.Lang(lang)
	var b strings.Builder
	if dl := S(a.Download); dl != "" {
		fmt.Fprintf(&b, `<a class="btn primary" href="%s">%s %s</a>`, esc(dl), esc(t.Str("download")), esc(a.Version))
	}
	fmt.Fprintf(&b, `<a class="btn fa" href="%s" rel="nofollow">%s</a>`, esc(FAInstallURL(a)), esc(t.Str("install_in_fa")))
	if gh := S(a.GitHub); gh != "" {
		fmt.Fprintf(&b, `<a class="btn" href="%s" rel="noopener">GitHub</a>`, esc(gh))
	}
	if hp := Homepage(a); hp != "" {
		fmt.Fprintf(&b, `<a class="btn" href="%s" rel="noopener nofollow ugc">%s</a>`, esc(hp), esc(t.Str("website")))
	}
	if cf := S(a.CurseForge); cf != "" {
		fmt.Fprintf(&b, `<a class="btn" href="%s" rel="noopener">CurseForge</a>`, esc(cf))
	}
	if details {
		fmt.Fprintf(&b, `<a class="btn ghost" href="%s/addons/%s">%s</a>`, texts.Prefix(lang), esc(a.Name), esc(t.Str("details")))
	}
	return `<div class="actions">` + b.String() + "</div>"
}

// Page is what Layout needs besides the snapshot: the page's path without the language prefix ("/",
// "/addons/x", "/ai"), its title, body, description and extra head elements.
type Page struct {
	Path, Title, Body, Description, Head string
	// Script is the page's island bundle (/static/<Script>); "" for the default, app.js.
	Script string
}

// Layout is a whole HTML page.
func Layout(snap *catalog.Snapshot, lang string, p Page) string {
	t := texts.Lang(lang)
	url := strings.TrimRight(snap.Site.URL, "/")
	prefix := texts.Prefix(lang)
	var alternates, menu strings.Builder
	for _, l := range texts.Langs {
		fmt.Fprintf(&alternates, `<link rel="alternate" hreflang="%s" href="%s%s%s">`, texts.HTMLLang[l], url, texts.Prefix(l), p.Path)
		current := ""
		if l == lang {
			current = ` aria-current="true"`
		}
		fmt.Fprintf(&menu, `<li><a href="%s%s" lang="%s" hreflang="%s" data-lang="%s"%s>%s</a></li>`, texts.Prefix(l),
			esc(p.Path), texts.HTMLLang[l], texts.HTMLLang[l], l, current, esc(texts.T[l].Str("lang_name")))
	}
	fmt.Fprintf(&alternates, `<link rel="alternate" hreflang="x-default" href="%s%s">`, url, p.Path)
	title := p.Title
	if title != t.Str("title") {
		title = p.Title + " · " + t.Str("title")
	}
	description := p.Description
	if description == "" {
		description = t.Str("tagline")
	}
	script := p.Script
	if script == "" {
		script = "app.js"
	}
	footer := texts.Format(t.Str("footer"), "github", esc(snap.Site.GitHub), "source", esc(snap.Site.Source))
	updated := esc(texts.Format(t.Str("updated"), "date", DateText(snap.Generated, lang)))
	r := strings.NewReplacer(
		"{html_lang}", texts.HTMLLang[lang], "{page_title}", esc(title), "{description}", esc(description),
		"{url}", esc(url), "{prefix}", prefix, "{path}", esc(p.Path), "{alternates}", alternates.String(),
		"{ver}", AssetVersion("style.css"), "{head}", p.Head, "{site_title}", esc(t.Str("title")),
		"{ai_title}", esc(t.Str("ai_title")), "{nav_app}", esc(t.Str("nav_app")), "{nav_upload}", esc(t.Str("nav_upload")),
		"{nav_account}", esc(t.Str("nav_account")), "{lang_label}", esc(t.Str("lang_label")),
		"{lang_name}", esc(t.Str("lang_name")), "{menu}", menu.String(), "{body}", p.Body, "{footer}", footer,
		"{updated}", updated, "{script}", script, "{assets}", AssetVersion(script))
	return r.Replace(layoutHTML)
}

// AssetVersion is what a static file's address carries, so a new build is fetched at once: the hash of its bytes
// when known (SetAssetVersions), else the server's version.
func AssetVersion(name string) string {
	if v, ok := assetVersions[name]; ok {
		return v
	}
	return catalog.Version
}

var assetVersions = map[string]string{}

// SetAssetVersions sets the versions of the static files (name: hash).
func SetAssetVersions(v map[string]string) { assetVersions = v }

const layoutHTML = `<!DOCTYPE html>
<html lang="{html_lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{page_title}</title>
<meta name="description" content="{description}">
<meta property="og:title" content="{page_title}">
<meta property="og:description" content="{description}">
<meta property="og:url" content="{url}{prefix}{path}">
<link rel="canonical" href="{url}{prefix}{path}">
{alternates}
<link rel="alternate" type="text/plain" title="llms.txt" href="/llms.txt">
<link rel="alternate" type="application/json" title="catalog.json" href="/catalog.json">
<link rel="icon" href="/static/icon.svg" type="image/svg+xml">
<link rel="stylesheet" href="/static/style.css?v={ver}">
{head}
</head>
<body>
<header class="top">
<a class="brand" href="{prefix}/"><img src="/static/icon.svg" alt="" width="28" height="28"><span>{site_title}</span></a>
<nav><a href="{prefix}/app">{nav_app}</a><a href="{prefix}/ai">{ai_title}</a><a class="add" href="{prefix}/upload">{nav_upload}</a><a href="{prefix}/account" rel="nofollow">{nav_account}</a>
<details class="langs"><summary aria-label="{lang_label}" lang="{html_lang}">{lang_name}</summary><ul>{menu}</ul></details></nav>
</header>
<main>
{body}
</main>
<footer class="bottom">
<p>{footer}</p>
<p class="small">{updated} · <a href="/llms.txt">llms.txt</a> · <a href="/catalog.json">catalog.json</a> · <a href="{prefix}/ai">MCP</a></p>
</footer>
<script type="module" src="/static/{script}?v={assets}"></script>
</body>
</html>
`

// JSONLD is a <script type="application/ld+json"> with data in it.
func JSONLD(data pyjson.Obj) string {
	return `<script type="application/ld+json">` + strings.ReplaceAll(pyjson.Dumps(data), "</", `<\/`) + "</script>"
}

// DataIsland is a <script type="application/json"> with data for the page's islands (not run: CSP allows it).
func DataIsland(id string, data any) string {
	body, err := pyjson.Marshal(data)
	if err != nil {
		return ""
	}
	return `<script type="application/json" id="` + esc(id) + `">` + strings.ReplaceAll(string(body), "</", `<\/`) + "</script>"
}
