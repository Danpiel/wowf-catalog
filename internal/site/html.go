package site

import (
	"fmt"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

// searchText is what the index's filter looks through for a card: name, title, author, notes, game names.
func searchText(a *catalog.Addon, lang string) string {
	t := texts.Lang(lang)
	fl := t.Map("flavors")
	parts := []string{a.Name, a.Title, S(a.Author), NotesOf(a, lang), NotesOf(a, "en")}
	for _, f := range a.Flavors {
		parts = append(parts, texts.Get(fl, f))
	}
	return strings.ToLower(strings.Join(parts, " "))
}

// Card is an addon's card on the index.
func Card(a *catalog.Addon, lang string) string {
	t := texts.Lang(lang)
	notes := NotesOf(a, lang)
	when := DateText(S(a.Released), lang)
	// the version and the date each stay whole and go under the name, onto two lines when the card is narrow
	meta := `<span class="v">` + esc(a.Version) + `</span>`
	if when != "" {
		meta += `<span class="when">` + esc(when) + `</span>`
	}
	if S(a.Download) == "" {
		meta = `<span class="when">` + esc(t.Str("no_release")) + `</span>`
	}
	prefix, name := texts.Prefix(lang), esc(a.Name)
	return fmt.Sprintf(`<article class="card" data-search="%s" data-name="%s" data-kind="%s" data-flavors="%s" data-released="%s">
<header><a class="logo-link" href="%s/addons/%s" tabindex="-1" aria-hidden="true">%s</a><div class="head"><h3><a href="%s/addons/%s">%s</a></h3><p class="ver">%s</p></div></header>
<p class="notes">%s</p>
%s
%s
</article>`, esc(searchText(a, lang)), name, esc(a.Kind), esc(strings.Join(a.Flavors, " ")), esc(S(a.Released)),
		prefix, name, logo(a, 64, "logo"), prefix, name, name, meta, esc(notes), tags(a, lang), actions(a, lang, true))
}

// IndexPage is the catalog's front page: every addon and library as a card, with the filter.
func IndexPage(snap *catalog.Snapshot, lang string) string {
	t := texts.Lang(lang)
	prefix := texts.Prefix(lang)
	var addons, libs []string
	for _, a := range snap.Addons {
		if a.Kind == "library" {
			libs = append(libs, Card(a, lang))
		} else {
			addons = append(addons, Card(a, lang))
		}
	}
	fl := t.Map("flavors")
	games := pyjson.Obj{}
	for _, f := range []string{"forever", "retail", "classic"} {
		games = append(games, pyjson.KV{K: f, V: texts.Get(fl, f)})
	}
	island := DataIsland("catalog-ui", pyjson.Obj{
		{K: "lang", V: lang},
		{K: "filter", V: t.Str("filter")},
		{K: "nothing", V: t.Str("nothing")},
		{K: "games", V: games},
		{K: "all", V: t.Str("all")},
		{K: "addons", V: t.Str("addons")},
		{K: "libraries", V: t.Str("libraries")},
		{K: "game", V: t.Str("game")},
		{K: "any_game", V: t.Str("any_game")},
		{K: "sort_name", V: t.Str("sort_name")},
		{K: "sort_new", V: t.Str("sort_new")},
	})
	body := fmt.Sprintf(`<section class="hero">
<h1>%s</h1>
<p class="lead">%s</p>
<input id="filter" type="search" placeholder="%s" aria-label="%s" autocomplete="off">
<div id="catalog-tools" class="tools" hidden></div>
</section>
<section class="fa-promo">
<img src="/static/fa-icon.png" alt="" width="40" height="40">
<div><h2>Forever Addons</h2><p>%s</p></div>
<a class="btn primary" href="%s/app">%s</a>
</section>
<section class="group" id="addons">
<h2>%s</h2>
<div class="grid">%s</div>
</section>
<section class="group" id="libraries">
<h2>%s</h2>
<p class="sub">%s</p>
<div class="grid">%s</div>
</section>
<p class="nothing" hidden>%s</p>
<section class="ai-teaser">
<h2>%s</h2>
<p>%s</p>
<p><code>%s/mcp</code> · <a href="/llms.txt">llms.txt</a> · <a href="%s/ai">%s →</a></p>
</section>
%s`, esc(t.Str("hero")), esc(t.Str("tagline")), esc(t.Str("filter")), esc(t.Str("filter")),
		esc(t.Str("fa_text")), prefix, esc(t.Str("fa_btn")),
		esc(t.Str("addons")), strings.Join(addons, "\n"),
		esc(t.Str("libraries")), esc(t.Str("libraries_intro")), strings.Join(libs, "\n"), esc(t.Str("nothing")),
		esc(t.Str("ai_title")), esc(t.Str("ai_teaser")), esc(snap.Site.URL), prefix, esc(t.Str("ai_more")), island)
	items := []any{}
	for i, a := range snap.Addons {
		items = append(items, pyjson.Obj{{K: "@type", V: "ListItem"}, {K: "position", V: i + 1},
			{K: "url", V: fmt.Sprintf("%s/addons/%s", snap.Site.URL, a.Name)}, {K: "name", V: a.Name}})
	}
	ld := pyjson.Obj{{K: "@context", V: "https://schema.org"}, {K: "@type", V: "ItemList"}, {K: "name", V: t.Str("title")},
		{K: "itemListElement", V: items}}
	return Layout(snap, lang, Page{Path: "/", Title: t.Str("title"), Body: body, Head: JSONLD(ld)})
}

// EmbedSnippet is how an addon embeds the library: its toc lines, the BigWigs packager's externals (only for one
// with a GitHub repository) and the LibStub call.
func EmbedSnippet(a *catalog.Addon) string {
	major := S(a.LibStub)
	if major == "" {
		major = a.Name + "-1.0"
	}
	pkgmeta := ""
	if S(a.Repo) != "" {
		pkgmeta = fmt.Sprintf("# .pkgmeta\nexternals:\n  Libs/%s:\n    url: https://github.com/%s.git\n    tag: latest\n\n", a.Name, S(a.Repo))
	}
	return fmt.Sprintf("## Interface: 16001\nLibs\\LibStub\\LibStub.lua\nLibs\\%s\\lib.xml\n\n", a.Name) + pkgmeta +
		fmt.Sprintf("-- Lua\nlocal lib = LibStub(\"%s\")", major)
}

// AddonPage is one addon's page.
func AddonPage(snap *catalog.Snapshot, a *catalog.Addon, lang string) string {
	t := texts.Lang(lang)
	site := snap.Site
	notes := NotesOf(a, lang)
	type fact struct{ k, v string }
	var facts []fact
	if a.Version != "" {
		facts = append(facts, fact{t.Str("version"), esc(a.Version)})
	}
	if S(a.Released) != "" {
		facts = append(facts, fact{t.Str("released"), esc(DateText(S(a.Released), lang))})
	}
	if len(a.Flavors) > 0 {
		fl := t.Map("flavors")
		names := make([]string, len(a.Flavors))
		for i, f := range a.Flavors {
			names[i] = texts.Get(fl, f)
		}
		facts = append(facts, fact{t.Str("game"), esc(strings.Join(names, ", "))})
	}
	if S(a.License) != "" {
		facts = append(facts, fact{t.Str("licence"), esc(S(a.License))})
	}
	if S(a.Author) != "" {
		facts = append(facts, fact{t.Str("author"), esc(S(a.Author))})
	}
	if S(a.LibStub) != "" {
		facts = append(facts, fact{"LibStub", "<code>" + esc(S(a.LibStub)) + "</code>"})
	}
	fork := ""
	if S(a.ForkOf) != "" {
		fork = `<p class="fork">` + esc(texts.Format(t.Str("fork_of"), "x", S(a.ForkOf))) + "</p>"
	}
	var sections []string
	fa := texts.Prefix(lang) + "/app"
	var install []string
	if Uploaded(a) {
		install = append(install, "<p>"+texts.Format(t.Str("install_fa_wowf"), "fa", esc(fa), "name", esc(a.Name))+"</p>")
		if S(a.Download) != "" {
			install = append(install, "<p>"+t.Str("install_zip")+"</p>")
		}
	} else {
		install = append(install, "<p>"+texts.Format(t.Str("install_fa"), "fa", esc(fa), "github", esc(S(a.GitHub)))+"</p>")
		if S(a.Download) != "" {
			install = append(install, "<p>"+t.Str("install_zip")+"</p>")
		} else {
			install = append(install, "<p>"+t.Str("install_src")+"</p>")
		}
	}
	sections = append(sections, fmt.Sprintf(`<section class="box"><h2>%s</h2>%s</section>`, esc(t.Str("install")), strings.Join(install, "")))
	if a.Kind == "library" {
		intro := t.Str("embed_intro")
		if S(a.Repo) == "" {
			intro = t.Str("embed_intro_zip")
		}
		parts := []string{"<p>" + esc(intro) + "</p>", "<pre><code>" + esc(EmbedSnippet(a)) + "</code></pre>"}
		if S(a.Agents) != "" && S(a.GitHub) != "" {
			branch := S(a.Branch)
			if branch == "" {
				branch = "main"
			}
			parts = append(parts, fmt.Sprintf(`<p>%s <a href="%s/blob/%s/AGENTS.md">AGENTS.md</a></p>`, esc(t.Str("agents_note")),
				esc(S(a.GitHub)), esc(branch)))
		}
		if a.Dataset != "" {
			parts = append(parts, fmt.Sprintf(`<p>%s <a href="%s">%s</a></p>`, esc(t.Str("dataset")), esc(a.Dataset),
				esc(a.Dataset[strings.LastIndex(a.Dataset, "/")+1:])))
		}
		sections = append(sections, fmt.Sprintf(`<section class="box"><h2>%s</h2>%s</section>`, esc(t.Str("embed")), strings.Join(parts, "")))
	}
	if a.ReleaseNotesHTML != "" {
		sections = append(sections, fmt.Sprintf(`<section class="box notes-html"><h2>%s</h2>%s</section>`,
			esc(texts.Format(t.Str("whats_new"), "version", a.Version)), a.ReleaseNotesHTML))
	}
	if a.Readme != "" {
		branch := S(a.Branch)
		if branch == "" {
			branch = "main"
		}
		sections = append(sections, fmt.Sprintf(`<section class="readme"><h2 class="label">%s</h2>%s</section>`,
			esc(t.Str("readme")), markup.Markdown(a.Readme, S(a.Repo), branch, 1)))
	}
	var fb strings.Builder
	for _, f := range facts {
		fmt.Fprintf(&fb, "<div><dt>%s</dt><dd>%s</dd></div>", esc(f.k), f.v)
	}
	body := fmt.Sprintf(`<nav class="crumbs"><a href="%s/">← %s</a></nav>
<section class="hero addon">
<div class="title">%s<h1>%s</h1></div>
<p class="lead">%s</p>
%s
%s
<dl class="facts">%s</dl>
%s
</section>
%s`, texts.Prefix(lang), esc(t.Str("all")), logo(a, 96, "logo big"), esc(a.Name), esc(notes), fork, tags(a, lang),
		fb.String(), actions(a, lang, false), strings.Join(sections, "\n"))
	ld := pyjson.Obj{{K: "@context", V: "https://schema.org"}, {K: "@type", V: "SoftwareApplication"}, {K: "name", V: a.Name},
		{K: "description", V: NotesOf(a, "en")}, {K: "applicationCategory", V: "GameApplication"},
		{K: "operatingSystem", V: "World of Warcraft"}, {K: "softwareVersion", V: a.Version},
		{K: "url", V: fmt.Sprintf("%s/addons/%s", site.URL, a.Name)}, {K: "isAccessibleForFree", V: true}}
	if S(a.GitHub) != "" {
		ld = append(ld, pyjson.KV{K: "codeRepository", V: S(a.GitHub)})
	}
	author := S(a.Author)
	if author == "" && !Uploaded(a) {
		author = site.Author
	}
	if author != "" {
		ld = append(ld, pyjson.KV{K: "author", V: pyjson.Obj{{K: "@type", V: "Person"}, {K: "name", V: author}}})
	}
	if hp := Homepage(a); hp != "" {
		ld = append(ld, pyjson.KV{K: "sameAs", V: hp})
	}
	if S(a.Download) != "" {
		ld = append(ld, pyjson.KV{K: "downloadUrl", V: S(a.Download)})
	}
	if S(a.License) != "" {
		ld = append(ld, pyjson.KV{K: "license", V: S(a.License)})
	}
	image := LogoURL(a, site.URL)
	if image != "" {
		ld = append(ld, pyjson.KV{K: "image", V: image})
	}
	head := JSONLD(ld) + fmt.Sprintf(`<link rel="alternate" type="text/markdown" href="/addons/%s.md"><link rel="alternate" type="application/json" href="/addons/%s.json">`,
		esc(a.Name), esc(a.Name))
	if image != "" {
		head += `<meta property="og:image" content="` + esc(image) + `">`
	}
	return Layout(snap, lang, Page{Path: "/addons/" + a.Name, Title: a.Name, Body: body, Description: notes, Head: head})
}

// AIPage is /ai: how AI agents connect to the catalog.
func AIPage(snap *catalog.Snapshot, lang string) string {
	a := texts.AI[lang]
	url := strings.TrimRight(snap.Site.URL, "/")
	cfg := pyjson.DumpsIndent(pyjson.Obj{{K: "mcpServers", V: pyjson.Obj{{K: "wowf", V: pyjson.Obj{
		{K: "type", V: "http"}, {K: "url", V: url + "/mcp"}}}}}}, 2)
	var libs strings.Builder
	for _, x := range snap.Addons {
		if x.Kind == "library" && S(x.Agents) != "" && S(x.GitHub) != "" {
			branch := S(x.Branch)
			if branch == "" {
				branch = "main"
			}
			fmt.Fprintf(&libs, `<li><a href="%s/blob/%s/AGENTS.md">%s</a></li>`, esc(S(x.GitHub)), esc(branch), esc(x.Name))
		}
	}
	var text strings.Builder
	for _, p := range a.Pairs("text") {
		fmt.Fprintf(&text, `<li><a href="%s"><code>%s</code></a>: %s</li>`, strings.ReplaceAll(p[0], "&lt;name&gt;", "dLootTable"), p[0], esc(p[1]))
	}
	body := fmt.Sprintf(`<section class="hero">
<h1>%s</h1>
<p class="lead">%s</p>
</section>
<section class="box"><h2>%s</h2><p>%s</p><pre><code>%s/mcp</code></pre><p>%s</p></section>
<section class="box"><h2>%s</h2>
<p>%s</p><pre><code>claude mcp add --transport http wowf %s/mcp</code></pre>
<p>%s</p><pre><code>%s</code></pre>
<p>%s</p>
<p>%s</p><pre><code>claude mcp add --transport http forever-addons-catalog %s/mcp/author</code></pre></section>
<section class="box"><h2>%s</h2><ul>%s</ul></section>
<section class="box"><h2>%s</h2><p>%s</p><ul>%s</ul></section>`,
		esc(a.Str("title")), esc(a.Str("lead")), esc(a.Str("mcp_h")), esc(a.Str("mcp")), esc(url), a.Str("tools"),
		esc(a.Str("connect_h")), esc(a.Str("claude_code")), esc(url), esc(a.Str("json_cfg")), esc(cfg), esc(a.Str("web")),
		esc(a.Str("author")), esc(url), esc(a.Str("text_h")), text.String(), esc(a.Str("libs_h")), esc(a.Str("libs")), libs.String())
	return Layout(snap, lang, Page{Path: "/ai", Title: a.Str("title"), Body: body, Description: a.Str("lead")})
}

// FAMCPCommand is the command "Settings → MCP" in the program shows, with the user's own token in it.
const FAMCPCommand = `claude mcp add --scope user --transport http forever-addons http://127.0.0.1:47616/mcp --header "Authorization: Bearer <token>"`

const svg = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">%s</svg>`

// the icons of the feature tiles: a magnifier, two arrows in a circle, an archive with a shield, a chat bubble
var icons = []string{
	`<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5 21 21"/>`,
	`<path d="M20 11a8 8 0 0 0-14.3-4.9L4 8"/><path d="M4 3v5h5"/><path d="M4 13a8 8 0 0 0 14.3 4.9L20 16"/><path d="M20 21v-5h-5"/>`,
	`<path d="M12 3 5 6v5c0 4.5 2.9 8.3 7 10 4.1-1.7 7-5.5 7-10V6z"/><path d="m9 12 2 2 4-4"/>`,
	`<path d="M4 5h16v11H9l-5 4z"/><path d="M8 9.5h8M8 12.5h5"/>`,
}

var downloadIcon = fmt.Sprintf(svg, `<path d="M12 3v12m0 0-5-5m5 5 5-5M4 20h16"/>`)

// SizeText is an installer's size in MB the way the language writes it (12.7 MB, 12,7 МБ); "" for none.
func SizeText(size int64, lang string) string {
	if size == 0 {
		return ""
	}
	t := texts.Lang(lang)
	mb := strings.Replace(fmt.Sprintf("%.1f", float64(size)/1048576), ".", t.Str("decimal"), 1)
	return texts.Format(t.Str("app_size"), "mb", mb)
}

// AppPage is the page of Forever Addons, the addon manager for Windows: the download (its newest release; the
// folder of every release when that is unknown), a screenshot, what it does, and below what's new and how AI
// assistants connect to it, folded.
func AppPage(snap *catalog.Snapshot, lang string) string {
	t := texts.Lang(lang)
	url := strings.TrimRight(snap.Site.URL, "/")
	fa := snap.FARelease
	if fa == nil {
		fa = &catalog.FARelease{}
	}
	installer := fa.Installer
	if installer == "" {
		installer = catalog.FAReleases
	}
	var size int64
	if fa.InstallerSize != nil {
		size = *fa.InstallerSize
	}
	var meta strings.Builder
	for _, m := range []string{fa.Version, DateText(catalog.S(fa.Date), lang), SizeText(size, lang)} {
		if m != "" {
			meta.WriteString("<span>" + esc(m) + "</span>")
		}
	}
	metaHTML := ""
	if meta.Len() > 0 {
		metaHTML = "<small>" + meta.String() + "</small>"
	}
	var tiles strings.Builder
	for i, icon := range icons {
		fmt.Fprintf(&tiles, `<div class="feature"><span class="ico">%s</span><h2>%s</h2><p>%s</p></div>`, fmt.Sprintf(svg, icon),
			esc(t.Str(fmt.Sprintf("app_f%d_h", i+1))), esc(t.Str(fmt.Sprintf("app_f%d", i+1))))
	}
	var links, more []string
	if len(fa.Changes) > 0 {
		whatsNew := texts.Format(t.Str("whats_new"), "version", fa.Version)
		links = append(links, `<a href="#changes">`+esc(whatsNew)+"</a>")
		var versions strings.Builder
		for _, c := range fa.Changes {
			when := ""
			if catalog.S(c.Date) != "" {
				when = ` <span class="when">` + esc(DateText(catalog.S(c.Date), lang)) + "</span>"
			}
			var items strings.Builder
			for _, item := range c.Items {
				items.WriteString("<li>" + markup.Inline(item, markup.Links{}) + "</li>")
			}
			fmt.Fprintf(&versions, `<h3>%s%s</h3><ul lang="ru">%s</ul>`, esc(c.Version), when, items.String())
		}
		note := ""
		if lang != "ru" {
			note = `<p class="sub">` + esc(t.Str("app_changes_ru")) + "</p>"
		}
		more = append(more, fmt.Sprintf(`<details class="box more" id="changes"><summary>%s</summary>%s%s</details>`,
			esc(whatsNew), note, versions.String()))
	}
	links = append(links, `<a href="#mcp">`+esc(t.Str("app_f4_h"))+"</a>")
	more = append(more, fmt.Sprintf(`<details class="box more" id="mcp"><summary>%s</summary><p>%s</p><pre><code>%s</code></pre><p>%s</p></details>`,
		esc(t.Str("app_f4_h")), t.Str("app_mcp"), esc(FAMCPCommand), texts.Format(t.Str("app_mcp_catalog"), "ai", esc(texts.Prefix(lang)+"/ai"))))
	sha := ""
	if catalog.S(fa.InstallerSHA256) != "" {
		sha = fmt.Sprintf(`<p class="sha">%s <code>%s</code></p>`, esc(t.Str("app_sha")), esc(*fa.InstallerSHA256))
	}
	body := fmt.Sprintf(`<section class="app-hero">
<img class="app-icon" src="/static/fa-icon.png" alt="" width="88" height="88">
<h1>Forever Addons</h1>
<p class="lead">%s</p>
<a class="download" href="%s">%s<span><b>%s</b>%s</span></a>
<p class="note">%s</p>
</section>
<figure class="shot"><img src="/static/fa-screenshot.png?v=%s" alt="%s" width="1920" height="1200" decoding="async"></figure>
<section class="features">%s</section>
<section class="app-end">
<p>%s</p>
<p class="links">%s</p>
%s
</section>
%s`, esc(t.Str("app_pitch")), esc(installer), downloadIcon, esc(t.Str("app_download")), metaHTML, esc(t.Str("app_note")),
		catalog.Version, esc(t.Str("app_shot_alt")), tiles.String(), esc(t.Str("app_end")), strings.Join(links, ""), sha,
		strings.Join(more, "\n"))
	ld := pyjson.Obj{{K: "@context", V: "https://schema.org"}, {K: "@type", V: "SoftwareApplication"}, {K: "name", V: "Forever Addons"},
		{K: "description", V: t.Str("app_pitch")}, {K: "applicationCategory", V: "UtilitiesApplication"},
		{K: "operatingSystem", V: "Windows 10, Windows 11"}, {K: "url", V: fmt.Sprintf("%s%s/app", url, texts.Prefix(lang))},
		{K: "image", V: url + "/static/fa-icon.png"}, {K: "screenshot", V: url + "/static/fa-screenshot.png"},
		{K: "author", V: pyjson.Obj{{K: "@type", V: "Person"}, {K: "name", V: snap.Site.Author}}}, {K: "isAccessibleForFree", V: true},
		{K: "offers", V: pyjson.Obj{{K: "@type", V: "Offer"}, {K: "price", V: "0"}, {K: "priceCurrency", V: "USD"}}},
		{K: "downloadUrl", V: installer}}
	if fa.Version != "" {
		ld = append(ld, pyjson.KV{K: "softwareVersion", V: fa.Version})
	}
	if catalog.S(fa.Date) != "" {
		ld = append(ld, pyjson.KV{K: "datePublished", V: *fa.Date})
	}
	if size > 0 {
		ld = append(ld, pyjson.KV{K: "fileSize", V: SizeText(size, "en")})
	}
	head := JSONLD(ld) + `<meta property="og:image" content="` + esc(url) + `/static/fa-screenshot.png">`
	return Layout(snap, lang, Page{Path: "/app", Title: t.Str("app_title"), Body: body, Description: t.Str("app_pitch"), Head: head})
}
