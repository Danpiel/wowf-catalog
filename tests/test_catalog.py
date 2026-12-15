"""Offline tests: the markdown, the pages, the MCP server and the HTTP routes, over tests/fixture/snapshot.json
(three GitHub-tracked addons as GitHub had them, READMEs cut short; one addon its author uploaded, QuestPins; the
program's newest release, fa_release). Run: python3 -m unittest discover -s tests"""

import base64
import gzip
import http.client
import json
import os
import re
import threading
import unittest

from wowf import mcp, pages, server, sources
from wowf.markup import clean_html, esc, html_to_text, markdown

HERE = os.path.dirname(os.path.abspath(__file__))
SNAPSHOT = sources.load_json(os.path.join(HERE, "fixture", "snapshot.json"))
UPLOAD = next(a for a in SNAPSHOT["addons"] if a.get("source") == "upload")


def tiny_png():
    """A 1x1 PNG, made here."""
    import struct
    import zlib

    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)
    return (sources.PNG + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(b"\x00\xe6\xb8\x5c\xff")) + chunk(b"IEND", b""))


LOGO = tiny_png()
# (the fixture was read before the catalog took logos: dMouseOverCasts gets one here, the others stay without)
for _a in SNAPSHOT["addons"]:
    if _a["name"] == "dMouseOverCasts":
        _a["logo"] = "0123456789ab"
        _a["logo_png"] = base64.b64encode(LOGO).decode("ascii")


class Markup(unittest.TestCase):
    def test_blocks(self):
        md = ("# Title\n\nSome *text* and **bold** with `code <x>`.\n\n- one\n  continued\n- two\n  - nested\n- three\n\n"
              "```lua\nlocal x = \"<b>\"\n```\n\n| a | b |\n|---|---|\n| 1 | 2 \\| 3 |\n\n> quoted\n")
        out = markdown(md, "Danpiel/x", "main", shift=1)
        self.assertIn('<h2 id="title">Title</h2>', out)
        self.assertIn("<em>text</em>", out)
        self.assertIn("<strong>bold</strong>", out)
        self.assertIn("<code>code &lt;x&gt;</code>", out)
        self.assertIn("<ul><li>one continued</li><li>two<ul><li>nested</li></ul></li><li>three</li></ul>", out)
        self.assertIn('<pre><code class="language-lua">local x = &quot;&lt;b&gt;&quot;</code></pre>', out)
        self.assertIn("<td>2 | 3</td>", out)
        self.assertIn("<blockquote><p>quoted</p></blockquote>", out)

    def test_links(self):
        out = markdown("[notice](NOTICE.md) [web](https://x.org) [bad](javascript:alert(1)) ![i](img/a.png) <https://y.org>",
                       "Danpiel/x", "main")
        self.assertIn('href="https://github.com/Danpiel/x/blob/main/NOTICE.md"', out)
        self.assertIn('href="https://x.org" rel="noopener"', out)
        self.assertNotIn("javascript:", out)
        self.assertIn('src="https://raw.githubusercontent.com/Danpiel/x/main/img/a.png"', out)
        self.assertIn('<a href="https://y.org" rel="noopener">https://y.org</a>', out)

    def test_escaping(self):
        out = markdown("<script>alert(1)</script> & <b>x</b>")
        self.assertNotIn("<script>", out)
        self.assertIn("&lt;script&gt;", out)
        self.assertNotIn("_", markdown("snake_case_name stays")[:0] or "")
        self.assertIn("snake_case_name", markdown("snake_case_name stays"))

    def test_clean_html(self):
        out = clean_html('<p onclick="x">hi <script>bad()</script><a href="javascript:x">l</a> <b>b</b></p><img src=x>')
        self.assertEqual(out, "<p>hi <a>l</a> <strong>b</strong></p>")
        self.assertEqual(html_to_text("<ul><li>a</li><li>b &amp; c</li></ul>"), "- a\n- b & c")


class Sources(unittest.TestCase):
    def test_toc(self):
        toc = sources.parse_toc("## Title: |cFFFFFFFFd|r|cFFE6B85CLootTable|r\n## Interface: 120100, 16001\n## Notes-ruRU: Привет\n")
        self.assertEqual(sources.strip_colors(toc["Title"]), "dLootTable")
        self.assertEqual(sources.flavors_of(toc["Interface"]), ["forever", "retail"])
        self.assertEqual(sources.flavors_of("11508, 16001"), ["forever", "classic"])
        self.assertEqual(toc["Notes-ruRU"], "Привет")
        self.assertEqual(sources.licence_of("MIT License\n\nCopyright"), "MIT")

    def test_atom(self):
        atom = ('<feed xmlns="http://www.w3.org/2005/Atom"><entry><updated>2026-12-14T13:15:30Z</updated>'
                '<link rel="alternate" href="https://github.com/Danpiel/L/releases/tag/v2026.12.14.2"/>'
                '<title>2026.12.14.2</title><content type="html">&lt;ul&gt;&lt;li&gt;x&lt;/li&gt;&lt;/ul&gt;</content>'
                '</entry></feed>')
        rel = sources.parse_atom(atom)
        self.assertEqual(rel["tag"], "v2026.12.14.2")
        self.assertEqual(rel["notes_html"], "<ul><li>x</li></ul>")
        self.assertIsNone(sources.parse_atom("not xml"))

    def test_logo(self):
        class Repo:
            def __init__(self, logo):
                self.logo = logo

            def get(self, url):
                if url.endswith(".toc"):
                    return "## Interface: 16001\n## Title: X\n## Version: 1.0\n"
                return None

            def get_bytes(self, url):
                return self.logo if url.endswith("/main/.github/logo.png") else None
        spec = {"name": "X", "repo": "Danpiel/X", "branch": "main"}
        rec = sources.read_addon(Repo(LOGO), spec, SNAPSHOT["site"])
        self.assertEqual(rec["source"], "github")
        self.assertEqual(base64.b64decode(rec["logo_png"]), LOGO)
        self.assertEqual(len(rec["logo"]), 12)
        for bad in (None, b"<html>not a png</html>", sources.PNG + b"\x00" * sources.MAX_LOGO):
            self.assertNotIn("logo", sources.read_addon(Repo(bad), spec, SNAPSHOT["site"]))
        self.assertNotIn("logo", sources.read_addon(Repo(LOGO), dict(spec, logo=False), SNAPSHOT["site"]))

    def test_build_keeps_old_records(self):
        class Down:
            def get(self, url):
                raise sources.FetchError("down")
        snap = sources.build({"site": SNAPSHOT["site"], "addons": [{"name": "dMouseOverCasts", "repo": "Danpiel/dMouseOverCasts"}]},
                             Down(), SNAPSHOT, log=lambda m: None)
        self.assertEqual([a["name"] for a in snap["addons"]], ["dMouseOverCasts"])
        self.assertEqual(snap["fa_release"], SNAPSHOT["fa_release"])

    def test_fa_release(self):
        installer = sources.FA_RELEASES + "ForeverAddons-Setup-0.1.12.exe"
        latest = json.dumps({"version": "0.1.12", "date": "2026-12-10", "installer": installer, "installer_sha256": "A5" * 32,
                             "installer_size": 13271552, "page": "https://addons.danpiel.net/", "notes": "",
                             "changes": [{"version": "0.1.%d" % i, "date": "2026-12-0%d" % i, "items": ["x%d" % i, 5, ""]}
                                         for i in (9, 8, 7, 6)]})
        rel = sources.parse_fa_release(latest)
        self.assertEqual(rel, {"version": "0.1.12", "date": "2026-12-10", "installer": installer, "installer_size": 13271552,
                               "installer_sha256": "a5" * 32,
                               "changes": [{"version": "0.1.%d" % i, "date": "2026-12-0%d" % i, "items": ["x%d" % i]}
                                           for i in (9, 8, 7)]})
        for bad in (None, "", "not json", "[]", json.dumps({"installer": installer}),
                    json.dumps({"version": "0.1.12", "installer": "https://example.org/ForeverAddons-Setup.exe"}),
                    json.dumps({"version": "0.1.12", "installer": sources.FA_RELEASES + 'x".exe'}),
                    json.dumps({"version": "<b>", "installer": installer})):
            self.assertIsNone(sources.parse_fa_release(bad), bad)
        odd = sources.parse_fa_release(json.dumps({"version": "1.0", "installer": installer, "installer_size": "big",
                                                   "installer_sha256": "no", "date": "soon", "changes": "none"}))
        self.assertEqual(odd, {"version": "1.0", "date": None, "installer": installer, "installer_size": None,
                               "installer_sha256": None, "changes": []})

        class Site:
            """latest.json answers (or fails with answer); every repository is down."""
            def __init__(self, answer):
                self.answer = answer

            def get(self, url):
                if url != sources.FA_LATEST:
                    raise sources.FetchError("down")
                if isinstance(self.answer, Exception):
                    raise self.answer
                return self.answer
        config = {"site": SNAPSHOT["site"], "addons": [{"name": "dMouseOverCasts", "repo": "Danpiel/dMouseOverCasts"}]}
        self.assertEqual(sources.build(config, Site(latest), SNAPSHOT, log=lambda m: None)["fa_release"], rel)
        for answer in (sources.FetchError("down"), None, "<html>maintenance</html>"):
            snap = sources.build(config, Site(answer), SNAPSHOT, log=lambda m: None)
            self.assertEqual(snap["fa_release"], SNAPSHOT["fa_release"], answer)
            self.assertNotIn("fa_release", sources.build(config, Site(answer), None, log=lambda m: None))


class Pages(unittest.TestCase):
    def test_index(self):
        for lang in pages.LANGS:
            out = pages.index_page(SNAPSHOT, lang)
            self.assertIn('<html lang="%s">' % pages.HTML_LANG[lang], out)
            for a in SNAPSHOT["addons"]:
                self.assertIn(">%s</a></h3>" % a["name"], out)
        self.assertIn("Аддоны", pages.index_page(SNAPSHOT, "ru"))

    def test_all_languages(self):
        """Every language has every text of English (no key missing or left untranslated by mistake), keeps its
        placeholders, and renders the pages without an English key or a stray placeholder showing."""
        self.assertEqual(pages.LANGS, ("en", "ru", "de", "fr", "es", "it", "pt-br", "ko", "zh-cn", "zh-tw"))
        for lang in pages.LANGS:
            t, ai = pages.T[lang], pages.AI[lang]
            self.assertEqual(set(t), set(pages.T["en"]), lang)
            self.assertEqual(set(ai), set(pages.AI["en"]), lang)
            self.assertEqual(len(t["months"]), 12, lang)
            self.assertEqual(len(ai["text"]), 5, lang)
            for key, en in pages.T["en"].items():
                if isinstance(en, str):
                    self.assertEqual(sorted(re.findall(r"\{\w+\}", t[key])), sorted(re.findall(r"\{\w+\}", en)), (lang, key))
                    self.assertEqual(sorted(re.findall(r"</?\w+", t[key])), sorted(re.findall(r"</?\w+", en)), (lang, key))
            for key, en in pages.AI["en"].items():
                if isinstance(en, str):
                    self.assertEqual(sorted(re.findall(r"</?\w+", ai[key])), sorted(re.findall(r"</?\w+", en)), (lang, key))
            self.assertEqual(pages.date_text("2026-12-14T10:00:00Z", lang), {
                "en": "14 December 2026", "ru": "14 декабря 2026", "de": "14. Dezember 2026", "fr": "14 décembre 2026",
                "es": "14 de diciembre de 2026", "it": "14 dicembre 2026", "pt-br": "14 de dezembro de 2026",
                "ko": "2026년 12월 14일", "zh-cn": "2026年12月14日", "zh-tw": "2026年12月14日"}[lang])
            htmls = [pages.index_page(SNAPSHOT, lang), pages.ai_page(SNAPSHOT, lang), pages.app_page(SNAPSHOT, lang)] + [
                pages.addon_page(SNAPSHOT, a, lang) for a in SNAPSHOT["addons"]]
            for out in htmls:
                self.assertIn('<html lang="%s">' % pages.HTML_LANG[lang], out)
                self.assertNotRegex(out, r"\{(date|version|x|fa|github|source|d|m|y|name|mb|ai)\}", lang)
                self.assertIn('<link rel="alternate" hreflang="x-default" href="https://foreveraddons.danpiel.net/', out)
                for l in pages.LANGS:
                    self.assertIn('hreflang="%s"' % pages.HTML_LANG[l], out)
                    self.assertIn(">%s</a></li>" % pages.T[l]["lang_name"], out)
                self.assertIn('<details class="langs"><summary', out)
                self.assertIn(">%s</summary>" % t["lang_name"], out)
            self.assertIn(t["title"], htmls[0])
            self.assertIn("<h1>%s</h1>" % esc(t["hero"]), htmls[0])
            self.assertIn(ai["title"], htmls[1])
            self.assertIn(esc(t["app_pitch"]), htmls[2])
            if lang != "en":
                self.assertNotIn(pages.T["en"]["fa_text"], htmls[0])
                self.assertNotIn(pages.AI["en"]["lead"], htmls[1])
                self.assertNotIn(pages.T["en"]["app_f1"], htmls[2])

    def test_notes_language(self):
        a = {"name": "X", "notes": {"en": "E", "ru": "R", "mx": "MX", "pt": "PT", "zh": "ZH", "tw": "TW", "ko": "KO"}}
        got = {l: pages.notes_of(a, l) for l in pages.LANGS}
        self.assertEqual(got, {"en": "E", "ru": "R", "de": "E", "fr": "E", "es": "MX", "it": "E", "pt-br": "PT",
                               "ko": "KO", "zh-cn": "ZH", "zh-tw": "TW"})
        self.assertEqual(pages.notes_of({"notes": {"es": "ES", "mx": "MX"}}, "es"), "ES")
        self.assertEqual(pages.notes_of({}, "de"), "")

    def test_install_button(self):
        mo = mcp.find(SNAPSHOT, "dMouseOverCasts")
        href = "foreveraddons://install?source=github&amp;id=Danpiel%2FdMouseOverCasts"
        self.assertEqual(pages.fa_install_url(mo), "foreveraddons://install?source=github&id=Danpiel%2FdMouseOverCasts")
        for lang in pages.LANGS:
            for out in (pages.index_page(SNAPSHOT, lang), pages.addon_page(SNAPSHOT, mo, lang)):
                self.assertIn('<a class="btn fa" href="%s" rel="nofollow">%s</a>' % (href, pages.T[lang]["install_in_fa"]), out)
            self.assertIn('<a class="btn primary" href="%s/app">%s</a>' % (pages.prefix(lang), pages.T[lang]["fa_btn"]),
                          pages.index_page(SNAPSHOT, lang))
            self.assertIn('<a href="%s/app">Forever Addons</a>' % pages.prefix(lang), pages.addon_page(SNAPSHOT, mo, lang))
        index = pages.index_page(SNAPSHOT, "en")
        self.assertEqual(index.count("foreveraddons://install"), len(SNAPSHOT["addons"]))
        self.assertIn('<img src="/static/fa-icon.png" alt="" width="40" height="40">', index)

    def test_nav(self):
        """Every page's header: the program, AI agents, adding an addon, signing in (the same for every visitor, as the
        pages are cached), then the language menu."""
        for lang in pages.LANGS:
            p, t = pages.prefix(lang), pages.T[lang]
            nav = ('<nav><a href="{p}/app">{app}</a><a href="{p}/ai">{ai}</a><a class="add" href="{p}/upload">{up}</a>'
                   '<a href="{p}/account" rel="nofollow">{acc}</a>\n<details class="langs">').format(
                p=p, app=esc(t["nav_app"]), ai=esc(t["ai_title"]), up=esc(t["nav_upload"]), acc=esc(t["nav_account"]))
            for out in (pages.index_page(SNAPSHOT, lang), pages.app_page(SNAPSHOT, lang), pages.ai_page(SNAPSHOT, lang),
                        pages.addon_page(SNAPSHOT, UPLOAD, lang)):
                self.assertIn(nav, out)
                self.assertIn('<a class="brand" href="%s/"><img src="/static/icon.svg" alt="" width="28" height="28">'
                              '<span>Forever Addons</span></a>' % p, out)

    def test_logos(self):
        out = pages.index_page(SNAPSHOT, "en")
        self.assertIn('<img class="logo" src="/logos/dMouseOverCasts.png?v=0123456789ab"', out)
        self.assertIn('<span class="logo none" aria-hidden="true">G</span>', out)  # GearSetImprover has none
        self.assertIn('<span class="logo none" aria-hidden="true">F</span>',
                      pages.card({"name": "sFilter", "kind": "addon", "github": "g", "repo": "Danpiel/sFilter"}, "en"))
        self.assertIn('<p class="ver"><span class="v">2.1.1</span><span class="when">', out)
        mo = mcp.find(SNAPSHOT, "dMouseOverCasts")
        page = pages.addon_page(SNAPSHOT, mo, "en")
        self.assertIn('<img class="logo big" src="/logos/dMouseOverCasts.png?v=0123456789ab"', page)
        self.assertIn('<meta property="og:image" content="https://foreveraddons.danpiel.net/logos/dMouseOverCasts.png?v=0123456789ab">', page)
        cat = pages.catalog_json(SNAPSHOT)
        for a in cat["addons"]:
            self.assertNotIn("logo_png", a)
        self.assertEqual(cat["addons"][0]["logo"], "https://foreveraddons.danpiel.net/logos/dMouseOverCasts.png?v=0123456789ab")
        self.assertIsNone(cat["addons"][1]["logo"])
        self.assertIn("- **Logo:** https://foreveraddons.danpiel.net/logos/dMouseOverCasts.png", pages.addon_markdown(SNAPSHOT, mo))

    def test_addon_pages(self):
        for a in SNAPSHOT["addons"]:
            for lang in pages.LANGS:
                out = pages.addon_page(SNAPSHOT, a, lang)
                self.assertIn("<h1>%s</h1>" % a["name"], out)
                self.assertIn("application/ld+json", out)
                if a.get("download"):
                    self.assertIn(a["download"], out)
        lib = mcp.find(SNAPSHOT, "LibForeverFactions")
        self.assertIn("LibStub(&quot;LibForeverFactions-1.0&quot;)", pages.addon_page(SNAPSHOT, lib, "en"))
        gsi = mcp.find(SNAPSHOT, "GearSetImprover")
        self.assertIn("A fork of GearSetImprover Forever by Yakilo", pages.addon_page(SNAPSHOT, gsi, "en"))

    def test_ai_texts(self):
        self.assertIn("/mcp", pages.ai_page(SNAPSHOT, "en"))
        llms = pages.llms_txt(SNAPSHOT)
        self.assertTrue(llms.startswith("# "))
        self.assertIn("## Libraries", llms)
        self.assertIn("[LibForeverFactions](https://foreveraddons.danpiel.net/addons/LibForeverFactions.md)", llms)
        full = pages.llms_full_txt(SNAPSHOT)
        self.assertIn("## AGENTS.md", full)
        cat = pages.catalog_json(SNAPSHOT)
        self.assertNotIn("readme", cat["addons"][0])
        self.assertEqual(len(cat["addons"]), len(SNAPSHOT["addons"]))
        sitemap = pages.sitemap(SNAPSHOT)
        self.assertIn("<loc>https://foreveraddons.danpiel.net/ru/addons/dMouseOverCasts</loc>", sitemap)
        for lang in pages.LANGS:
            self.assertIn("<loc>https://foreveraddons.danpiel.net%s/ai</loc>" % pages.prefix(lang), sitemap)
            self.assertIn("<loc>https://foreveraddons.danpiel.net%s/app</loc>" % pages.prefix(lang), sitemap)
            self.assertIn("<loc>https://foreveraddons.danpiel.net%s/addons/dMouseOverCasts</loc>" % pages.prefix(lang), sitemap)
        self.assertIn("<loc>https://foreveraddons.danpiel.net/zh-tw/</loc>", sitemap)
        self.assertIn("- [Forever Addons, the addon manager for Windows](https://foreveraddons.danpiel.net/app): version "
                      "0.1.12, installer https://addons.danpiel.net/releases/ForeverAddons-Setup-0.1.12.exe", llms)

    def test_app_page(self):
        """The program's page: the download of its newest release, the screenshot, four tiles, what's new and MCP
        folded, in every language; the folder of all releases when the newest is unknown."""
        fa = SNAPSHOT["fa_release"]
        for lang in pages.LANGS:
            t, p = pages.T[lang], pages.prefix(lang)
            out = pages.app_page(SNAPSHOT, lang)
            self.assertIn("<title>%s · Forever Addons</title>" % esc(t["app_title"]), out)
            self.assertIn('<link rel="canonical" href="https://foreveraddons.danpiel.net%s/app">' % p, out)
            self.assertIn('<img class="app-icon" src="/static/fa-icon.png" alt="" width="88" height="88">\n<h1>Forever Addons</h1>', out)
            self.assertIn('<a class="download" href="%s">' % fa["installer"], out)
            self.assertIn("<b>%s</b><small><span>%s</span><span>%s</span><span>%s</span></small>" % (
                esc(t["app_download"]), fa["version"], pages.date_text(fa["date"], lang),
                pages.size_text(fa["installer_size"], lang)), out)
            self.assertIn('<img src="/static/fa-screenshot.png?v=%s" alt="%s" width="1920" height="1200"' % (
                pages.VERSION, esc(t["app_shot_alt"])), out)
            self.assertEqual(out.count('<div class="feature">'), 4)
            for i in range(1, 5):
                self.assertIn("<h2>%s</h2><p>%s</p>" % (esc(t["app_f%d_h" % i]), esc(t["app_f%d" % i])), out)
            self.assertIn('<p class="links"><a href="#changes">%s</a><a href="#mcp">%s</a></p>' % (
                esc(t["whats_new"].format(version="0.1.12")), esc(t["app_f4_h"])), out)
            self.assertIn("<code>%s</code>" % fa["installer_sha256"], out)
            self.assertIn('<details class="box more" id="changes">', out)
            self.assertIn('<ul lang="ru"><li>%s</li>' % esc(fa["changes"][0]["items"][0]), out)
            self.assertEqual(out.count('<ul lang="ru">'), len(fa["changes"]))
            self.assertEqual(esc(t["app_changes_ru"]) in out, lang != "ru")
            self.assertIn('<details class="box more" id="mcp">', out)
            self.assertIn(esc(pages.FA_MCP_COMMAND), out)
            self.assertIn('<a href="%s/ai">' % p, out)
            ld = json.loads(re.search(r'<script type="application/ld\+json">(.*?)</script>', out).group(1))
            self.assertEqual((ld["name"], ld["softwareVersion"], ld["downloadUrl"]), ("Forever Addons", "0.1.12", fa["installer"]))
        self.assertIn("<span>12.7 MB</span>", pages.app_page(SNAPSHOT, "en"))
        self.assertIn("<span>10 December 2026</span>", pages.app_page(SNAPSHOT, "en"))
        self.assertIn("<span>12,7 МБ</span>", pages.app_page(SNAPSHOT, "ru"))
        self.assertIn("<span>12,7 Mo</span>", pages.app_page(SNAPSHOT, "fr"))
        self.assertIn("<span>12.7 MB</span>", pages.app_page(SNAPSHOT, "zh-tw"))
        bare = {k: v for k, v in SNAPSHOT.items() if k != "fa_release"}
        out = pages.app_page(bare, "de")
        self.assertIn('<a class="download" href="https://addons.danpiel.net/releases/">', out)
        self.assertIn("<b>%s</b></span></a>" % pages.T["de"]["app_download"], out)
        self.assertNotIn('id="changes"', out)
        self.assertNotIn('class="sha"', out)
        self.assertIn('<p class="links"><a href="#mcp">', out)
        # a changelog line's markdown: code and escaping
        snap = dict(SNAPSHOT, fa_release=dict(fa, changes=[{"version": "0.2.0", "date": None, "items": ["`C:\\x` <b>"]}]))
        self.assertIn('<h3>0.2.0</h3><ul lang="ru"><li><code>C:\\x</code> &lt;b&gt;</li></ul>', pages.app_page(snap, "ru"))

    def test_uploaded_addon(self):
        """An addon its author uploaded: no GitHub anywhere, the install link by its name in this catalog, its website,
        its README without a repository to resolve links in, and text outputs without a None."""
        self.assertEqual(pages.fa_install_url(UPLOAD), "foreveraddons://install?source=wowf&id=QuestPins")
        for lang in pages.LANGS:
            t = pages.T[lang]
            page = pages.addon_page(SNAPSHOT, UPLOAD, lang)
            main = page[page.index("<main>"):page.index("</main>")]
            self.assertNotIn("github", main.lower())
            self.assertNotIn("None", page)
            self.assertIn('<a class="btn primary" href="%s">' % UPLOAD["download"], main)
            self.assertIn('<a class="btn fa" href="foreveraddons://install?source=wowf&amp;id=QuestPins" rel="nofollow">', main)
            self.assertIn('<a class="btn" href="https://example.org/questpins" rel="noopener nofollow ugc">%s</a>' %
                          esc(t["website"]), main)
            self.assertIn("<p>%s</p><p>%s</p>" % (t["install_fa_wowf"].format(fa=pages.prefix(lang) + "/app", name="QuestPins"),
                                                  t["install_zip"]), main)
            self.assertNotIn(t["install_src"], main)
            card = pages.card(UPLOAD, lang)
            self.assertNotIn("github", card.lower())
            self.assertIn("brightwing", card)  # (the filter finds an addon by its author)
            self.assertIn(">QuestPins</a></h3>", pages.index_page(SNAPSHOT, lang))
        page = pages.addon_page(SNAPSHOT, UPLOAD, "en")
        ld = json.loads(re.search(r'<script type="application/ld\+json">(.*?)</script>', page).group(1))
        self.assertNotIn("codeRepository", ld)
        self.assertEqual((ld["author"]["name"], ld["sameAs"], ld["downloadUrl"]), ("Brightwing", UPLOAD["homepage"], UPLOAD["download"]))
        self.assertIn('<h2 id="quest-pins">Quest Pins</h2>', page)
        self.assertIn('<a href="https://example.org/questpins" rel="noopener">the website</a>', page)
        self.assertNotIn('href="docs/guide.md"', page)  # (a relative link has nothing to point to)
        self.assertIn("<li>Fixed: a pin &lt;stuck&gt; on the map after its quest was done</li>", page)
        md = pages.addon_markdown(SNAPSHOT, UPLOAD)
        self.assertNotIn("None", md)
        self.assertNotIn("GitHub", md)
        self.assertIn("- **Website:** https://example.org/questpins", md)
        self.assertIn("- With Forever Addons (https://foreveraddons.danpiel.net/app): open "
                      "foreveraddons://install?source=wowf&id=QuestPins, or search for QuestPins in it.", md)
        data = pages.addon_json(SNAPSHOT, UPLOAD)
        self.assertEqual((data["source"], data["github"], data["repo"], data["agents"]), ("upload", None, None, None))
        self.assertEqual(data["page"], "https://foreveraddons.danpiel.net/addons/QuestPins")
        self.assertEqual(data["release_notes"], "- Pins for the quests inside dungeons\n"
                                                "- Fixed: a pin <stuck> on the map after its quest was done")
        self.assertNotIn("None", json.dumps(pages.catalog_json(SNAPSHOT)))
        self.assertNotIn("None", pages.llms_full_txt(SNAPSHOT))
        self.assertIn("[QuestPins](https://foreveraddons.danpiel.net/addons/QuestPins.md): Pins the objectives",
                      pages.llms_txt(SNAPSHOT))
        # an uploaded library: embedded without the packager's externals; a website that is not http(s) is left out
        lib = dict(UPLOAD, kind="library", libstub="LibQuestPins-1.0", homepage="javascript:alert(1)", author=None)
        page = pages.addon_page(SNAPSHOT, lib, "en")
        self.assertIn("<p>%s</p><pre><code>" % esc(pages.T["en"]["embed_intro_zip"]), page)
        self.assertIn("LibStub(&quot;LibQuestPins-1.0&quot;)", page)
        self.assertNotIn(".pkgmeta", page)
        self.assertNotIn("javascript:", page)
        self.assertNotIn('"author"', page)  # (not the catalog's own author)
        md = pages.addon_markdown(SNAPSHOT, lib)
        self.assertNotIn("None", md)
        self.assertNotIn("javascript:", md)
        self.assertNotIn("github", md.lower())
        # the site owner's upload of a GitHub-tracked addon: installed from this catalog, its repository still shown
        lib = dict(mcp.find(SNAPSHOT, "LibForeverFactions"), source="upload", version="2026.12.15.1")
        self.assertEqual(pages.fa_install_url(lib), "foreveraddons://install?source=wowf&id=LibForeverFactions")
        page = pages.addon_page(SNAPSHOT, lib, "en")
        self.assertIn('<a class="btn" href="https://github.com/Danpiel/LibForeverFactions" rel="noopener">GitHub</a>', page)
        self.assertIn("url: https://github.com/Danpiel/LibForeverFactions.git", page)
        self.assertIn('"codeRepository": "https://github.com/Danpiel/LibForeverFactions"', page)


def rpc(method, params=None, mid=1):
    msg = {"jsonrpc": "2.0", "method": method}
    if mid is not None:
        msg["id"] = mid
    if params is not None:
        msg["params"] = params
    return msg


class Mcp(unittest.TestCase):
    def call(self, msg):
        status, answer = mcp.handle(SNAPSHOT, json.dumps(msg).encode())
        return status, answer

    def test_initialize(self):
        status, a = self.call(rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                                 "clientInfo": {"name": "t", "version": "1"}}))
        self.assertEqual(status, 200)
        self.assertEqual(a["result"]["protocolVersion"], "2025-06-18")
        self.assertIn("tools", a["result"]["capabilities"])
        status, a = self.call(rpc("initialize", {"protocolVersion": "1999-01-01"}))
        self.assertEqual(a["result"]["protocolVersion"], mcp.PROTOCOLS[0])
        self.assertEqual(self.call(rpc("notifications/initialized", mid=None)), (202, None))

    def test_tools(self):
        _, a = self.call(rpc("tools/list"))
        self.assertEqual([t["name"] for t in a["result"]["tools"]], ["list_addons", "get_addon", "search_catalog"])
        _, a = self.call(rpc("tools/call", {"name": "list_addons", "arguments": {"kind": "library"}}))
        self.assertEqual([x["name"] for x in a["result"]["structuredContent"]["addons"]], ["LibForeverFactions"])
        _, a = self.call(rpc("tools/call", {"name": "list_addons", "arguments": {"game": "classic"}}))
        self.assertEqual([x["name"] for x in a["result"]["structuredContent"]["addons"]], ["GearSetImprover"])
        _, a = self.call(rpc("tools/call", {"name": "get_addon", "arguments": {"name": "libforeverfactions"}}))
        text = a["result"]["content"][0]["text"]
        self.assertTrue(text.startswith("# LibForeverFactions"))
        self.assertIn("## Use it in your addon", text)
        _, a = self.call(rpc("tools/call", {"name": "get_addon", "arguments": {"name": "nope"}}))
        self.assertTrue(a["result"]["isError"])
        _, a = self.call(rpc("tools/call", {"name": "search_catalog", "arguments": {"query": "reputation"}}))
        self.assertEqual(a["result"]["structuredContent"]["addons"][0]["name"], "LibForeverFactions")
        _, a = self.call(rpc("tools/call", {"name": "search_catalog", "arguments": {"query": "?"}}))
        self.assertEqual(a["error"]["code"], -32602)

    def test_resources_and_errors(self):
        _, a = self.call(rpc("resources/list"))
        uris = [r["uri"] for r in a["result"]["resources"]]
        self.assertIn("wowf://addons/dMouseOverCasts", uris)
        _, a = self.call(rpc("resources/read", {"uri": "wowf://addons/dMouseOverCasts"}))
        self.assertIn("# dMouseOverCasts", a["result"]["contents"][0]["text"])
        _, a = self.call(rpc("resources/read", {"uri": "wowf://nope"}))
        self.assertEqual(a["error"]["code"], -32002)
        _, a = self.call(rpc("no/such"))
        self.assertEqual(a["error"]["code"], -32601)
        status, a = mcp.handle(SNAPSHOT, b"{not json")
        self.assertEqual((status, a["error"]["code"]), (400, -32700))
        status, a = self.call([rpc("ping", mid=1), rpc("notifications/initialized", mid=None)])
        self.assertEqual((status, len(a)), (200, 1))


class Http(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        server.Handler.store = server.Store(SNAPSHOT)
        server.Handler.quiet = True
        cls.httpd = server.Server(("127.0.0.1", 0), server.Handler)
        cls.port = cls.httpd.server_address[1]
        threading.Thread(target=cls.httpd.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.httpd.shutdown()
        cls.httpd.server_close()

    def req(self, method, path, body=None, headers=None):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        c.request(method, path, body=body, headers=headers or {})
        r = c.getresponse()
        data = r.read()
        if r.getheader("Content-Encoding") == "gzip":
            data = gzip.decompress(data)
        c.close()
        return r, data.decode("utf-8", "replace")

    def test_routes(self):
        for path, ctype in (("/", "text/html"), ("/ru/", "text/html"), ("/ru", "text/html"), ("/zh-tw/", "text/html"), ("/pt-br/ai", "text/html"), ("/ai", "text/html"),
                            ("/addons/LibForeverFactions", "text/html"), ("/ru/addons/dMouseOverCasts", "text/html"),
                            ("/addons/dMouseOverCasts.md", "text/markdown"), ("/addons/dMouseOverCasts.json", "application/json"),
                            ("/llms.txt", "text/plain"), ("/llms-full.txt", "text/plain"), ("/catalog.json", "application/json"),
                            ("/sitemap.xml", "application/xml"), ("/robots.txt", "text/plain"), ("/static/style.css", "text/css"),
                            ("/static/app.js", "text/javascript"), ("/static/icon.svg", "image/svg+xml"), ("/healthz", "text/plain"),
                            ("/app", "text/html"), ("/ko/app", "text/html"), ("/static/fa-icon.png", "image/png"),
                            ("/static/fa-screenshot.png", "image/png")):
            r, _ = self.req("GET", path, headers={"Accept-Encoding": "gzip"})
            self.assertEqual(r.status, 200, path)
            self.assertTrue(r.getheader("Content-Type").startswith(ctype), path)
        for lang in pages.LANGS:
            r, body = self.req("GET", pages.prefix(lang) + "/app", headers={"Cookie": "lang=en"})
            self.assertEqual(r.status, 200, lang)
            self.assertIn('<html lang="%s">' % pages.HTML_LANG[lang], body)
            self.assertIn('<a class="download" href="%s">' % SNAPSHOT["fa_release"]["installer"], body)
        # (the screenshot stays a small PNG: the page loads it at once)
        r, png = self.req("GET", "/static/fa-screenshot.png")
        self.assertLess(int(r.getheader("Content-Length")), 250 * 1024)
        r, _ = self.req("GET", "/addons/libforeverfactions")
        self.assertEqual((r.status, r.getheader("Location")), (301, "/addons/LibForeverFactions"))
        for path in ("/nope", "/addons/nope", "/static/../server.py", "/static/x.py", "/ru/llms.txt"):
            r, _ = self.req("GET", path)
            self.assertEqual(r.status, 404, path)
        r, _ = self.req("GET", "/")
        self.assertIn("Content-Security-Policy", dict(r.getheaders()))

    def test_uploaded_addon(self):
        for path, ctype in (("/addons/QuestPins", "text/html"), ("/de/addons/QuestPins", "text/html"),
                            ("/addons/QuestPins.md", "text/markdown"), ("/addons/QuestPins.json", "application/json")):
            r, body = self.req("GET", path, headers={"Cookie": "lang=en"})
            self.assertEqual(r.status, 200, path)
            self.assertTrue(r.getheader("Content-Type").startswith(ctype), path)
            self.assertNotIn("None", body, path)
        r, body = self.req("GET", "/catalog.json")
        self.assertIn("QuestPins", [a["name"] for a in json.loads(body)["addons"]])

    def test_accept_language(self):
        best = server.accept_lang
        for header, want in (("", "en"), (None, "en"), ("ru", "ru"), ("ru-RU,ru;q=0.9,en;q=0.8", "ru"),
                             ("en-US,en;q=0.9,de;q=0.8", "en"), ("de;q=0.5, fr;q=0.9", "fr"), ("de;q=0.5, fr;q=0", "de"),
                             ("ja,ko;q=0.5", "ko"), ("ja, ar", "en"), ("*", "en"), ("de-AT", "de"), ("fr-CA", "fr"),
                             ("es-MX", "es"), ("it-CH", "it"), ("pt-PT", "pt-br"), ("pt-BR", "pt-br"),
                             ("zh-TW", "zh-tw"), ("zh-HK", "zh-tw"), ("zh-MO", "zh-tw"), ("zh-Hant", "zh-tw"),
                             ("zh-Hant-CN", "zh-tw"), ("zh-CN", "zh-cn"), ("zh", "zh-cn"), ("zh-Hans-TW", "zh-cn"),
                             ("zh-SG", "zh-cn"), ("de;q=abc", "en"), (",,;q=1", "en")):
            self.assertEqual(best(header), want, header)
        self.assertEqual(server.cookie_lang("a=b; lang=de; c=d"), "de")
        self.assertIsNone(server.cookie_lang("lang=xx"))
        self.assertIsNone(server.cookie_lang(None))

    def test_language_redirects(self):
        def go(path, **headers):
            r, _ = self.req("GET", path, headers=headers)
            return r
        for path, accept, to in (("/", "de-DE,de;q=0.9", "/de/"), ("/ai", "fr", "/fr/ai"),
                                 ("/addons/dMouseOverCasts", "pt-BR", "/pt-br/addons/dMouseOverCasts"),
                                 ("/addons/dMouseOverCasts?x=1&y=2", "zh-TW", "/zh-tw/addons/dMouseOverCasts?x=1&y=2"),
                                 ("/index.html", "ko", "/ko/"), ("/?q=loot", "ru", "/ru/?q=loot"), ("/app", "it", "/it/app")):
            r = go(path, **{"Accept-Language": accept})
            self.assertEqual((r.status, r.getheader("Location")), (302, to), path)
            self.assertEqual(r.getheader("Cache-Control"), "no-store")
            self.assertEqual(r.getheader("Vary"), "Accept-Language, Cookie")
        # no redirect: English first, no header, no match, cookie lang=en, prefixed pages
        for path, headers in (("/", {"Accept-Language": "en-GB,de;q=0.5"}), ("/", {}), ("/ai", {"Accept-Language": "ja"}),
                              ("/", {"Accept-Language": "de", "Cookie": "lang=en"}),
                              ("/ai", {"Accept-Language": "de", "Cookie": "x=1; lang=en"}),
                              ("/ru/", {"Accept-Language": "de"}), ("/de/ai", {"Accept-Language": "fr"}),
                              ("/en/", {"Accept-Language": "de"})):
            r = go(path, **headers)
            self.assertEqual(r.status, 200 if path != "/en/" else 404, (path, headers))
            if not path.startswith("/en"):
                self.assertEqual(r.getheader("Vary") is not None, path in ("/", "/ai"), path)
        r = go("/", **{"Accept-Language": "en", "Accept-Encoding": "gzip"})
        self.assertEqual(r.getheader("Vary"), "Accept-Language, Cookie, Accept-Encoding")
        # the cookie wins over Accept-Language
        r = go("/ai", **{"Cookie": "lang=de", "Accept-Language": "fr"})
        self.assertEqual((r.status, r.getheader("Location")), (302, "/de/ai"))
        r = go("/", **{"Cookie": "lang=bogus", "Accept-Language": "it"})
        self.assertEqual((r.status, r.getheader("Location")), (302, "/it/"))
        # a page that does not exist is not redirected, and nothing but the HTML pages is
        for path in ("/addons/nope", "/mcp", "/addons/dMouseOverCasts.md", "/addons/dMouseOverCasts.json", "/llms.txt",
                     "/llms-full.txt", "/catalog.json", "/sitemap.xml", "/robots.txt", "/static/style.css",
                     "/logos/dMouseOverCasts.png", "/healthz"):
            r = go(path, **{"Accept-Language": "de", "Cookie": "lang=de"})
            self.assertNotEqual(r.status, 302, path)
            self.assertIsNone(r.getheader("Location"), path)
        for lang in pages.LANGS:
            r, body = self.req("GET", "/" + lang + "/ai" if lang != "en" else "/ai", headers={"Cookie": "lang=en"})
            self.assertEqual(r.status, 200, lang)
            self.assertIn('<html lang="%s">' % pages.HTML_LANG[lang], body)
        r, _ = self.req("GET", "/ru/llms.txt")
        self.assertEqual(r.status, 404)

    def test_logo(self):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        c.request("GET", "/logos/dMouseOverCasts.png?v=0123456789ab", headers={"Accept-Encoding": "gzip"})
        r = c.getresponse()
        data = r.read()
        c.close()
        self.assertEqual((r.status, r.getheader("Content-Type"), r.getheader("Content-Encoding")), (200, "image/png", None))
        self.assertEqual(data, LOGO)
        for path in ("/logos/GearSetImprover.png", "/logos/nope.png", "/logos/dmouseovercasts.png", "/logos/dMouseOverCasts.gif"):
            r, _ = self.req("GET", path)
            self.assertEqual(r.status, 404, path)

    def test_mcp(self):
        body = json.dumps(rpc("tools/call", {"name": "get_addon", "arguments": {"name": "dMouseOverCasts", "readme": False}}))
        r, data = self.req("POST", "/mcp", body, {"Content-Type": "application/json",
                                                  "Accept": "application/json, text/event-stream"})
        self.assertEqual(r.status, 200)
        self.assertEqual(r.getheader("Access-Control-Allow-Origin"), "*")
        self.assertIn("# dMouseOverCasts", json.loads(data)["result"]["content"][0]["text"])
        r, data = self.req("POST", "/mcp", json.dumps(rpc("notifications/initialized", mid=None)),
                           {"Content-Type": "application/json"})
        self.assertEqual((r.status, data), (202, ""))
        r, _ = self.req("GET", "/mcp")
        self.assertEqual(r.status, 405)
        r, _ = self.req("OPTIONS", "/mcp")
        self.assertEqual(r.status, 204)
        r, _ = self.req("POST", "/elsewhere", "{}")
        self.assertEqual(r.status, 404)


class Launcher(unittest.TestCase):
    def test_branch_commit(self):
        import importlib.util
        spec = importlib.util.spec_from_file_location("launcher", os.path.join(os.path.dirname(HERE), "deploy", "launcher.py"))
        launcher = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(launcher)
        def pkt(s):
            return b"%04x" % (len(s) + 4) + s
        a, b = "a1" * 20, "02" * 20
        refs = (pkt(b"# service=git-upload-pack\n") + b"0000"
                + pkt(a.encode() + b" HEAD\x00multi_ack symref=HEAD:refs/heads/main\n")
                + pkt(b.encode() + b" refs/heads/main-old\n")
                + pkt(a.encode() + b" refs/heads/main\n") + b"0000")
        self.assertEqual(launcher.branch_commit(refs, "main"), a)
        self.assertEqual(launcher.branch_commit(refs, "main-old"), b)
        self.assertIsNone(launcher.branch_commit(refs, "dev"))
        self.assertIsNone(launcher.branch_commit(b"<html>not refs</html>", "main"))


if __name__ == "__main__":
    unittest.main()
