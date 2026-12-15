"""The catalog's web server: the pages, the text and JSON for AI clients, and the MCP endpoint, from a snapshot of
the addons that a background thread reads again from GitHub every ten minutes, joined with the addons authors
uploaded (wowf/portal.py: accounts, uploads and moderation, on when WOWF_DATA names a folder).

    python3 -m wowf.server [--port 8080] [--cache DIR] [--config catalog.json] [--offline SNAPSHOT]

WOWF_OLD_HOSTS (comma-separated) are the site's former addresses: their requests are sent on to the same path on
the site's address (301; 308 for POST and the other methods, so MCP clients keep their requests).

The port is opened with SO_REUSEPORT, so a newer copy can start beside the running one before that one stops
(deploy/launcher.py). With WOWF_READY_FILE set, the server writes that file once it has a snapshot and listens."""

import argparse
import base64
import gzip
import json
import os
import signal
import socket
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import quote, unquote, urlsplit

from . import VERSION, mcp, pages, portal, sources

HERE = os.path.dirname(os.path.abspath(__file__))
STATIC = os.path.join(HERE, "static")
ROOT = os.path.dirname(HERE)
REFRESH = int(os.environ.get("WOWF_REFRESH", "600"))
MAX_BODY = 1 << 20
OLD_HOSTS = {h.strip().lower() for h in os.environ.get("WOWF_OLD_HOSTS", "").split(",") if h.strip()}

CSP = ("default-src 'self'; img-src 'self' https: data:; script-src 'self'; style-src 'self'; "
       "frame-ancestors 'none'; base-uri 'none'; form-action 'self'")


def tag_lang(tag):
    """The site language for one language tag of Accept-Language (ru, de-AT, pt-PT, zh-Hant-TW, ...); None for a
    language the site does not have."""
    parts = tag.strip().lower().split("-")
    primary = parts[0]
    if primary in ("en", "ru", "de", "fr", "es", "it", "ko"):
        return primary
    if primary == "pt":
        return "pt-br"
    if primary == "zh":
        traditional = "hant" in parts or (parts[1:2] in (["tw"], ["hk"], ["mo"]) and "hans" not in parts)
        return "zh-tw" if traditional else "zh-cn"
    return None


def accept_lang(header):
    """The best supported language of an Accept-Language header (q-values and order respected; for equal q the
    earlier tag wins), "en" when it names none that the site has or is empty."""
    ranked = []
    for i, item in enumerate((header or "")[:1000].split(",")):
        tag, _, params = item.partition(";")
        q = 1.0
        for param in params.split(";"):
            name, _, value = param.partition("=")
            if name.strip().lower() == "q":
                try:
                    q = float(value)
                except ValueError:
                    q = 0.0
        lang = tag_lang(tag) if tag.strip() and q > 0 else None
        if lang:
            ranked.append((-q, i, lang))
    return min(ranked)[2] if ranked else "en"


def cookie_lang(header):
    """The language in the lang cookie, None for none or for a value the site does not have."""
    for item in (header or "")[:4000].split(";"):
        name, _, value = item.strip().partition("=")
        if name == "lang" and value in pages.LANGS:
            return value
    return None


class Store:
    """The current snapshot and the pages made from it (made again when the snapshot changes). base is the snapshot
    read from GitHub; merge (the portal's) adds the published uploads to it."""

    def __init__(self, snapshot=None, merge=None):
        self.lock = threading.Lock()
        self.base = None
        self.snapshot = None
        self.cache = {}
        self.merge = merge
        if snapshot:
            self.set(snapshot)

    def set(self, base):
        self.base = base
        self.rebuild()

    def rebuild(self):
        base = self.base
        snap = base
        if self.merge is not None and base is not None:
            try:
                snap = self.merge(base)
            except Exception as e:  # (the GitHub part of the catalog still works)
                print("wowf: adding the uploads failed: %r" % e, file=sys.stderr, flush=True)
        with self.lock:
            self.snapshot = snap
            self.cache = {}

    def get(self, key, make):
        with self.lock:
            snap, cached = self.snapshot, self.cache.get(key)
        if cached is not None:
            return cached
        value = make(snap)
        with self.lock:
            if self.snapshot is snap:
                self.cache[key] = value
        return value


def refresher(store, config, cache_path, ready_file=None):
    """Reads the catalog from GitHub now and every REFRESH seconds, keeping the last good snapshot on disk."""
    fetch = sources.Fetcher()
    while True:
        started = time.time()
        try:
            snap = sources.build(config, fetch, store.base, log=lambda m: print(m, file=sys.stderr, flush=True))
            if snap["addons"]:
                store.set(snap)
                if cache_path:
                    sources.save_json(cache_path, snap)
                if ready_file and not os.path.exists(ready_file):
                    open(ready_file, "w").close()
                print("wowf: catalog read: %d addons in %.1fs" % (len(snap["addons"]), time.time() - started), flush=True)
        except Exception as e:  # (a bad answer from GitHub must not stop the thread)
            print("wowf: refresh failed: %r" % e, file=sys.stderr, flush=True)
        time.sleep(REFRESH)


class Handler(BaseHTTPRequestHandler):
    server_version = "wowf-catalog/" + VERSION
    sys_version = ""
    protocol_version = "HTTP/1.1"
    store = None
    portal = None
    quiet = False

    def log_message(self, fmt, *args):
        if not self.quiet and not getattr(self, "path", "").startswith("/healthz"):
            sys.stdout.write("%s %s\n" % (self.address_string(), fmt % args))
            sys.stdout.flush()

    # -------------------------------------------------------------- answers

    def send(self, status, body, ctype, extra=None, cache="public, max-age=300"):
        if isinstance(body, str):
            body = body.encode("utf-8")
        headers = {"Content-Type": ctype, "Cache-Control": cache, "X-Content-Type-Options": "nosniff",
                   "Referrer-Policy": "strict-origin-when-cross-origin"}
        if ctype.startswith("text/html"):
            headers["Content-Security-Policy"] = CSP
        else:
            headers["Access-Control-Allow-Origin"] = "*"
        headers.update(extra or {})
        headers = {k: v for k, v in headers.items() if v is not None}
        vary = headers.pop("Vary", "")
        packed = ctype.startswith("image/") and ctype != "image/svg+xml"  # (PNGs don't get smaller)
        if body and len(body) > 1024 and not packed and "gzip" in (self.headers.get("Accept-Encoding") or ""):
            body = gzip.compress(body, 6)
            headers["Content-Encoding"] = "gzip"
            vary = (vary + ", " if vary else "") + "Accept-Encoding"
        if vary:
            headers["Vary"] = vary
        self.send_response(status)
        for k, v in headers.items():
            for one in v if isinstance(v, list) else [v]:
                self.send_header(k, one)
        self.send_header("Content-Length", str(len(body or b"")))
        self.end_headers()
        if self.command != "HEAD" and body:
            self.wfile.write(body)

    def not_found(self):
        self.send(404, "Not found\n", "text/plain; charset=utf-8", cache="no-store")

    # -------------------------------------------------------------- routes

    def finish(self):
        # (each connection has its own thread, and with it its own database connection: close that too)
        try:
            super().finish()
        finally:
            if self.portal is not None:
                self.portal.db.close()

    def moved(self):
        """Sends a request for one of the site's former addresses on to the site; True when it did."""
        host = (self.headers.get("Host") or "").split(":")[0].strip().lower()
        if not OLD_HOSTS or host not in OLD_HOSTS or self.store.base is None or not self.path.startswith("/") or \
                self.path.startswith("//"):
            return False
        self.close_connection = self.command not in ("GET", "HEAD", "OPTIONS")  # (its body stays unread)
        target = self.store.base["site"]["url"].rstrip("/") + self.path
        self.send(301 if self.command in ("GET", "HEAD") else 308, "", "text/plain", {"Location": target},
                  "public, max-age=86400")
        return True

    def portal_route(self, method, path, lang="en"):
        """The account, upload and moderation requests; True when this was one."""
        if not (path.startswith(("/api/v1", "/auth/", "/files/")) or path in ("/account", "/upload", "/admin")
                or path.startswith(("/account/", "/admin/"))):
            return False
        if self.portal is None:
            if path.startswith("/api/v1"):
                self.close_connection = method not in ("GET", "HEAD")
                return self.send(503, '{"error": "uploads are not open on this server yet"}\n',
                                 "application/json", cache="no-store") or True
            if path in ("/account", "/upload") and method in ("GET", "HEAD"):
                return portal.closed(self, lang, path) or True
            self.close_connection = method not in ("GET", "HEAD")
            self.not_found()
            return True
        if not self.portal.dispatch(self, method, path, lang):
            self.close_connection = method not in ("GET", "HEAD")
            self.not_found()
        return True

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
        if self.moved():
            return
        path = unquote(urlsplit(self.path).path)
        if path == "/healthz":
            ok = self.store.snapshot is not None
            commit = os.environ.get("WOWF_COMMIT", "local")[:12]
            return self.send(200 if ok else 503, ("ok %s\n" if ok else "starting %s\n") % commit, "text/plain",
                             cache="no-store")
        snap = self.store.snapshot
        if snap is None:
            return self.send(503, "The catalog is starting.\n", "text/plain; charset=utf-8", {"Retry-After": "10"}, "no-store")
        if path.startswith("/static/"):
            return self.static(path[len("/static/"):])
        if path.startswith("/logos/") and path.endswith(".png"):
            return self.logo(snap, path[len("/logos/"):-len(".png")])
        if path == "/mcp":
            return self.send(405, json.dumps({"error": "POST JSON-RPC messages here (MCP Streamable HTTP)"}),
                             "application/json", {"Allow": "POST, OPTIONS"}, "no-store")
        if path.startswith(("/api/v1", "/auth/", "/files/")):
            return self.portal_route(self.command, path)
        lang = "en"
        for l in pages.LANGS:
            if l != "en" and (path == "/" + l or path.startswith("/%s/" % l)):
                lang, path = l, path[len(l) + 1:] or "/"
        if path in ("/account", "/upload", "/admin"):
            if lang == "en" and self.wanted_lang() != "en":
                query = urlsplit(self.path).query
                return self.send(302, "", "text/plain", {"Location": pages.prefix(self.wanted_lang()) + path + (
                    "?" + query if query else ""), "Vary": "Accept-Language, Cookie"}, "no-store")
            return self.portal_route(self.command, path, lang)
        if path in ("/", "/index.html"):
            return self.html(("index", lang), lambda s: pages.index_page(s, lang), lang, "/")
        if path == "/ai":
            return self.html(("ai", lang), lambda s: pages.ai_page(s, lang), lang, "/ai")
        if path == "/app":
            return self.html(("app", lang), lambda s: pages.app_page(s, lang), lang, "/app")
        if path.startswith("/addons/"):
            name = path[len("/addons/"):].strip("/")
            for ext, kind in ((".md", "md"), (".json", "json")):
                if name.endswith(ext):
                    addon = mcp.find(snap, name[: -len(ext)])
                    if not addon or lang != "en":
                        return self.not_found()
                    if kind == "md":
                        return self.send(200, self.store.get(("md", addon["name"]), lambda s: pages.addon_markdown(s, addon)),
                                         "text/markdown; charset=utf-8")
                    return self.json(("json", addon["name"]), lambda s: pages.addon_json(s, addon))
            addon = mcp.find(snap, name)
            if not addon:
                return self.not_found()
            if addon["name"] != name:
                return self.send(301, "", "text/plain", {"Location": "%s/addons/%s" % (pages.prefix(lang), addon["name"])})
            return self.html(("addon", addon["name"], lang), lambda s: pages.addon_page(s, addon, lang), lang,
                             "/addons/" + quote(addon["name"]))
        if lang != "en":
            return self.not_found()
        if path == "/llms.txt":
            return self.send(200, self.store.get("llms", pages.llms_txt), "text/plain; charset=utf-8")
        if path == "/llms-full.txt":
            return self.send(200, self.store.get("llms-full", pages.llms_full_txt), "text/plain; charset=utf-8")
        if path == "/catalog.json":
            return self.json("catalog", pages.catalog_json)
        if path == "/sitemap.xml":
            return self.send(200, self.store.get("sitemap", pages.sitemap), "application/xml; charset=utf-8")
        if path == "/robots.txt":
            return self.send(200, pages.robots(snap), "text/plain; charset=utf-8")
        if path == "/favicon.ico":
            return self.send(301, "", "text/plain", {"Location": "/static/icon.svg"})
        return self.not_found()

    def wanted_lang(self):
        """The language a visitor of an English (unprefixed) page wants: the lang cookie, else Accept-Language."""
        return cookie_lang(self.headers.get("Cookie")) or accept_lang(self.headers.get("Accept-Language"))

    def html(self, key, make, lang, path):
        """A page. One without a language prefix (English) is answered with a 302 to the same page in the language
        the visitor asked for, when that is another one; the answer then depends on Accept-Language and Cookie."""
        if lang != "en":
            return self.send(200, self.store.get(key, make), "text/html; charset=utf-8")
        vary = {"Vary": "Accept-Language, Cookie"}
        want = self.wanted_lang()
        if want != "en":
            query = urlsplit(self.path).query
            target = pages.prefix(want) + path + ("?" + query if query else "")
            return self.send(302, "", "text/plain", dict(vary, Location=target), "no-store")
        self.send(200, self.store.get(key, make), "text/html; charset=utf-8", vary)

    def json(self, key, make):
        self.send(200, self.store.get(key, lambda s: json.dumps(make(s), ensure_ascii=False, indent=1)),
                  "application/json; charset=utf-8")

    def static(self, name):
        types = {".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml",
                 ".png": "image/png"}
        ext = os.path.splitext(name)[1]
        if "/" in name or "\\" in name or name.startswith(".") or ext not in types:
            return self.not_found()
        try:
            with open(os.path.join(STATIC, name), "rb") as f:
                data = f.read()
        except OSError:
            return self.not_found()
        self.send(200, data, types[ext], cache="public, max-age=86400")

    def logo(self, snap, name):
        """An addon's logo, as the last read of its repository had it."""
        addon = mcp.find(snap, name)
        if not addon or addon["name"] != name or not addon.get("logo_png"):
            return self.not_found()
        data = self.store.get(("logo", name), lambda s: base64.b64decode(addon["logo_png"]))
        # (the pages ask for /logos/<name>.png?v=<hash>: a new logo has a new address)
        self.send(200, data, "image/png", {"ETag": '"%s"' % addon.get("logo", "")}, cache="public, max-age=86400")

    def do_OPTIONS(self):
        if self.moved():
            return
        if urlsplit(self.path).path != "/mcp":
            return self.not_found()
        self.send_response(204)
        for k, v in (("Access-Control-Allow-Origin", "*"), ("Access-Control-Allow-Methods", "POST, OPTIONS"),
                     ("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Mcp-Session-Id, "
                                                      "Mcp-Protocol-Version, Last-Event-ID"),
                     ("Access-Control-Max-Age", "86400"), ("Content-Length", "0")):
            self.send_header(k, v)
        self.end_headers()

    def do_PUT(self):
        self.other_method()

    def do_PATCH(self):
        self.other_method()

    def do_DELETE(self):
        self.other_method()

    def other_method(self):
        if self.moved():
            return
        path = unquote(urlsplit(self.path).path)
        if self.store.snapshot is None:
            self.close_connection = True
            return self.send(503, "{}", "application/json", {"Retry-After": "10"}, "no-store")
        if not self.portal_route(self.command, path):
            self.close_connection = True
            self.not_found()

    def do_POST(self):
        # An answer that leaves the body unread closes the connection, so the body is not read as the next request.
        if self.moved():
            return
        path = unquote(urlsplit(self.path).path)
        if path != "/mcp":
            if self.store.snapshot is None:
                self.close_connection = True
                return self.send(503, "{}", "application/json", {"Retry-After": "10"}, "no-store")
            if not self.portal_route("POST", path):
                self.close_connection = True
                self.not_found()
            return
        snap = self.store.snapshot
        if snap is None:
            self.close_connection = True
            return self.send(503, "{}", "application/json", {"Retry-After": "10"}, "no-store")
        try:
            length = int(self.headers.get("Content-Length") or 0)
        except ValueError:
            length = -1
        if length < 0 or length > MAX_BODY:
            self.close_connection = True
            return self.send(413, '{"error":"too large"}', "application/json", cache="no-store")
        body = self.rfile.read(length)
        user, key_given = self.portal.bearer(self) if self.portal is not None else (None, False)
        status, answer = mcp.handle(snap, body, self.portal, user, key_given)
        extra = {"Access-Control-Expose-Headers": "Mcp-Session-Id"}
        if answer is None:
            return self.send(status, b"", "application/json", extra, "no-store")
        self.send(status, json.dumps(answer, ensure_ascii=False), "application/json; charset=utf-8", extra, "no-store")


class Server(ThreadingHTTPServer):
    daemon_threads = True

    def server_bind(self):
        self.socket.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        if hasattr(socket, "SO_REUSEPORT"):
            self.socket.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEPORT, 1)
        super().server_bind()


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--port", type=int, default=int(os.environ.get("WOWF_PORT", "8080")))
    ap.add_argument("--host", default=os.environ.get("WOWF_HOST", "0.0.0.0"))
    ap.add_argument("--config", default=os.path.join(ROOT, "catalog.json"))
    ap.add_argument("--cache", default=os.environ.get("WOWF_CACHE"), help="folder for the last snapshot")
    ap.add_argument("--offline", help="serve this snapshot file and read nothing from GitHub")
    args = ap.parse_args(argv)
    config = sources.load_config(args.config)
    ready_file = os.environ.get("WOWF_READY_FILE")
    cache_path = os.path.join(args.cache, "snapshot.json") if args.cache else None
    store = Store()
    cfg = portal.Config(os.environ, config["site"]["url"])
    if cfg.data:
        Handler.portal = portal.Portal(cfg, store, [a["name"] for a in config["addons"]])
        store.merge = Handler.portal.merge
        threading.Thread(target=Handler.portal.watch, daemon=True).start()
        print("wowf: accounts and uploads on (%s; Battle.net sign-in %s)" % (
            cfg.data, "on" if cfg.client_id and cfg.client_secret else "off"), flush=True)
    if args.offline:
        store.set(sources.load_json(args.offline))
    else:
        saved = sources.load_json(cache_path) if cache_path else None
        if saved and saved.get("addons"):
            saved["site"] = config["site"]
            store.set(saved)
    Handler.store = store
    httpd = Server((args.host, args.port), Handler)
    if store.snapshot is not None and ready_file:
        open(ready_file, "w").close()
    if not args.offline:
        threading.Thread(target=refresher, args=(store, config, cache_path, ready_file), daemon=True).start()
    # SIGTERM (the launcher switching to newer code, or Kubernetes stopping the pod): stop taking connections, give
    # the requests in progress a moment, then leave.
    signal.signal(signal.SIGTERM, lambda *_: threading.Thread(target=httpd.shutdown, daemon=True).start())
    print("wowf %s: listening on %s:%d" % (VERSION, args.host, args.port), flush=True)
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    httpd.server_close()
    time.sleep(2)
    print("wowf %s: stopped" % VERSION, flush=True)


if __name__ == "__main__":
    main()
