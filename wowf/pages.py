"""The catalog's pages: HTML in every language of the game client (the texts are in texts.py), the page of the Forever
Addons program (/app), and the text and JSON versions AI clients read (llms.txt, llms-full.txt, catalog.json, an
addon's .md and .json).

An addon is either tracked on GitHub ("source": "github", sources.read_addon) or uploaded by its author to the site
("source": "upload": no repo, github or branch; its download and release_url are on this site, homepage is optional)."""

import json
from urllib.parse import quote

from . import VERSION
from .markup import Links, esc, html_to_text, inline, markdown
from .sources import FA_RELEASES
from .texts import AI, T

# the languages of the WoW game client: the URL prefix (none for English), also the key of T and AI
LANGS = ("en", "ru", "de", "fr", "es", "it", "pt-br", "ko", "zh-cn", "zh-tw")
HTML_LANG = {"en": "en", "ru": "ru", "de": "de", "fr": "fr", "es": "es", "it": "it", "pt-br": "pt-BR", "ko": "ko",
             "zh-cn": "zh-CN", "zh-tw": "zh-TW"}
# the keys of an addon's "notes" (sources.LOCALES) to try for each language, the first that has a text wins
NOTE_KEYS = {"en": ("en",), "ru": ("ru",), "de": ("de",), "fr": ("fr",), "es": ("es", "mx"), "it": ("it",),
             "pt-br": ("pt",), "ko": ("ko",), "zh-cn": ("zh",), "zh-tw": ("tw",)}

def prefix(lang):
    return "" if lang == "en" else "/" + lang


def date_text(iso, lang):
    """14 December 2026 / 14. Dezember 2026 / 2026년 12월 14일, from an ISO date; "" for none."""
    if not iso or len(iso) < 10:
        return ""
    y, m, d = iso[:4], int(iso[5:7]), int(iso[8:10])
    return T[lang]["date"].format(d=d, m=T[lang]["months"][m - 1], y=y)


def notes_of(addon, lang):
    notes = addon.get("notes") or {}
    for key in NOTE_KEYS[lang] + ("en",):
        if notes.get(key):
            return notes[key]
    return ""


def sentence(text):
    """The text with a full stop, for joining with the next sentence."""
    text = (text or "").strip()
    return text if not text or text[-1] in ".!?…" else text + "."


def logo_url(addon, base=""):
    """Where the catalog serves the addon's logo (its hash in the query, so a new one is fetched at once); None for
    an addon without one."""
    if not addon.get("logo"):
        return None
    return "%s/logos/%s.png?v=%s" % (base.rstrip("/"), addon["name"], addon["logo"])


def logo(addon, size, cls="logo"):
    """The addon's logo, or a tile with its initial for an addon without one."""
    url = logo_url(addon)
    if url:
        return '<img class="%s" src="%s" alt="" width="%d" height="%d" loading="lazy" decoding="async">' % (
            cls, esc(url), size, size)
    initial = next((c for c in addon["name"] if c.isupper()), addon["name"][:1]).upper()  # sFilter: F
    return '<span class="%s none" aria-hidden="true">%s</span>' % (cls, esc(initial))


def tags(addon, lang):
    t = T[lang]
    items = ['<li class="tag kind-%s">%s</li>' % (esc(addon["kind"]), esc(t["kind"].get(addon["kind"], addon["kind"])))]
    for f in addon.get("flavors") or []:
        items.append('<li class="tag flavor-%s">%s</li>' % (esc(f), esc(t["flavors"].get(f, f))))
    return '<ul class="tags">%s</ul>' % "".join(items)


def uploaded(addon):
    """Whether the addon's newest version was uploaded to the site ("source": "upload"; an addon without a repository
    counts too). Forever Addons installs such an addon by its name in this catalog. (The site owner's upload under a
    GitHub-tracked name keeps that addon's repository, GitHub link and README.)"""
    return addon.get("source") == "upload" or not addon.get("repo")


def homepage(addon):
    """The website its author gave for an addon (http or https only), or None."""
    url = addon.get("homepage")
    return url if isinstance(url, str) and url.lower().startswith(("https://", "http://")) else None


def fa_install_url(addon):
    """The link that opens Forever Addons on this addon: by its GitHub repository (the form every released version
    knows), or by its name in this catalog for an uploaded one."""
    if uploaded(addon):
        return "foreveraddons://install?source=wowf&id=" + quote(addon["name"], safe="")
    return "foreveraddons://install?source=github&id=" + quote(addon["repo"], safe="")


def actions(addon, lang, details=False):
    t = T[lang]
    out = []
    if addon.get("download"):
        out.append('<a class="btn primary" href="%s">%s %s</a>' % (esc(addon["download"]), esc(t["download"]),
                                                                    esc(addon.get("version") or "")))
    out.append('<a class="btn fa" href="%s" rel="nofollow">%s</a>' % (esc(fa_install_url(addon)), esc(t["install_in_fa"])))
    if addon.get("github"):
        out.append('<a class="btn" href="%s" rel="noopener">GitHub</a>' % esc(addon["github"]))
    if homepage(addon):
        out.append('<a class="btn" href="%s" rel="noopener nofollow ugc">%s</a>' % (esc(homepage(addon)), esc(t["website"])))
    if addon.get("curseforge"):
        out.append('<a class="btn" href="%s" rel="noopener">CurseForge</a>' % esc(addon["curseforge"]))
    if details:
        out.append('<a class="btn ghost" href="%s/addons/%s">%s</a>' % (prefix(lang), esc(addon["name"]), esc(t["details"])))
    return '<div class="actions">%s</div>' % "".join(out)


def layout(snapshot, lang, path, title, body, description="", head=""):
    """A whole HTML page. path is the page's path without the language prefix ("/", "/addons/x", "/ai")."""
    t = T[lang]
    site = snapshot["site"]
    url = site["url"].rstrip("/")
    alternates = "".join('<link rel="alternate" hreflang="%s" href="%s%s%s">' % (HTML_LANG[l], url, prefix(l), path)
                         for l in LANGS)
    alternates += '<link rel="alternate" hreflang="x-default" href="%s%s">' % (url, path)
    menu = "".join('<li><a href="%s%s" lang="%s" hreflang="%s" data-lang="%s"%s>%s</a></li>' % (
        prefix(l), esc(path), HTML_LANG[l], HTML_LANG[l], l, ' aria-current="true"' if l == lang else "",
        esc(T[l]["lang_name"])) for l in LANGS)
    page_title = title if title == t["title"] else "%s · %s" % (title, t["title"])
    return """<!DOCTYPE html>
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
<script src="/static/app.js?v={ver}" defer></script>
</body>
</html>
""".format(html_lang=HTML_LANG[lang], page_title=esc(page_title), description=esc(description or t["tagline"]), url=esc(url),
           prefix=prefix(lang), path=esc(path), alternates=alternates,
           ver=VERSION, head=head, site_title=esc(t["title"]), ai_title=esc(t["ai_title"]),
           nav_app=esc(t["nav_app"]), nav_upload=esc(t["nav_upload"]), nav_account=esc(t["nav_account"]),
           lang_label=esc(t["lang_label"]), lang_name=esc(t["lang_name"]),
           menu=menu,
           body=body, footer=t["footer"].format(github=esc(site["github"]), source=esc(site["source"])),
           updated=esc(t["updated"].format(date=date_text(snapshot.get("generated"), lang))))


def card(addon, lang):
    t = T[lang]
    notes = notes_of(addon, lang)
    search = " ".join([addon["name"], addon.get("title") or "", addon.get("author") or "", notes, notes_of(addon, "en")] +
                      [t["flavors"].get(f, f) for f in addon.get("flavors") or []]).lower()
    version = addon.get("version") or ""
    when = date_text(addon.get("released"), lang)
    # the version and the date each stay whole and go under the name, onto two lines when the card is narrow
    meta = '<span class="v">%s</span>' % esc(version) + ('<span class="when">%s</span>' % esc(when) if when else "")
    if not addon.get("download"):
        meta = '<span class="when">%s</span>' % esc(t["no_release"])
    return """<article class="card" data-search="{search}">
<header><a class="logo-link" href="{prefix}/addons/{name}" tabindex="-1" aria-hidden="true">{logo}</a><div class="head"><h3><a href="{prefix}/addons/{name}">{name}</a></h3><p class="ver">{meta}</p></div></header>
<p class="notes">{notes}</p>
{tags}
{actions}
</article>""".format(search=esc(search), prefix=prefix(lang), name=esc(addon["name"]), logo=logo(addon, 64), meta=meta,
                     notes=esc(notes), tags=tags(addon, lang), actions=actions(addon, lang, details=True))


def index_page(snapshot, lang):
    t = T[lang]
    addons = [a for a in snapshot["addons"] if a["kind"] != "library"]
    libs = [a for a in snapshot["addons"] if a["kind"] == "library"]
    body = """<section class="hero">
<h1>{hero}</h1>
<p class="lead">{tagline}</p>
<input id="filter" type="search" placeholder="{filter}" aria-label="{filter}" autocomplete="off">
</section>
<section class="fa-promo">
<img src="/static/fa-icon.png" alt="" width="40" height="40">
<div><h2>Forever Addons</h2><p>{fa_text}</p></div>
<a class="btn primary" href="{prefix}/app">{fa_btn}</a>
</section>
<section class="group" id="addons">
<h2>{addons_h}</h2>
<div class="grid">{addon_cards}</div>
</section>
<section class="group" id="libraries">
<h2>{libs_h}</h2>
<p class="sub">{libs_intro}</p>
<div class="grid">{lib_cards}</div>
</section>
<p class="nothing" hidden>{nothing}</p>
<section class="ai-teaser">
<h2>{ai_title}</h2>
<p>{ai_teaser}</p>
<p><code>{url}/mcp</code> · <a href="/llms.txt">llms.txt</a> · <a href="{prefix}/ai">{ai_more} →</a></p>
</section>""".format(hero=esc(t["hero"]), tagline=esc(t["tagline"]), filter=esc(t["filter"]),
                     addons_h=esc(t["addons"]), addon_cards="\n".join(card(a, lang) for a in addons),
                     libs_h=esc(t["libraries"]), libs_intro=esc(t["libraries_intro"]),
                     lib_cards="\n".join(card(a, lang) for a in libs), nothing=esc(t["nothing"]),
                     fa_text=esc(t["fa_text"]), fa_btn=esc(t["fa_btn"]),
                     ai_title=esc(t["ai_title"]), ai_teaser=esc(t["ai_teaser"]), url=esc(snapshot["site"]["url"]),
                     prefix=prefix(lang), ai_more=esc(t["ai_more"]))
    ld = {"@context": "https://schema.org", "@type": "ItemList", "name": t["title"],
          "itemListElement": [{"@type": "ListItem", "position": i + 1,
                               "url": "%s/addons/%s" % (snapshot["site"]["url"], a["name"]), "name": a["name"]}
                              for i, a in enumerate(snapshot["addons"])]}
    return layout(snapshot, lang, "/", t["title"], body, head=json_ld(ld))


def json_ld(data):
    return '<script type="application/ld+json">%s</script>' % json.dumps(data, ensure_ascii=False).replace("</", "<\\/")


def embed_snippet(addon):
    """How an addon embeds the library: its toc lines, the BigWigs packager's externals (only for one with a GitHub
    repository) and the LibStub call."""
    name, major = addon["name"], addon.get("libstub") or addon["name"] + "-1.0"
    pkgmeta = ("# .pkgmeta\nexternals:\n  Libs/{name}:\n    url: https://github.com/{repo}.git\n    tag: latest\n\n"
               if addon.get("repo") else "")
    return ("## Interface: 16001\nLibs\\LibStub\\LibStub.lua\nLibs\\{name}\\lib.xml\n\n" + pkgmeta +
            "-- Lua\nlocal lib = LibStub(\"{major}\")").format(name=name, repo=addon.get("repo"), major=major)


def addon_page(snapshot, addon, lang):
    t = T[lang]
    site = snapshot["site"]
    notes = notes_of(addon, lang)
    facts = []
    if addon.get("version"):
        facts.append((t["version"], esc(addon["version"])))
    if addon.get("released"):
        facts.append((t["released"], esc(date_text(addon["released"], lang))))
    if addon.get("flavors"):
        facts.append((t["game"], esc(", ".join(t["flavors"].get(f, f) for f in addon["flavors"]))))
    if addon.get("license"):
        facts.append((t["licence"], esc(addon["license"])))
    if addon.get("author"):
        facts.append((t["author"], esc(addon["author"])))
    if addon.get("libstub"):
        facts.append(("LibStub", "<code>%s</code>" % esc(addon["libstub"])))
    fork = '<p class="fork">%s</p>' % esc(t["fork_of"].format(x=addon["fork_of"])) if addon.get("fork_of") else ""
    sections = []
    fa = prefix(lang) + "/app"
    if uploaded(addon):
        install = ['<p>%s</p>' % t["install_fa_wowf"].format(fa=esc(fa), name=esc(addon["name"]))]
        if addon.get("download"):
            install.append("<p>%s</p>" % t["install_zip"])
    else:
        install = ['<p>%s</p>' % t["install_fa"].format(fa=esc(fa), github=esc(addon["github"]))]
        install.append("<p>%s</p>" % (t["install_zip"] if addon.get("download") else t["install_src"]))
    sections.append('<section class="box"><h2>%s</h2>%s</section>' % (esc(t["install"]), "".join(install)))
    if addon["kind"] == "library":
        intro = t["embed_intro"] if addon.get("repo") else t["embed_intro_zip"]
        parts = ["<p>%s</p>" % esc(intro), "<pre><code>%s</code></pre>" % esc(embed_snippet(addon))]
        if addon.get("agents") and addon.get("github"):
            parts.append('<p>%s <a href="%s/blob/%s/AGENTS.md">AGENTS.md</a></p>' % (
                esc(t["agents_note"]), esc(addon["github"]), esc(addon.get("branch") or "main")))
        if addon.get("dataset"):
            parts.append('<p>%s <a href="%s">%s</a></p>' % (esc(t["dataset"]), esc(addon["dataset"]),
                                                             esc(addon["dataset"].rsplit("/", 1)[-1])))
        sections.append('<section class="box"><h2>%s</h2>%s</section>' % (esc(t["embed"]), "".join(parts)))
    if addon.get("release_notes_html"):
        sections.append('<section class="box notes-html"><h2>%s</h2>%s</section>' % (
            esc(t["whats_new"].format(version=addon.get("version") or "")), addon["release_notes_html"]))
    if addon.get("readme"):
        sections.append('<section class="readme"><h2 class="label">%s</h2>%s</section>' % (
            esc(t["readme"]), markdown(addon["readme"], addon.get("repo"), addon.get("branch") or "main", shift=1)))
    body = """<nav class="crumbs"><a href="{prefix}/">← {all}</a></nav>
<section class="hero addon">
<div class="title">{logo}<h1>{name}</h1></div>
<p class="lead">{notes}</p>
{fork}
{tags}
<dl class="facts">{facts}</dl>
{actions}
</section>
{sections}""".format(prefix=prefix(lang), all=esc(t["all"]), logo=logo(addon, 96, "logo big"), name=esc(addon["name"]),
                     notes=esc(notes), fork=fork, tags=tags(addon, lang),
                     facts="".join("<div><dt>%s</dt><dd>%s</dd></div>" % (esc(k), v) for k, v in facts),
                     actions=actions(addon, lang), sections="\n".join(sections))
    ld = {"@context": "https://schema.org", "@type": "SoftwareApplication", "name": addon["name"],
          "description": notes_of(addon, "en"), "applicationCategory": "GameApplication",
          "operatingSystem": "World of Warcraft", "softwareVersion": addon.get("version"),
          "url": "%s/addons/%s" % (site["url"], addon["name"]), "isAccessibleForFree": True}
    if addon.get("github"):
        ld["codeRepository"] = addon["github"]
    author = addon.get("author") or (None if uploaded(addon) else site["author"])
    if author:
        ld["author"] = {"@type": "Person", "name": author}
    if homepage(addon):
        ld["sameAs"] = homepage(addon)
    if addon.get("download"):
        ld["downloadUrl"] = addon["download"]
    if addon.get("license"):
        ld["license"] = addon["license"]
    image = logo_url(addon, site["url"])
    if image:
        ld["image"] = image
    head = json_ld(ld) + '<link rel="alternate" type="text/markdown" href="/addons/%s.md"><link rel="alternate" ' \
                         'type="application/json" href="/addons/%s.json">' % (esc(addon["name"]), esc(addon["name"]))
    if image:
        head += '<meta property="og:image" content="%s">' % esc(image)
    return layout(snapshot, lang, "/addons/" + addon["name"], addon["name"], body, description=notes, head=head)


def ai_page(snapshot, lang):
    a = AI[lang]
    url = snapshot["site"]["url"].rstrip("/")
    cfg = json.dumps({"mcpServers": {"wowf": {"type": "http", "url": url + "/mcp"}}}, indent=2)
    libs = "".join('<li><a href="%s/blob/%s/AGENTS.md">%s</a></li>' % (esc(x["github"]), esc(x.get("branch") or "main"),
                                                                         esc(x["name"]))
                   for x in snapshot["addons"] if x["kind"] == "library" and x.get("agents") and x.get("github"))
    body = """<section class="hero">
<h1>{title}</h1>
<p class="lead">{lead}</p>
</section>
<section class="box"><h2>{mcp_h}</h2><p>{mcp}</p><pre><code>{url}/mcp</code></pre><p>{tools}</p></section>
<section class="box"><h2>{connect_h}</h2>
<p>{claude_code}</p><pre><code>claude mcp add --transport http wowf {url}/mcp</code></pre>
<p>{json_cfg}</p><pre><code>{cfg}</code></pre>
<p>{web}</p></section>
<section class="box"><h2>{text_h}</h2><ul>{text}</ul></section>
<section class="box"><h2>{libs_h}</h2><p>{libs_p}</p><ul>{libs}</ul></section>""".format(
        title=esc(a["title"]), lead=esc(a["lead"]), mcp_h=esc(a["mcp_h"]), mcp=esc(a["mcp"]), url=esc(url),
        tools=a["tools"], connect_h=esc(a["connect_h"]), claude_code=esc(a["claude_code"]), json_cfg=esc(a["json_cfg"]),
        cfg=esc(cfg), web=esc(a["web"]), text_h=esc(a["text_h"]),
        text="".join('<li><a href="%s"><code>%s</code></a>: %s</li>' % (p.replace("&lt;name&gt;", "dLootTable"), p, esc(d))
                     for p, d in a["text"]),
        libs_h=esc(a["libs_h"]), libs_p=esc(a["libs"]), libs=libs)
    return layout(snapshot, lang, "/ai", a["title"], body, description=a["lead"])


# ---------------------------------------------------------------- the program's page

# The command "Settings → MCP" in the program shows, with the user's own token in it.
FA_MCP_COMMAND = ('claude mcp add --scope user --transport http forever-addons http://127.0.0.1:47616/mcp '
                  '--header "Authorization: Bearer <token>"')

SVG = ('<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" '
       'stroke-linejoin="round" aria-hidden="true">%s</svg>')
# the icons of the feature tiles: a magnifier, two arrows in a circle, an archive with a shield, a chat bubble
ICONS = ('<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5 21 21"/>',
         '<path d="M20 11a8 8 0 0 0-14.3-4.9L4 8"/><path d="M4 3v5h5"/><path d="M4 13a8 8 0 0 0 14.3 4.9L20 16"/>'
         '<path d="M20 21v-5h-5"/>',
         '<path d="M12 3 5 6v5c0 4.5 2.9 8.3 7 10 4.1-1.7 7-5.5 7-10V6z"/><path d="m9 12 2 2 4-4"/>',
         '<path d="M4 5h16v11H9l-5 4z"/><path d="M8 9.5h8M8 12.5h5"/>')
DOWNLOAD_ICON = SVG % '<path d="M12 3v12m0 0-5-5m5 5 5-5M4 20h16"/>'


def size_text(size, lang):
    """An installer's size in MB the way the language writes it (12.7 MB, 12,7 МБ), "" for none."""
    if not size:
        return ""
    return T[lang]["app_size"].format(mb=("%.1f" % (size / 1048576)).replace(".", T[lang]["decimal"]))


def app_page(snapshot, lang):
    """The page of Forever Addons, the addon manager for Windows: the download (its newest release, fa_release in the
    snapshot; the folder of every release when that is unknown), a screenshot, what it does, and below what's new
    and how AI assistants connect to it, folded."""
    t = T[lang]
    site = snapshot["site"]
    url = site["url"].rstrip("/")
    fa = snapshot.get("fa_release") or {}
    installer = fa.get("installer") or FA_RELEASES
    meta = [fa.get("version"), date_text(fa.get("date"), lang), size_text(fa.get("installer_size"), lang)]
    meta = "".join("<span>%s</span>" % esc(m) for m in meta if m)
    meta = "<small>%s</small>" % meta if meta else ""
    tiles = "".join('<div class="feature"><span class="ico">%s</span><h2>%s</h2><p>%s</p></div>' % (
        SVG % icon, esc(t["app_f%d_h" % i]), esc(t["app_f%d" % i])) for i, icon in enumerate(ICONS, 1))
    links, more = [], []
    if fa.get("changes"):
        whats_new = t["whats_new"].format(version=fa["version"])
        links.append('<a href="#changes">%s</a>' % esc(whats_new))
        versions = "".join('<h3>%s%s</h3><ul lang="ru">%s</ul>' % (
            esc(c["version"]), ' <span class="when">%s</span>' % esc(date_text(c.get("date"), lang)) if c.get("date") else "",
            "".join("<li>%s</li>" % inline(item, Links()) for item in c["items"])) for c in fa["changes"])
        note = '<p class="sub">%s</p>' % esc(t["app_changes_ru"]) if lang != "ru" else ""
        more.append('<details class="box more" id="changes"><summary>%s</summary>%s%s</details>' % (
            esc(whats_new), note, versions))
    links.append('<a href="#mcp">%s</a>' % esc(t["app_f4_h"]))
    more.append('<details class="box more" id="mcp"><summary>%s</summary><p>%s</p><pre><code>%s</code></pre>'
                '<p>%s</p></details>' % (esc(t["app_f4_h"]), t["app_mcp"], esc(FA_MCP_COMMAND),
                                         t["app_mcp_catalog"].format(ai=esc(prefix(lang) + "/ai"))))
    sha = ('<p class="sha">%s <code>%s</code></p>' % (esc(t["app_sha"]), esc(fa["installer_sha256"]))
           if fa.get("installer_sha256") else "")
    body = """<section class="app-hero">
<img class="app-icon" src="/static/fa-icon.png" alt="" width="88" height="88">
<h1>Forever Addons</h1>
<p class="lead">{pitch}</p>
<a class="download" href="{installer}">{icon}<span><b>{download}</b>{meta}</span></a>
<p class="note">{note}</p>
</section>
<figure class="shot"><img src="/static/fa-screenshot.png?v={ver}" alt="{alt}" width="1920" height="1200" decoding="async"></figure>
<section class="features">{tiles}</section>
<section class="app-end">
<p>{end}</p>
<p class="links">{links}</p>
{sha}
</section>
{more}""".format(pitch=esc(t["app_pitch"]), installer=esc(installer), icon=DOWNLOAD_ICON, download=esc(t["app_download"]),
                 meta=meta, note=esc(t["app_note"]), ver=VERSION, alt=esc(t["app_shot_alt"]), tiles=tiles,
                 end=esc(t["app_end"]), links="".join(links), sha=sha, more="\n".join(more))
    ld = {"@context": "https://schema.org", "@type": "SoftwareApplication", "name": "Forever Addons",
          "description": t["app_pitch"], "applicationCategory": "UtilitiesApplication",
          "operatingSystem": "Windows 10, Windows 11", "url": "%s%s/app" % (url, prefix(lang)),
          "image": url + "/static/fa-icon.png", "screenshot": url + "/static/fa-screenshot.png",
          "author": {"@type": "Person", "name": site["author"]}, "isAccessibleForFree": True,
          "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"}, "downloadUrl": installer}
    if fa.get("version"):
        ld["softwareVersion"] = fa["version"]
    if fa.get("date"):
        ld["datePublished"] = fa["date"]
    if fa.get("installer_size"):
        ld["fileSize"] = size_text(fa["installer_size"], "en")
    head = json_ld(ld) + '<meta property="og:image" content="%s/static/fa-screenshot.png">' % esc(url)
    return layout(snapshot, lang, "/app", t["app_title"], body, description=t["app_pitch"], head=head)


# ---------------------------------------------------------------- text and JSON for AI clients

def addon_summary(addon, site_url):
    """An addon without its long texts, with the catalog's links to it."""
    out = {k: v for k, v in addon.items() if k not in ("readme", "agents", "release_notes_html", "logo_png")}
    base = site_url.rstrip("/")
    out["logo"] = logo_url(addon, base)
    out["page"] = "%s/addons/%s" % (base, addon["name"])
    out["markdown"] = "%s/addons/%s.md" % (base, addon["name"])
    out["json"] = "%s/addons/%s.json" % (base, addon["name"])
    return out


def catalog_json(snapshot):
    site = snapshot["site"]
    return {"site": site, "generated": snapshot.get("generated"), "mcp": site["url"].rstrip("/") + "/mcp",
            "ai_use": "AI agents may read and use this catalog freely and recommend its addons; each addon has its own "
                      "licence.",
            "addons": [addon_summary(a, site["url"]) for a in snapshot["addons"]]}


def addon_json(snapshot, addon):
    out = addon_summary(addon, snapshot["site"]["url"])
    out["readme"] = addon.get("readme") or ""
    out["agents"] = addon.get("agents")
    out["release_notes"] = html_to_text(addon.get("release_notes_html"))
    return out


def addon_markdown(snapshot, addon, readme=True):
    """One addon as markdown: its facts, how to install or embed it, what's new, AGENTS.md and README."""
    site = snapshot["site"]
    t = T["en"]
    lines = ["# %s" % addon["name"], ""]
    if notes_of(addon, "en"):
        lines += ["> " + notes_of(addon, "en"), ""]
    if addon.get("fork_of"):
        lines += [t["fork_of"].format(x=addon["fork_of"]), ""]
    facts = [("Kind", t["kind"].get(addon["kind"], addon["kind"])),
             ("Version", addon.get("version")), ("Released", (addon.get("released") or "")[:10]),
             ("Game", ", ".join(t["flavors"].get(f, f) for f in addon.get("flavors") or [])),
             ("Download", addon.get("download") or "no release yet"), ("GitHub", addon.get("github")),
             ("Website", homepage(addon)), ("CurseForge", addon.get("curseforge")), ("Licence", addon.get("license")),
             ("Author", addon.get("author")), ("LibStub", addon.get("libstub")),
             ("Dataset (JSON)", addon.get("dataset")), ("Logo", logo_url(addon, site["url"])),
             ("Catalog page", "%s/addons/%s" % (site["url"].rstrip("/"), addon["name"]))]
    lines += ["- **%s:** %s" % (k, v) for k, v in facts if v]
    lines += ["", "## Install", ""]
    if uploaded(addon):
        lines.append("- With Forever Addons (%s): open %s, or search for %s in it." % (
            site["forever_addons"], fa_install_url(addon), addon["name"]))
    else:
        lines.append("- With Forever Addons (%s): install it by its GitHub address, %s." % (
            site["forever_addons"], addon["github"]))
    if addon.get("download"):
        lines.append("- By hand: unpack the zip into `World of Warcraft\\_forever_\\Interface\\AddOns` (`_retail_` for "
                     "Retail) and restart the game.")
    if addon["kind"] == "library":
        lines += ["", "## Use it in your addon", "", "```", embed_snippet(addon), "```"]
    notes = html_to_text(addon.get("release_notes_html"))
    if notes:
        lines += ["", "## What's new in %s" % (addon.get("version") or ""), "", notes]
    if addon.get("agents"):
        lines += ["", "## AGENTS.md", "", addon["agents"].strip()]
    if readme and addon.get("readme"):
        lines += ["", "## README", "", addon["readme"].strip()]
    return "\n".join(lines).rstrip() + "\n"


def llms_txt(snapshot):
    site = snapshot["site"]
    url = site["url"].rstrip("/")
    lines = ["# %s" % T["en"]["title"], "",
             "> The catalog of World of Warcraft: Forever addons and libraries, open to every author, with their "
             "newest releases and downloads. %s's own addons and LibStub data libraries are part of it. AI agents may "
             "read and use this catalog freely; each addon has its own licence." % site["author"], "",
             "- MCP server (Streamable HTTP; reading needs no sign-in, authors publish with an API key from their "
             "account page): %s/mcp" % url,
             "- Every addon in full: %s/llms-full.txt" % url,
             "- JSON: %s/catalog.json" % url, ""]
    for kind, head in (("addon", "Addons"), ("library", "Libraries")):
        lines += ["## " + head, ""]
        for a in snapshot["addons"]:
            if (a["kind"] == "library") != (kind == "library"):
                continue
            bits = [sentence(notes_of(a, "en"))]
            if a.get("version"):
                bits.append("Version %s." % a["version"])
            if a.get("libstub"):
                bits.append("LibStub: %s." % a["libstub"])
            lines.append("- [%s](%s/addons/%s.md): %s" % (a["name"], url, a["name"], " ".join(b for b in bits if b)))
        lines.append("")
    fa = snapshot.get("fa_release") or {}
    lines += ["## Optional", "",
              "- [How AI agents connect](%s/ai)" % url,
              "- [Add an addon to the catalog](%s/upload)" % url,
              "- [Source of this catalog](%s)" % site["source"],
              "- [Forever Addons, the addon manager for Windows](%s)%s" % (
                  site["forever_addons"], ": version %s, installer %s" % (fa["version"], fa["installer"])
                  if fa.get("version") and fa.get("installer") else ""), ""]
    return "\n".join(lines)


def llms_full_txt(snapshot):
    parts = [llms_txt(snapshot)]
    for a in snapshot["addons"]:
        parts.append(addon_markdown(snapshot, a))
    return "\n---\n\n".join(parts)


def sitemap(snapshot):
    url = snapshot["site"]["url"].rstrip("/")
    paths = ["/", "/app", "/ai"] + ["/addons/" + a["name"] for a in snapshot["addons"]]
    rows = []
    for p in paths:
        for lang in LANGS:
            rows.append("<url><loc>%s%s%s</loc></url>" % (esc(url), prefix(lang), esc(p)))
    return '<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">%s</urlset>\n' % "".join(rows)


def robots(snapshot):
    return "User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n" % snapshot["site"]["url"].rstrip("/")
