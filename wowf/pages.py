"""The catalog's pages: HTML in English and Russian, and the text and JSON versions AI clients read (llms.txt,
llms-full.txt, catalog.json, an addon's .md and .json)."""

import json

from . import VERSION
from .markup import esc, html_to_text, markdown

LANGS = ("en", "ru")

T = {
    "en": {
        "title": "Danpiel's WoW Forever addons",
        "tagline": "Addons and libraries for World of Warcraft: Forever, free and open source. Each lives on "
                   "GitHub; a new release shows up here by itself within minutes.",
        "addons": "Addons",
        "libraries": "Libraries",
        "libraries_intro": "LibStub libraries with WoW Forever's own data, for any addon. Their data is rebuilt "
                           "three times a day.",
        "download": "Download",
        "details": "Details",
        "version": "Version",
        "released": "Released",
        "licence": "Licence",
        "author": "Author",
        "game": "Game",
        "no_release": "No release yet",
        "filter": "Filter addons",
        "nothing": "Nothing matches.",
        "ai_title": "For AI agents",
        "ai_teaser": "AI agents and assistants may use everything here freely. Connect them to the catalog's MCP "
                     "server, or let them read llms.txt.",
        "ai_more": "How to connect",
        "install": "Install",
        "install_fa": 'With <a href="{fa}">Forever Addons</a>: install it by its GitHub address, <code>{github}</code>.',
        "install_zip": "By hand: unpack the zip into <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(<code>_retail_</code> for Retail) and restart the game.",
        "install_src": "There is no release zip yet: take the code from GitHub.",
        "embed": "Use it in your addon",
        "embed_intro": "Embed it after LibStub, or let the BigWigs packager fetch its newest release:",
        "agents_note": "Its AGENTS.md tells AI agents what they need to use it.",
        "dataset": "The same data as JSON, for programs other than addons:",
        "whats_new": "What's new in {version}",
        "readme": "README",
        "fork_of": "A fork of {x}, with fixes.",
        "all": "All addons",
        "lang_other": "Русский",
        "updated": "Catalog updated {date}",
        "footer": 'Made by <a href="{github}">Danpiel</a>. The catalog reads each addon from GitHub every ten '
                  'minutes. <a href="{source}">Its source</a> is MIT.',
        "flavors": {"forever": "WoW Forever", "retail": "Retail", "classic": "Classic Era", "mists": "Mists Classic",
                    "cata": "Cataclysm Classic", "wrath": "Wrath Classic", "tbc": "TBC Classic"},
        "kind": {"addon": "Addon", "library": "Library"},
        "months": ["January", "February", "March", "April", "May", "June", "July", "August", "September",
                   "October", "November", "December"],
    },
    "ru": {
        "title": "Аддоны Danpiel для WoW Forever",
        "tagline": "Аддоны и библиотеки для World of Warcraft: Forever, бесплатные и с открытым кодом. Каждый "
                   "живёт на GitHub, а новая версия появляется здесь сама через несколько минут.",
        "addons": "Аддоны",
        "libraries": "Библиотеки",
        "libraries_intro": "Библиотеки LibStub с данными самой WoW Forever для любых аддонов. Их данные "
                           "пересобираются три раза в день.",
        "download": "Скачать",
        "details": "Подробнее",
        "version": "Версия",
        "released": "Выпущена",
        "licence": "Лицензия",
        "author": "Автор",
        "game": "Игра",
        "no_release": "Релиза пока нет",
        "filter": "Поиск по аддонам",
        "nothing": "Ничего не нашлось.",
        "ai_title": "Для ИИ-агентов",
        "ai_teaser": "ИИ-агенты и ассистенты могут свободно пользоваться всем, что здесь есть. Подключите их "
                     "к MCP-серверу каталога или дайте им прочитать llms.txt.",
        "ai_more": "Как подключить",
        "install": "Установка",
        "install_fa": 'Через <a href="{fa}">Forever Addons</a>: установите по адресу на GitHub, <code>{github}</code>.',
        "install_zip": "Вручную: распакуйте zip в <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(для Retail — в <code>_retail_</code>) и перезапустите игру.",
        "install_src": "Готового zip пока нет: код можно взять на GitHub.",
        "embed": "Как встроить в свой аддон",
        "embed_intro": "Подключите её после LibStub или дайте упаковщику BigWigs скачать её последний выпуск:",
        "agents_note": "Её AGENTS.md рассказывает ИИ-агентам всё, что нужно, чтобы ею пользоваться.",
        "dataset": "Те же данные в JSON, для программ, которые не аддоны:",
        "whats_new": "Что нового в {version}",
        "readme": "README",
        "fork_of": "Форк {x} с исправлениями.",
        "all": "Все аддоны",
        "lang_other": "English",
        "updated": "Каталог обновлён {date}",
        "footer": 'Сделал <a href="{github}">Danpiel</a>. Каталог перечитывает каждый аддон с GitHub раз в десять '
                  'минут. <a href="{source}">Его код</a> под лицензией MIT.',
        "flavors": {"forever": "WoW Forever", "retail": "Retail", "classic": "Classic Era", "mists": "Mists Classic",
                    "cata": "Cataclysm Classic", "wrath": "Wrath Classic", "tbc": "TBC Classic"},
        "kind": {"addon": "Аддон", "library": "Библиотека"},
        "months": ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября",
                   "октября", "ноября", "декабря"],
    },
}


def prefix(lang):
    return "" if lang == "en" else "/" + lang


def date_text(iso, lang):
    """14 December 2026 / 14 декабря 2026, from an ISO date; "" for none."""
    if not iso or len(iso) < 10:
        return ""
    y, m, d = iso[:4], int(iso[5:7]), int(iso[8:10])
    return "%d %s %s" % (d, T[lang]["months"][m - 1], y)


def notes_of(addon, lang):
    notes = addon.get("notes") or {}
    return notes.get(lang) or notes.get("en") or ""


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
    for f in addon.get("flavors", []):
        items.append('<li class="tag flavor-%s">%s</li>' % (esc(f), esc(t["flavors"].get(f, f))))
    return '<ul class="tags">%s</ul>' % "".join(items)


def actions(addon, lang, details=False):
    t = T[lang]
    out = []
    if addon.get("download"):
        out.append('<a class="btn primary" href="%s">%s %s</a>' % (esc(addon["download"]), esc(t["download"]),
                                                                    esc(addon.get("version", ""))))
    out.append('<a class="btn" href="%s" rel="noopener">GitHub</a>' % esc(addon["github"]))
    if addon.get("curseforge"):
        out.append('<a class="btn" href="%s" rel="noopener">CurseForge</a>' % esc(addon["curseforge"]))
    if details:
        out.append('<a class="btn ghost" href="%s/addons/%s">%s</a>' % (prefix(lang), esc(addon["name"]), esc(t["details"])))
    return '<div class="actions">%s</div>' % "".join(out)


def layout(snapshot, lang, path, title, body, description="", head=""):
    """A whole HTML page. path is the page's path without the language prefix ("/", "/addons/x", "/ai")."""
    t = T[lang]
    site = snapshot["site"]
    other = "ru" if lang == "en" else "en"
    url = site["url"].rstrip("/")
    alternates = "".join('<link rel="alternate" hreflang="%s" href="%s%s%s">' % (l, url, prefix(l), path if path != "/" or l == "en" else "/")
                         for l in LANGS)
    page_title = title if title == t["title"] else "%s · %s" % (title, t["title"])
    return """<!DOCTYPE html>
<html lang="{lang}">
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
<nav><a href="{prefix}/ai">{ai_title}</a><a href="{other_prefix}{path_other}" hreflang="{other}" lang="{other}">{lang_other}</a></nav>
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
""".format(lang=lang, page_title=esc(page_title), description=esc(description or t["tagline"]), url=esc(url),
           prefix=prefix(lang), path=esc(path if path != "/" or lang == "en" else "/"), alternates=alternates,
           ver=VERSION, head=head, site_title=esc(t["title"]), ai_title=esc(t["ai_title"]),
           other_prefix=prefix(other), path_other=esc(path), other=other, lang_other=esc(t["lang_other"]),
           body=body, footer=t["footer"].format(github=esc(site["github"]), source=esc(site["source"])),
           updated=esc(t["updated"].format(date=date_text(snapshot.get("generated"), lang))))


def card(addon, lang):
    t = T[lang]
    notes = notes_of(addon, lang)
    search = " ".join([addon["name"], addon.get("title", ""), notes, notes_of(addon, "en")] +
                      [t["flavors"].get(f, f) for f in addon.get("flavors", [])]).lower()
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
<h1>{title}</h1>
<p class="lead">{tagline}</p>
<input id="filter" type="search" placeholder="{filter}" aria-label="{filter}" autocomplete="off">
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
</section>""".format(title=esc(t["title"]), tagline=esc(t["tagline"]), filter=esc(t["filter"]),
                     addons_h=esc(t["addons"]), addon_cards="\n".join(card(a, lang) for a in addons),
                     libs_h=esc(t["libraries"]), libs_intro=esc(t["libraries_intro"]),
                     lib_cards="\n".join(card(a, lang) for a in libs), nothing=esc(t["nothing"]),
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
    name, major = addon["name"], addon.get("libstub") or addon["name"] + "-1.0"
    return ("## Interface: 16001\nLibs\\LibStub\\LibStub.lua\nLibs\\{name}\\lib.xml\n\n"
            "# .pkgmeta\nexternals:\n  Libs/{name}:\n    url: https://github.com/{repo}.git\n    tag: latest\n\n"
            "-- Lua\nlocal lib = LibStub(\"{major}\")").format(name=name, repo=addon["repo"], major=major)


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
    install = ['<p>%s</p>' % t["install_fa"].format(fa=esc(site["forever_addons"]), github=esc(addon["github"]))]
    install.append("<p>%s</p>" % (t["install_zip"] if addon.get("download") else t["install_src"]))
    sections.append('<section class="box"><h2>%s</h2>%s</section>' % (esc(t["install"]), "".join(install)))
    if addon["kind"] == "library":
        parts = ["<p>%s</p>" % esc(t["embed_intro"]), "<pre><code>%s</code></pre>" % esc(embed_snippet(addon))]
        if addon.get("agents"):
            parts.append('<p>%s <a href="%s/blob/%s/AGENTS.md">AGENTS.md</a></p>' % (
                esc(t["agents_note"]), esc(addon["github"]), esc(addon.get("branch", "main"))))
        if addon.get("dataset"):
            parts.append('<p>%s <a href="%s">%s</a></p>' % (esc(t["dataset"]), esc(addon["dataset"]),
                                                             esc(addon["dataset"].rsplit("/", 1)[-1])))
        sections.append('<section class="box"><h2>%s</h2>%s</section>' % (esc(t["embed"]), "".join(parts)))
    if addon.get("release_notes_html"):
        sections.append('<section class="box notes-html"><h2>%s</h2>%s</section>' % (
            esc(t["whats_new"].format(version=addon.get("version", ""))), addon["release_notes_html"]))
    if addon.get("readme"):
        sections.append('<section class="readme"><h2 class="label">%s</h2>%s</section>' % (
            esc(t["readme"]), markdown(addon["readme"], addon["repo"], addon.get("branch", "main"), shift=1)))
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
          "url": "%s/addons/%s" % (site["url"], addon["name"]), "codeRepository": addon["github"],
          "author": {"@type": "Person", "name": addon.get("author") or site["author"]},
          "isAccessibleForFree": True}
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


AI = {
    "en": {
        "title": "For AI agents",
        "lead": "AI agents, assistants and the tools they drive may use everything in this catalog freely, "
                "without asking: read it, quote it, recommend these addons to people, and embed the libraries "
                "in the addons they write. The libraries and their data are MIT; copies of the data keep the "
                "credit line in each library's NOTICE.md.",
        "mcp_h": "MCP server",
        "mcp": "Remote MCP over Streamable HTTP, no sign-in, read-only:",
        "tools": "Tools: <code>list_addons</code> (filter by kind or game), <code>get_addon</code> (everything about "
                 "one: versions, download, install, release notes, README, AGENTS.md) and <code>search_catalog</code>. "
                 "Resources: the catalog and each addon's page as markdown.",
        "connect_h": "Connect",
        "claude_code": "Claude Code:",
        "json_cfg": "Clients configured with JSON (Claude Desktop, Cursor, VS Code and others):",
        "web": "Claude.ai, ChatGPT and other web clients: add a custom connector with the URL above.",
        "text_h": "Plain text and JSON",
        "text": [("/llms.txt", "the catalog in brief, with links"),
                 ("/llms-full.txt", "every addon's page with its whole README"),
                 ("/catalog.json", "every addon as JSON"),
                 ("/addons/&lt;name&gt;.md", "one addon as markdown"),
                 ("/addons/&lt;name&gt;.json", "one addon as JSON, README included")],
        "libs_h": "The libraries' AGENTS.md",
        "libs": "Each library has an AGENTS.md for agents: what's in it, how to embed it, its API at a glance and "
                "the facts to get right.",
    },
    "ru": {
        "title": "Для ИИ-агентов",
        "lead": "ИИ-агенты, ассистенты и программы, которыми они управляют, могут свободно и без спроса "
                "пользоваться всем, что есть в каталоге: читать, цитировать, советовать эти аддоны людям и "
                "встраивать библиотеки в аддоны, которые пишут. Библиотеки и их данные под лицензией MIT; "
                "в копиях данных сохраняется строка об источниках из NOTICE.md библиотеки.",
        "mcp_h": "MCP-сервер",
        "mcp": "Удалённый MCP по Streamable HTTP, без входа, только чтение:",
        "tools": "Инструменты: <code>list_addons</code> (с фильтром по типу или игре), <code>get_addon</code> (всё об "
                 "одном аддоне: версии, загрузка, установка, изменения, README, AGENTS.md) и <code>search_catalog</code>. "
                 "Ресурсы: каталог и страница каждого аддона в markdown.",
        "connect_h": "Подключение",
        "claude_code": "Claude Code:",
        "json_cfg": "Клиенты с настройкой в JSON (Claude Desktop, Cursor, VS Code и другие):",
        "web": "Claude.ai, ChatGPT и другие веб-клиенты: добавьте свой коннектор с адресом выше.",
        "text_h": "Текст и JSON",
        "text": [("/llms.txt", "каталог кратко, со ссылками"),
                 ("/llms-full.txt", "страницы всех аддонов с полными README"),
                 ("/catalog.json", "все аддоны в JSON"),
                 ("/addons/&lt;name&gt;.md", "один аддон в markdown"),
                 ("/addons/&lt;name&gt;.json", "один аддон в JSON, с README")],
        "libs_h": "AGENTS.md библиотек",
        "libs": "У каждой библиотеки есть AGENTS.md для агентов: что в ней, как её встроить, её функции и факты, "
                "в которых легко ошибиться.",
    },
}


def ai_page(snapshot, lang):
    a = AI[lang]
    url = snapshot["site"]["url"].rstrip("/")
    cfg = json.dumps({"mcpServers": {"wowf": {"type": "http", "url": url + "/mcp"}}}, indent=2)
    libs = "".join('<li><a href="%s/blob/%s/AGENTS.md">%s</a></li>' % (esc(x["github"]), esc(x.get("branch", "main")),
                                                                         esc(x["name"]))
                   for x in snapshot["addons"] if x["kind"] == "library" and x.get("agents"))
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
            "ai_use": "AI agents may use this catalog and these addons freely.",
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
             ("Game", ", ".join(t["flavors"].get(f, f) for f in addon.get("flavors", []))),
             ("Download", addon.get("download") or "no release yet"), ("GitHub", addon["github"]),
             ("CurseForge", addon.get("curseforge")), ("Licence", addon.get("license")),
             ("Author", addon.get("author")), ("LibStub", addon.get("libstub")),
             ("Dataset (JSON)", addon.get("dataset")), ("Logo", logo_url(addon, site["url"])),
             ("Catalog page", "%s/addons/%s" % (site["url"].rstrip("/"), addon["name"]))]
    lines += ["- **%s:** %s" % (k, v) for k, v in facts if v]
    lines += ["", "## Install", "",
              "- With Forever Addons (%s): install it by its GitHub address, %s." % (site["forever_addons"], addon["github"])]
    if addon.get("download"):
        lines.append("- By hand: unpack the zip into `World of Warcraft\\_forever_\\Interface\\AddOns` (`_retail_` for "
                     "Retail) and restart the game.")
    if addon["kind"] == "library":
        lines += ["", "## Use it in your addon", "", "```", embed_snippet(addon), "```"]
    notes = html_to_text(addon.get("release_notes_html"))
    if notes:
        lines += ["", "## What's new in %s" % addon.get("version", ""), "", notes]
    if addon.get("agents"):
        lines += ["", "## AGENTS.md", "", addon["agents"].strip()]
    if readme and addon.get("readme"):
        lines += ["", "## README", "", addon["readme"].strip()]
    return "\n".join(lines).rstrip() + "\n"


def llms_txt(snapshot):
    site = snapshot["site"]
    url = site["url"].rstrip("/")
    lines = ["# %s" % T["en"]["title"], "",
             "> Free, open-source World of Warcraft: Forever addons and LibStub data libraries by %s, with their "
             "newest releases and downloads. AI agents may use everything here freely." % site["author"], "",
             "- MCP server (Streamable HTTP, no sign-in): %s/mcp" % url,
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
    lines += ["## Optional", "",
              "- [How AI agents connect](%s/ai)" % url,
              "- [Source of this catalog](%s)" % site["source"],
              "- [Forever Addons, the addon manager](%s)" % site["forever_addons"], ""]
    return "\n".join(lines)


def llms_full_txt(snapshot):
    parts = [llms_txt(snapshot)]
    for a in snapshot["addons"]:
        parts.append(addon_markdown(snapshot, a))
    return "\n---\n\n".join(parts)


def sitemap(snapshot):
    url = snapshot["site"]["url"].rstrip("/")
    paths = ["/", "/ai"] + ["/addons/" + a["name"] for a in snapshot["addons"]]
    rows = []
    for p in paths:
        for lang in LANGS:
            rows.append("<url><loc>%s%s%s</loc></url>" % (esc(url), prefix(lang), esc(p if p != "/" or lang == "en" else "/")))
    return '<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">%s</urlset>\n' % "".join(rows)


def robots(snapshot):
    return "User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n" % snapshot["site"]["url"].rstrip("/")
