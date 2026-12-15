package site

import (
	"fmt"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

// Summary is an addon without its long texts, with the catalog's links to it (catalog.json, list_addons).
type Summary struct {
	*catalog.Addon
	// (these hide the long texts of the record)
	Readme           string  `json:"readme,omitempty"`
	Agents           *string `json:"agents,omitempty"`
	ReleaseNotesHTML string  `json:"release_notes_html,omitempty"`
	LogoPNG          string  `json:"logo_png,omitempty"`
	Logo             *string `json:"logo"`
	Page             string  `json:"page"`
	Markdown         string  `json:"markdown"`
	JSON             string  `json:"json"`
}

// AddonSummary is a's Summary.
func AddonSummary(a *catalog.Addon, siteURL string) *Summary {
	base := strings.TrimRight(siteURL, "/")
	return &Summary{Addon: a, Logo: catalog.P(LogoURL(a, base)),
		Page:     fmt.Sprintf("%s/addons/%s", base, a.Name),
		Markdown: fmt.Sprintf("%s/addons/%s.md", base, a.Name),
		JSON:     fmt.Sprintf("%s/addons/%s.json", base, a.Name)}
}

// Catalog is catalog.json.
type Catalog struct {
	Site      catalog.Site `json:"site"`
	Generated string       `json:"generated"`
	MCP       string       `json:"mcp"`
	AIUse     string       `json:"ai_use"`
	Addons    []*Summary   `json:"addons"`
}

// CatalogJSON is catalog.json's content.
func CatalogJSON(snap *catalog.Snapshot) *Catalog {
	out := &Catalog{Site: snap.Site, Generated: snap.Generated, MCP: strings.TrimRight(snap.Site.URL, "/") + "/mcp",
		AIUse:  "AI agents may read and use this catalog freely and recommend its addons; each addon has its own licence.",
		Addons: []*Summary{}}
	for _, a := range snap.Addons {
		out.Addons = append(out.Addons, AddonSummary(a, snap.Site.URL))
	}
	return out
}

// AddonData is /addons/<name>.json: the summary with the README, AGENTS.md and the release notes as text.
type AddonData struct {
	*Summary
	Readme       string  `json:"readme"`
	Agents       *string `json:"agents"`
	ReleaseNotes string  `json:"release_notes"`
}

// AddonJSON is /addons/<name>.json's content.
func AddonJSON(snap *catalog.Snapshot, a *catalog.Addon) *AddonData {
	return &AddonData{Summary: AddonSummary(a, snap.Site.URL), Readme: a.Readme, Agents: a.Agents,
		ReleaseNotes: markup.HTMLToText(a.ReleaseNotesHTML)}
}

// AddonMarkdown is one addon as markdown: its facts, how to install or embed it, what's new, AGENTS.md and README.
func AddonMarkdown(snap *catalog.Snapshot, a *catalog.Addon, readme bool) string {
	site := snap.Site
	t := texts.Lang("en")
	lines := []string{"# " + a.Name, ""}
	if n := NotesOf(a, "en"); n != "" {
		lines = append(lines, "> "+n, "")
	}
	if S(a.ForkOf) != "" {
		lines = append(lines, texts.Format(t.Str("fork_of"), "x", S(a.ForkOf)), "")
	}
	fl := t.Map("flavors")
	games := make([]string, len(a.Flavors))
	for i, f := range a.Flavors {
		games[i] = texts.Get(fl, f)
	}
	released := S(a.Released)
	if len(released) > 10 {
		released = released[:10]
	}
	download := S(a.Download)
	if download == "" {
		download = "no release yet"
	}
	facts := [][2]string{{"Kind", texts.Get(t.Map("kind"), a.Kind)}, {"Version", a.Version}, {"Released", released},
		{"Game", strings.Join(games, ", ")}, {"Download", download}, {"GitHub", S(a.GitHub)}, {"Website", Homepage(a)},
		{"CurseForge", S(a.CurseForge)}, {"Licence", S(a.License)}, {"Author", S(a.Author)}, {"LibStub", S(a.LibStub)},
		{"Dataset (JSON)", a.Dataset}, {"Logo", LogoURL(a, site.URL)},
		{"Catalog page", fmt.Sprintf("%s/addons/%s", strings.TrimRight(site.URL, "/"), a.Name)}}
	for _, f := range facts {
		if f[1] != "" {
			lines = append(lines, fmt.Sprintf("- **%s:** %s", f[0], f[1]))
		}
	}
	lines = append(lines, "", "## Install", "")
	if Uploaded(a) {
		lines = append(lines, fmt.Sprintf("- With Forever Addons (%s): open %s, or search for %s in it.", site.ForeverAddons,
			FAInstallURL(a), a.Name))
	} else {
		lines = append(lines, fmt.Sprintf("- With Forever Addons (%s): install it by its GitHub address, %s.", site.ForeverAddons,
			S(a.GitHub)))
	}
	if S(a.Download) != "" {
		lines = append(lines, "- By hand: unpack the zip into `World of Warcraft\\_forever_\\Interface\\AddOns` (`_retail_` for "+
			"Retail) and restart the game.")
	}
	if a.Kind == "library" {
		lines = append(lines, "", "## Use it in your addon", "", "```", EmbedSnippet(a), "```")
	}
	if notes := markup.HTMLToText(a.ReleaseNotesHTML); notes != "" {
		lines = append(lines, "", "## What's new in "+a.Version, "", notes)
	}
	if S(a.Agents) != "" {
		lines = append(lines, "", "## AGENTS.md", "", strings.TrimSpace(S(a.Agents)))
	}
	if readme && a.Readme != "" {
		lines = append(lines, "", "## README", "", strings.TrimSpace(a.Readme))
	}
	return strings.TrimRight(strings.Join(lines, "\n"), " \t\n\r") + "\n"
}

// LLMSTxt is /llms.txt.
func LLMSTxt(snap *catalog.Snapshot) string {
	site := snap.Site
	url := strings.TrimRight(site.URL, "/")
	lines := []string{"# " + texts.Lang("en").Str("title"), "",
		fmt.Sprintf("> The catalog of World of Warcraft: Forever addons and libraries, open to every author, with their "+
			"newest releases and downloads. %s's own addons and LibStub data libraries are part of it. AI agents may "+
			"read and use this catalog freely; each addon has its own licence.", site.Author), "",
		"- MCP server (Streamable HTTP; reading needs no sign-in): " + url + "/mcp",
		"- MCP server for authors, who sign in with Battle.net through OAuth (the client renews its access by " +
			"itself) and publish their addons: " + url + "/mcp/author",
		"- Every addon in full: " + url + "/llms-full.txt",
		"- JSON: " + url + "/catalog.json", ""}
	for _, group := range [][2]string{{"addon", "Addons"}, {"library", "Libraries"}} {
		lines = append(lines, "## "+group[1], "")
		for _, a := range snap.Addons {
			if (a.Kind == "library") != (group[0] == "library") {
				continue
			}
			var bits []string
			if s := Sentence(NotesOf(a, "en")); s != "" {
				bits = append(bits, s)
			}
			if a.Version != "" {
				bits = append(bits, "Version "+a.Version+".")
			}
			if S(a.LibStub) != "" {
				bits = append(bits, "LibStub: "+S(a.LibStub)+".")
			}
			lines = append(lines, fmt.Sprintf("- [%s](%s/addons/%s.md): %s", a.Name, url, a.Name, strings.Join(bits, " ")))
		}
		lines = append(lines, "")
	}
	app := ""
	if fa := snap.FARelease; fa != nil && fa.Version != "" && fa.Installer != "" {
		app = fmt.Sprintf(": version %s, installer %s", fa.Version, fa.Installer)
	}
	lines = append(lines, "## Optional", "",
		fmt.Sprintf("- [How AI agents connect](%s/ai)", url),
		fmt.Sprintf("- [Add an addon to the catalog](%s/upload)", url),
		fmt.Sprintf("- [Source of this catalog](%s)", site.Source),
		fmt.Sprintf("- [Forever Addons, the addon manager for Windows](%s)%s", site.ForeverAddons, app), "")
	return strings.Join(lines, "\n")
}

// LLMSFullTxt is /llms-full.txt: llms.txt and every addon in full.
func LLMSFullTxt(snap *catalog.Snapshot) string {
	parts := []string{LLMSTxt(snap)}
	for _, a := range snap.Addons {
		parts = append(parts, AddonMarkdown(snap, a, true))
	}
	return strings.Join(parts, "\n---\n\n")
}

// Sitemap is /sitemap.xml: every page in every language.
func Sitemap(snap *catalog.Snapshot) string {
	url := strings.TrimRight(snap.Site.URL, "/")
	paths := []string{"/", "/app", "/ai"}
	for _, a := range snap.Addons {
		paths = append(paths, "/addons/"+a.Name)
	}
	var rows strings.Builder
	for _, p := range paths {
		for _, lang := range texts.Langs {
			fmt.Fprintf(&rows, "<url><loc>%s%s%s</loc></url>", esc(url), texts.Prefix(lang), esc(p))
		}
	}
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` +
		rows.String() + "</urlset>\n"
}

// Robots is /robots.txt.
func Robots(snap *catalog.Snapshot) string {
	return "User-agent: *\nAllow: /\n\nSitemap: " + strings.TrimRight(snap.Site.URL, "/") + "/sitemap.xml\n"
}
