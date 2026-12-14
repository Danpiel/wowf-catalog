"""The catalog's web server: the pages, the text and JSON for AI clients, and the MCP endpoint, from a snapshot of
the addons that a background thread reads again from GitHub every ten minutes.

    python3 -m wowf.server [--port 8080] [--cache DIR] [--config catalog.json] [--offline SNAPSHOT]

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
from urllib.parse import unquote, urlsplit

from . import VERSION, mcp, pages, sources

HERE = os.path.dirname(os.path.abspath(__file__))
STATIC = os.path.join(HERE, "static")
ROOT = os.path.dirname(HERE)
REFRESH = int(os.environ.get("WOWF_REFRESH", "600"))
MAX_BODY = 1 << 20

CSP = ("default-src 'self'; img-src 'self' https: data:; script-src 'self'; style-src 'self'; "
       "frame-ancestors 'none'; base-uri 'none'; form-action 'none'")


class Store:
    """The current snapshot and the pages made from it (made again when the snapshot changes)."""

    def __init__(self, snapshot=None):
        self.lock = threading.Lock()
        self.snapshot = None
        self.cache = {}
        if snapshot:
            self.set(snapshot)

    def set(self, snapshot):
        with self.lock:
            self.snapshot = snapshot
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
            snap = sources.build(config, fetch, store.snapshot, log=lambda m: print(m, file=sys.stderr, flush=True))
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
        packed = ctype.startswith("image/") and ctype != "image/svg+xml"  # (PNGs don't get smaller)
        if body and len(body) > 1024 and not packed and "gzip" in (self.headers.get("Accept-Encoding") or ""):
            body = gzip.compress(body, 6)
            headers["Content-Encoding"] = "gzip"
            headers["Vary"] = "Accept-Encoding"
        self.send_response(status)
        for k, v in headers.items():
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(body or b"")))
        self.end_headers()
        if self.command != "HEAD" and body:
            self.wfile.write(body)

    def not_found(self):
        self.send(404, "Not found\n", "text/plain; charset=utf-8", cache="no-store")

    # -------------------------------------------------------------- routes

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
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
        lang = "en"
        for l in pages.LANGS:
            if l != "en" and (path == "/" + l or path.startswith("/%s/" % l)):
                lang, path = l, path[len(l) + 1:] or "/"
        if path in ("/", "/index.html"):
            return self.html(("index", lang), lambda s: pages.index_page(s, lang))
        if path == "/ai":
            return self.html(("ai", lang), lambda s: pages.ai_page(s, lang))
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
            return self.html(("addon", addon["name"], lang), lambda s: pages.addon_page(s, addon, lang))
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

    def html(self, key, make):
        self.send(200, self.store.get(key, make), "text/html; charset=utf-8")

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
        if urlsplit(self.path).path != "/mcp":
            return self.not_found()
        self.send_response(204)
        for k, v in (("Access-Control-Allow-Origin", "*"), ("Access-Control-Allow-Methods", "POST, OPTIONS"),
                     ("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Mcp-Session-Id, "
                                                      "Mcp-Protocol-Version, Last-Event-ID"),
                     ("Access-Control-Max-Age", "86400"), ("Content-Length", "0")):
            self.send_header(k, v)
        self.end_headers()

    def do_POST(self):
        # An answer that leaves the body unread closes the connection, so the body is not read as the next request.
        if urlsplit(self.path).path != "/mcp":
            self.close_connection = True
            return self.not_found()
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
        status, answer = mcp.handle(snap, body)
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
