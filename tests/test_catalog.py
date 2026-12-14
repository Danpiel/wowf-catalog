"""Offline tests: the markdown, the pages, the MCP server and the HTTP routes, over tests/fixture/snapshot.json
(three addons as GitHub had them, READMEs cut short). Run: python3 -m unittest discover -s tests"""

import base64
import gzip
import http.client
import json
import os
import threading
import unittest

from wowf import mcp, pages, server, sources
from wowf.markup import clean_html, html_to_text, markdown

HERE = os.path.dirname(os.path.abspath(__file__))
SNAPSHOT = sources.load_json(os.path.join(HERE, "fixture", "snapshot.json"))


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


class Pages(unittest.TestCase):
    def test_index(self):
        for lang in pages.LANGS:
            out = pages.index_page(SNAPSHOT, lang)
            self.assertIn('<html lang="%s">' % lang, out)
            for a in SNAPSHOT["addons"]:
                self.assertIn(">%s</a></h3>" % a["name"], out)
        self.assertIn("Аддоны", pages.index_page(SNAPSHOT, "ru"))

    def test_logos(self):
        out = pages.index_page(SNAPSHOT, "en")
        self.assertIn('<img class="logo" src="/logos/dMouseOverCasts.png?v=0123456789ab"', out)
        self.assertIn('<span class="logo none" aria-hidden="true">G</span>', out)  # GearSetImprover has none
        self.assertIn('<span class="logo none" aria-hidden="true">F</span>',
                      pages.card({"name": "sFilter", "kind": "addon", "github": "g"}, "en"))
        self.assertIn('<p class="ver"><span class="v">2.1.1</span><span class="when">', out)
        mo = mcp.find(SNAPSHOT, "dMouseOverCasts")
        page = pages.addon_page(SNAPSHOT, mo, "en")
        self.assertIn('<img class="logo big" src="/logos/dMouseOverCasts.png?v=0123456789ab"', page)
        self.assertIn('<meta property="og:image" content="https://wowf.danpiel.net/logos/dMouseOverCasts.png?v=0123456789ab">', page)
        cat = pages.catalog_json(SNAPSHOT)
        for a in cat["addons"]:
            self.assertNotIn("logo_png", a)
        self.assertEqual(cat["addons"][0]["logo"], "https://wowf.danpiel.net/logos/dMouseOverCasts.png?v=0123456789ab")
        self.assertIsNone(cat["addons"][1]["logo"])
        self.assertIn("- **Logo:** https://wowf.danpiel.net/logos/dMouseOverCasts.png", pages.addon_markdown(SNAPSHOT, mo))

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
        self.assertIn("[LibForeverFactions](https://wowf.danpiel.net/addons/LibForeverFactions.md)", llms)
        full = pages.llms_full_txt(SNAPSHOT)
        self.assertIn("## AGENTS.md", full)
        cat = pages.catalog_json(SNAPSHOT)
        self.assertNotIn("readme", cat["addons"][0])
        self.assertEqual(len(cat["addons"]), len(SNAPSHOT["addons"]))
        self.assertIn("<loc>https://wowf.danpiel.net/ru/addons/dMouseOverCasts</loc>", pages.sitemap(SNAPSHOT))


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
        return r, data.decode("utf-8")

    def test_routes(self):
        for path, ctype in (("/", "text/html"), ("/ru/", "text/html"), ("/ru", "text/html"), ("/ai", "text/html"),
                            ("/addons/LibForeverFactions", "text/html"), ("/ru/addons/dMouseOverCasts", "text/html"),
                            ("/addons/dMouseOverCasts.md", "text/markdown"), ("/addons/dMouseOverCasts.json", "application/json"),
                            ("/llms.txt", "text/plain"), ("/llms-full.txt", "text/plain"), ("/catalog.json", "application/json"),
                            ("/sitemap.xml", "application/xml"), ("/robots.txt", "text/plain"), ("/static/style.css", "text/css"),
                            ("/static/app.js", "text/javascript"), ("/static/icon.svg", "image/svg+xml"), ("/healthz", "text/plain")):
            r, _ = self.req("GET", path, headers={"Accept-Encoding": "gzip"})
            self.assertEqual(r.status, 200, path)
            self.assertTrue(r.getheader("Content-Type").startswith(ctype), path)
        r, _ = self.req("GET", "/addons/libforeverfactions")
        self.assertEqual((r.status, r.getheader("Location")), (301, "/addons/LibForeverFactions"))
        for path in ("/nope", "/addons/nope", "/static/../server.py", "/static/x.py", "/ru/llms.txt"):
            r, _ = self.req("GET", path)
            self.assertEqual(r.status, 404, path)
        r, _ = self.req("GET", "/")
        self.assertIn("Content-Security-Policy", dict(r.getheaders()))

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
