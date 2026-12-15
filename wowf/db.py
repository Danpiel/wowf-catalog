"""The catalog's own data: accounts, sessions, API tokens, uploaded addons and their versions, moderation and the
audit log, in one SQLite file (WAL, so the old and the new server of a code switch can both use it).

Everything that changes the catalog's pages bumps a counter (meta.generation); each server reads it every few
seconds and makes its pages again when it moved."""

import contextlib
import datetime
import hashlib
import json
import os
import secrets
import sqlite3
import threading

SCHEMA = """
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    bnet_id TEXT NOT NULL UNIQUE,
    battletag TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    blocked INTEGER NOT NULL DEFAULT 0,
    created TEXT NOT NULL,
    last_login TEXT
);
CREATE TABLE IF NOT EXISTS sessions (
    hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf TEXT NOT NULL,
    created TEXT NOT NULL,
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS oauth_states (
    hash TEXT PRIMARY KEY,
    next TEXT NOT NULL,
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    hash TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    hint TEXT NOT NULL,
    created TEXT NOT NULL,
    last_used TEXT
);
CREATE TABLE IF NOT EXISTS addons (
    name TEXT PRIMARY KEY COLLATE NOCASE,
    owner_id INTEGER NOT NULL REFERENCES users(id),
    status TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'addon',
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    homepage TEXT NOT NULL DEFAULT '',
    license TEXT NOT NULL DEFAULT '',
    logo BLOB,
    review_note TEXT NOT NULL DEFAULT '',
    created TEXT NOT NULL,
    updated TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS versions (
    id INTEGER PRIMARY KEY,
    addon TEXT NOT NULL COLLATE NOCASE REFERENCES addons(name) ON DELETE CASCADE,
    version TEXT NOT NULL COLLATE NOCASE,
    status TEXT NOT NULL,
    file TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    size INTEGER NOT NULL,
    meta TEXT NOT NULL,
    changelog TEXT NOT NULL DEFAULT '',
    uploader_id INTEGER NOT NULL REFERENCES users(id),
    created TEXT NOT NULL,
    UNIQUE (addon, version)
);
CREATE TABLE IF NOT EXISTS reviews (
    id INTEGER PRIMARY KEY,
    addon TEXT NOT NULL COLLATE NOCASE,
    version_id INTEGER,
    reviewer TEXT NOT NULL,
    verdict TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS upload_slots (
    hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    changelog TEXT NOT NULL DEFAULT '',
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS audit (
    id INTEGER PRIMARY KEY,
    at TEXT NOT NULL,
    user_id INTEGER,
    action TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    detail TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS versions_addon ON versions (addon, created);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id);
CREATE INDEX IF NOT EXISTS reviews_addon ON reviews (addon, created);
"""

# addons.status: pending (first version waits for the site owner), approved, rejected, hidden (taken down)
# versions.status: published, pending (its addon waits), rejected, hidden


def now():
    return datetime.datetime.now(datetime.timezone.utc).replace(microsecond=0)


def iso(t):
    return t.isoformat().replace("+00:00", "Z")


def now_iso():
    return iso(now())


def later(seconds):
    return iso(now() + datetime.timedelta(seconds=seconds))


def digest(token):
    """What the database keeps of a secret token: its SHA-256, never the token."""
    return hashlib.sha256(token.encode("utf-8")).hexdigest()


def new_token(prefix=""):
    return prefix + secrets.token_urlsafe(32)


class DB:
    """One SQLite file; a connection per thread (the server answers each request in its own thread)."""

    def __init__(self, path):
        self.path = path
        self.local = threading.local()
        os.makedirs(os.path.dirname(os.path.abspath(path)), exist_ok=True)
        c = self.conn()
        c.executescript(SCHEMA)  # (executescript commits by itself, so it runs outside tx())
        c.execute("INSERT OR IGNORE INTO meta (key, value) VALUES ('generation', '0')")

    def conn(self):
        c = getattr(self.local, "conn", None)
        if c is None:
            c = sqlite3.connect(self.path, timeout=15, isolation_level=None, check_same_thread=False)
            c.row_factory = sqlite3.Row
            c.execute("PRAGMA journal_mode=WAL")
            c.execute("PRAGMA foreign_keys=ON")
            c.execute("PRAGMA synchronous=NORMAL")
            c.execute("PRAGMA busy_timeout=15000")
            self.local.conn = c
        return c

    @contextlib.contextmanager
    def tx(self):
        """A write transaction (BEGIN IMMEDIATE, so two writers wait for each other instead of failing)."""
        c = self.conn()
        c.execute("BEGIN IMMEDIATE")
        try:
            yield c
        except BaseException:
            c.execute("ROLLBACK")
            raise
        c.execute("COMMIT")

    def one(self, sql, *args):
        row = self.conn().execute(sql, args).fetchone()
        return dict(row) if row else None

    def all(self, sql, *args):
        return [dict(r) for r in self.conn().execute(sql, args).fetchall()]

    def close(self):
        c = getattr(self.local, "conn", None)
        if c is not None:
            c.close()
            self.local.conn = None

    # ------------------------------------------------------------------ the pages' counter

    def generation(self):
        row = self.one("SELECT value FROM meta WHERE key = 'generation'")
        return int(row["value"]) if row else 0

    @staticmethod
    def bump(c):
        c.execute("UPDATE meta SET value = CAST(value AS INTEGER) + 1 WHERE key = 'generation'")

    @staticmethod
    def log(c, user_id, action, target="", detail=None):
        if detail is not None and not isinstance(detail, str):
            detail = json.dumps(detail, ensure_ascii=False)
        c.execute("INSERT INTO audit (at, user_id, action, target, detail) VALUES (?, ?, ?, ?, ?)",
                  (now_iso(), user_id, action, target, detail or ""))

    # ------------------------------------------------------------------ users

    def login(self, bnet_id, battletag, owner):
        """The user with this Battle.net account, made on the first sign-in; owner makes them the site owner."""
        bnet_id = str(bnet_id)
        with self.tx() as c:
            row = c.execute("SELECT * FROM users WHERE bnet_id = ?", (bnet_id,)).fetchone()
            if row is None:
                c.execute("INSERT INTO users (bnet_id, battletag, role, created, last_login) VALUES (?, ?, ?, ?, ?)",
                          (bnet_id, battletag, "owner" if owner else "user", now_iso(), now_iso()))
                uid = c.execute("SELECT last_insert_rowid()").fetchone()[0]
                self.log(c, uid, "user.create", battletag, {"owner": bool(owner)})
            else:
                uid = row["id"]
                role = "owner" if owner else ("user" if row["role"] == "owner" else row["role"])
                c.execute("UPDATE users SET battletag = ?, role = ?, last_login = ? WHERE id = ?",
                          (battletag, role, now_iso(), uid))
                if role != row["role"]:
                    self.log(c, uid, "user.role", battletag, {"role": role})
        return self.user(uid)

    def user(self, uid):
        return self.one("SELECT * FROM users WHERE id = ?", uid)

    def find_user(self, key):
        """A user by id, Battle.net account id or BattleTag (any case)."""
        key = str(key or "").strip()
        if not key:
            return None
        if key.isdigit():
            row = self.one("SELECT * FROM users WHERE id = ?", int(key)) or self.one(
                "SELECT * FROM users WHERE bnet_id = ?", key)
            if row:
                return row
        return self.one("SELECT * FROM users WHERE battletag = ? COLLATE NOCASE", key)

    def set_blocked(self, actor, uid, blocked):
        """Blocks (or unblocks) a user: a blocked one can't sign in or upload, and their addons leave the catalog."""
        with self.tx() as c:
            c.execute("UPDATE users SET blocked = ? WHERE id = ? AND role != 'owner'", (1 if blocked else 0, uid))
            changed = c.execute("SELECT changes()").fetchone()[0]
            if changed:
                if blocked:
                    c.execute("DELETE FROM sessions WHERE user_id = ?", (uid,))
                    c.execute("DELETE FROM tokens WHERE user_id = ?", (uid,))
                    c.execute("DELETE FROM upload_slots WHERE user_id = ?", (uid,))
                self.log(c, actor, "user.block" if blocked else "user.unblock", str(uid))
                self.bump(c)
        return bool(changed)

    # ------------------------------------------------------------------ sessions

    def new_session(self, uid, days=30):
        token, csrf = new_token(), secrets.token_urlsafe(24)
        with self.tx() as c:
            c.execute("DELETE FROM sessions WHERE expires < ?", (now_iso(),))
            c.execute("INSERT INTO sessions (hash, user_id, csrf, created, expires) VALUES (?, ?, ?, ?, ?)",
                      (digest(token), uid, csrf, now_iso(), later(days * 86400)))
        return token

    def session(self, token):
        """(user, csrf) for a session cookie's token, or (None, None)."""
        if not token or len(token) > 200:
            return None, None
        row = self.one("SELECT s.csrf, s.expires, u.* FROM sessions s JOIN users u ON u.id = s.user_id "
                       "WHERE s.hash = ?", digest(token))
        if not row or row["expires"] < now_iso() or row["blocked"]:
            return None, None
        csrf = row.pop("csrf")
        row.pop("expires")
        return row, csrf

    def end_session(self, token):
        with self.tx() as c:
            c.execute("DELETE FROM sessions WHERE hash = ?", (digest(token or ""),))

    MAX_STATES = 5000  # sign-ins started in the last ten minutes (anyone can start one)

    def new_state(self, next_path):
        state = secrets.token_urlsafe(24)
        with self.tx() as c:
            c.execute("DELETE FROM oauth_states WHERE expires < ?", (now_iso(),))
            if c.execute("SELECT COUNT(*) FROM oauth_states").fetchone()[0] >= self.MAX_STATES:
                raise OverflowError("too many sign-ins at once")
            c.execute("INSERT INTO oauth_states (hash, next, expires) VALUES (?, ?, ?)",
                      (digest(state), next_path, later(600)))
        return state

    def take_state(self, state):
        """The path a sign-in started from, once, for a state that is known and not expired; else None."""
        if not state or len(state) > 200:
            return None
        with self.tx() as c:
            row = c.execute("SELECT next, expires FROM oauth_states WHERE hash = ?", (digest(state),)).fetchone()
            c.execute("DELETE FROM oauth_states WHERE hash = ?", (digest(state),))
        if not row or row["expires"] < now_iso():
            return None
        return row["next"]

    # ------------------------------------------------------------------ API tokens

    MAX_TOKENS = 10

    def new_api_token(self, uid, name):
        """A new personal API token: (token, id). The token is shown once; only its hash is kept."""
        token = new_token("fa_")
        with self.tx() as c:
            n = c.execute("SELECT COUNT(*) FROM tokens WHERE user_id = ?", (uid,)).fetchone()[0]
            if n >= self.MAX_TOKENS:
                raise ValueError("too many tokens")
            c.execute("INSERT INTO tokens (user_id, hash, name, hint, created) VALUES (?, ?, ?, ?, ?)",
                      (uid, digest(token), name[:60] or "token", token[:7] + "…" + token[-4:], now_iso()))
            tid = c.execute("SELECT last_insert_rowid()").fetchone()[0]
            self.log(c, uid, "token.create", str(tid), {"name": name[:60]})
        return token, tid

    def token_user(self, token):
        if not token or not token.startswith("fa_") or len(token) > 200:
            return None
        row = self.one("SELECT t.id AS token_id, t.last_used, u.* FROM tokens t JOIN users u ON u.id = t.user_id "
                       "WHERE t.hash = ?", digest(token))
        if not row or row["blocked"]:
            return None
        if (row["last_used"] or "")[:13] != now_iso()[:13]:  # (once an hour is enough)
            with self.tx() as c:
                c.execute("UPDATE tokens SET last_used = ? WHERE id = ?", (now_iso(), row["token_id"]))
        row.pop("token_id")
        row.pop("last_used")
        return row

    def api_tokens(self, uid):
        return self.all("SELECT id, name, hint, created, last_used FROM tokens WHERE user_id = ? ORDER BY id", uid)

    def revoke_token(self, uid, tid):
        with self.tx() as c:
            c.execute("DELETE FROM tokens WHERE id = ? AND user_id = ?", (tid, uid))
            ok = c.execute("SELECT changes()").fetchone()[0]
            if ok:
                self.log(c, uid, "token.revoke", str(tid))
        return bool(ok)

    # ------------------------------------------------------------------ upload slots (one-time upload addresses)

    def new_slot(self, uid, name="", changelog="", seconds=3600):
        token = new_token("up_")
        with self.tx() as c:
            c.execute("DELETE FROM upload_slots WHERE expires < ?", (now_iso(),))
            c.execute("INSERT INTO upload_slots (hash, user_id, name, changelog, expires) VALUES (?, ?, ?, ?, ?)",
                      (digest(token), uid, name or "", changelog or "", later(seconds)))
        return token

    def take_slot(self, token):
        """The slot's {user, name, changelog}, once; None for an unknown, used or expired one."""
        if not token or len(token) > 200:
            return None
        with self.tx() as c:
            row = c.execute("SELECT * FROM upload_slots WHERE hash = ?", (digest(token),)).fetchone()
            c.execute("DELETE FROM upload_slots WHERE hash = ?", (digest(token),))
        if not row or row["expires"] < now_iso():
            return None
        user = self.user(row["user_id"])
        if not user or user["blocked"]:
            return None
        return {"user": user, "name": row["name"], "changelog": row["changelog"]}

    # ------------------------------------------------------------------ addons and versions

    def addon(self, name):
        return self.one("SELECT * FROM addons WHERE name = ?", name)

    def versions(self, name, statuses=None):
        rows = self.all("SELECT * FROM versions WHERE addon = ? ORDER BY created DESC, id DESC", name)
        return [r for r in rows if statuses is None or r["status"] in statuses]

    def version(self, name, version):
        return self.one("SELECT * FROM versions WHERE addon = ? AND version = ?", name, version)

    def addons_of(self, uid):
        return self.all("SELECT * FROM addons WHERE owner_id = ? ORDER BY name", uid)

    def published(self):
        """[(addon row, its newest published version row, owner row)] for the catalog."""
        out = []
        for a in self.all("SELECT a.*, u.battletag AS owner_tag, u.role AS owner_role FROM addons a "
                          "JOIN users u ON u.id = a.owner_id WHERE a.status = 'approved' AND u.blocked = 0 "
                          "ORDER BY a.name"):
            v = self.one("SELECT * FROM versions WHERE addon = ? AND status = 'published' "
                         "ORDER BY created DESC, id DESC LIMIT 1", a["name"])
            if v:
                out.append((a, v))
        return out

    def queue(self):
        """Addons waiting for the site owner, oldest first, each with its pending versions and reviews."""
        out = []
        for a in self.all("SELECT a.*, u.battletag AS owner_tag, u.id AS owner_uid FROM addons a "
                          "JOIN users u ON u.id = a.owner_id WHERE a.status = 'pending' AND u.blocked = 0 "
                          "ORDER BY a.created"):
            a.pop("logo", None)
            a["versions"] = self.versions(a["name"], ("pending",))
            a["reviews"] = self.all("SELECT * FROM reviews WHERE addon = ? ORDER BY created", a["name"])
            out.append(a)
        return out

    def add_version(self, user, info, file_name, sha256, size, changelog, owner_names):
        """Records an upload that passed the checks. info is uploads.inspect()'s result. Returns the version row
        and the addon row as they are now. Raises PermissionError / LookupError / ValueError (the message says why)."""
        name, version = info["name"], info["version"]
        is_owner = user["role"] == "owner"
        with self.tx() as c:
            addon = c.execute("SELECT * FROM addons WHERE name = ?", (name,)).fetchone()
            for folder in info["folders"]:
                if folder.lower() == name.lower():
                    continue
                other = c.execute("SELECT owner_id FROM addons WHERE name = ?", (folder,)).fetchone()
                if other and other["owner_id"] != user["id"] or (folder.lower() in owner_names and not is_owner):
                    raise PermissionError("folder %s belongs to another addon in the catalog" % folder)
            if name.lower() in owner_names and not is_owner:
                raise PermissionError("the name %s belongs to an addon of the site owner" % name)
            if addon is None:
                status = "approved" if is_owner else "pending"
                c.execute("INSERT INTO addons (name, owner_id, status, kind, title, description, homepage, license, "
                          "created, updated) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                          (name, user["id"], status, info.get("kind", "addon"), info.get("title", ""),
                           info.get("description", ""), info.get("homepage", ""), info.get("license", ""),
                           now_iso(), now_iso()))
                self.log(c, user["id"], "addon.create", name, {"status": status})
            else:
                if addon["owner_id"] != user["id"] and not is_owner:
                    raise PermissionError("the addon %s belongs to another author" % addon["name"])
                if addon["status"] == "hidden" and not is_owner:
                    raise PermissionError("the addon %s was taken down by the site owner" % addon["name"])
                status = addon["status"]
                if status == "rejected":
                    status = "approved" if is_owner else "pending"  # (a new version asks again)
                    c.execute("UPDATE addons SET status = ?, updated = ? WHERE name = ?", (status, now_iso(), name))
                    self.log(c, user["id"], "addon.resubmit", name, {"status": status})
                name = addon["name"]
            if c.execute("SELECT 1 FROM versions WHERE addon = ? AND version = ?", (name, version)).fetchone():
                raise LookupError("version %s of %s is already uploaded: raise the version in the toc" % (version, name))
            # Only an addon's first version waits for the site owner; once the addon is approved, new versions go
            # out at once. (An upload to a hidden addon can only be the site owner's; the addon stays hidden.)
            vstatus = "published" if is_owner or status in ("approved", "hidden") else "pending"
            meta = {k: info[k] for k in ("folders", "flavors", "interface", "toc", "notes", "title", "author",
                                         "dependencies", "optional_dependencies", "curseforge", "files",
                                         "unpacked") if k in info}
            c.execute("INSERT INTO versions (addon, version, status, file, sha256, size, meta, changelog, uploader_id, "
                      "created) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                      (name, version, vstatus, file_name, sha256, size, json.dumps(meta, ensure_ascii=False),
                       changelog or "", user["id"], now_iso()))
            vid = c.execute("SELECT last_insert_rowid()").fetchone()[0]
            c.execute("UPDATE addons SET updated = ? WHERE name = ?", (now_iso(), name))
            if addon and not addon["title"] and info.get("title"):
                c.execute("UPDATE addons SET title = ? WHERE name = ?", (info["title"], name))
            self.log(c, user["id"], "version.upload", "%s %s" % (name, version), {"status": vstatus, "sha256": sha256})
            if vstatus == "published":
                self.bump(c)
        return self.one("SELECT * FROM versions WHERE id = ?", vid), self.addon(name)

    def update_info(self, user, name, fields):
        allowed = {"title", "description", "homepage", "license", "kind"}
        fields = {k: v for k, v in fields.items() if k in allowed}
        with self.tx() as c:
            addon = c.execute("SELECT * FROM addons WHERE name = ?", (name,)).fetchone()
            if not addon:
                raise LookupError("no addon named %s" % name)
            if addon["owner_id"] != user["id"] and user["role"] != "owner":
                raise PermissionError("the addon %s belongs to another author" % addon["name"])
            for k, v in fields.items():
                c.execute("UPDATE addons SET %s = ?, updated = ? WHERE name = ?" % k, (v, now_iso(), addon["name"]))
            if fields:
                self.log(c, user["id"], "addon.edit", addon["name"], sorted(fields))
                self.bump(c)
        return self.addon(name)

    def set_logo(self, user, name, png):
        with self.tx() as c:
            addon = c.execute("SELECT owner_id, name FROM addons WHERE name = ?", (name,)).fetchone()
            if not addon:
                raise LookupError("no addon named %s" % name)
            if addon["owner_id"] != user["id"] and user["role"] != "owner":
                raise PermissionError("the addon %s belongs to another author" % addon["name"])
            c.execute("UPDATE addons SET logo = ?, updated = ? WHERE name = ?", (png, now_iso(), addon["name"]))
            self.log(c, user["id"], "addon.logo", addon["name"], {"bytes": len(png or b"")})
            self.bump(c)

    # ------------------------------------------------------------------ moderation (the site owner)

    def moderate(self, actor, name, action, note=""):
        """approve / reject / hide / restore an addon. Approving publishes its waiting versions."""
        status = {"approve": "approved", "reject": "rejected", "hide": "hidden", "restore": "approved"}[action]
        with self.tx() as c:
            addon = c.execute("SELECT * FROM addons WHERE name = ?", (name,)).fetchone()
            if not addon:
                raise LookupError("no addon named %s" % name)
            name = addon["name"]
            c.execute("UPDATE addons SET status = ?, review_note = ?, updated = ? WHERE name = ?",
                      (status, note or "", now_iso(), name))
            if action == "approve":
                c.execute("UPDATE versions SET status = 'published' WHERE addon = ? AND status = 'pending'", (name,))
            elif action == "reject":
                c.execute("UPDATE versions SET status = 'rejected' WHERE addon = ? AND status = 'pending'", (name,))
            c.execute("INSERT INTO reviews (addon, version_id, reviewer, verdict, note, created) VALUES (?, ?, ?, ?, ?, ?)",
                      (name, None, "owner:%s" % actor, action, note or "", now_iso()))
            self.log(c, actor, "addon." + action, name, {"note": note} if note else None)
            self.bump(c)
        return self.addon(name)

    def delete_addon(self, actor, name):
        """Removes an addon with all its versions and reviews (spam, a name taken in bad faith): its name is free
        again. Returns the removed addon's name; the caller removes its zips."""
        with self.tx() as c:
            addon = c.execute("SELECT name FROM addons WHERE name = ?", (name,)).fetchone()
            if not addon:
                raise LookupError("no addon named %s" % name)
            name = addon["name"]
            c.execute("DELETE FROM versions WHERE addon = ?", (name,))
            c.execute("DELETE FROM reviews WHERE addon = ?", (name,))
            c.execute("DELETE FROM addons WHERE name = ?", (name,))
            self.log(c, actor, "addon.delete", name)
            self.bump(c)
        return name

    def set_version_status(self, actor, name, version, hidden):
        with self.tx() as c:
            row = c.execute("SELECT * FROM versions WHERE addon = ? AND version = ?", (name, version)).fetchone()
            if not row:
                raise LookupError("no version %s of %s" % (version, name))
            status = "hidden" if hidden else "published"
            c.execute("UPDATE versions SET status = ? WHERE id = ?", (status, row["id"]))
            self.log(c, actor, "version.hide" if hidden else "version.restore", "%s %s" % (row["addon"], version))
            self.bump(c)
        return self.one("SELECT * FROM versions WHERE id = ?", row["id"])

    def add_review(self, reviewer, name, version, verdict, note):
        """A reviewer's note on an addon (or one version): the place an automatic (AI) reviewer writes to. It
        changes nothing by itself; the site owner reads it in the queue."""
        addon = self.addon(name)
        if not addon:
            raise LookupError("no addon named %s" % name)
        vid = None
        if version:
            v = self.version(addon["name"], version)
            if not v:
                raise LookupError("no version %s of %s" % (version, addon["name"]))
            vid = v["id"]
        with self.tx() as c:
            c.execute("INSERT INTO reviews (addon, version_id, reviewer, verdict, note, created) VALUES (?, ?, ?, ?, ?, ?)",
                      (addon["name"], vid, reviewer[:80], verdict[:20], (note or "")[:20000], now_iso()))
            rid = c.execute("SELECT last_insert_rowid()").fetchone()[0]
        return rid

    def audit(self, limit=100):
        return self.all("SELECT a.*, u.battletag FROM audit a LEFT JOIN users u ON u.id = a.user_id "
                        "ORDER BY a.id DESC LIMIT ?", limit)

    def users(self, limit=500):
        return self.all("SELECT u.*, (SELECT COUNT(*) FROM addons a WHERE a.owner_id = u.id) AS addons "
                        "FROM users u ORDER BY u.id DESC LIMIT ?", limit)
