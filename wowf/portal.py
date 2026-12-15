"""Accounts, uploads and moderation: Battle.net sign-in, the pages /account, /upload and /admin, the JSON API under
/api/v1/, the uploaded zips under /files/, and the MCP tools that change things.

Who may do what:
- anyone: read the catalog, download published addons;
- a signed-in author (a session cookie, or an API key as "Authorization: Bearer fa_..."): upload addons, edit their
  own addons' texts and logo, make and revoke their keys;
- the site owner (WOWF_OWNERS names their BattleTag or Battle.net account number): their uploads publish at once;
  they approve, reject, take down and put back addons, hide versions and block authors.
An addon's first version from another author waits in the review queue; once the site owner approves the addon,
its next versions go out at once.

Settings come from the environment: WOWF_DATA (the folder for the database and the zips; without it uploads and
accounts are off), WOWF_BNET_CLIENT_ID and WOWF_BNET_CLIENT_SECRET (a Battle.net OAuth client), WOWF_OWNERS,
WOWF_PUBLIC_URL (the site's address, default the site url in catalog.json) and, for local tests only,
WOWF_DEV_LOGIN=1 (signing in without Battle.net, from this computer only)."""

import base64
import json
import os
import re
import secrets
import shutil
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from urllib.parse import quote, urlsplit

from . import VERSION
from . import db as dbm
from . import pages, uploads
from .markup import esc
from .portal_texts import at, pt

MAX_FORM = 1 << 20
MAX_MULTIPART = uploads.MAX_ZIP + (1 << 20)  # a form with the zip and the other fields
SESSION_DAYS = 30
PENDING_LIMIT = 3  # an author's addons waiting for review at a time
DAILY_UPLOADS = 30  # an author's uploads in 24 hours (the site owner has no limit)
USER_AGENT = "forever-addons-catalog/%s" % VERSION


class HttpError(Exception):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status
        self.message = message


class Config:
    """The settings, from the environment (the pod's Deployment and Secret)."""

    def __init__(self, env, site_url=""):
        self.data = env.get("WOWF_DATA") or ""
        self.client_id = env.get("WOWF_BNET_CLIENT_ID") or ""
        self.client_secret = env.get("WOWF_BNET_CLIENT_SECRET") or ""
        self.oauth = (env.get("WOWF_BNET_OAUTH") or "https://oauth.battle.net").rstrip("/")
        self.owners = {o.strip().lower() for o in (env.get("WOWF_OWNERS") or "").split(",") if o.strip()}
        self.public_url = (env.get("WOWF_PUBLIC_URL") or site_url).rstrip("/")
        self.dev_login = env.get("WOWF_DEV_LOGIN") == "1"
        self.secure = self.public_url.startswith("https://")
        u = urlsplit(self.public_url)
        self.origin = "%s://%s" % (u.scheme, u.netloc) if u.netloc else ""
        # (__Host- cookies only go back to this host, over HTTPS, for the whole site)
        self.session_cookie = ("__Host-" if self.secure else "") + "fa_session"
        self.oauth_cookie = ("__Host-" if self.secure else "") + "fa_oauth"


# ---------------------------------------------------------------------- requests


def get_cookie(h, name):
    for item in (h.headers.get("Cookie") or "")[:8000].split(";"):
        key, _, value = item.strip().partition("=")
        if key == name:
            return value
    return ""


def query_of(h):
    return {k: v[-1] for k, v in urllib.parse.parse_qs(urlsplit(h.path).query, keep_blank_values=True).items()}


def content_length(h, limit):
    if h.headers.get("Transfer-Encoding"):
        raise HttpError(411, "send the body with a Content-Length")
    try:
        n = int(h.headers.get("Content-Length") or "0")
    except ValueError:
        raise HttpError(400, "bad Content-Length")
    if n < 0:
        raise HttpError(400, "bad Content-Length")
    if n > limit:
        raise HttpError(413, "the body is larger than %d MB" % max(1, limit >> 20))
    return n


def read_body(h, limit):
    n = content_length(h, limit)
    chunks, left = [], n
    while left > 0:
        chunk = h.rfile.read(min(left, 1 << 16))
        if not chunk:
            raise HttpError(400, "the body ended early")
        chunks.append(chunk)
        left -= len(chunk)
    h.body_read = True
    return b"".join(chunks)


def body_to_file(h, path, limit):
    left = content_length(h, limit)
    if left == 0:
        raise HttpError(400, "send the addon's zip as the body")
    with open(path, "wb") as f:
        while left > 0:
            chunk = h.rfile.read(min(left, 1 << 16))
            if not chunk:
                raise HttpError(400, "the body ended early")
            f.write(chunk)
            left -= len(chunk)
    h.body_read = True


def parse_multipart(body, ctype):
    """({field: text}, {field: (file name, bytes)}) of a multipart/form-data body."""
    m = re.search(r'boundary=(?:"([^"]+)"|([^;\s]+))', ctype)
    if not m:
        raise HttpError(400, "bad form")
    boundary = b"\r\n--" + (m.group(1) or m.group(2)).encode("latin-1")
    fields, files = {}, {}
    for part in (b"\r\n" + body).split(boundary)[1:]:
        if part.startswith(b"--"):
            break
        head, sep, content = part.partition(b"\r\n\r\n")
        if not sep:
            continue
        disp = ""
        for line in head.decode("utf-8", "replace").split("\r\n"):
            key, _, value = line.partition(":")
            if key.strip().lower() == "content-disposition":
                disp = value
        name = re.search(r'\bname="([^"]*)"', disp)
        filename = re.search(r'\bfilename="([^"]*)"', disp)
        if not name:
            continue
        if filename:
            files[name.group(1)] = (filename.group(1), content)
        else:
            fields[name.group(1)] = content.decode("utf-8", "replace")
    return fields, files


def parse_form(h, limit=MAX_FORM):
    ctype = h.headers.get("Content-Type") or ""
    body = read_body(h, limit)
    if ctype.startswith("multipart/form-data"):
        return parse_multipart(body, ctype)
    pairs = urllib.parse.parse_qs(body.decode("utf-8", "replace"), keep_blank_values=True)
    return {k: v[-1] for k, v in pairs.items()}, {}


def safe_next(path):
    """A path on this site to go back to after signing in; "/account" for anything else."""
    path = path or ""
    if not path.startswith("/") or path.startswith("//") or "\\" in path or any(ord(c) < 32 for c in path):
        return "/account"
    return path[:300]


def form_lang(value):
    return value if value in pages.LANGS else "en"


def size_text(n):
    return "%.1f MB" % (n / 1048576) if n >= 1048576 else "%d KB" % max(1, round(n / 1024))


def json_answer(h, status, data):
    h.send(status, json.dumps(data, ensure_ascii=False, indent=1), "application/json; charset=utf-8",
           {"Access-Control-Allow-Origin": None}, "no-store")


def closed(h, lang, path):
    """The account pages while accounts are off (no WOWF_DATA)."""
    body = '<section class="portal narrow"><h1>%s</h1><p>%s</p></section>' % (
        esc(pt(lang, "account_title")), esc(pt(lang, "closed")))
    render(h, lang, path, pt(lang, "account_title"), body, 503)


def render(h, lang, path, title, body, status=200, extra=None):
    head = ('<meta name="robots" content="noindex">'
            '<link rel="stylesheet" href="/static/portal.css?v=%s">' % VERSION)
    html = pages.layout(h.store.snapshot, lang, path, title, body, title, head)
    h.send(status, html, "text/html; charset=utf-8", extra, "private, no-store")


# ---------------------------------------------------------------------- the portal


class Portal:
    def __init__(self, cfg, store=None, owner_names=()):
        self.cfg = cfg
        self.db = dbm.DB(os.path.join(cfg.data, "wowf.sqlite3"))
        self.files = os.path.join(cfg.data, "files")
        self.incoming = os.path.join(cfg.data, "incoming")
        os.makedirs(self.files, exist_ok=True)
        os.makedirs(self.incoming, exist_ok=True)
        self.store = store
        self.owner_names = {n.lower() for n in owner_names}
        self.generation = self.db.generation()
        self.lock = threading.Lock()
        self.clean_incoming()

    @property
    def redirect_uri(self):
        return self.cfg.public_url + "/auth/battlenet/callback"

    def login_open(self):
        return bool(self.cfg.client_id and self.cfg.client_secret) or self.cfg.dev_login

    def clean_incoming(self, age=3600):
        for name in os.listdir(self.incoming):
            path = os.path.join(self.incoming, name)
            try:
                if time.time() - os.path.getmtime(path) > age:
                    os.remove(path)
            except OSError:
                pass

    # ------------------------------------------------------------------ the catalog's snapshot

    def merge(self, base):
        """The GitHub snapshot with the published uploads in it (Store calls this)."""
        if base is None:
            return None
        records = [uploads.record(a, v, self.cfg.public_url) for a, v in self.db.published()]
        return uploads.merge(base, records)

    def changed(self):
        self.generation = self.db.generation()
        if self.store is not None:
            self.store.rebuild()

    def watch(self, every=5):
        """Makes the pages again when another server process changed the catalog (a code switch runs two)."""
        while True:
            time.sleep(every)
            try:
                g = self.db.generation()
                if g != self.generation:
                    self.generation = g
                    if self.store is not None:
                        self.store.rebuild()
                if int(time.time()) % 600 < every:
                    self.clean_incoming()
            except Exception as e:  # (a busy database must not stop the thread)
                print("wowf: watch failed: %r" % e, flush=True)

    # ------------------------------------------------------------------ who is asking

    def viewer(self, h):
        """(user, csrf) of the session cookie, or (None, None)."""
        return self.db.session(get_cookie(h, self.cfg.session_cookie))

    def bearer(self, h):
        """(user, True) for an "Authorization: Bearer" header (user None when the key is wrong); (None, False) for
        no header."""
        auth = h.headers.get("Authorization") or ""
        if auth[:7].lower() != "bearer ":
            return None, False
        return self.db.token_user(auth[7:].strip()), True

    def same_origin(self, h):
        origin = h.headers.get("Origin")
        return origin is None or origin == self.cfg.origin

    def check_csrf(self, h, csrf, sent):
        if not csrf or not sent or not secrets.compare_digest(csrf, sent) or not self.same_origin(h):
            raise HttpError(403, "csrf")

    def api_user(self, h, unsafe):
        user, by_key = self.bearer(h)
        if by_key:
            if not user:
                raise HttpError(401, "the API key is wrong or was revoked")
            return user
        user, csrf = self.viewer(h)
        if not user:
            raise HttpError(401, "sign in at %s/account, create an API key there and send it as the header "
                                 "Authorization: Bearer <key>" % self.cfg.public_url)
        if unsafe:
            self.check_csrf(h, csrf, h.headers.get("X-CSRF-Token") or "")
        return user

    def is_owner(self, bnet_id, battletag):
        return str(bnet_id).lower() in self.cfg.owners or (battletag or "").lower() in self.cfg.owners

    # ------------------------------------------------------------------ routing

    def dispatch(self, h, method, path, lang="en"):
        """Answers the portal's requests; False for a path that is not the portal's."""
        try:
            if path.startswith("/api/v1/") or path == "/api/v1":
                return self.api(h, method, path) or True
            if path.startswith("/auth/"):
                return self.auth(h, method, path) or True
            if path.startswith("/files/") and method in ("GET", "HEAD"):
                return self.serve_file(h, path) or True
            if path in ("/account", "/upload", "/admin") and method in ("GET", "HEAD"):
                return self.page(h, path, lang, *self.viewer(h)) or True
            if method == "POST" and path in ("/account/token", "/account/token/revoke", "/account/addon", "/upload",
                                             "/admin/action"):
                return self.form(h, path) or True
        except HttpError as e:
            if method not in ("GET", "HEAD") and not getattr(h, "body_read", False):
                h.close_connection = True
            if path.startswith("/api/v1"):
                json_answer(h, e.status, {"error": e.message})
            else:
                h.send(e.status, e.message + "\n", "text/plain; charset=utf-8", cache="no-store")
            return True
        return False

    # ------------------------------------------------------------------ Battle.net sign-in

    def auth(self, h, method, path):
        q = query_of(h)
        if path == "/auth/battlenet/login" and method in ("GET", "HEAD"):
            nxt = safe_next(q.get("next"))
            if not (self.cfg.client_id and self.cfg.client_secret):
                if self.cfg.dev_login:
                    return h.send(302, "", "text/plain", {"Location": "/auth/dev?next=" + quote(nxt)}, "no-store")
                raise HttpError(503, "Battle.net sign-in is not set up yet")
            try:
                state = self.db.new_state(nxt)
            except OverflowError:
                raise HttpError(429, "too many sign-ins at once; try again in a few minutes")
            url = self.cfg.oauth + "/authorize?" + urllib.parse.urlencode({
                "response_type": "code", "client_id": self.cfg.client_id, "redirect_uri": self.redirect_uri,
                "scope": "openid", "state": state})
            return h.send(302, "", "text/plain", {"Location": url, "Set-Cookie": self.cookie(
                self.cfg.oauth_cookie, state, 600)}, "no-store")
        if path == "/auth/battlenet/callback" and method in ("GET", "HEAD"):
            state, code = q.get("state", ""), q.get("code", "")
            sent = get_cookie(h, self.cfg.oauth_cookie)
            nxt = self.db.take_state(state) if state and sent and secrets.compare_digest(state, sent) else None
            if nxt is None or not code or q.get("error"):
                return self.login_failed(h)
            try:
                bnet_id, battletag = self.battlenet_user(code)
            except (urllib.error.URLError, TimeoutError, OSError, ValueError, KeyError) as e:
                print("wowf: Battle.net sign-in failed: %r" % e, flush=True)
                return self.login_failed(h)
            return self.signed_in(h, bnet_id, battletag, nxt)
        if path == "/auth/dev" and method in ("GET", "HEAD"):
            if not self.cfg.dev_login or h.client_address[0] not in ("127.0.0.1", "::1"):
                raise HttpError(404, "Not found")
            tag = q.get("tag") or "Dev#1000"
            return self.signed_in(h, "dev-" + (q.get("id") or re.sub(r"\D", "", tag) or "1000"), tag,
                                  safe_next(q.get("next")))
        if path == "/auth/logout" and method == "POST":
            fields, _ = parse_form(h)
            user, csrf = self.viewer(h)
            lang = form_lang(fields.get("lang"))
            if user:
                self.check_csrf(h, csrf, fields.get("csrf", ""))
                self.db.end_session(get_cookie(h, self.cfg.session_cookie))
            return h.send(303, "", "text/plain", {"Location": pages.prefix(lang) + "/",
                                                  "Set-Cookie": self.cookie(self.cfg.session_cookie, "", 0)}, "no-store")
        raise HttpError(404, "Not found")

    def cookie(self, name, value, max_age):
        parts = ["%s=%s" % (name, value), "Path=/", "HttpOnly", "SameSite=Lax", "Max-Age=%d" % max_age]
        if self.cfg.secure:
            parts.append("Secure")
        return "; ".join(parts)

    def battlenet_user(self, code):
        """(account number, BattleTag) for an authorization code."""
        basic = base64.b64encode(("%s:%s" % (quote(self.cfg.client_id, safe=""),
                                             quote(self.cfg.client_secret, safe=""))).encode()).decode()
        data = urllib.parse.urlencode({"grant_type": "authorization_code", "code": code,
                                       "redirect_uri": self.redirect_uri}).encode()
        req = urllib.request.Request(self.cfg.oauth + "/token", data=data, headers={
            "Authorization": "Basic " + basic, "Content-Type": "application/x-www-form-urlencoded",
            "Accept": "application/json", "User-Agent": USER_AGENT})
        with urllib.request.urlopen(req, timeout=15) as resp:
            access = json.loads(resp.read())["access_token"]
        req = urllib.request.Request(self.cfg.oauth + "/userinfo", headers={
            "Authorization": "Bearer " + access, "Accept": "application/json", "User-Agent": USER_AGENT})
        with urllib.request.urlopen(req, timeout=15) as resp:
            info = json.loads(resp.read())
        bnet_id = str(info.get("id") or info.get("sub") or "")
        if not bnet_id:
            raise ValueError("no account id in the user info")
        return bnet_id, str(info.get("battletag") or "")[:40] or "Player#" + bnet_id[-4:]

    def signed_in(self, h, bnet_id, battletag, nxt):
        user = self.db.login(bnet_id, battletag, self.is_owner(bnet_id, battletag))
        clear = self.cookie(self.cfg.oauth_cookie, "", 0)
        if user["blocked"]:
            lang = h.wanted_lang()
            body = '<section class="portal narrow"><h1>%s</h1><p class="flash bad">%s</p></section>' % (
                esc(pt(lang, "signin_title")), esc(pt(lang, "blocked")))
            return render(h, lang, "/account", pt(lang, "signin_title"), body, 403, {"Set-Cookie": clear})
        token = self.db.new_session(user["id"], SESSION_DAYS)
        h.send(302, "", "text/plain", {"Location": nxt, "Set-Cookie": [
            self.cookie(self.cfg.session_cookie, token, SESSION_DAYS * 86400), clear]}, "no-store")

    def login_failed(self, h):
        lang = h.wanted_lang()
        body = ('<section class="portal narrow"><h1>%s</h1><p class="flash bad">%s</p>'
                '<p><a class="btn primary" href="/auth/battlenet/login?next=%s">%s</a></p></section>') % (
            esc(pt(lang, "signin_title")), esc(pt(lang, "login_failed")), quote(pages.prefix(lang) + "/account"),
            esc(pt(lang, "signin_button")))
        render(h, lang, "/account", pt(lang, "signin_title"), body, 400,
               {"Set-Cookie": self.cookie(self.cfg.oauth_cookie, "", 0)})

    # ------------------------------------------------------------------ uploads

    def receive(self, h):
        """The request's body (a zip), in a file of its own."""
        path = uploads.temp_path(self.incoming)
        try:
            body_to_file(h, path, uploads.MAX_ZIP)
        except BaseException:
            os.remove(path)
            raise
        return path

    def upload(self, user, src, name="", version="", changelog=""):
        """Checks and records one upload; src is a zip file this call removes. Returns the answer for its author;
        raises HttpError."""
        clean = None
        try:
            if user["blocked"]:
                raise HttpError(403, "this account is blocked")
            owner = user["role"] == "owner"
            if not owner:
                since = dbm.iso(dbm.now() - dbm.datetime.timedelta(days=1))
                n = self.db.one("SELECT COUNT(*) AS n FROM versions WHERE uploader_id = ? AND created > ?",
                                user["id"], since)["n"]
                if n >= DAILY_UPLOADS:
                    raise HttpError(429, "you uploaded %d times in a day; try again tomorrow" % n)
            clean = uploads.temp_path(self.incoming)
            try:
                info = uploads.inspect(src, clean, (name or "").strip(), (version or "").strip())
            except uploads.UploadError as e:
                raise HttpError(400, str(e))
            existing = self.db.addon(info["name"])
            canonical = existing["name"] if existing else info["name"]
            if not existing and not owner:
                waiting = self.db.one("SELECT COUNT(*) AS n FROM addons WHERE owner_id = ? AND status = 'pending'",
                                      user["id"])["n"]
                if waiting >= PENDING_LIMIT:
                    raise HttpError(429, "%d of your addons already wait for review; add more once they are "
                                         "checked" % waiting)
            if self.db.version(canonical, info["version"]):
                raise HttpError(409, "version %s of %s is already uploaded: raise ## Version in the toc"
                                % (info["version"], canonical))
            file_name = "%s-%s.zip" % (canonical, info["version"])
            folder = os.path.join(self.files, canonical)
            os.makedirs(folder, exist_ok=True)
            dest = os.path.join(folder, file_name)
            with self.lock:
                os.replace(clean, dest)
                clean = None
                try:
                    v, a = self.db.add_version(user, dict(info, name=canonical), file_name, info["sha256"],
                                               info["size"], (changelog or "")[:uploads.MAX_TEXT], self.owner_names)
                except PermissionError as e:
                    os.remove(dest)
                    raise HttpError(403, str(e))
                except LookupError as e:
                    raise HttpError(409, str(e))
            if v["status"] == "published":
                self.changed()
            return self.upload_answer(a, v, info)
        finally:
            for path in (src, clean):
                if path and os.path.exists(path):
                    os.remove(path)

    def upload_answer(self, a, v, info):
        url = self.cfg.public_url
        out = {"ok": True, "addon": a["name"], "version": v["version"], "status": v["status"],
               "addon_status": a["status"], "folders": info["folders"], "flavors": info["flavors"],
               "files": info["files"], "size": v["size"], "sha256": v["sha256"]}
        if v["status"] == "published" and a["status"] == "approved":
            out["page"] = "%s/addons/%s" % (url, quote(a["name"]))
            out["download"] = "%s/files/%s/%s" % (url, quote(a["name"]), quote(v["file"]))
            out["message"] = "%s %s is in the catalog: %s" % (a["name"], v["version"], out["page"])
        elif v["status"] == "pending":
            out["message"] = ("%s %s is uploaded and waits for the site owner's review. Only an addon's first "
                              "version is reviewed; once it is approved, new versions go out at once."
                              % (a["name"], v["version"]))
        else:
            out["message"] = "%s %s is uploaded; the addon is not shown in the catalog (%s)." % (
                a["name"], v["version"], a["status"])
        return out

    def upload_from_url(self, user, url, name="", changelog=""):
        try:
            uploads.check_release_url(url)
        except uploads.UploadError as e:
            raise HttpError(400, str(e))
        src = uploads.temp_path(self.incoming)
        try:
            uploads.fetch_release(url, src)
        except uploads.UploadError as e:
            os.remove(src)
            raise HttpError(400, str(e))
        return self.upload(user, src, name, "", changelog)

    def new_slot(self, user, name="", changelog=""):
        if user["blocked"]:
            raise HttpError(403, "this account is blocked")
        token = self.db.new_slot(user["id"], (name or "")[:64], (changelog or "")[:uploads.MAX_TEXT])
        url = "%s/api/v1/upload/%s" % (self.cfg.public_url, token)
        return {"upload_url": url, "method": "PUT", "expires_in": 3600,
                "curl": 'curl --fail-with-body -T "MyAddon.zip" "%s"' % url,
                "how": "PUT the addon's zip to upload_url once, within an hour (curl -T <zip> <upload_url>); "
                       "the answer says whether it is in the catalog or waits for review."}

    # ------------------------------------------------------------------ an author's addons

    def edit_addon(self, user, name, fields):
        clean = {}
        for key in ("title", "homepage", "license", "description", "kind"):
            if key not in fields or fields[key] is None:
                continue
            value = str(fields[key]).strip()
            if key == "homepage" and value and not re.match(r"^https://[^\s\"'<>]{3,300}$", value):
                raise HttpError(400, "the website must be an https:// address")
            if key == "kind" and value not in ("addon", "library"):
                raise HttpError(400, "kind is addon or library")
            limit = {"title": 100, "homepage": 300, "license": 60, "description": uploads.MAX_TEXT, "kind": 10}[key]
            clean[key] = value[:limit]
        try:
            self.db.update_info(user, name, clean)
        except LookupError as e:
            raise HttpError(404, str(e))
        except PermissionError as e:
            raise HttpError(403, str(e))
        self.changed()

    def set_logo(self, user, name, png):
        try:
            uploads.check_logo(png)
            self.db.set_logo(user, name, png)
        except uploads.UploadError as e:
            raise HttpError(400, str(e))
        except LookupError as e:
            raise HttpError(404, str(e))
        except PermissionError as e:
            raise HttpError(403, str(e))
        self.changed()

    def addon_info(self, a, versions=20):
        url = self.cfg.public_url
        vs = self.db.versions(a["name"])
        live = a["status"] == "approved" and any(v["status"] == "published" for v in vs)
        out = {"name": a["name"], "status": a["status"], "kind": a["kind"], "title": a["title"],
               "homepage": a["homepage"], "license": a["license"], "review_note": a["review_note"],
               "has_logo": bool(a.get("logo")), "created": a["created"], "updated": a["updated"],
               "versions": [{"version": v["version"], "status": v["status"], "uploaded": v["created"],
                             "size": v["size"], "sha256": v["sha256"],
                             "download": "%s/files/%s/%s" % (url, quote(a["name"]), quote(v["file"]))}
                            for v in vs[:versions]]}
        if live:
            out["page"] = "%s/addons/%s" % (url, quote(a["name"]))
        return out

    def me(self, user):
        return {"id": user["id"], "battletag": user["battletag"], "battlenet_id": user["bnet_id"],
                "role": user["role"], "addons": [self.addon_info(a, 3) for a in self.db.addons_of(user["id"])]}

    # ------------------------------------------------------------------ moderation

    def need_owner(self, user):
        if user["role"] != "owner":
            raise HttpError(403, "only the site owner can do this")

    def queue(self):
        url = self.cfg.public_url
        out = []
        for a in self.db.queue():
            out.append({"name": a["name"], "author": a["owner_tag"], "author_id": a["owner_uid"],
                        "uploaded": a["created"], "title": a["title"], "description": a["description"][:2000],
                        "versions": [dict(version=v["version"], uploaded=v["created"], size=v["size"],
                                          sha256=v["sha256"], changelog=v["changelog"][:2000],
                                          download="%s/files/%s/%s" % (url, quote(a["name"]), quote(v["file"])),
                                          **{k: json.loads(v["meta"]).get(k) for k in (
                                              "folders", "flavors", "files", "unpacked", "toc")})
                                     for v in a["versions"]],
                        "reviews": [{"reviewer": r["reviewer"], "verdict": r["verdict"], "note": r["note"],
                                     "at": r["created"]} for r in a["reviews"]]})
        return out

    def moderate(self, user, name, action, note=""):
        self.need_owner(user)
        if action == "delete":
            return self.delete(user, name)
        if action not in ("approve", "reject", "hide", "restore"):
            raise HttpError(400, "action is approve, reject, hide, restore or delete")
        try:
            a = self.db.moderate(user["id"], name, action, (note or "")[:2000])
        except LookupError as e:
            raise HttpError(404, str(e))
        self.changed()
        return {"ok": True, "addon": a["name"], "status": a["status"]}

    def delete(self, user, name):
        self.need_owner(user)
        try:
            name = self.db.delete_addon(user["id"], name)
        except LookupError as e:
            raise HttpError(404, str(e))
        folder = os.path.join(self.files, name)
        if os.path.isdir(folder):
            shutil.rmtree(folder, ignore_errors=True)
        self.changed()
        return {"ok": True, "addon": name, "status": "deleted"}

    def version_visibility(self, user, name, version, hidden):
        self.need_owner(user)
        try:
            v = self.db.set_version_status(user["id"], name, version, hidden)
        except LookupError as e:
            raise HttpError(404, str(e))
        self.changed()
        return {"ok": True, "addon": v["addon"], "version": v["version"], "status": v["status"]}

    def block(self, user, key, blocked):
        self.need_owner(user)
        target = self.db.find_user(key)
        if not target:
            raise HttpError(404, "no account %s" % key)
        if target["role"] == "owner":
            raise HttpError(400, "the site owner can't be blocked")
        self.db.set_blocked(user["id"], target["id"], blocked)
        self.changed()
        return {"ok": True, "user": target["battletag"], "blocked": bool(blocked)}

    def review(self, user, name, version, verdict, note, reviewer=""):
        self.need_owner(user)
        if verdict not in ("ok", "concern", "reject", "note"):
            raise HttpError(400, "verdict is ok, concern, reject or note")
        try:
            rid = self.db.add_review(reviewer or "key:%s" % user["battletag"], name, version, verdict, note)
        except LookupError as e:
            raise HttpError(404, str(e))
        return {"ok": True, "review": rid}

    # ------------------------------------------------------------------ the JSON API

    def api(self, h, method, path):
        parts = [unquote_part(p) for p in path[len("/api/v1/"):].strip("/").split("/")] if path != "/api/v1" else [""]
        unsafe = method not in ("GET", "HEAD")

        # A one-time upload address (from upload_addon / POST /api/v1/slots): the address is the key.
        if len(parts) == 2 and parts[0] == "upload" and method in ("PUT", "POST"):
            slot = self.db.take_slot(parts[1])
            if not slot:
                raise HttpError(404, "this upload address is unknown, used or expired: ask for a new one")
            src = self.receive(h)
            return json_answer(h, 201, self.upload(slot["user"], src, slot["name"], "", slot["changelog"]))

        if parts == [""] or parts == ["openapi"]:
            return json_answer(h, 200, api_help(self.cfg.public_url))
        user = self.api_user(h, unsafe)
        q = query_of(h)

        if parts == ["me"] and method in ("GET", "HEAD"):
            return json_answer(h, 200, self.me(user))
        if parts == ["upload"] and method in ("POST", "PUT"):
            src = self.receive(h)
            return json_answer(h, 201, self.upload(user, src, q.get("name", ""), q.get("version", ""),
                                                   q.get("changelog", "")))
        if parts == ["upload-url"] and method == "POST":
            data = self.json_body(h)
            return json_answer(h, 201, self.upload_from_url(user, str(data.get("url") or ""),
                                                            str(data.get("name") or ""),
                                                            str(data.get("changelog") or "")))
        if parts == ["slots"] and method == "POST":
            data = self.json_body(h)
            return json_answer(h, 201, self.new_slot(user, str(data.get("name") or ""),
                                                     str(data.get("changelog") or "")))
        if parts == ["addons"] and method in ("GET", "HEAD"):
            return json_answer(h, 200, {"addons": [self.addon_info(a) for a in self.db.addons_of(user["id"])]})
        if len(parts) == 2 and parts[0] == "addons" and method in ("GET", "HEAD"):
            a = self.db.addon(parts[1])
            if not a or (a["owner_id"] != user["id"] and user["role"] != "owner"):
                raise HttpError(404, "no addon of yours named %s" % parts[1])
            return json_answer(h, 200, self.addon_info(a, 100))
        if len(parts) == 2 and parts[0] == "addons" and method == "PATCH":
            self.edit_addon(user, parts[1], self.json_body(h))
            return json_answer(h, 200, self.addon_info(self.db.addon(parts[1])))
        if len(parts) == 3 and parts[0] == "addons" and parts[2] == "logo" and method in ("PUT", "POST"):
            self.set_logo(user, parts[1], read_body(h, uploads.MAX_LOGO))
            return json_answer(h, 200, {"ok": True})
        if parts == ["tokens"] and method in ("GET", "HEAD"):
            return json_answer(h, 200, {"tokens": self.db.api_tokens(user["id"])})
        if parts == ["tokens"] and method == "POST":
            data = self.json_body(h)
            try:
                token, tid = self.db.new_api_token(user["id"], str(data.get("name") or "API key"))
            except ValueError:
                raise HttpError(400, "you have %d keys already; revoke one first" % dbm.DB.MAX_TOKENS)
            return json_answer(h, 201, {"id": tid, "token": token,
                                        "note": "shown once: keep it secret, like a password"})
        if len(parts) == 2 and parts[0] == "tokens" and method == "DELETE" and parts[1].isdigit():
            if not self.db.revoke_token(user["id"], int(parts[1])):
                raise HttpError(404, "no such key")
            return json_answer(h, 200, {"ok": True})

        if parts[0] == "admin":
            self.need_owner(user)
            if parts == ["admin", "queue"] and method in ("GET", "HEAD"):
                return json_answer(h, 200, {"queue": self.queue()})
            if len(parts) == 4 and parts[1] == "addons" and method == "POST":
                data = self.json_body(h)
                return json_answer(h, 200, self.moderate(user, parts[2], parts[3], str(data.get("note") or "")))
            if len(parts) == 6 and parts[1] == "addons" and parts[3] == "versions" and method == "POST" and \
                    parts[5] in ("hide", "restore"):
                return json_answer(h, 200, self.version_visibility(user, parts[2], parts[4], parts[5] == "hide"))
            if len(parts) == 4 and parts[1] == "users" and method == "POST" and parts[3] in ("block", "unblock"):
                return json_answer(h, 200, self.block(user, parts[2], parts[3] == "block"))
            if parts == ["admin", "reviews"] and method == "POST":
                d = self.json_body(h)
                return json_answer(h, 201, self.review(user, str(d.get("name") or ""), str(d.get("version") or ""),
                                                       str(d.get("verdict") or ""), str(d.get("note") or ""),
                                                       str(d.get("reviewer") or "")))
        raise HttpError(404, "no such API call; GET %s/api/v1 lists them" % self.cfg.public_url)

    def json_body(self, h):
        body = read_body(h, MAX_FORM)
        if not body.strip():
            return {}
        try:
            data = json.loads(body)
        except (ValueError, UnicodeDecodeError):
            raise HttpError(400, "the body is not JSON")
        if not isinstance(data, dict):
            raise HttpError(400, "the body must be a JSON object")
        return data

    # ------------------------------------------------------------------ the zips

    def serve_file(self, h, path):
        parts = path[len("/files/"):].split("/")
        if len(parts) != 2 or not parts[0] or not parts[1]:
            raise HttpError(404, "Not found")
        row = self.db.one("SELECT v.*, a.status AS addon_status, a.owner_id, u.blocked FROM versions v "
                          "JOIN addons a ON a.name = v.addon JOIN users u ON u.id = a.owner_id "
                          "WHERE v.addon = ? AND v.file = ?", parts[0], parts[1])
        if not row:
            raise HttpError(404, "Not found")
        public = row["status"] == "published" and row["addon_status"] == "approved" and not row["blocked"]
        if not public:
            viewer, _ = self.viewer(h)
            if not viewer or (viewer["role"] != "owner" and viewer["id"] != row["owner_id"]):
                raise HttpError(404, "Not found")
        file_path = os.path.join(self.files, row["addon"], row["file"])
        try:
            f = open(file_path, "rb")
        except OSError:
            raise HttpError(404, "Not found")
        with f:
            size = os.fstat(f.fileno()).st_size
            etag = '"%s"' % row["sha256"][:32]
            if h.headers.get("If-None-Match") == etag:
                h.send_response(304)
                h.send_header("ETag", etag)
                h.send_header("Content-Length", "0")
                h.end_headers()
                return
            h.send_response(200)
            for k, v in (("Content-Type", "application/zip"), ("Content-Length", str(size)), ("ETag", etag),
                         ("Content-Disposition", 'attachment; filename="%s"' % row["file"].replace('"', "")),
                         ("Cache-Control", "public, max-age=31536000, immutable" if public else "private, no-store"),
                         ("X-Content-Type-Options", "nosniff"), ("Access-Control-Allow-Origin", "*")):
                h.send_header(k, v)
            h.end_headers()
            if h.command != "HEAD":
                while True:
                    chunk = f.read(1 << 16)
                    if not chunk:
                        break
                    h.wfile.write(chunk)

    # ------------------------------------------------------------------ forms of the pages

    def form(self, h, path):
        limit = MAX_MULTIPART if path in ("/upload", "/account/addon") else MAX_FORM
        fields, files = parse_form(h, limit)
        lang = form_lang(fields.get("lang"))
        user, csrf = self.viewer(h)
        if not user:
            return h.send(303, "", "text/plain", {"Location": "%s/account" % pages.prefix(lang)}, "no-store")
        try:
            self.check_csrf(h, csrf, fields.get("csrf", ""))
        except HttpError:
            return self.page(h, "/account", lang, user, csrf, flash=("bad", pt(lang, "error_csrf")), status=403)
        back = pages.prefix(lang) + ("/admin" if path.startswith("/admin") else "/account")
        if path == "/upload":
            name, data = files.get("zip") or ("", b"")
            if not data:
                return self.page(h, "/upload", lang, user, csrf,
                                 flash=("bad", pt(lang, "result_failed", error="choose the addon's zip")), status=400)
            src = uploads.temp_path(self.incoming)
            with open(src, "wb") as f:
                f.write(data)
            try:
                result = self.upload(user, src, fields.get("name", ""), "", fields.get("changelog", ""))
            except HttpError as e:
                return self.page(h, "/upload", lang, user, csrf,
                                 flash=("bad", pt(lang, "result_failed", error=e.message)), status=e.status)
            return self.page(h, "/upload", lang, user, csrf, result=result)
        if path == "/account/token":
            try:
                token, _ = self.db.new_api_token(user["id"], fields.get("name", "").strip() or "API key")
            except ValueError:
                return self.page(h, "/account", lang, user, csrf, status=400, flash=(
                    "bad", "%d keys at most: revoke one first." % dbm.DB.MAX_TOKENS))
            return self.page(h, "/account", lang, user, csrf, new_token=token)
        if path == "/account/token/revoke":
            if fields.get("id", "").isdigit():
                self.db.revoke_token(user["id"], int(fields["id"]))
            return h.send(303, "", "text/plain", {"Location": back + "#keys"}, "no-store")
        if path == "/account/addon":
            name = fields.get("name", "")
            try:
                self.edit_addon(user, name, {k: fields.get(k) for k in ("title", "homepage", "license", "description")})
                logo = files.get("logo")
                if logo and logo[1]:
                    self.set_logo(user, name, logo[1])
            except HttpError as e:
                return self.page(h, "/account", lang, user, csrf, flash=("bad", e.message), status=e.status)
            return self.page(h, "/account", lang, user, csrf, flash=("good", pt(lang, "saved")))
        if path == "/admin/action":
            self.need_owner(user)
            action, name = fields.get("action", ""), fields.get("name", "")
            if action in ("approve", "reject", "hide", "restore", "delete"):
                self.moderate(user, name, action, fields.get("note", ""))
            elif action in ("hide_version", "restore_version"):
                self.version_visibility(user, name, fields.get("version", ""), action == "hide_version")
            elif action in ("block", "unblock"):
                self.block(user, fields.get("user", ""), action == "block")
            else:
                raise HttpError(400, "unknown action")
            return h.send(303, "", "text/plain", {"Location": back + "?done=1"}, "no-store")
        raise HttpError(404, "Not found")

    # ------------------------------------------------------------------ the pages

    def page(self, h, path, lang, user, csrf, flash=None, result=None, new_token=None, status=200):
        if path == "/admin":
            if not user or user["role"] != "owner":
                raise HttpError(404, "Not found")
            return render(h, lang, path, at(lang, "admin_title"), self.admin_body(lang, csrf), status)
        if not user:
            title = pt(lang, "signin_title")
            lead = pt(lang, "upload_signin") if path == "/upload" else pt(lang, "signin_lead")
            body = ('<section class="portal narrow"><h1>%s</h1><p class="lead">%s</p>%s'
                    '<p class="small muted">%s</p></section>') % (
                esc(pt(lang, "upload_title") if path == "/upload" else title), esc(lead),
                ('<p><a class="btn primary bnet" href="/auth/battlenet/login?next=%s">%s</a></p>' % (
                    quote(pages.prefix(lang) + path), esc(pt(lang, "signin_button"))))
                if self.login_open() else '<p class="flash">%s</p>' % esc(pt(lang, "closed")),
                esc(pt(lang, "signin_privacy")))
            return render(h, lang, path, title, body, status)
        if path == "/upload":
            return render(h, lang, path, pt(lang, "upload_title"), self.upload_body(lang, csrf, flash, result), status)
        return render(h, lang, path, pt(lang, "account_title"),
                      self.account_body(lang, user, csrf, flash, new_token), status)

    def hidden(self, lang, csrf):
        return '<input type="hidden" name="csrf" value="%s"><input type="hidden" name="lang" value="%s">' % (
            esc(csrf), esc(lang))

    def account_body(self, lang, user, csrf, flash, new_token):
        p = pages.prefix(lang)
        out = ['<section class="portal"><div class="head-row"><h1>%s</h1>' % esc(pt(lang, "account_title")),
               '<form method="post" action="/auth/logout">%s<button class="btn ghost" type="submit">%s</button>'
               '</form></div>' % (self.hidden(lang, csrf), esc(pt(lang, "signout")))]
        badge = ' <span class="badge">%s</span>' % esc(pt(lang, "owner_badge")) if user["role"] == "owner" else ""
        out.append('<p class="who">%s%s <span class="muted small">· %s</span></p>' % (
            esc(pt(lang, "signed_in_as", tag=user["battletag"])), badge,
            esc(pt(lang, "account_id", id=user["bnet_id"]))))
        if flash:
            out.append('<p class="flash %s">%s</p>' % (flash[0], esc(flash[1])))
        if user["role"] == "owner":
            n = len(self.db.queue())
            out.append('<p><a class="btn%s" href="%s/admin">%s</a></p>' % (
                " primary" if n else "", p, esc(pt(lang, "admin_link", n=n))))

        out.append('<div class="head-row section-head"><h2>%s</h2><a class="btn primary" href="%s/upload">%s</a></div>' % (
            esc(pt(lang, "your_addons")), p, esc(pt(lang, "add_addon"))))
        mine = self.db.addons_of(user["id"])
        if not mine:
            out.append('<p class="muted">%s</p>' % esc(pt(lang, "no_addons")))
        out.append('<ul class="mine">')
        for a in mine:
            vs = self.db.versions(a["name"])
            live = a["status"] == "approved" and any(v["status"] == "published" for v in vs)
            name = ('<a href="%s/addons/%s">%s</a>' % (p, quote(a["name"]), esc(a["name"])) if live
                    else esc(a["name"]))
            out.append('<li><div class="row"><strong>%s</strong> <span class="status s-%s">%s</span>%s</div>' % (
                name, esc(a["status"]), esc(pt(lang, "status_" + a["status"])),
                ' <span class="muted small">%s</span>' % esc(pt(lang, "newest", version=vs[0]["version"])) if vs else ""))
            if a["review_note"]:
                out.append('<p class="note">%s</p>' % esc(pt(lang, "review_note", note=a["review_note"])))
            out.append(
                '<details><summary>%s</summary><form method="post" action="/account/addon" '
                'enctype="multipart/form-data" class="stack">%s<input type="hidden" name="name" value="%s">'
                '<label>%s<input name="title" maxlength="100" value="%s"></label>'
                '<label>%s<input name="homepage" type="url" maxlength="300" pattern="https://.+" value="%s"></label>'
                '<label>%s<input name="license" maxlength="60" value="%s"></label>'
                '<label>%s<textarea name="description" rows="8">%s</textarea></label>'
                '<label>%s<input name="logo" type="file" accept="image/png"></label>'
                '<p><button class="btn primary" type="submit">%s</button></p></form></details></li>' % (
                    esc(pt(lang, "edit")), self.hidden(lang, csrf), esc(a["name"]),
                    esc(pt(lang, "f_title")), esc(a["title"]), esc(pt(lang, "f_homepage")), esc(a["homepage"]),
                    esc(pt(lang, "f_license")), esc(a["license"]), esc(pt(lang, "f_description")),
                    esc(a["description"]), esc(pt(lang, "f_logo")), esc(pt(lang, "save"))))
        out.append("</ul>")

        out.append('<h2 id="keys">%s</h2><p>%s</p>' % (esc(pt(lang, "tokens_title")), esc(pt(lang, "tokens_lead"))))
        if new_token:
            out.append('<div class="flash good"><p>%s</p><pre class="token"><code>%s</code></pre></div>' % (
                esc(pt(lang, "token_new")), esc(new_token)))
        tokens = self.db.api_tokens(user["id"])
        if tokens:
            out.append('<table class="keys"><tbody>')
            for t in tokens:
                used = pt(lang, "token_used", date=pages.date_text(t["last_used"], lang)) if t["last_used"] else \
                    pt(lang, "token_never")
                out.append('<tr><td><strong>%s</strong></td><td><code>%s</code></td><td class="muted small">%s · %s'
                           '</td><td><form method="post" action="/account/token/revoke">%s<input type="hidden" '
                           'name="id" value="%d"><button class="btn ghost small" type="submit">%s</button></form>'
                           '</td></tr>' % (esc(t["name"]), esc(t["hint"]), esc(pages.date_text(t["created"], lang)),
                                           esc(used), self.hidden(lang, csrf), t["id"], esc(pt(lang, "token_revoke"))))
            out.append("</tbody></table>")
        else:
            out.append('<p class="muted">%s</p>' % esc(pt(lang, "token_none")))
        out.append('<form method="post" action="/account/token" class="inline">%s<label class="sr">%s</label>'
                   '<input name="name" maxlength="60" placeholder="%s"><button class="btn" type="submit">%s</button>'
                   '</form>' % (self.hidden(lang, csrf), esc(pt(lang, "token_name")), esc(pt(lang, "token_name")),
                                esc(pt(lang, "token_create"))))
        url = self.cfg.public_url
        out.append('<h2>%s</h2><p>%s</p><pre><code>claude mcp add --transport http forever-addons %s/mcp \\\n'
                   '  --header "Authorization: Bearer fa_…"</code></pre></section>' % (
                       esc(pt(lang, "ai_title")), esc(pt(lang, "ai_lead")), esc(url)))
        return "".join(out)

    def upload_body(self, lang, csrf, flash, result):
        p = pages.prefix(lang)
        out = ['<section class="portal narrow"><h1>%s</h1><p class="lead">%s</p>' % (
            esc(pt(lang, "upload_title")), esc(pt(lang, "upload_lead")))]
        if flash:
            out.append('<p class="flash %s">%s</p>' % (flash[0], esc(flash[1])))
        if result:
            key = "result_published" if result.get("page") else "result_pending"
            out.append('<div class="flash good"><p>%s</p>%s</div>' % (
                esc(pt(lang, key, name=result["addon"], version=result["version"])),
                '<p><a class="btn" href="%s/addons/%s">%s</a></p>' % (p, quote(result["addon"]),
                                                                       esc(pt(lang, "open_page")))
                if result.get("page") else ""))
        out.append(
            '<form method="post" action="/upload" enctype="multipart/form-data" class="stack upload">%s'
            '<label>%s<input name="zip" type="file" accept=".zip,application/zip" required></label>'
            '<label>%s<input name="name" maxlength="64" pattern="[!A-Za-z0-9_][A-Za-z0-9_.!+\\-]*"></label>'
            '<label>%s<textarea name="changelog" rows="5"></textarea></label>'
            '<p><button class="btn primary" type="submit">%s</button></p></form>' % (
                self.hidden(lang, csrf), esc(pt(lang, "f_zip")), esc(pt(lang, "f_name")),
                esc(pt(lang, "f_changelog")), esc(pt(lang, "upload_button"))))
        out.append('<h2>%s</h2><ul class="rules">%s</ul>' % (esc(pt(lang, "rules_title")), "".join(
            "<li>%s</li>" % esc(pt(lang, k)) for k in ("rule_folder", "rule_version", "rule_size", "rule_review"))))
        url = self.cfg.public_url
        out.append('<h2>%s</h2><p>%s</p><pre><code>curl -H "Authorization: Bearer fa_…" \\\n'
                   '  --data-binary @MyAddon.zip "%s/api/v1/upload"</code></pre></section>' % (
                       esc(pt(lang, "api_title")), esc(pt(lang, "api_lead")), esc(url)))
        return "".join(out)

    def admin_body(self, lang, csrf):
        url = self.cfg.public_url
        p = pages.prefix(lang)
        hid = self.hidden(lang, csrf)

        def button(action, label, name="", extra="", cls="btn ghost small", note=False):
            return ('<form method="post" action="/admin/action" class="inline">%s<input type="hidden" name="action" '
                    'value="%s"><input type="hidden" name="name" value="%s">%s%s<button class="%s" type="submit">%s'
                    '</button></form>' % (hid, action, esc(name), extra,
                                          '<input name="note" maxlength="2000" placeholder="%s">' % esc(
                                              at(lang, "note")) if note else "", cls, esc(label)))

        out = ['<section class="portal"><h1>%s</h1>' % esc(at(lang, "admin_title")),
               '<h2>%s</h2>' % esc(at(lang, "queue_title"))]
        queue = self.queue()
        if not queue:
            out.append('<p class="muted">%s</p>' % esc(at(lang, "queue_empty")))
        for a in queue:
            out.append('<article class="review"><h3>%s <span class="muted small">%s %s · %s %s</span></h3>' % (
                esc(a["name"]), esc(at(lang, "author")), esc(a["author"]), esc(at(lang, "uploaded")),
                esc(pages.date_text(a["uploaded"], lang))))
            for v in a["versions"]:
                out.append('<p><strong>%s</strong> · %s · <a href="%s">%s</a> · <code>%s</code></p>' % (
                    esc(v["version"]), esc(at(lang, "files", n=v.get("files") or 0, size=size_text(v["size"]))),
                    esc(v["download"]), esc(at(lang, "download")), esc(v["sha256"][:16])))
                toc = v.get("toc") or {}
                out.append('<details><summary>%s</summary><pre>%s</pre></details>' % (
                    esc(at(lang, "toc")), esc("\n".join("%s: %s" % kv for kv in toc.items()))))
                if v["changelog"]:
                    out.append('<pre class="changelog">%s</pre>' % esc(v["changelog"]))
            if a["description"]:
                out.append('<details><summary>README</summary><pre>%s</pre></details>' % esc(a["description"]))
            if a["reviews"]:
                out.append('<h4>%s</h4><ul>%s</ul>' % (esc(at(lang, "reviews")), "".join(
                    '<li><strong>%s</strong> %s: %s</li>' % (esc(r["reviewer"]), esc(r["verdict"]), esc(r["note"]))
                    for r in a["reviews"])))
            out.append('<div class="actions">%s%s%s%s</div></article>' % (
                button("approve", at(lang, "approve"), a["name"], cls="btn primary small"),
                button("reject", at(lang, "reject"), a["name"], note=True),
                button("delete", at(lang, "delete"), a["name"]),
                button("block", at(lang, "block"), "", '<input type="hidden" name="user" value="%d">' % a["author_id"])))

        out.append('<h2>%s</h2><table class="admin"><tbody>' % esc(at(lang, "all_title")))
        for a in self.db.all("SELECT a.name, a.status, a.updated, u.battletag, u.id AS uid FROM addons a "
                             "JOIN users u ON u.id = a.owner_id ORDER BY a.updated DESC LIMIT 300"):
            vs = self.db.versions(a["name"])
            versions = " ".join(
                '%s%s' % (esc(v["version"]), button(
                    "restore_version" if v["status"] == "hidden" else "hide_version",
                    at(lang, "restore_version" if v["status"] == "hidden" else "hide_version"), a["name"],
                    '<input type="hidden" name="version" value="%s">' % esc(v["version"])))
                for v in vs[:5] if v["status"] in ("published", "hidden"))
            toggle = button("restore", at(lang, "restore"), a["name"]) if a["status"] in ("hidden", "rejected") else \
                button("hide", at(lang, "hide"), a["name"]) if a["status"] == "approved" else ""
            out.append('<tr><td><a href="%s/addons/%s">%s</a></td><td><span class="status s-%s">%s</span></td>'
                       '<td>%s</td><td class="small">%s</td><td>%s</td></tr>' % (
                           p, quote(a["name"]), esc(a["name"]), esc(a["status"]), esc(pt(lang, "status_" + a["status"])),
                           esc(a["battletag"]), versions, toggle))
        out.append('</tbody></table>')

        out.append('<h2>%s</h2><table class="admin"><tbody>' % esc(at(lang, "users_title")))
        for u in self.db.users(200):
            act = "" if u["role"] == "owner" else button(
                "unblock" if u["blocked"] else "block", at(lang, "unblock" if u["blocked"] else "block_user"), "",
                '<input type="hidden" name="user" value="%d">' % u["id"])
            out.append('<tr><td>%s</td><td class="muted small">%s</td><td>%s</td><td>%d</td><td>%s</td></tr>' % (
                esc(u["battletag"]), esc(u["bnet_id"]), esc(u["role"] + (" · blocked" if u["blocked"] else "")),
                u["addons"], act))
        out.append('</tbody></table>')

        out.append('<h2>%s</h2><table class="admin log"><tbody>' % esc(at(lang, "audit_title")))
        for e in self.db.audit(60):
            out.append('<tr><td class="small muted">%s</td><td>%s</td><td>%s</td><td>%s</td><td class="small">%s</td>'
                       '</tr>' % (esc(e["at"].replace("T", " ")[:16]), esc(e["battletag"] or ""), esc(e["action"]),
                                  esc(e["target"]), esc(e["detail"][:200])))
        out.append('</tbody></table><p class="small muted">API: <code>%s/api/v1</code></p></section>' % esc(url))
        return "".join(out)


def unquote_part(part):
    return urllib.parse.unquote(part)


def api_help(url):
    return {
        "about": "The Forever Addons catalog's API. Authenticate with an API key from %s/account as the header "
                 "'Authorization: Bearer <key>'. Uploads take the addon's zip as the request body." % url,
        "calls": {
            "GET /api/v1/me": "your account and addons",
            "POST /api/v1/upload?name=&version=&changelog=": "upload a zip (body: the zip). name: the addon's folder "
                                                             "when the zip has several; version: when the toc has "
                                                             "none",
            "POST /api/v1/upload-url": "{url, name?, changelog?}: upload a .zip from a GitHub release",
            "POST /api/v1/slots": "{name?, changelog?}: a one-time upload address that needs no key "
                                  "(PUT the zip there within an hour)",
            "GET /api/v1/addons": "your addons with their versions and review status",
            "PATCH /api/v1/addons/<name>": "{title?, description?, homepage?, license?, kind?}",
            "PUT /api/v1/addons/<name>/logo": "body: a PNG up to 1 MB",
            "GET|POST /api/v1/tokens, DELETE /api/v1/tokens/<id>": "your API keys",
            "GET /api/v1/admin/queue": "(site owner) addons waiting for review",
            "POST /api/v1/admin/addons/<name>/<approve|reject|hide|restore|delete>": "(site owner) {note?}; "
                                                                             "delete frees the name",
            "POST /api/v1/admin/addons/<name>/versions/<version>/<hide|restore>": "(site owner)",
            "POST /api/v1/admin/users/<id or BattleTag>/<block|unblock>": "(site owner)",
            "POST /api/v1/admin/reviews": "(site owner) {name, version?, verdict: ok|concern|reject|note, note, "
                                          "reviewer?}: a review note, e.g. from an AI reviewer",
        },
        "mcp": "%s/mcp (the same key as an Authorization header enables the upload tools)" % url,
    }
