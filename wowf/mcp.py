"""The catalog's MCP server: JSON-RPC 2.0 over Streamable HTTP, stateless. POST /mcp takes one message (or a batch,
as older clients send) and answers with JSON; notifications get 202 and no body.

Reading needs nothing. The tools that upload and change addons need an author's API key (from /account) as the
header "Authorization: Bearer <key>"; the moderation tools are listed only for the site owner's key."""

import json
import re

from . import VERSION
from .pages import T, addon_markdown, addon_summary, catalog_json, llms_txt, notes_of, sentence

PROTOCOLS = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"]

INSTRUCTIONS = (
    "Forever Addons: an open catalog of World of Warcraft: Forever addons and LibStub data libraries, with their "
    "newest releases. Use list_addons to see them all, get_addon for one addon's details (download, install, "
    "release notes, README and, for libraries, AGENTS.md), and search_catalog to find one by what it does. "
    "Authors publish addons here: with an API key from the site's /account page sent as 'Authorization: Bearer "
    "<key>', upload_addon (a one-time upload address for the zip) or upload_addon_from_url (a zip in a GitHub "
    "release) add a new addon or a new version; whoami and my_addons show the author's addons and their review "
    "status. An addon's first version waits for the site owner's review; later versions go out at once."
)

KEY_NEEDED = ("This tool needs an API key: sign in with Battle.net at {url}/account, create a key there, and send it "
              "to this MCP server as the header 'Authorization: Bearer <key>'.")

WRITE_TOOLS = [
    {
        "name": "whoami",
        "title": "Who am I",
        "description": "The account the API key belongs to (BattleTag, role) and its addons with their review status.",
        "inputSchema": {"type": "object", "properties": {}, "additionalProperties": False},
        "annotations": {"readOnlyHint": True, "openWorldHint": False},
    },
    {
        "name": "upload_addon",
        "title": "Upload an addon",
        "description": "Starts an upload of an addon's zip: a new addon or a new version of one of yours. Returns a "
                       "one-time address; PUT the zip's bytes there within an hour (curl -T MyAddon.zip <address>). "
                       "The zip holds the addon's folder with its toc (MyAddon/MyAddon.toc; several folders are "
                       "fine) and a new '## Version:' in the toc; up to 25 MB, game files only (Lua, XML, textures, "
                       "sounds, fonts, texts). The answer to the PUT says whether the addon is in the catalog or "
                       "waits for review (only an addon's first version is reviewed).",
        "inputSchema": {
            "type": "object",
            "properties": {
                "name": {"type": "string", "description": "The addon's folder, only when the zip has several."},
                "changelog": {"type": "string", "description": "What's new in this version (Markdown)."},
            },
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": False, "openWorldHint": False},
    },
    {
        "name": "upload_addon_from_url",
        "title": "Upload an addon from a GitHub release",
        "description": "Uploads the addon zip attached to a GitHub release (a new addon or a new version of one of "
                       "yours) and answers whether it is in the catalog or waits for review. Only "
                       "https://github.com/<owner>/<repo>/releases/download/<tag>/<file>.zip addresses.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "url": {"type": "string", "description": "The release asset's address."},
                "name": {"type": "string", "description": "The addon's folder, only when the zip has several."},
                "changelog": {"type": "string", "description": "What's new in this version (Markdown)."},
            },
            "required": ["url"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": False, "openWorldHint": True},
    },
    {
        "name": "my_addons",
        "title": "My addons",
        "description": "Your uploaded addons: review status, the moderator's note, versions and download links.",
        "inputSchema": {"type": "object", "properties": {}, "additionalProperties": False},
        "annotations": {"readOnlyHint": True, "openWorldHint": False},
    },
    {
        "name": "update_addon_info",
        "title": "Edit an addon's page",
        "description": "Changes the catalog page of one of your addons: its title, description (Markdown, shown as "
                       "the README), website, license or kind. Fields left out stay as they are.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "name": {"type": "string"},
                "title": {"type": "string"},
                "description": {"type": "string"},
                "homepage": {"type": "string", "description": "An https:// address, or empty."},
                "license": {"type": "string"},
                "kind": {"type": "string", "enum": ["addon", "library"]},
            },
            "required": ["name"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": False, "idempotentHint": True,
                        "openWorldHint": False},
    },
]

OWNER_TOOLS = [
    {
        "name": "review_queue",
        "title": "Review queue",
        "description": "(Site owner) Addons whose first version waits for review: author, versions with toc fields, "
                       "file count, download link, changelog, README and earlier review notes.",
        "inputSchema": {"type": "object", "properties": {}, "additionalProperties": False},
        "annotations": {"readOnlyHint": True, "openWorldHint": False},
    },
    {
        "name": "moderate_addon",
        "title": "Approve, reject, take down or restore an addon",
        "description": "(Site owner) approve publishes the addon and its waiting versions; reject turns it down "
                       "(the note is shown to the author); hide takes a published addon out of the catalog; "
                       "restore puts it back; delete removes the addon, its versions and zips, and frees its name.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "name": {"type": "string"},
                "action": {"type": "string", "enum": ["approve", "reject", "hide", "restore", "delete"]},
                "note": {"type": "string", "description": "For the author: why."},
            },
            "required": ["name", "action"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": True, "openWorldHint": False},
    },
    {
        "name": "set_version_hidden",
        "title": "Hide or show a version",
        "description": "(Site owner) Hides one version of an addon (the catalog then offers the newest one left) "
                       "or shows it again.",
        "inputSchema": {
            "type": "object",
            "properties": {"name": {"type": "string"}, "version": {"type": "string"}, "hidden": {"type": "boolean"}},
            "required": ["name", "version", "hidden"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": True, "openWorldHint": False},
    },
    {
        "name": "block_author",
        "title": "Block or unblock an author",
        "description": "(Site owner) A blocked author can't sign in or upload, their keys stop working and their "
                       "addons leave the catalog. user: the account's number, Battle.net id or BattleTag.",
        "inputSchema": {
            "type": "object",
            "properties": {"user": {"type": "string"}, "blocked": {"type": "boolean"}},
            "required": ["user", "blocked"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": True, "openWorldHint": False},
    },
    {
        "name": "add_review",
        "title": "Add a review note",
        "description": "(Site owner, or an AI reviewer with the owner's key) Records a review of an addon waiting in "
                       "the queue: verdict ok, concern, reject or note, with the reasons. It changes nothing by "
                       "itself; the site owner sees it next to the addon in the queue.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "name": {"type": "string"},
                "version": {"type": "string"},
                "verdict": {"type": "string", "enum": ["ok", "concern", "reject", "note"]},
                "note": {"type": "string"},
                "reviewer": {"type": "string", "description": "Who reviewed, e.g. ai:claude."},
            },
            "required": ["name", "verdict", "note"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": False, "destructiveHint": False, "openWorldHint": False},
    },
]
WRITE_NAMES = {t["name"] for t in WRITE_TOOLS}
OWNER_NAMES = {t["name"] for t in OWNER_TOOLS}

TOOLS = [
    {
        "name": "list_addons",
        "title": "List addons",
        "description": "Every addon and library in the catalog: name, kind, what it does, newest version, the games "
                       "it supports and its download link.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "kind": {"type": "string", "enum": ["addon", "library"], "description": "Only addons or only libraries."},
                "game": {"type": "string", "enum": ["forever", "retail", "classic"],
                         "description": "Only those that support this game: WoW Forever, Retail or Classic Era."},
            },
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": True, "openWorldHint": False},
    },
    {
        "name": "get_addon",
        "title": "Get an addon",
        "description": "Everything about one addon or library: facts, download, how to install it (or embed it, for a "
                       "library), what's new in its newest release, its AGENTS.md and README.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "name": {"type": "string", "description": "The addon's name, as list_addons gives it (any case)."},
                "readme": {"type": "boolean", "description": "Include the whole README (default true)."},
            },
            "required": ["name"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": True, "openWorldHint": False},
    },
    {
        "name": "search_catalog",
        "title": "Search the catalog",
        "description": "Finds addons and libraries by words in their names, descriptions and READMEs "
                       "(for example 'loot', 'reputation', 'mouseover', 'recipes').",
        "inputSchema": {
            "type": "object",
            "properties": {"query": {"type": "string", "description": "Words to look for."}},
            "required": ["query"],
            "additionalProperties": False,
        },
        "annotations": {"readOnlyHint": True, "openWorldHint": False},
    },
]


class RpcError(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code
        self.message = message


def find(snapshot, name):
    name = (name or "").strip().lower()
    if not name:
        return None
    for a in snapshot["addons"]:
        if a["name"].lower() == name or (a.get("repo") or "").lower().split("/")[-1] == name:
            return a
    return None


def text_result(text, structured=None):
    out = {"content": [{"type": "text", "text": text}], "isError": False}
    if structured is not None:
        out["structuredContent"] = structured
    return out


def line(a):
    bits = ["**%s** (%s" % (a["name"], T["en"]["kind"].get(a["kind"], a["kind"]))]
    if a.get("version"):
        bits[0] += ", %s" % a["version"]
    bits[0] += ")"
    bits.append(sentence(notes_of(a, "en")))
    if a.get("flavors"):
        bits.append("Games: %s." % ", ".join(T["en"]["flavors"].get(f, f) for f in a["flavors"]))
    bits.append("Download: %s" % (a.get("download") or a.get("github") or a.get("release_url") or ""))
    return "- " + " ".join(b for b in bits if b)


def tools_for(portal, user):
    tools = list(TOOLS)
    if portal is not None:
        tools += WRITE_TOOLS
        if user and user["role"] == "owner":
            tools += OWNER_TOOLS
    return tools


def write_tool(snapshot, name, args, portal, user, key_given):
    from .portal import HttpError  # (portal imports this module's neighbours; import late)
    url = snapshot["site"]["url"].rstrip("/")
    if portal is None:
        return error_result("Uploads are not open on this server yet.")
    if user is None:
        return error_result(("The API key is wrong or was revoked. " if key_given else "") + KEY_NEEDED.format(url=url))
    try:
        if name == "whoami":
            out = portal.me(user)
        elif name == "my_addons":
            out = {"addons": [portal.addon_info(a) for a in portal.db.addons_of(user["id"])]}
        elif name == "upload_addon":
            out = portal.new_slot(user, str(args.get("name") or ""), str(args.get("changelog") or ""))
            return text_result("Upload the zip with one PUT to this address within an hour (it works once):\n\n"
                               "%s\n\n%s" % (out["upload_url"], out["curl"]), out)
        elif name == "upload_addon_from_url":
            out = portal.upload_from_url(user, str(args.get("url") or ""), str(args.get("name") or ""),
                                         str(args.get("changelog") or ""))
            return text_result(out["message"], out)
        elif name == "update_addon_info":
            fields = {k: args[k] for k in ("title", "description", "homepage", "license", "kind") if k in args}
            portal.edit_addon(user, str(args.get("name") or ""), fields)
            out = portal.addon_info(portal.db.addon(str(args.get("name") or "")))
        elif name in OWNER_NAMES and user["role"] != "owner":
            return error_result("Only the site owner can use %s." % name)
        elif name == "review_queue":
            out = {"queue": portal.queue()}
        elif name == "moderate_addon":
            out = portal.moderate(user, str(args.get("name") or ""), str(args.get("action") or ""),
                                  str(args.get("note") or ""))
        elif name == "set_version_hidden":
            out = portal.version_visibility(user, str(args.get("name") or ""), str(args.get("version") or ""),
                                            bool(args.get("hidden")))
        elif name == "block_author":
            out = portal.block(user, str(args.get("user") or ""), bool(args.get("blocked")))
        elif name == "add_review":
            out = portal.review(user, str(args.get("name") or ""), str(args.get("version") or ""),
                                str(args.get("verdict") or ""), str(args.get("note") or ""),
                                str(args.get("reviewer") or ""))
        else:
            raise RpcError(-32602, "unknown tool %r" % name)
    except HttpError as e:
        return error_result(e.message)
    return text_result(json.dumps(out, ensure_ascii=False, indent=1), out)


def error_result(text):
    return {"content": [{"type": "text", "text": text}], "isError": True}


def call_tool(snapshot, name, args, portal=None, user=None, key_given=False):
    args = args or {}
    if not isinstance(args, dict):
        raise RpcError(-32602, "arguments must be an object")
    site_url = snapshot["site"]["url"]
    if name in WRITE_NAMES or name in OWNER_NAMES:
        return write_tool(snapshot, name, args, portal, user, key_given)
    if name == "list_addons":
        kind, game = args.get("kind"), args.get("game")
        found = [a for a in snapshot["addons"] if (not kind or a["kind"] == kind) and (not game or game in a.get("flavors", []))]
        text = "\n".join(line(a) for a in found) or "No addon matches."
        return text_result(text, {"addons": [addon_summary(a, site_url) for a in found]})
    if name == "get_addon":
        a = find(snapshot, args.get("name"))
        if not a:
            names = ", ".join(x["name"] for x in snapshot["addons"])
            return {"content": [{"type": "text", "text": "No addon named %r. The catalog has: %s." % (args.get("name"), names)}],
                    "isError": True}
        return text_result(addon_markdown(snapshot, a, readme=args.get("readme", True) is not False))
    if name == "search_catalog":
        words = [w for w in re.findall(r"\w+", (args.get("query") or "").lower()) if len(w) > 1]
        if not words:
            raise RpcError(-32602, "query has no words")
        scored = []
        for a in snapshot["addons"]:
            head = " ".join([a["name"], a.get("title", "")] + list((a.get("notes") or {}).values())).lower()
            body = (a.get("readme") or "").lower() + " " + (a.get("agents") or "").lower()
            score = sum(5 * head.count(w) + min(body.count(w), 20) for w in words)
            if all(w in head or w in body for w in words):
                scored.append((score, a))
        scored.sort(key=lambda x: -x[0])
        text = "\n".join(line(a) for _, a in scored) or "Nothing in the catalog matches %r." % args.get("query")
        return text_result(text, {"addons": [addon_summary(a, site_url) for _, a in scored]})
    raise RpcError(-32602, "unknown tool %r" % name)


def resources(snapshot):
    out = [{"uri": "wowf://catalog", "name": "catalog", "title": "The whole catalog (llms.txt)",
            "mimeType": "text/markdown"}]
    for a in snapshot["addons"]:
        out.append({"uri": "wowf://addons/%s" % a["name"], "name": a["name"], "title": a["name"],
                    "description": notes_of(a, "en"), "mimeType": "text/markdown"})
    out.append({"uri": "wowf://catalog.json", "name": "catalog.json", "title": "The catalog as JSON",
                "mimeType": "application/json"})
    return out


def read_resource(snapshot, uri):
    if uri == "wowf://catalog":
        return {"uri": uri, "mimeType": "text/markdown", "text": llms_txt(snapshot)}
    if uri == "wowf://catalog.json":
        return {"uri": uri, "mimeType": "application/json",
                "text": json.dumps(catalog_json(snapshot), ensure_ascii=False, indent=1)}
    m = re.match(r"^wowf://addons/(.+)$", uri or "")
    a = find(snapshot, m.group(1)) if m else None
    if not a:
        raise RpcError(-32002, "resource not found: %s" % uri)
    return {"uri": uri, "mimeType": "text/markdown", "text": addon_markdown(snapshot, a)}


def handle_one(snapshot, msg, portal=None, user=None, key_given=False):
    """The answer to one JSON-RPC message, or None for a notification."""
    if not isinstance(msg, dict) or msg.get("jsonrpc") != "2.0" or not isinstance(msg.get("method"), str):
        if isinstance(msg, dict) and ("result" in msg or "error" in msg):
            return None  # (a client's answer to a request we never send)
        return {"jsonrpc": "2.0", "id": msg.get("id") if isinstance(msg, dict) else None,
                "error": {"code": -32600, "message": "invalid request"}}
    method, params, mid = msg["method"], msg.get("params") or {}, msg.get("id")
    notification = "id" not in msg
    try:
        if method == "initialize":
            asked = params.get("protocolVersion")
            result = {"protocolVersion": asked if asked in PROTOCOLS else PROTOCOLS[0],
                      "capabilities": {"tools": {"listChanged": False}, "resources": {"listChanged": False}},
                      "serverInfo": {"name": "forever-addons-catalog", "title": "Forever Addons",
                                     "version": VERSION, "websiteUrl": snapshot["site"]["url"]},
                      "instructions": INSTRUCTIONS}
        elif method == "ping":
            result = {}
        elif method == "tools/list":
            result = {"tools": tools_for(portal, user)}
        elif method == "tools/call":
            result = call_tool(snapshot, params.get("name"), params.get("arguments"), portal, user, key_given)
        elif method == "resources/list":
            result = {"resources": resources(snapshot)}
        elif method == "resources/templates/list":
            result = {"resourceTemplates": [{"uriTemplate": "wowf://addons/{name}", "name": "addon",
                                             "title": "One addon as markdown", "mimeType": "text/markdown"}]}
        elif method == "resources/read":
            result = {"contents": [read_resource(snapshot, params.get("uri"))]}
        elif method == "prompts/list":
            result = {"prompts": []}
        elif method.startswith("notifications/"):
            return None
        else:
            raise RpcError(-32601, "method not found: %s" % method)
    except RpcError as e:
        if notification:
            return None
        return {"jsonrpc": "2.0", "id": mid, "error": {"code": e.code, "message": e.message}}
    if notification:
        return None
    return {"jsonrpc": "2.0", "id": mid, "result": result}


def handle(snapshot, body, portal=None, user=None, key_given=False):
    """(status, answer) for a POST's body: answer is a dict, a list or None (202, no body). user is the API key's
    account (None without a key or with a wrong one: key_given tells which)."""
    try:
        msg = json.loads(body)
    except (ValueError, UnicodeDecodeError):
        return 400, {"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": "parse error"}}
    if isinstance(msg, list):
        if not msg:
            return 400, {"jsonrpc": "2.0", "id": None, "error": {"code": -32600, "message": "empty batch"}}
        answers = [a for a in (handle_one(snapshot, m, portal, user, key_given) for m in msg) if a is not None]
        return (200, answers) if answers else (202, None)
    answer = handle_one(snapshot, msg, portal, user, key_given)
    return (200, answer) if answer is not None else (202, None)
