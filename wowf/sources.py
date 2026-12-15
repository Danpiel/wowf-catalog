"""Reads the catalog's GitHub-tracked addons without GitHub's API, so no rate limit applies: each repository's toc,
README.md, AGENTS.md and logo (.github/logo.png) from raw.githubusercontent.com, its newest release from the
releases' Atom feed, and the release's zip from the release.json the BigWigs packager uploads with it. Also reads the
newest release of the Forever Addons program from its download site (latest.json), for the /app page."""

import base64
import concurrent.futures
import datetime
import hashlib
import json
import os
import re
import tempfile
import urllib.error
import urllib.request
from xml.etree import ElementTree

from . import VERSION
from .markup import clean_html

RAW = "https://raw.githubusercontent.com/{repo}/{branch}/{path}"
ATOM = "https://github.com/{repo}/releases.atom"
RELEASE_JSON = "https://github.com/{repo}/releases/latest/download/release.json"
USER_AGENT = "wowf-catalog/%s (+https://foreveraddons.danpiel.net)" % VERSION
NS = {"a": "http://www.w3.org/2005/Atom"}

# The Forever Addons program: its newest release, and where its installers are (the program itself takes an update
# only from there).
FA_LATEST = "https://addons.danpiel.net/latest.json"
FA_RELEASES = "https://addons.danpiel.net/releases/"
FA_CHANGES = 3  # the newest versions of its changelog the snapshot keeps

# The game's flavours by a toc's Interface number.
FLAVORS = [  # (lowest interface, highest, key)
    (16000, 16999, "forever"),
    (11300, 11999, "classic"),
    (100000, 999999, "retail"),
    (50000, 59999, "mists"),
    (40000, 49999, "cata"),
    (30000, 39999, "wrath"),
    (20000, 29999, "tbc"),
]

LOCALES = {"enUS": "en", "ruRU": "ru", "deDE": "de", "esES": "es", "esMX": "mx", "frFR": "fr", "itIT": "it",
           "koKR": "ko", "ptBR": "pt", "zhCN": "zh", "zhTW": "tw"}

LOGO = ".github/logo.png"  # where a repository keeps its logo, unless catalog.json names another ("logo")
MAX_LOGO = 1 << 20
PNG = b"\x89PNG\r\n\x1a\n"


class FetchError(Exception):
    pass


class Fetcher:
    """GETs files over HTTPS, keeping each answer's ETag so an unchanged file costs a 304."""

    def __init__(self, timeout=20):
        self.timeout = timeout
        self.etags = {}  # url -> (etag, bytes)

    def get(self, url):
        """The text at url; None for a 404."""
        data = self.get_bytes(url)
        return None if data is None else data.decode("utf-8", "replace")

    def get_bytes(self, url):
        """The bytes at url; None for a 404."""
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT, "Accept-Encoding": "identity"})
        known = self.etags.get(url)
        if known:
            req.add_header("If-None-Match", known[0])
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                data = resp.read()
                etag = resp.headers.get("ETag")
                if etag:
                    self.etags[url] = (etag, data)
                return data
        except urllib.error.HTTPError as e:
            if e.code == 304 and known:
                return known[1]
            if e.code == 404:
                return None
            raise FetchError("%s: HTTP %d" % (url, e.code)) from e
        except (urllib.error.URLError, TimeoutError, OSError) as e:
            raise FetchError("%s: %s" % (url, e)) from e


def strip_colors(text):
    """A toc's Title without its color codes (|cFFE6B85CLootTable|r)."""
    return re.sub(r"\|c[0-9A-Fa-f]{8}|\|r", "", text or "").strip()


def parse_toc(text):
    """A toc's ## fields, in a dict."""
    fields = {}
    for line in (text or "").splitlines():
        m = re.match(r"^##\s*([^:]+?)\s*:\s*(.*?)\s*$", line)
        if m:
            fields[m.group(1)] = m.group(2)
    return fields


def flavors_of(interface):
    """The game flavours a toc's Interface field names, in the catalog's order, without repeats."""
    out = []
    for part in re.split(r"[,\s]+", interface or ""):
        if not part.isdigit():
            continue
        n = int(part)
        for low, high, key in FLAVORS:
            if low <= n <= high and key not in out:
                out.append(key)
    order = [key for _, _, key in FLAVORS]
    return sorted(out, key=order.index)


def parse_atom(text):
    """The newest release in a releases.atom feed: { tag, title, date, url, notes_html }, or None."""
    if not text:
        return None
    try:
        root = ElementTree.fromstring(text)
    except ElementTree.ParseError:
        return None
    entry = root.find("a:entry", NS)
    if entry is None:
        return None
    link = entry.find("a:link", NS)
    url = link.get("href") if link is not None else None
    tag = url.rsplit("/", 1)[-1] if url else None
    content = entry.findtext("a:content", default="", namespaces=NS)
    return {
        "tag": tag,
        "title": (entry.findtext("a:title", default="", namespaces=NS) or "").strip(),
        "date": (entry.findtext("a:updated", default="", namespaces=NS) or "").strip(),
        "url": url,
        "notes_html": clean_html(content),
    }


def read_addon(fetch, spec, site):
    """One addon's record, read from its repository."""
    repo, branch, name = spec["repo"], spec.get("branch", "main"), spec["name"]

    def raw(path):
        return fetch.get(RAW.format(repo=repo, branch=branch, path=path))

    toc_text = raw(spec.get("toc", name + ".toc"))
    if toc_text is None:
        raise FetchError("%s: no %s.toc on %s" % (repo, name, branch))
    toc = parse_toc(toc_text)
    notes = {}
    if toc.get("Notes"):
        notes["en"] = toc["Notes"]
    for key, value in toc.items():
        m = re.match(r"^Notes-(\w{4})$", key)
        if m and m.group(1) in LOCALES and value:
            notes[LOCALES[m.group(1)]] = value
    release = parse_atom(fetch.get(ATOM.format(repo=repo)))
    download = None
    if release:
        meta = fetch.get(RELEASE_JSON.format(repo=repo))
        try:
            rel = (json.loads(meta)["releases"] or [None])[0] if meta else None
        except (ValueError, KeyError, TypeError):
            rel = None
        if rel and rel.get("filename"):
            tag = rel.get("version") or release["tag"]
            download = "https://github.com/%s/releases/download/%s/%s" % (repo, tag, rel["filename"])
    version = (release["title"] if release else "") or toc.get("Version", "")
    version = re.sub(r"^v(?=\d)", "", version.split()[-1] if version else "")
    curse = toc.get("X-Curse-Project-ID")
    rec = {
        "name": name,
        "source": "github",  # (an addon its author uploaded to the site has "upload")
        "kind": spec.get("kind", "addon"),
        "title": strip_colors(toc.get("Title")) or name,
        "notes": notes,
        "version": version or toc.get("Version", ""),
        "toc_version": toc.get("Version", ""),
        "released": release["date"] if release else None,
        "flavors": flavors_of(toc.get("Interface")),
        "interface": [int(p) for p in re.split(r"[,\s]+", toc.get("Interface", "")) if p.isdigit()],
        "author": toc.get("Author") or site.get("author"),
        "license": spec.get("license") or toc.get("X-License") or licence_of(raw("LICENSE")) or None,
        "repo": repo,
        "branch": branch,
        "github": "https://github.com/" + repo,
        "download": download,
        "release_url": release["url"] if release else None,
        "release_notes_html": release["notes_html"] if release else "",
        "curseforge": ("https://www.curseforge.com/projects/" + curse) if curse and spec.get("curseforge", True) else None,
        "fork_of": spec.get("fork_of"),
        "dependencies": [d.strip() for d in re.split(r",", toc.get("Dependencies", "") or toc.get("RequiredDeps", "")) if d.strip()],
        "optional_dependencies": [d.strip() for d in re.split(r",", toc.get("OptionalDeps", "")) if d.strip()],
        "readme": raw("README.md") or "",
        "agents": raw("AGENTS.md"),
    }
    logo_path = spec.get("logo", LOGO)
    if logo_path:
        png = fetch.get_bytes(RAW.format(repo=repo, branch=branch, path=logo_path))
        if png and png.startswith(PNG) and len(png) <= MAX_LOGO:
            # (the pages link to /logos/<name>.png?v=<logo>, so a new picture is fetched at once)
            rec["logo"] = hashlib.sha256(png).hexdigest()[:12]
            rec["logo_png"] = base64.b64encode(png).decode("ascii")
    if rec["kind"] == "library":
        rec["libstub"] = spec.get("libstub")
        if spec.get("dataset"):
            rec["dataset"] = RAW.format(repo=repo, branch=branch, path=spec["dataset"])
        if not rec["license"]:
            rec["license"] = "MIT"
    return rec


def licence_of(text):
    """The licence a LICENSE file is, by its first lines (MIT, GPL-3.0...), or None."""
    head = " ".join((text or "").split()[:40]).lower()
    for needle, name in (("mit license", "MIT"), ("gnu general public license version 3", "GPL-3.0"),
                         ("gnu general public license version 2", "GPL-2.0"), ("apache license", "Apache-2.0"),
                         ("mozilla public license", "MPL-2.0"), ("bsd 3-clause", "BSD-3-Clause"),
                         ("the unlicense", "Unlicense"), ("all rights reserved", "All rights reserved")):
        if needle in head:
            return name
    return None


def now_iso():
    return datetime.datetime.now(datetime.timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z")


def iso_day(value):
    """value when it is a date (2026-12-10), else None."""
    return value if isinstance(value, str) and re.fullmatch(r"\d{4}-\d\d-\d\d", value) else None


def parse_fa_release(text):
    """The program's newest release from its latest.json: { version, date, installer, installer_size,
    installer_sha256, changes: [{ version, date, items }] (the newest few, in Russian) }, or None when the file is not
    one. The installer must be one of FA_RELEASES; a field that is not what it should be becomes None."""
    try:
        data = json.loads(text) if text else None
    except ValueError:
        return None
    if not isinstance(data, dict):
        return None
    version, installer = data.get("version"), data.get("installer")
    if not isinstance(version, str) or not re.fullmatch(r"[0-9A-Za-z][0-9A-Za-z.+-]{0,39}", version):
        return None
    if not isinstance(installer, str) or not installer.startswith(FA_RELEASES) or not re.fullmatch(r"[\w./:+-]+", installer):
        return None
    size, sha = data.get("installer_size"), data.get("installer_sha256")
    changes = []
    for c in data.get("changes") or []:
        if len(changes) == FA_CHANGES:
            break
        if isinstance(c, dict) and isinstance(c.get("version"), str) and isinstance(c.get("items"), list):
            items = [i for i in c["items"] if isinstance(i, str) and i.strip()]
            if items:
                changes.append({"version": c["version"][:40], "date": iso_day(c.get("date")), "items": items})
    return {
        "version": version,
        "date": iso_day(data.get("date")),
        "installer": installer,
        "installer_size": size if isinstance(size, int) and not isinstance(size, bool) and size > 0 else None,
        "installer_sha256": sha.lower() if isinstance(sha, str) and re.fullmatch(r"[0-9a-fA-F]{64}", sha) else None,
        "changes": changes,
    }


def build(config, fetch, previous=None, log=print):
    """The catalog snapshot: { site, generated, addons, fa_release }. An addon whose repository can't be read now
    keeps its record from the previous snapshot, and so does the program's release (fa_release, see
    parse_fa_release) when latest.json can't be read."""
    old = {a["name"]: a for a in (previous or {}).get("addons", [])}

    def one(spec):
        try:
            return read_addon(fetch, spec, config["site"])
        except FetchError as e:
            log("wowf: %s" % e)
            return old.get(spec["name"])

    def fa_release():
        try:
            release = parse_fa_release(fetch.get(FA_LATEST))
        except FetchError as e:
            log("wowf: %s" % e)
            release = None
        if release is None:
            return (previous or {}).get("fa_release")
        return release

    with concurrent.futures.ThreadPoolExecutor(4) as pool:
        fa = pool.submit(fa_release)
        addons = [a for a in pool.map(one, config["addons"]) if a]
        snap = {"site": config["site"], "generated": now_iso(), "addons": addons}
        if fa.result():
            snap["fa_release"] = fa.result()
    return snap


def load_config(path):
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def save_json(path, data):
    """Writes data to path through a temporary file, so a reader never sees half of it."""
    d = os.path.dirname(path) or "."
    os.makedirs(d, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=d, prefix=".snapshot-")
    with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as f:
        json.dump(data, f, ensure_ascii=False, indent=1)
    os.replace(tmp, path)


def load_json(path):
    try:
        with open(path, encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None
