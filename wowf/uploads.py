"""Uploaded addons: checking a zip and repacking it, fetching one from a GitHub release, and the catalog records of
the published ones (the same fields sources.read_addon gives a GitHub-tracked addon, with "source": "upload").

A zip is taken apart and packed again, so the file people download holds only the addon folders, with nothing the
game can't use: no paths outside the folders, no links, no programs, no hidden files."""

import base64
import hashlib
import json
import os
import re
import tempfile
import urllib.error
import urllib.request
import zipfile
from urllib.parse import quote, urlsplit

from .markup import markdown
from .sources import LOCALES, USER_AGENT, flavors_of, parse_toc, strip_colors

MAX_ZIP = 25 << 20  # the upload
MAX_UNPACKED = 200 << 20  # all files, unpacked
MAX_ENTRY = 64 << 20  # one file, unpacked
MAX_FILES = 5000
MAX_LOGO = 1 << 20
MAX_TEXT = 100_000  # description, changelog
PNG = b"\x89PNG\r\n\x1a\n"

# What an addon may ship. Anything else (programs, scripts for the system, archives) is refused.
ALLOWED = {
    "lua", "xml", "toc", "tga", "blp", "ttf", "otf", "ogg", "mp3", "wav", "txt", "md", "markdown", "html", "htm",
    "json", "yml", "yaml", "png", "jpg", "jpeg", "gif", "bmp", "m2", "skin", "anim", "bls", "csv", "tsv", "cfg", "ini",
    "svg", "lic", "license", "pkgmeta", "luacheckrc", "rst", "adoc", "properties", "db2", "dbc", "wtf",
}
JUNK_DIRS = {"__MACOSX", ".git", ".github", ".svn", ".hg", ".idea", ".vscode", ".release"}
JUNK_FILES = {".DS_Store", "Thumbs.db", "desktop.ini", "ehthumbs.db"}
NAME = re.compile(r"^[!A-Za-z0-9_][A-Za-z0-9_.!+-]{0,63}$")
VERSION = re.compile(r"^[0-9A-Za-z][0-9A-Za-z._+~-]{0,39}$")
GITHUB_RELEASE = re.compile(r"^/[\w.-]+/[\w.-]+/releases/download/[^/]+/[^/]+\.zip$", re.I)
GITHUB_HOSTS = {"github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com",
                "codeload.github.com"}


class UploadError(ValueError):
    """An upload that can't go in; the message tells its author what to change."""


def valid_name(name):
    return bool(NAME.match(name or "")) and not name.endswith(".") and not re.search(r"\.(json|md|png)$", name, re.I)


def tag_name(battletag):
    """A BattleTag without its number (Name#1234 -> Name): what the catalog shows as an uploader's name."""
    return (battletag or "").split("#")[0]


def clean_path(name):
    """A zip entry's path as a list of parts, or None for a path that points outside the archive."""
    name = name.replace("\\", "/")
    if name.startswith("/") or re.match(r"^[A-Za-z]:", name) or any(ord(ch) < 32 for ch in name):
        return None
    parts = [p for p in name.split("/") if p != ""]
    if not parts or any(p in (".", "..") for p in parts):
        return None
    return parts


def is_junk(parts):
    return any(p in JUNK_DIRS or p.startswith(".") for p in parts[:-1]) or parts[-1] in JUNK_FILES or \
        parts[-1].startswith(".")


def toc_names(folder, files):
    """The folder's own toc files (Folder.toc, Folder_Mainline.toc, Folder-Classic.toc...), base one first."""
    own = re.compile(r"^%s(?:[-_]\w+)?\.toc$" % re.escape(folder), re.I)
    found = [f for f in files if len(f) == 2 and f[0] == folder and own.match(f[1])]
    return sorted(found, key=lambda f: (f[1].lower() != (folder + ".toc").lower(), f[1].lower()))


def read_text(zf, entry, limit=MAX_TEXT * 4):
    with zf.open(entry) as f:
        data = f.read(limit)
    return data.decode("utf-8-sig", "replace")


def inspect(src, dest, want_name="", want_version=""):
    """Checks the zip at src and writes the clean copy to dest. Returns what the upload is: name, version, folders,
    the main toc's fields, title, notes, author, flavors, interface, dependencies... Raises UploadError."""
    size = os.path.getsize(src)
    if size > MAX_ZIP:
        raise UploadError("the zip is larger than %d MB" % (MAX_ZIP >> 20))
    try:
        zf = zipfile.ZipFile(src)
    except (zipfile.BadZipFile, OSError):
        raise UploadError("this is not a zip file")
    with zf:
        infos = zf.infolist()
        if len(infos) > MAX_FILES:
            raise UploadError("the zip has more than %d files" % MAX_FILES)
        kept, refused, total = [], [], 0
        for info in infos:
            parts = clean_path(info.filename)
            if parts is None:
                raise UploadError("the zip has a path outside its folder: %s" % info.filename[:200])
            if info.flag_bits & 0x1:
                raise UploadError("the zip has an encrypted file: %s" % info.filename[:200])
            mode = (info.external_attr >> 16) & 0o170000
            if mode == 0o120000:
                raise UploadError("the zip has a link: %s" % info.filename[:200])
            if info.is_dir() or is_junk(parts):
                continue
            ext = parts[-1].rsplit(".", 1)[1].lower() if "." in parts[-1] else ""
            if ext and ext not in ALLOWED:
                refused.append("/".join(parts))
                continue
            if info.file_size > MAX_ENTRY:
                raise UploadError("%s is larger than %d MB" % ("/".join(parts), MAX_ENTRY >> 20))
            total += info.file_size
            kept.append((parts, info))
        if refused:
            more = " and %d more" % (len(refused) - 10) if len(refused) > 10 else ""
            raise UploadError("files of these kinds can't be in an addon: %s%s" % (", ".join(refused[:10]), more))
        if total > MAX_UNPACKED:
            raise UploadError("the addon is larger than %d MB unpacked" % (MAX_UNPACKED >> 20))
        if not kept:
            raise UploadError("the zip is empty")

        # A zip that wraps the addon folders in one more folder (MyAddon-1.2/MyAddon/MyAddon.toc) is unwrapped.
        roots = {p[0] for p, _ in kept}
        if len(roots) == 1:
            root = next(iter(roots))
            inner = [p[1:] for p, _ in kept if len(p) > 1]
            if not toc_names(root, [p for p, _ in kept]) and any(
                    toc_names(f, inner) for f in {p[0] for p in inner if len(p) > 1}):
                kept = [(p[1:], i) for p, i in kept if len(p) > 1]
        files = [p for p, _ in kept]
        loose = [p[0] for p in files if len(p) == 1]
        if loose:
            raise UploadError("the zip must hold the addon's folder (MyAddon/MyAddon.toc), not loose files like %s"
                              % loose[0])
        folders = sorted({p[0] for p in files}, key=str.lower)
        for folder in folders:
            if not valid_name(folder):
                raise UploadError("%r can't be an addon folder's name (letters, digits and _ . ! + - only)" % folder)
            if not toc_names(folder, files):
                raise UploadError("the folder %s has no %s.toc" % (folder, folder))

        if want_name:
            match = [f for f in folders if f.lower() == want_name.lower()]
            if not match:
                raise UploadError("the zip has no folder %s (it has %s)" % (want_name, ", ".join(folders)))
            main = match[0]
        elif len(folders) == 1:
            main = folders[0]
        else:
            heads = [f for f in folders if all(o.lower().startswith(f.lower()) for o in folders)]
            if not heads:
                raise UploadError("the zip has several addon folders (%s): say which one is the addon (name)"
                                  % ", ".join(folders))
            main = heads[0]

        by_path = {"/".join(p): i for p, i in kept}
        tocs = toc_names(main, files)
        toc = parse_toc(read_text(zf, by_path["/".join(tocs[0])]))
        interface = []
        for t in tocs:
            fields = toc if t is tocs[0] else parse_toc(read_text(zf, by_path["/".join(t)]))
            for part in re.split(r"[,\s]+", fields.get("Interface", "")):
                if part.isdigit() and int(part) not in interface:
                    interface.append(int(part))
        version = (want_version or toc.get("Version", "")).strip()
        version = re.sub(r"^v(?=\d)", "", version)
        if not version:
            raise UploadError("%s.toc has no ## Version: line; add one (or give the version)" % main)
        if "@" in version or not VERSION.match(version):
            raise UploadError("%r is not a version (use something like 1.2.3)" % version[:60])
        notes = {}
        if toc.get("Notes"):
            notes["en"] = toc["Notes"][:300]
        for key, value in toc.items():
            m = re.match(r"^Notes-(\w{4})$", key)
            if m and m.group(1) in LOCALES and value:
                notes[LOCALES[m.group(1)]] = value[:300]
        description = ""
        for readme in ("README.md", "readme.md", "Readme.md", "README.txt"):
            entry = by_path.get("%s/%s" % (main, readme))
            if entry is not None:
                description = read_text(zf, entry)[:MAX_TEXT]
                break
        homepage = next((toc[k] for k in ("X-Website", "X-URL", "X-Homepage") if
                         re.match(r"^https://[^\s\"'<>]+$", toc.get(k, ""))), "")
        curse = toc.get("X-Curse-Project-ID", "")

        # The clean copy: only the addon folders, in a fixed order.
        tmp = dest + ".part"
        h = hashlib.sha256()
        with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as out:
            for parts, info in sorted(kept, key=lambda x: [p.lower() for p in x[0]]):
                zi = zipfile.ZipInfo("/".join(parts), date_time=max(info.date_time, (1980, 1, 1, 0, 0, 0)))
                zi.compress_type = zipfile.ZIP_DEFLATED
                zi.external_attr = 0o644 << 16
                with zf.open(info) as src_f, out.open(zi, "w") as dst_f:
                    while True:
                        chunk = src_f.read(1 << 16)
                        if not chunk:
                            break
                        dst_f.write(chunk)
        with open(tmp, "rb") as f:
            for chunk in iter(lambda: f.read(1 << 16), b""):
                h.update(chunk)
        os.replace(tmp, dest)
    deps = [d.strip() for d in (toc.get("Dependencies") or toc.get("RequiredDeps") or "").split(",") if d.strip()]
    optional = [d.strip() for d in (toc.get("OptionalDeps") or "").split(",") if d.strip()]
    return {
        "name": main,
        "version": version,
        "folders": folders,
        "toc": {k: v[:500] for k, v in toc.items()},
        "title": strip_colors(toc.get("Title"))[:100] or main,
        "notes": notes,
        "author": strip_colors(toc.get("Author"))[:100],
        "flavors": flavors_of(",".join(str(i) for i in interface)),
        "interface": interface,
        "dependencies": deps[:50],
        "optional_dependencies": optional[:50],
        "curseforge": curse if curse.isdigit() else "",
        "homepage": homepage[:300],
        "license": toc.get("X-License", "")[:60],
        "description": description,
        "files": len(kept),
        "unpacked": total,
        "sha256": h.hexdigest(),
        "size": os.path.getsize(dest),
    }


def check_logo(png):
    if not png or not png.startswith(PNG):
        raise UploadError("the logo must be a PNG")
    if len(png) > MAX_LOGO:
        raise UploadError("the logo is larger than 1 MB")
    return png


# ---------------------------------------------------------------------- fetching a zip from a GitHub release


class GithubOnly(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        u = urlsplit(newurl)
        if u.scheme != "https" or (u.hostname or "").lower() not in GITHUB_HOSTS:
            raise UploadError("the download went to %s, which is not GitHub" % (u.hostname or newurl[:80]))
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def check_release_url(url):
    u = urlsplit(url or "")
    if u.scheme != "https" or (u.hostname or "").lower() != "github.com" or not GITHUB_RELEASE.match(u.path) or \
            u.username or u.password or u.port not in (None, 443):
        raise UploadError("give the address of a .zip in a GitHub release "
                          "(https://github.com/<owner>/<repo>/releases/download/<tag>/<file>.zip)")
    return url


def fetch_release(url, dest, timeout=60):
    """Downloads a GitHub release's zip to dest (at most MAX_ZIP bytes)."""
    check_release_url(url)
    opener = urllib.request.build_opener(GithubOnly())
    req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    try:
        with opener.open(req, timeout=timeout) as resp, open(dest, "wb") as f:
            got = 0
            while True:
                chunk = resp.read(1 << 16)
                if not chunk:
                    break
                got += len(chunk)
                if got > MAX_ZIP:
                    raise UploadError("the zip is larger than %d MB" % (MAX_ZIP >> 20))
                f.write(chunk)
    except urllib.error.HTTPError as e:
        raise UploadError("GitHub answered %d for %s" % (e.code, url))
    except (urllib.error.URLError, TimeoutError, OSError) as e:
        raise UploadError("could not download %s: %s" % (url, e))


# ---------------------------------------------------------------------- the catalog's records


def record(addon, version, site_url):
    """A published upload as a catalog record (the fields sources.read_addon gives, plus source/homepage/sha256)."""
    meta = json.loads(version["meta"])
    url = site_url.rstrip("/")
    name = addon["name"]
    rec = {
        "name": name,
        "kind": addon["kind"] or "addon",
        "title": addon["title"] or meta.get("title") or name,
        "notes": meta.get("notes") or {},
        "version": version["version"],
        "toc_version": (meta.get("toc") or {}).get("Version", ""),
        "released": version["created"],
        "flavors": meta.get("flavors") or [],
        "interface": meta.get("interface") or [],
        "author": meta.get("author") or tag_name(addon.get("owner_tag")),
        "license": addon["license"] or (meta.get("toc") or {}).get("X-License") or None,
        "repo": None,
        "branch": None,
        "github": None,
        "download": "%s/files/%s/%s" % (url, quote(name), quote(version["file"])),
        "release_url": "%s/addons/%s" % (url, quote(name)),
        "release_notes_html": markdown(version["changelog"]) if version["changelog"].strip() else "",
        "curseforge": ("https://www.curseforge.com/projects/" + meta["curseforge"]) if meta.get("curseforge") else None,
        "fork_of": None,
        "dependencies": meta.get("dependencies") or [],
        "optional_dependencies": meta.get("optional_dependencies") or [],
        "readme": addon["description"] or "",
        "agents": None,
        "source": "upload",
        "homepage": addon["homepage"] or None,
        "sha256": version["sha256"],
        "size": version["size"],
    }
    if addon.get("logo"):
        png = bytes(addon["logo"])
        rec["logo"] = hashlib.sha256(png).hexdigest()[:12]
        rec["logo_png"] = base64.b64encode(png).decode("ascii")
    return rec


# Fields an upload of a GitHub-tracked addon (the site owner's) takes over when it is newer than the GitHub release.
NEWER = ("version", "toc_version", "released", "download", "release_url", "release_notes_html", "flavors", "interface",
         "sha256", "size", "source")


def merge(base, records):
    """The snapshot with the published uploads in it. GitHub-tracked addons keep their place; an upload under one
    of their names (only the site owner can make one) gives it the newer version."""
    if base is None:
        return None
    for a in base["addons"]:
        a.setdefault("source", "github")
    if not records:
        return base
    addons = list(base["addons"])
    index = {a["name"].lower(): i for i, a in enumerate(addons)}
    for r in records:
        i = index.get(r["name"].lower())
        if i is None:
            addons.append(r)
        elif (r["released"] or "") > (addons[i].get("released") or ""):
            g = dict(addons[i])
            g.update({k: r[k] for k in NEWER})
            addons[i] = g
    return dict(base, addons=addons)


def temp_path(folder, suffix=".zip"):
    os.makedirs(folder, exist_ok=True)
    fd, path = tempfile.mkstemp(dir=folder, prefix="upload-", suffix=suffix)
    os.close(fd)
    return path
