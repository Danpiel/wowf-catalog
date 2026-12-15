package tests

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

var esc = markup.Esc

// ---------------------------------------------------------------------- markup

func TestMarkupBlocks(t *testing.T) {
	md := "# Title\n\nSome *text* and **bold** with `code <x>`.\n\n- one\n  continued\n- two\n  - nested\n- three\n\n" +
		"```lua\nlocal x = \"<b>\"\n```\n\n| a | b |\n|---|---|\n| 1 | 2 \\| 3 |\n\n> quoted\n"
	out := markup.Markdown(md, "Danpiel/x", "main", 1)
	for _, want := range []string{`<h2 id="title">Title</h2>`, "<em>text</em>", "<strong>bold</strong>",
		"<code>code &lt;x&gt;</code>", "<ul><li>one continued</li><li>two<ul><li>nested</li></ul></li><li>three</li></ul>",
		`<pre><code class="language-lua">local x = &quot;&lt;b&gt;&quot;</code></pre>`, "<td>2 | 3</td>",
		"<blockquote><p>quoted</p></blockquote>"} {
		has(t, out, want)
	}
}

func TestMarkupLinks(t *testing.T) {
	out := markup.Markdown("[notice](NOTICE.md) [web](https://x.org) [bad](javascript:alert(1)) ![i](img/a.png) <https://y.org>",
		"Danpiel/x", "main", 0)
	has(t, out, `href="https://github.com/Danpiel/x/blob/main/NOTICE.md"`)
	has(t, out, `href="https://x.org" rel="noopener"`)
	hasNot(t, out, "javascript:")
	has(t, out, `src="https://raw.githubusercontent.com/Danpiel/x/main/img/a.png"`)
	has(t, out, `<a href="https://y.org" rel="noopener">https://y.org</a>`)
}

func TestMarkupEscaping(t *testing.T) {
	out := markup.Markdown("<script>alert(1)</script> & <b>x</b>", "", "main", 0)
	hasNot(t, out, "<script>")
	has(t, out, "&lt;script&gt;")
	has(t, markup.Markdown("snake_case_name stays", "", "main", 0), "snake_case_name")
}

func TestCleanHTML(t *testing.T) {
	out := markup.CleanHTML(`<p onclick="x">hi <script>bad()</script><a href="javascript:x">l</a> <b>b</b></p><img src=x>`)
	equal(t, out, "<p>hi <a>l</a> <strong>b</strong></p>")
	equal(t, markup.HTMLToText("<ul><li>a</li><li>b &amp; c</li></ul>"), "- a\n- b & c")
}

// ---------------------------------------------------------------------- reading GitHub

func TestToc(t *testing.T) {
	toc := catalog.ParseToc("## Title: |cFFFFFFFFd|r|cFFE6B85CLootTable|r\n## Interface: 120100, 16001\n## Notes-ruRU: Привет\n")
	equal(t, catalog.StripColors(toc.Get("Title")), "dLootTable")
	equal(t, strings.Join(catalog.FlavorsOf(toc.Get("Interface")), ","), "forever,retail")
	equal(t, strings.Join(catalog.FlavorsOf("11508, 16001"), ","), "forever,classic")
	equal(t, toc.Get("Notes-ruRU"), "Привет")
	equal(t, catalog.LicenceOf("MIT License\n\nCopyright"), "MIT")
}

func TestAtom(t *testing.T) {
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><updated>2026-12-14T13:15:30Z</updated>` +
		`<link rel="alternate" href="https://github.com/Danpiel/L/releases/tag/v2026.12.14.2"/>` +
		`<title>2026.12.14.2</title><content type="html">&lt;ul&gt;&lt;li&gt;x&lt;/li&gt;&lt;/ul&gt;</content>` +
		`</entry></feed>`
	rel := catalog.ParseAtom(atom)
	if rel == nil {
		t.Fatal("no release")
	}
	equal(t, rel.Tag, "v2026.12.14.2")
	equal(t, rel.NotesHTML, "<ul><li>x</li></ul>")
	if catalog.ParseAtom("not xml") != nil {
		t.Error("not xml gave a release")
	}
}

// fakeRepo answers a toc and, at .github/logo.png, logo.
type fakeRepo struct{ logo []byte }

func (r fakeRepo) Get(url string) ([]byte, error) {
	if strings.HasSuffix(url, ".toc") {
		return []byte("## Interface: 16001\n## Title: X\n## Version: 1.0\n"), nil
	}
	if strings.HasSuffix(url, "/main/.github/logo.png") {
		return r.logo, nil
	}
	return nil, nil
}

func TestLogo(t *testing.T) {
	spec := &catalog.Spec{Name: "X", Repo: "Danpiel/X", Branch: "main"}
	rec, err := catalog.ReadAddon(fakeRepo{logoPNG}, spec, snap.Site)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, rec.Source, "github")
	png, _ := base64.StdEncoding.DecodeString(rec.LogoPNG)
	equal(t, string(png), string(logoPNG))
	equal(t, len(rec.Logo), 12)
	big := append(append([]byte{}, catalog.PNGMagic...), make([]byte, catalog.MaxLogo)...)
	for i, bad := range [][]byte{nil, []byte("<html>not a png</html>"), big} {
		rec, err := catalog.ReadAddon(fakeRepo{bad}, spec, snap.Site)
		if err != nil || rec.Logo != "" || rec.LogoPNG != "" {
			t.Errorf("bad logo %d was taken", i)
		}
	}
	noLogo := *spec
	noLogo.Logo = json.RawMessage("false")
	rec, _ = catalog.ReadAddon(fakeRepo{logoPNG}, &noLogo, snap.Site)
	equal(t, rec.Logo, "")
}

type down struct{}

func (down) Get(url string) ([]byte, error) { return nil, &catalog.FetchError{Msg: "down"} }

func quiet(string, ...any) {}

func TestBuildKeepsOldRecords(t *testing.T) {
	cfg := &catalog.Config{Site: snap.Site, Addons: []*catalog.Spec{{Name: "dMouseOverCasts", Repo: "Danpiel/dMouseOverCasts"}}}
	s := catalog.Build(cfg, down{}, snapshot(), quiet)
	if len(s.Addons) != 1 || s.Addons[0].Name != "dMouseOverCasts" {
		t.Fatalf("addons: %v", s.Addons)
	}
	if !reflect.DeepEqual(s.FARelease, snap.FARelease) {
		t.Error("fa_release was not kept")
	}
}

// faSite answers latest.json (or fails); every repository is down.
type faSite struct {
	answer []byte
	err    error
}

func (s faSite) Get(url string) ([]byte, error) {
	if url != catalog.FALatest {
		return nil, &catalog.FetchError{Msg: "down"}
	}
	return s.answer, s.err
}

func TestFARelease(t *testing.T) {
	installer := catalog.FAReleases + "ForeverAddons-Setup-0.1.12.exe"
	changes := []any{}
	for _, i := range []int{9, 8, 7, 6} {
		changes = append(changes, map[string]any{"version": fmt.Sprintf("0.1.%d", i), "date": fmt.Sprintf("2026-12-0%d", i),
			"items": []any{fmt.Sprintf("x%d", i), 5, ""}})
	}
	latest := jsonText(t, map[string]any{"version": "0.1.12", "date": "2026-12-10", "installer": installer,
		"installer_sha256": strings.Repeat("A5", 32), "installer_size": 13271552, "page": "https://addons.danpiel.net/",
		"notes": "", "changes": changes})
	rel := catalog.ParseFARelease(latest)
	want := map[string]any{"version": "0.1.12", "date": "2026-12-10", "installer": installer, "installer_size": 13271552.0,
		"installer_sha256": strings.Repeat("a5", 32), "changes": []any{
			map[string]any{"version": "0.1.9", "date": "2026-12-09", "items": []any{"x9"}},
			map[string]any{"version": "0.1.8", "date": "2026-12-08", "items": []any{"x8"}},
			map[string]any{"version": "0.1.7", "date": "2026-12-07", "items": []any{"x7"}}}}
	if got := generic(t, rel); !reflect.DeepEqual(got, want) {
		t.Errorf("fa_release: %v", got)
	}
	for _, bad := range []string{"", "not json", "[]", jsonText(t, map[string]any{"installer": installer}),
		jsonText(t, map[string]any{"version": "0.1.12", "installer": "https://example.org/ForeverAddons-Setup.exe"}),
		jsonText(t, map[string]any{"version": "0.1.12", "installer": catalog.FAReleases + `x".exe`}),
		jsonText(t, map[string]any{"version": "<b>", "installer": installer})} {
		if catalog.ParseFARelease(bad) != nil {
			t.Errorf("taken: %s", bad)
		}
	}
	odd := catalog.ParseFARelease(jsonText(t, map[string]any{"version": "1.0", "installer": installer,
		"installer_size": "big", "installer_sha256": "no", "date": "soon", "changes": "none"}))
	wantOdd := map[string]any{"version": "1.0", "date": nil, "installer": installer, "installer_size": nil,
		"installer_sha256": nil, "changes": []any{}}
	if got := generic(t, odd); !reflect.DeepEqual(got, wantOdd) {
		t.Errorf("odd: %v", got)
	}

	cfg := &catalog.Config{Site: snap.Site, Addons: []*catalog.Spec{{Name: "dMouseOverCasts", Repo: "Danpiel/dMouseOverCasts"}}}
	if got := catalog.Build(cfg, faSite{answer: []byte(latest)}, snapshot(), quiet).FARelease; !reflect.DeepEqual(got, rel) {
		t.Errorf("build: %v", got)
	}
	for _, s := range []faSite{{err: &catalog.FetchError{Msg: "down"}}, {}, {answer: []byte("<html>maintenance</html>")}} {
		if got := catalog.Build(cfg, s, snapshot(), quiet).FARelease; !reflect.DeepEqual(got, snap.FARelease) {
			t.Errorf("%v: fa_release not kept", s)
		}
		if got := catalog.Build(cfg, s, nil, quiet).FARelease; got != nil {
			t.Errorf("%v: fa_release from nothing", s)
		}
	}
}

// ---------------------------------------------------------------------- pages

func TestIndex(t *testing.T) {
	for _, lang := range texts.Langs {
		out := site.IndexPage(snap, lang)
		has(t, out, fmt.Sprintf(`<html lang="%s">`, texts.HTMLLang[lang]), lang)
		for _, a := range snap.Addons {
			has(t, out, ">"+a.Name+"</a></h3>", lang)
		}
	}
	has(t, site.IndexPage(snap, "ru"), "Аддоны")
}

var (
	placeholderRe = regexp.MustCompile(`\{\w+\}`)
	tagRe         = regexp.MustCompile(`</?\w+`)
	strayRe       = regexp.MustCompile(`\{(date|version|x|fa|github|source|d|m|y|name|mb|ai)\}`)
)

func sorted(list []string) string {
	sort.Strings(list)
	return strings.Join(list, " ")
}

func keys(m texts.Table) string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return sorted(out)
}

// TestAllLanguages: every language has every text of English (no key missing), keeps its placeholders and tags,
// and renders the pages without an English key or a stray placeholder showing.
func TestAllLanguages(t *testing.T) {
	equal(t, strings.Join(texts.Langs, " "), "en ru de fr es it pt-br ko zh-cn zh-tw")
	dates := map[string]string{"en": "14 December 2026", "ru": "14 декабря 2026", "de": "14. Dezember 2026",
		"fr": "14 décembre 2026", "es": "14 de diciembre de 2026", "it": "14 dicembre 2026",
		"pt-br": "14 de dezembro de 2026", "ko": "2026년 12월 14일", "zh-cn": "2026年12月14日", "zh-tw": "2026年12月14日"}
	for _, lang := range texts.Langs {
		tt, ai := texts.T[lang], texts.AI[lang]
		equal(t, keys(tt), keys(texts.T["en"]), lang)
		equal(t, keys(ai), keys(texts.AI["en"]), lang)
		equal(t, len(tt.List("months")), 12, lang)
		equal(t, len(ai.List("text")), 5, lang)
		for key, en := range texts.T["en"] {
			if s, ok := en.(string); ok {
				equal(t, sorted(placeholderRe.FindAllString(tt.Str(key), -1)), sorted(placeholderRe.FindAllString(s, -1)), lang, key)
				equal(t, sorted(tagRe.FindAllString(tt.Str(key), -1)), sorted(tagRe.FindAllString(s, -1)), lang, key)
			}
		}
		for key, en := range texts.AI["en"] {
			if s, ok := en.(string); ok {
				equal(t, sorted(tagRe.FindAllString(ai.Str(key), -1)), sorted(tagRe.FindAllString(s, -1)), lang, key)
			}
		}
		equal(t, site.DateText("2026-12-14T10:00:00Z", lang), dates[lang], lang)
		htmls := []string{site.IndexPage(snap, lang), site.AIPage(snap, lang), site.AppPage(snap, lang)}
		for _, a := range snap.Addons {
			htmls = append(htmls, site.AddonPage(snap, a, lang))
		}
		for i, out := range htmls {
			has(t, out, fmt.Sprintf(`<html lang="%s">`, texts.HTMLLang[lang]), lang, i)
			if m := strayRe.FindString(out); m != "" {
				t.Errorf("%s %d: placeholder %s", lang, i, m)
			}
			has(t, out, `<link rel="alternate" hreflang="x-default" href="https://foreveraddons.danpiel.net/`, lang, i)
			for _, l := range texts.Langs {
				has(t, out, fmt.Sprintf(`hreflang="%s"`, texts.HTMLLang[l]), lang, i)
				has(t, out, ">"+texts.T[l].Str("lang_name")+"</a></li>", lang, i)
			}
			has(t, out, `<details class="langs"><summary`, lang, i)
			has(t, out, ">"+tt.Str("lang_name")+"</summary>", lang, i)
		}
		has(t, htmls[0], tt.Str("title"), lang)
		has(t, htmls[0], "<h1>"+esc(tt.Str("hero"))+"</h1>", lang)
		has(t, htmls[1], ai.Str("title"), lang)
		has(t, htmls[2], esc(tt.Str("app_pitch")), lang)
		if lang != "en" {
			hasNot(t, htmls[0], texts.T["en"].Str("fa_text"), lang)
			hasNot(t, htmls[1], texts.AI["en"].Str("lead"), lang)
			hasNot(t, htmls[2], texts.T["en"].Str("app_f1"), lang)
		}
	}
}

func TestNotesLanguage(t *testing.T) {
	a := &catalog.Addon{Name: "X", Notes: map[string]string{"en": "E", "ru": "R", "mx": "MX", "pt": "PT", "zh": "ZH", "tw": "TW", "ko": "KO"}}
	want := map[string]string{"en": "E", "ru": "R", "de": "E", "fr": "E", "es": "MX", "it": "E", "pt-br": "PT",
		"ko": "KO", "zh-cn": "ZH", "zh-tw": "TW"}
	for _, l := range texts.Langs {
		equal(t, site.NotesOf(a, l), want[l], l)
	}
	equal(t, site.NotesOf(&catalog.Addon{Notes: map[string]string{"es": "ES", "mx": "MX"}}, "es"), "ES")
	equal(t, site.NotesOf(&catalog.Addon{}, "de"), "")
}

func TestInstallButton(t *testing.T) {
	mo := find(snap, "dMouseOverCasts")
	href := "foreveraddons://install?source=github&amp;id=Danpiel%2FdMouseOverCasts"
	equal(t, site.FAInstallURL(mo), "foreveraddons://install?source=github&id=Danpiel%2FdMouseOverCasts")
	for _, lang := range texts.Langs {
		for _, out := range []string{site.IndexPage(snap, lang), site.AddonPage(snap, mo, lang)} {
			has(t, out, fmt.Sprintf(`<a class="btn fa" href="%s" rel="nofollow">%s</a>`, href, texts.T[lang].Str("install_in_fa")), lang)
		}
		has(t, site.IndexPage(snap, lang), fmt.Sprintf(`<a class="btn primary" href="%s/app">%s</a>`, texts.Prefix(lang),
			texts.T[lang].Str("fa_btn")), lang)
		has(t, site.AddonPage(snap, mo, lang), fmt.Sprintf(`<a href="%s/app">Forever Addons</a>`, texts.Prefix(lang)), lang)
	}
	index := site.IndexPage(snap, "en")
	equal(t, strings.Count(index, "foreveraddons://install"), len(snap.Addons))
	has(t, index, `<img src="/static/fa-icon.png" alt="" width="40" height="40">`)
}

// TestNav: every page's header: the program, AI agents, adding an addon, signing in (the same for every visitor,
// as the pages are cached), then the language menu.
func TestNav(t *testing.T) {
	up := upload(snap)
	for _, lang := range texts.Langs {
		p, tt := texts.Prefix(lang), texts.T[lang]
		nav := fmt.Sprintf(`<nav><a href="%[1]s/app">%[2]s</a><a href="%[1]s/ai">%[3]s</a><a class="add" href="%[1]s/upload">%[4]s</a>`+
			`<a href="%[1]s/account" rel="nofollow">%[5]s</a>`+"\n"+`<details class="langs">`,
			p, esc(tt.Str("nav_app")), esc(tt.Str("ai_title")), esc(tt.Str("nav_upload")), esc(tt.Str("nav_account")))
		for _, out := range []string{site.IndexPage(snap, lang), site.AppPage(snap, lang), site.AIPage(snap, lang), site.AddonPage(snap, up, lang)} {
			has(t, out, nav, lang)
			has(t, out, fmt.Sprintf(`<a class="brand" href="%s/"><img src="/static/icon.svg" alt="" width="28" height="28">`+
				`<span>Forever Addons</span></a>`, p), lang)
		}
	}
}

func TestLogos(t *testing.T) {
	out := site.IndexPage(snap, "en")
	has(t, out, `<img class="logo" src="/logos/dMouseOverCasts.png?v=0123456789ab"`)
	has(t, out, `<span class="logo none" aria-hidden="true">G</span>`) // GearSetImprover has none
	has(t, site.Card(&catalog.Addon{Name: "sFilter", Kind: "addon", GitHub: catalog.Ptr("g"), Repo: catalog.Ptr("Danpiel/sFilter")}, "en"),
		`<span class="logo none" aria-hidden="true">F</span>`)
	has(t, out, `<p class="ver"><span class="v">2.1.1</span><span class="when">`)
	mo := find(snap, "dMouseOverCasts")
	page := site.AddonPage(snap, mo, "en")
	has(t, page, `<img class="logo big" src="/logos/dMouseOverCasts.png?v=0123456789ab"`)
	has(t, page, `<meta property="og:image" content="https://foreveraddons.danpiel.net/logos/dMouseOverCasts.png?v=0123456789ab">`)
	cat := generic(t, site.CatalogJSON(snap)).(map[string]any)
	addons := cat["addons"].([]any)
	for _, a := range addons {
		if _, ok := a.(map[string]any)["logo_png"]; ok {
			t.Error("logo_png in catalog.json")
		}
	}
	equal(t, addons[0].(map[string]any)["logo"], any("https://foreveraddons.danpiel.net/logos/dMouseOverCasts.png?v=0123456789ab"))
	equal(t, addons[1].(map[string]any)["logo"], nil)
	has(t, site.AddonMarkdown(snap, mo, true), "- **Logo:** https://foreveraddons.danpiel.net/logos/dMouseOverCasts.png")
}

func TestAddonPages(t *testing.T) {
	for _, a := range snap.Addons {
		for _, lang := range texts.Langs {
			out := site.AddonPage(snap, a, lang)
			has(t, out, "<h1>"+a.Name+"</h1>", a.Name, lang)
			has(t, out, "application/ld+json", a.Name, lang)
			if dl := catalog.S(a.Download); dl != "" {
				has(t, out, dl, a.Name, lang)
			}
		}
	}
	has(t, site.AddonPage(snap, find(snap, "LibForeverFactions"), "en"), "LibStub(&quot;LibForeverFactions-1.0&quot;)")
	has(t, site.AddonPage(snap, find(snap, "GearSetImprover"), "en"), "A fork of GearSetImprover Forever by Yakilo")
}

func TestAITexts(t *testing.T) {
	has(t, site.AIPage(snap, "en"), "/mcp")
	llms := site.LLMSTxt(snap)
	if !strings.HasPrefix(llms, "# ") {
		t.Error("llms.txt has no title")
	}
	has(t, llms, "## Libraries")
	has(t, llms, "[LibForeverFactions](https://foreveraddons.danpiel.net/addons/LibForeverFactions.md)")
	has(t, site.LLMSFullTxt(snap), "## AGENTS.md")
	cat := generic(t, site.CatalogJSON(snap)).(map[string]any)
	addons := cat["addons"].([]any)
	if _, ok := addons[0].(map[string]any)["readme"]; ok {
		t.Error("readme in catalog.json")
	}
	equal(t, len(addons), len(snap.Addons))
	sitemap := site.Sitemap(snap)
	has(t, sitemap, "<loc>https://foreveraddons.danpiel.net/ru/addons/dMouseOverCasts</loc>")
	for _, lang := range texts.Langs {
		for _, p := range []string{"/ai", "/app", "/addons/dMouseOverCasts"} {
			has(t, sitemap, "<loc>https://foreveraddons.danpiel.net"+texts.Prefix(lang)+p+"</loc>", lang)
		}
	}
	has(t, sitemap, "<loc>https://foreveraddons.danpiel.net/zh-tw/</loc>")
	has(t, llms, "- [Forever Addons, the addon manager for Windows](https://foreveraddons.danpiel.net/app): version "+
		"0.1.12, installer https://addons.danpiel.net/releases/ForeverAddons-Setup-0.1.12.exe")
}

// TestAppPage: the program's page: the download of its newest release, the screenshot, four tiles, what's new
// and MCP folded, in every language; the folder of all releases when the newest is unknown.
func TestAppPage(t *testing.T) {
	fa := snap.FARelease
	for _, lang := range texts.Langs {
		tt, p := texts.T[lang], texts.Prefix(lang)
		out := site.AppPage(snap, lang)
		has(t, out, fmt.Sprintf("<title>%s · Forever Addons</title>", esc(tt.Str("app_title"))), lang)
		has(t, out, fmt.Sprintf(`<link rel="canonical" href="https://foreveraddons.danpiel.net%s/app">`, p), lang)
		has(t, out, `<img class="app-icon" src="/static/fa-icon.png" alt="" width="88" height="88">`+"\n<h1>Forever Addons</h1>", lang)
		has(t, out, fmt.Sprintf(`<a class="download" href="%s">`, fa.Installer), lang)
		has(t, out, fmt.Sprintf("<b>%s</b><small><span>%s</span><span>%s</span><span>%s</span></small>",
			esc(tt.Str("app_download")), fa.Version, site.DateText(*fa.Date, lang), site.SizeText(*fa.InstallerSize, lang)), lang)
		has(t, out, fmt.Sprintf(`<img src="/static/fa-screenshot.png?v=%s" alt="%s" width="1920" height="1200"`,
			site.AssetVersion("fa-screenshot.png"), esc(tt.Str("app_shot_alt"))), lang)
		equal(t, strings.Count(out, `<div class="feature">`), 4, lang)
		for i := 1; i <= 4; i++ {
			has(t, out, fmt.Sprintf("<h2>%s</h2><p>%s</p>", esc(tt.Str(fmt.Sprintf("app_f%d_h", i))), esc(tt.Str(fmt.Sprintf("app_f%d", i)))), lang)
		}
		has(t, out, fmt.Sprintf(`<p class="links"><a href="#changes">%s</a><a href="#mcp">%s</a></p>`,
			esc(texts.Format(tt.Str("whats_new"), "version", "0.1.12")), esc(tt.Str("app_f4_h"))), lang)
		has(t, out, "<code>"+*fa.InstallerSHA256+"</code>", lang)
		has(t, out, `<details class="box more" id="changes">`, lang)
		has(t, out, fmt.Sprintf(`<ul lang="ru"><li>%s</li>`, esc(fa.Changes[0].Items[0])), lang)
		equal(t, strings.Count(out, `<ul lang="ru">`), len(fa.Changes), lang)
		equal(t, strings.Contains(out, esc(tt.Str("app_changes_ru"))), lang != "ru", lang)
		has(t, out, `<details class="box more" id="mcp">`, lang)
		has(t, out, esc(site.FAMCPCommand), lang)
		has(t, out, fmt.Sprintf(`<a href="%s/ai">`, p), lang)
		ld := jsonLD(t, out)
		equal(t, fmt.Sprintln(ld["name"], ld["softwareVersion"], ld["downloadUrl"]), fmt.Sprintln("Forever Addons", "0.1.12", fa.Installer), lang)
	}
	has(t, site.AppPage(snap, "en"), "<span>12.7 MB</span>")
	has(t, site.AppPage(snap, "en"), "<span>10 December 2026</span>")
	has(t, site.AppPage(snap, "ru"), "<span>12,7 МБ</span>")
	has(t, site.AppPage(snap, "fr"), "<span>12,7 Mo</span>")
	has(t, site.AppPage(snap, "zh-tw"), "<span>12.7 MB</span>")
	bare := snapshot()
	bare.FARelease = nil
	out := site.AppPage(bare, "de")
	has(t, out, `<a class="download" href="https://addons.danpiel.net/releases/">`)
	has(t, out, "<b>"+texts.T["de"].Str("app_download")+"</b></span></a>")
	hasNot(t, out, `id="changes"`)
	hasNot(t, out, `class="sha"`)
	has(t, out, `<p class="links"><a href="#mcp">`)
	// a changelog line's markdown: code and escaping
	odd := snapshot()
	odd.FARelease.Changes = []catalog.Change{{Version: "0.2.0", Items: []string{"`C:\\x` <b>"}}}
	has(t, site.AppPage(odd, "ru"), `<h3>0.2.0</h3><ul lang="ru"><li><code>C:\x</code> &lt;b&gt;</li></ul>`)
}

// TestUploadedAddon: an addon its author uploaded: no GitHub anywhere, the install link by its name in this
// catalog, its website, its README without a repository to resolve links in, and text outputs without a None.
func TestUploadedAddon(t *testing.T) {
	up := upload(snap)
	equal(t, site.FAInstallURL(up), "foreveraddons://install?source=wowf&id=QuestPins")
	for _, lang := range texts.Langs {
		tt := texts.T[lang]
		page := site.AddonPage(snap, up, lang)
		main := page[strings.Index(page, "<main>"):strings.Index(page, "</main>")]
		hasNot(t, strings.ToLower(main), "github", lang)
		hasNot(t, page, "None", lang)
		has(t, main, fmt.Sprintf(`<a class="btn primary" href="%s">`, catalog.S(up.Download)), lang)
		has(t, main, `<a class="btn fa" href="foreveraddons://install?source=wowf&amp;id=QuestPins" rel="nofollow">`, lang)
		has(t, main, fmt.Sprintf(`<a class="btn" href="https://example.org/questpins" rel="noopener nofollow ugc">%s</a>`, esc(tt.Str("website"))), lang)
		has(t, main, fmt.Sprintf("<p>%s</p><p>%s</p>", texts.Format(tt.Str("install_fa_wowf"), "fa", texts.Prefix(lang)+"/app",
			"name", "QuestPins"), tt.Str("install_zip")), lang)
		hasNot(t, main, tt.Str("install_src"), lang)
		card := site.Card(up, lang)
		hasNot(t, strings.ToLower(card), "github", lang)
		has(t, card, "brightwing", lang) // (the filter finds an addon by its author)
		has(t, site.IndexPage(snap, lang), ">QuestPins</a></h3>", lang)
	}
	page := site.AddonPage(snap, up, "en")
	ld := jsonLD(t, page)
	if _, ok := ld["codeRepository"]; ok {
		t.Error("codeRepository for an upload")
	}
	equal(t, fmt.Sprintln(ld["author"].(map[string]any)["name"], ld["sameAs"], ld["downloadUrl"]),
		fmt.Sprintln("Brightwing", catalog.S(up.Homepage), catalog.S(up.Download)))
	has(t, page, `<h2 id="quest-pins">Quest Pins</h2>`)
	has(t, page, `<a href="https://example.org/questpins" rel="noopener">the website</a>`)
	hasNot(t, page, `href="docs/guide.md"`) // (a relative link has nothing to point to)
	has(t, page, "<li>Fixed: a pin &lt;stuck&gt; on the map after its quest was done</li>")
	md := site.AddonMarkdown(snap, up, true)
	hasNot(t, md, "None")
	hasNot(t, md, "GitHub")
	has(t, md, "- **Website:** https://example.org/questpins")
	has(t, md, "- With Forever Addons (https://foreveraddons.danpiel.net/app): open "+
		"foreveraddons://install?source=wowf&id=QuestPins, or search for QuestPins in it.")
	data := generic(t, site.AddonJSON(snap, up)).(map[string]any)
	equal(t, fmt.Sprintln(data["source"], data["github"], data["repo"], data["agents"]), fmt.Sprintln("upload", nil, nil, nil))
	equal(t, data["page"], any("https://foreveraddons.danpiel.net/addons/QuestPins"))
	equal(t, data["release_notes"], any("- Pins for the quests inside dungeons\n- Fixed: a pin <stuck> on the map after its quest was done"))
	hasNot(t, jsonText(t, site.CatalogJSON(snap)), "None")
	hasNot(t, site.LLMSFullTxt(snap), "None")
	has(t, site.LLMSTxt(snap), "[QuestPins](https://foreveraddons.danpiel.net/addons/QuestPins.md): Pins the objectives")

	// an uploaded library: embedded without the packager's externals; a website that is not http(s) is left out
	lib := up.Clone()
	lib.Kind, lib.LibStub, lib.Homepage, lib.Author = "library", catalog.Ptr("LibQuestPins-1.0"), catalog.Ptr("javascript:alert(1)"), nil
	page = site.AddonPage(snap, lib, "en")
	has(t, page, "<p>"+esc(texts.T["en"].Str("embed_intro_zip"))+"</p><pre><code>")
	has(t, page, "LibStub(&quot;LibQuestPins-1.0&quot;)")
	hasNot(t, page, ".pkgmeta")
	hasNot(t, page, "javascript:")
	hasNot(t, page, `"author"`) // (not the catalog's own author)
	md = site.AddonMarkdown(snap, lib, true)
	hasNot(t, md, "None")
	hasNot(t, md, "javascript:")
	hasNot(t, strings.ToLower(md), "github")

	// the site owner's upload of a GitHub-tracked addon: installed from this catalog, its repository still shown
	ff := find(snap, "LibForeverFactions").Clone()
	ff.Source, ff.Version = "upload", "2026.12.15.1"
	equal(t, site.FAInstallURL(ff), "foreveraddons://install?source=wowf&id=LibForeverFactions")
	page = site.AddonPage(snap, ff, "en")
	has(t, page, `<a class="btn" href="https://github.com/Danpiel/LibForeverFactions" rel="noopener">GitHub</a>`)
	has(t, page, "url: https://github.com/Danpiel/LibForeverFactions.git")
	has(t, page, `"codeRepository": "https://github.com/Danpiel/LibForeverFactions"`)
}
