"""Accounts, uploads and moderation (wowf/portal.py, db.py, uploads.py), offline: every test works in a folder of its
own, never in WOWF_DATA (the launcher runs these tests inside the live pod)."""

import http.client
import io
import json
import os
import re
import shutil
import tempfile
import threading
import unittest
import zipfile
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, quote, urlsplit

from wowf import db as dbm
from wowf import mcp, portal, server, sources, uploads
from wowf.portal_texts import ADMIN, P

HERE = os.path.dirname(os.path.abspath(__file__))
SNAPSHOT = sources.load_json(os.path.join(HERE, "fixture", "snapshot.json"))


def make_zip(files, links=()):
    """A zip's bytes from {path: text or bytes}; links are paths stored as symbolic links."""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        for path, data in files.items():
            z.writestr(path, data)
        for path in links:
            info = zipfile.ZipInfo(path)
            info.external_attr = 0o120777 << 16
            z.writestr(info, "../../etc/passwd")
    return buf.getvalue()


def toc(name, version="1.0.0", interface="16001", extra=""):
    return "## Interface: %s\n## Title: |cFFE6B85C%s|r\n## Notes: Does things.\n## Notes-ruRU: Делает дела.\n" \
           "## Author: Someone\n## Version: %s\n%s\n%s.lua\n" % (interface, name, version, extra, name)


def addon_zip(name="MyAddon", version="1.0.0", **more):
    files = {"%s/%s.toc" % (name, name): toc(name, version), "%s/%s.lua" % (name, name): "print('hi')\n"}
    files.update(more)
    return make_zip(files)


class Temp(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.mkdtemp(prefix="wowf-test-")

    def tearDown(self):
        shutil.rmtree(self.dir, ignore_errors=True)

    def file(self, data, name="in.zip"):
        path = os.path.join(self.dir, name)
        with open(path, "wb") as f:
            f.write(data)
        return path


class Inspect(Temp):
    def check(self, data, name="", version=""):
        out = os.path.join(self.dir, "out.zip")
        return uploads.inspect(self.file(data), out, name, version), out

    def refused(self, data, words, name=""):
        with self.assertRaises(uploads.UploadError) as cm:
            self.check(data, name)
        self.assertIn(words, str(cm.exception))

    def test_good_zip(self):
        info, out = self.check(addon_zip(**{"MyAddon/.git/config": "x", "__MACOSX/MyAddon/._a": "x",
                                            "MyAddon/.DS_Store": "x", "MyAddon/media/icon.tga": b"\0" * 10}))
        self.assertEqual(info["name"], "MyAddon")
        self.assertEqual(info["version"], "1.0.0")
        self.assertEqual(info["title"], "MyAddon")
        self.assertEqual(info["notes"], {"en": "Does things.", "ru": "Делает дела."})
        self.assertEqual(info["flavors"], ["forever"])
        self.assertEqual(info["folders"], ["MyAddon"])
        with zipfile.ZipFile(out) as z:
            self.assertEqual(set(z.namelist()), {"MyAddon/media/icon.tga", "MyAddon/MyAddon.lua", "MyAddon/MyAddon.toc"})
        self.assertEqual(info["size"], os.path.getsize(out))

    def test_wrapped_and_flavored(self):
        data = make_zip({"MyAddon-1.2/MyAddon/MyAddon_Mainline.toc": toc("MyAddon", "v1.2", "110100"),
                         "MyAddon-1.2/MyAddon/MyAddon_Vanilla.toc": toc("MyAddon", "1.2", "16001"),
                         "MyAddon-1.2/MyAddon/core.lua": "x"})
        info, out = self.check(data)
        self.assertEqual((info["name"], info["version"]), ("MyAddon", "1.2"))
        self.assertEqual(info["flavors"], ["forever", "retail"])
        with zipfile.ZipFile(out) as z:
            self.assertTrue(all(n.startswith("MyAddon/") for n in z.namelist()))

    def test_several_folders(self):
        data = make_zip({"DBM/DBM.toc": toc("DBM", "2.0"), "DBM-GUI/DBM-GUI.toc": toc("DBM-GUI", "2.0"),
                         "Other/Other.toc": toc("Other")})
        self.refused(data, "several addon folders")
        info, _ = self.check(data, "dbm-gui")
        self.assertEqual(info["name"], "DBM-GUI")
        info, _ = self.check(make_zip({"DBM/DBM.toc": toc("DBM", "2.0"), "DBM-GUI/DBM-GUI.toc": toc("DBM-GUI")}))
        self.assertEqual(info["name"], "DBM")

    def test_refusals(self):
        self.refused(b"not a zip", "not a zip")
        self.refused(make_zip({"../evil/evil.toc": toc("evil")}), "outside")
        self.refused(make_zip({"/abs/abs.toc": toc("abs")}), "outside")
        self.refused(make_zip({"C:/x/x.toc": toc("x")}), "outside")
        self.refused(make_zip({"MyAddon/MyAddon.toc": toc("MyAddon")}, links=["MyAddon/link.lua"]), "link")
        self.refused(addon_zip(**{"MyAddon/run.exe": b"MZ"}), "can't be in an addon")
        self.refused(addon_zip(**{"MyAddon/x.dll": b"MZ", "MyAddon/x.bat": "x", "MyAddon/x.ps1": "x"}), "x.dll")
        self.refused(make_zip({"MyAddon.toc": toc("MyAddon"), "MyAddon.lua": "x"}), "loose files")
        self.refused(make_zip({"MyAddon/Other.toc": toc("Other")}), "has no MyAddon.toc")
        self.refused(make_zip({"MyAddon/MyAddon.toc": "## Title: x\n"}), "no ## Version")
        self.refused(make_zip({"MyAddon/MyAddon.toc": toc("MyAddon", "@project-version@")}), "not a version")
        self.refused(make_zip({"My Addon/My Addon.toc": toc("My Addon")}), "can't be an addon folder")
        self.refused(make_zip({"Foo.json/Foo.json.toc": toc("Foo.json")}), "can't be an addon folder")
        self.refused(make_zip({}), "empty")
        self.refused(addon_zip(), "no folder Nope", name="Nope")

    def test_release_urls(self):
        uploads.check_release_url("https://github.com/Danpiel/dLootTable/releases/download/v1.0/dLootTable-v1.0.zip")
        for bad in ("http://github.com/a/b/releases/download/v1/x.zip", "https://evil.com/a/b/releases/download/v1/x.zip",
                    "https://github.com/a/b/archive/main.zip", "https://github.com:8443/a/b/releases/download/v1/x.zip",
                    "https://user@github.com/a/b/releases/download/v1/x.zip", "file:///etc/passwd"):
            with self.assertRaises(uploads.UploadError):
                uploads.check_release_url(bad)


class FakeStore:
    def __init__(self):
        self.rebuilt = 0

    def rebuild(self):
        self.rebuilt += 1


class Moderation(Temp):
    def setUp(self):
        super().setUp()
        env = {"WOWF_DATA": os.path.join(self.dir, "data"), "WOWF_OWNERS": "Boss#1111"}
        self.p = portal.Portal(portal.Config(env, "https://example.test"), FakeStore(), ["dMouseOverCasts"])
        self.owner = self.p.db.login("1", "Boss#1111", self.p.is_owner("1", "Boss#1111"))
        self.author = self.p.db.login("2", "Author#2222", self.p.is_owner("2", "Author#2222"))
        self.other = self.p.db.login("3", "Other#3333", False)

    def tearDown(self):
        self.p.db.close()
        super().tearDown()

    def up(self, user, data, name=""):
        return self.p.upload(user, self.file(data, "u-%s.zip" % os.urandom(4).hex()), name)

    def catalog(self):
        return {a["name"]: a for a in self.p.merge(json.loads(json.dumps(SNAPSHOT)))["addons"]}

    def test_roles(self):
        self.assertEqual(self.owner["role"], "owner")
        self.assertEqual(self.author["role"], "user")
        # (a BattleTag taken off WOWF_OWNERS loses the role at the next sign-in)
        self.assertEqual(self.p.db.login("1", "Boss#1111", False)["role"], "user")

    def test_first_version_waits(self):
        r = self.up(self.author, addon_zip("NewOne", "1.0"))
        self.assertEqual((r["status"], r["addon_status"]), ("pending", "pending"))
        self.assertNotIn("NewOne", self.catalog())
        self.assertEqual([a["name"] for a in self.p.queue()], ["NewOne"])
        self.p.review(self.owner, "NewOne", "1.0", "ok", "looks fine", "ai:test")
        self.assertEqual(self.p.queue()[0]["reviews"][0]["reviewer"], "ai:test")
        self.p.moderate(self.owner, "NewOne", "approve")
        rec = self.catalog()["NewOne"]
        self.assertEqual((rec["source"], rec["version"], rec["repo"], rec["github"]), ("upload", "1.0", None, None))
        self.assertEqual(rec["download"], "https://example.test/files/NewOne/NewOne-1.0.zip")
        self.assertEqual(rec["notes"]["ru"], "Делает дела.")
        # an approved addon's next version goes out at once
        r = self.up(self.author, addon_zip("NewOne", "1.1"))
        self.assertEqual(r["status"], "published")
        self.assertEqual(self.catalog()["NewOne"]["version"], "1.1")
        self.assertEqual(self.p.queue(), [])
        with self.assertRaises(portal.HttpError) as cm:
            self.up(self.author, addon_zip("NewOne", "1.1"))
        self.assertEqual(cm.exception.status, 409)

    def test_owner_publishes_at_once(self):
        r = self.up(self.owner, addon_zip("BossAddon", "3.0"))
        self.assertEqual((r["status"], r["addon_status"]), ("published", "approved"))
        self.assertIn("BossAddon", self.catalog())
        self.assertGreater(self.p.store.rebuilt, 0)

    def test_names_belong_to_their_authors(self):
        self.up(self.author, addon_zip("Mine", "1.0"))
        for data, name in ((addon_zip("Mine", "2.0"), ""), (addon_zip("dMouseOverCasts", "9.0"), ""),
                           (make_zip({"Sneaky/Sneaky.toc": toc("Sneaky"), "Mine/Mine.toc": toc("Mine", "5")}), "Sneaky")):
            with self.assertRaises(portal.HttpError) as cm:
                self.up(self.other, data, name)
            self.assertEqual(cm.exception.status, 403)
        # the site owner's upload under a GitHub-tracked name gives that addon the newer version
        self.up(self.owner, addon_zip("dMouseOverCasts", "9.0"))
        rec = self.catalog()["dMouseOverCasts"]
        self.assertEqual((rec["version"], rec["source"]), ("9.0", "upload"))
        self.assertTrue(rec["repo"])

    def test_pending_limit(self):
        for i in range(portal.PENDING_LIMIT):
            self.up(self.other, addon_zip("Wait%d" % i))
        with self.assertRaises(portal.HttpError) as cm:
            self.up(self.other, addon_zip("WaitMore"))
        self.assertEqual(cm.exception.status, 429)

    def test_reject_hide_block(self):
        self.up(self.author, addon_zip("Bad", "1.0"))
        self.p.moderate(self.owner, "Bad", "reject", "no")
        self.assertEqual(self.p.db.addon("Bad")["review_note"], "no")
        self.assertEqual(self.p.db.versions("Bad")[0]["status"], "rejected")
        self.up(self.author, addon_zip("Bad", "1.1"))  # (a new version asks again)
        self.assertEqual(self.p.db.addon("Bad")["status"], "pending")
        self.p.moderate(self.owner, "Bad", "approve")
        self.assertIn("Bad", self.catalog())
        self.p.version_visibility(self.owner, "Bad", "1.1", True)
        self.assertNotIn("Bad", self.catalog())  # (1.0 was rejected: nothing left to offer)
        self.p.version_visibility(self.owner, "Bad", "1.1", False)
        self.p.moderate(self.owner, "Bad", "hide")
        self.assertNotIn("Bad", self.catalog())
        with self.assertRaises(portal.HttpError):
            self.up(self.author, addon_zip("Bad", "1.2"))
        self.p.moderate(self.owner, "Bad", "restore")
        token, _ = self.p.db.new_api_token(self.author["id"], "ci")
        self.assertEqual(self.p.db.token_user(token)["id"], self.author["id"])
        self.p.block(self.owner, "Author#2222", True)
        self.assertNotIn("Bad", self.catalog())
        self.assertIsNone(self.p.db.token_user(token))
        with self.assertRaises(portal.HttpError):
            self.p.block(self.author, "Boss#1111", True)
        with self.assertRaises(portal.HttpError):
            self.p.block(self.owner, "Boss#1111", True)

    def test_delete_frees_the_name(self):
        self.up(self.author, addon_zip("Squat", "1.0"))
        with self.assertRaises(portal.HttpError):
            self.p.moderate(self.author, "Squat", "delete")
        self.assertEqual(self.p.moderate(self.owner, "squat", "delete")["status"], "deleted")
        self.assertIsNone(self.p.db.addon("Squat"))
        self.assertFalse(os.path.exists(os.path.join(self.p.files, "Squat")))
        self.assertEqual(self.up(self.other, addon_zip("Squat", "1.0"))["status"], "pending")

    def test_edit_and_logo(self):
        self.up(self.owner, addon_zip("Pretty"))
        self.p.edit_addon(self.owner, "Pretty", {"title": "Pretty UI", "homepage": "https://x.test", "description": "# Hi"})
        with self.assertRaises(portal.HttpError):
            self.p.edit_addon(self.owner, "Pretty", {"homepage": "javascript:alert(1)"})
        with self.assertRaises(portal.HttpError):
            self.p.edit_addon(self.other, "Pretty", {"title": "mine now"})
        png = uploads.PNG + b"\0" * 20
        self.p.set_logo(self.owner, "Pretty", png)
        with self.assertRaises(portal.HttpError):
            self.p.set_logo(self.owner, "Pretty", b"GIF89a")
        rec = self.catalog()["Pretty"]
        self.assertEqual((rec["title"], rec["homepage"], rec["readme"]), ("Pretty UI", "https://x.test", "# Hi"))
        self.assertTrue(rec["logo_png"])

    def test_sessions_tokens_slots(self):
        token = self.p.db.new_session(self.author["id"])
        user, csrf = self.p.db.session(token)
        self.assertEqual(user["id"], self.author["id"])
        self.assertTrue(csrf)
        self.assertEqual(self.p.db.session("nope"), (None, None))
        self.p.db.end_session(token)
        self.assertEqual(self.p.db.session(token), (None, None))
        state = self.p.db.new_state("/upload")
        self.assertEqual(self.p.db.take_state(state), "/upload")
        self.assertIsNone(self.p.db.take_state(state))
        slot = self.p.new_slot(self.author, "X")["upload_url"].rsplit("/", 1)[1]
        self.assertEqual(self.p.db.take_slot(slot)["name"], "X")
        self.assertIsNone(self.p.db.take_slot(slot))
        for i in range(dbm.DB.MAX_TOKENS):
            self.p.db.new_api_token(self.other["id"], "k%d" % i)
        with self.assertRaises(ValueError):
            self.p.db.new_api_token(self.other["id"], "one more")
        # nothing secret is stored as is
        stored = json.dumps(self.p.db.all("SELECT * FROM sessions") + self.p.db.all("SELECT hash FROM tokens"))
        self.assertNotIn(token, stored)


class FakeBattleNet(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def answer(self, status, data):
        body = json.dumps(data).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        body = parse_qs(self.rfile.read(int(self.headers["Content-Length"])).decode())
        if self.path != "/token" or self.headers.get("Authorization") != "Basic aWQ6c2VjcmV0" or \
                body.get("code") != ["good-code"]:
            return self.answer(400, {"error": "invalid_grant"})
        self.answer(200, {"access_token": "at-1", "token_type": "bearer"})

    def do_GET(self):
        if self.path == "/userinfo" and self.headers.get("Authorization") == "Bearer at-1":
            return self.answer(200, {"sub": "4242", "id": 4242, "battletag": "Author#4242"})
        self.answer(401, {})


class Http(Temp):
    """The whole path through the server: sign-in, pages, forms, the API, MCP and the downloads."""

    def setUp(self):
        super().setUp()
        self.bnet = ThreadingHTTPServer(("127.0.0.1", 0), FakeBattleNet)
        threading.Thread(target=self.bnet.serve_forever, daemon=True).start()

        class Handler(server.Handler):
            quiet = True

        self.httpd = server.Server(("127.0.0.1", 0), Handler)
        self.port = self.httpd.server_address[1]
        env = {"WOWF_DATA": os.path.join(self.dir, "data"), "WOWF_OWNERS": "Boss#1111,4242x",
               "WOWF_BNET_CLIENT_ID": "id", "WOWF_BNET_CLIENT_SECRET": "secret",
               "WOWF_BNET_OAUTH": "http://127.0.0.1:%d" % self.bnet.server_address[1],
               "WOWF_PUBLIC_URL": "http://127.0.0.1:%d" % self.port}
        store = server.Store()
        Handler.portal = portal.Portal(portal.Config(env, "https://example.test"), store, ["dMouseOverCasts"])
        store.merge = Handler.portal.merge
        store.set(json.loads(json.dumps(SNAPSHOT)))
        Handler.store = store
        self.portal = Handler.portal
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()
        self.cookies = {}

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.bnet.shutdown()
        self.bnet.server_close()
        self.portal.db.close()
        super().tearDown()

    def req(self, method, path, body=None, headers=None):
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        h = dict(headers or {})
        if self.cookies:
            h.setdefault("Cookie", "; ".join("%s=%s" % kv for kv in self.cookies.items()))
        conn.request(method, path, body=body, headers=h)
        resp = conn.getresponse()
        data = resp.read()
        for value in resp.headers.get_all("Set-Cookie") or []:
            name, _, rest = value.partition("=")
            val = rest.split(";")[0]
            if "Max-Age=0" in value:
                self.cookies.pop(name, None)
            else:
                self.cookies[name] = val
        conn.close()
        return resp.status, resp.headers, data

    def sign_in(self):
        status, headers, _ = self.req("GET", "/auth/battlenet/login?next=/upload")
        self.assertEqual(status, 302)
        location = urlsplit(headers["Location"])
        q = parse_qs(location.query)
        self.assertEqual(location.path, "/authorize")
        self.assertEqual(q["scope"], ["openid"])
        self.assertEqual(q["redirect_uri"], ["http://127.0.0.1:%d/auth/battlenet/callback" % self.port])
        state = q["state"][0]
        status, headers, _ = self.req("GET", "/auth/battlenet/callback?code=good-code&state=" + quote(state))
        self.assertEqual((status, headers["Location"]), (302, "/upload"))
        self.assertIn("fa_session", self.cookies)

    def csrf(self, page="/account"):
        status, _, body = self.req("GET", page)
        self.assertEqual(status, 200)
        return re.search(r'name="csrf" value="([^"]+)"', body.decode()).group(1)

    def multipart(self, fields, files):
        boundary = "----wowftest" + os.urandom(6).hex()
        out = []
        for k, v in fields.items():
            out.append(('--%s\r\nContent-Disposition: form-data; name="%s"\r\n\r\n%s\r\n' % (boundary, k, v)).encode())
        for k, (fname, data) in files.items():
            out.append(('--%s\r\nContent-Disposition: form-data; name="%s"; filename="%s"\r\n'
                        'Content-Type: application/zip\r\n\r\n' % (boundary, k, fname)).encode() + data + b"\r\n")
        out.append(("--%s--\r\n" % boundary).encode())
        return b"".join(out), "multipart/form-data; boundary=" + boundary

    def test_signed_out(self):
        status, _, body = self.req("GET", "/account")
        self.assertEqual(status, 200)
        self.assertIn(b"/auth/battlenet/login?next=/account", body)
        self.assertEqual(self.req("GET", "/api/v1/me")[0], 401)
        self.assertEqual(self.req("GET", "/admin")[0], 404)
        status, headers, _ = self.req("GET", "/upload", headers={"Accept-Language": "ru"})
        self.assertEqual((status, headers["Location"]), (302, "/ru/upload"))
        status, _, body = self.req("GET", "/ru/upload")
        self.assertIn("Войти через Battle.net".encode(), body)
        # a callback without the state cookie is refused
        self.assertEqual(self.req("GET", "/auth/battlenet/callback?code=good-code&state=x")[0], 400)

    def test_author_flow(self):
        self.sign_in()
        status, _, body = self.req("GET", "/account")
        self.assertIn(b"Author#4242", body)
        csrf = self.csrf()
        # forms need the CSRF token, and a same-site Origin
        self.assertEqual(self.req("POST", "/account/token", "name=x&lang=en",
                                  {"Content-Type": "application/x-www-form-urlencoded"})[0], 403)
        self.assertEqual(self.req("POST", "/account/token", "name=x&lang=en&csrf=" + csrf,
                                  {"Content-Type": "application/x-www-form-urlencoded",
                                   "Origin": "https://evil.test"})[0], 403)
        status, _, body = self.req("POST", "/account/token", "name=ci&lang=en&csrf=" + csrf,
                                   {"Content-Type": "application/x-www-form-urlencoded"})
        self.assertEqual(status, 200)
        key = re.search(r"(fa_[\w-]+)</code>", body.decode()).group(1)

        # the web form
        body, ctype = self.multipart({"csrf": csrf, "lang": "en", "changelog": "First!"},
                                     {"zip": ("Web.zip", addon_zip("WebAddon", "0.1"))})
        status, _, page = self.req("POST", "/upload", body, {"Content-Type": ctype})
        self.assertEqual(status, 200)
        self.assertIn(b"waits for the moderator", page)
        self.assertEqual(self.portal.db.versions("WebAddon")[0]["changelog"], "First!")
        body, ctype = self.multipart({"csrf": csrf, "lang": "en"}, {"zip": ("bad.zip", b"nope")})
        status, _, page = self.req("POST", "/upload", body, {"Content-Type": ctype})
        self.assertEqual(status, 400)
        self.assertIn(b"not a zip file", page)

        # the API with the key, no cookie
        self.cookies, saved = {}, self.cookies
        auth = {"Authorization": "Bearer " + key}
        status, _, data = self.req("POST", "/api/v1/upload?changelog=Hi", addon_zip("ApiAddon", "2.0"), auth)
        self.assertEqual(status, 201, data)
        self.assertEqual(json.loads(data)["status"], "pending")
        status, _, data = self.req("GET", "/api/v1/me", headers=auth)
        self.assertEqual(sorted(a["name"] for a in json.loads(data)["addons"]), ["ApiAddon", "WebAddon"])
        self.assertEqual(self.req("GET", "/api/v1/me", headers={"Authorization": "Bearer fa_wrong"})[0], 401)
        self.assertEqual(self.req("GET", "/api/v1/admin/queue", headers=auth)[0], 403)
        status, _, data = self.req("PATCH", "/api/v1/addons/ApiAddon", json.dumps({"title": "Api!"}), auth)
        self.assertEqual((status, json.loads(data)["title"]), (200, "Api!"))
        # a pending addon's zip only for its author and the site owner
        dl = "/files/ApiAddon/ApiAddon-2.0.zip"
        self.assertEqual(self.req("GET", dl)[0], 404)
        self.cookies = saved
        status, headers, data = self.req("GET", dl)
        self.assertEqual((status, headers["Content-Type"], headers["Cache-Control"]),
                         (200, "application/zip", "private, no-store"))
        self.assertTrue(zipfile.is_zipfile(io.BytesIO(data)))

        # MCP: the write tools with the key
        self.cookies = {}

        def rpc(method, params=None, key_=key):
            msg = {"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}
            h = {"Content-Type": "application/json"}
            if key_:
                h["Authorization"] = "Bearer " + key_
            status, _, data = self.req("POST", "/mcp", json.dumps(msg), h)
            self.assertEqual(status, 200)
            return json.loads(data)["result"]

        names = [t["name"] for t in rpc("tools/list")["tools"]]
        self.assertIn("upload_addon", names)
        self.assertNotIn("moderate_addon", names)
        self.assertEqual(rpc("tools/call", {"name": "whoami"})["structuredContent"]["battletag"], "Author#4242")
        anon = rpc("tools/call", {"name": "whoami"}, None)
        self.assertTrue(anon["isError"])
        self.assertIn("/account", anon["content"][0]["text"])
        slot = rpc("tools/call", {"name": "upload_addon", "arguments": {"changelog": "via MCP"}})["structuredContent"]
        path = urlsplit(slot["upload_url"]).path
        status, _, data = self.req("PUT", path, addon_zip("McpAddon", "1.0"))
        self.assertEqual(status, 201, data)
        self.assertEqual(self.req("PUT", path, addon_zip("McpAddon", "1.1"))[0], 404)  # (once only)
        mine = rpc("tools/call", {"name": "my_addons"})["structuredContent"]["addons"]
        self.assertEqual(sorted(a["name"] for a in mine), ["ApiAddon", "McpAddon", "WebAddon"])
        bad = rpc("tools/call", {"name": "upload_addon_from_url", "arguments": {"url": "https://evil.test/x.zip"}})
        self.assertTrue(bad["isError"])

    def test_owner_flow(self):
        author = self.portal.db.login("7", "Author#7777", False)
        self.portal.upload(author, self.file(addon_zip("Queued", "1.0")))
        owner = self.portal.db.login("1", "Boss#1111", True)
        key, _ = self.portal.db.new_api_token(owner["id"], "owner")
        session = self.portal.db.new_session(owner["id"])
        self.cookies = {"fa_session": session}
        status, _, body = self.req("GET", "/admin")
        self.assertEqual(status, 200)
        self.assertIn(b"Queued", body)
        status, _, body = self.req("GET", "/ru/admin")
        self.assertIn("Одобрить".encode(), body)
        csrf = self.csrf("/admin")
        status, headers, _ = self.req("POST", "/admin/action", "action=approve&name=Queued&lang=ru&csrf=" + csrf,
                                      {"Content-Type": "application/x-www-form-urlencoded"})
        self.assertEqual((status, headers["Location"]), (303, "/ru/admin?done=1"))
        # the catalog has it now: its page, catalog.json and the public zip
        self.cookies = {}
        self.assertEqual(self.req("GET", "/addons/Queued")[0], 200)
        catalog = json.loads(self.req("GET", "/catalog.json")[2])
        rec = [a for a in catalog["addons"] if a["name"] == "Queued"][0]
        dl = urlsplit(rec["download"]).path
        status, headers, _ = self.req("GET", dl)
        self.assertEqual((status, headers["Cache-Control"]), (200, "public, max-age=31536000, immutable"))
        # MCP: the moderation tools for the owner's key
        msg = {"jsonrpc": "2.0", "id": 1, "method": "tools/list"}
        data = json.loads(self.req("POST", "/mcp", json.dumps(msg), {"Content-Type": "application/json",
                                                                     "Authorization": "Bearer " + key})[2])
        self.assertIn("moderate_addon", [t["name"] for t in data["result"]["tools"]])
        msg = {"jsonrpc": "2.0", "id": 2, "method": "tools/call",
               "params": {"name": "moderate_addon", "arguments": {"name": "Queued", "action": "hide"}}}
        data = json.loads(self.req("POST", "/mcp", json.dumps(msg), {"Content-Type": "application/json",
                                                                     "Authorization": "Bearer " + key})[2])
        self.assertFalse(data["result"]["isError"])
        self.assertEqual(self.req("GET", "/addons/Queued")[0], 404)
        self.assertEqual(self.req("GET", dl)[0], 404)

    def test_old_host(self):
        saved = server.OLD_HOSTS
        server.OLD_HOSTS = {"wowf.danpiel.net"}
        try:
            site = SNAPSHOT["site"]["url"].rstrip("/")
            status, headers, _ = self.req("GET", "/ru/addons/x?y=1", headers={"Host": "wowf.danpiel.net"})
            self.assertEqual((status, headers["Location"]), (301, site + "/ru/addons/x?y=1"))
            status, headers, _ = self.req("POST", "/mcp", "{}", {"Host": "wowf.danpiel.net"})
            self.assertEqual((status, headers["Location"]), (308, site + "/mcp"))
            self.assertEqual(self.req("GET", "/healthz")[0], 200)
        finally:
            server.OLD_HOSTS = saved


class Texts(unittest.TestCase):
    def test_every_language(self):
        from wowf.pages import LANGS
        for lang in LANGS:
            self.assertEqual(sorted(P[lang]), sorted(P["en"]), lang)
            for key, text in P["en"].items():
                self.assertEqual(sorted(re.findall(r"\{\w+\}", text)), sorted(re.findall(r"\{\w+\}", P[lang][key])),
                                 (lang, key))
        self.assertEqual(sorted(ADMIN["ru"]), sorted(ADMIN["en"]))

    def test_mcp_lists_write_tools_only_with_a_portal(self):
        status, answer = mcp.handle(SNAPSHOT, json.dumps({"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).encode())
        self.assertEqual([t["name"] for t in answer["result"]["tools"]], ["list_addons", "get_addon", "search_catalog"])


if __name__ == "__main__":
    unittest.main()
