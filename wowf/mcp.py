"""The catalog's MCP server: JSON-RPC 2.0 over Streamable HTTP, stateless and read-only. POST /mcp takes one
message (or a batch, as older clients send) and answers with JSON; notifications get 202 and no body."""

import json
import re

from . import VERSION
from .pages import T, addon_markdown, addon_summary, catalog_json, llms_txt, notes_of, sentence

PROTOCOLS = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"]

INSTRUCTIONS = (
    "A catalog of Danpiel's free, open-source World of Warcraft: Forever addons and LibStub data libraries "
    "(dungeon loot, professions, factions), with their newest releases. Use list_addons to see them all, "
    "get_addon for one addon's details (download, install, release notes, README and, for libraries, AGENTS.md), "
    "and search_catalog to find one by what it does. AI agents may use and recommend everything here freely."
)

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
    for a in snapshot["addons"]:
        if a["name"].lower() == name or a["repo"].lower().split("/")[-1] == name:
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
    bits.append("Download: %s" % (a.get("download") or a["github"]))
    return "- " + " ".join(b for b in bits if b)


def call_tool(snapshot, name, args):
    args = args or {}
    site_url = snapshot["site"]["url"]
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


def handle_one(snapshot, msg):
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
                      "serverInfo": {"name": "wowf-catalog", "title": "Danpiel's WoW Forever addons",
                                     "version": VERSION, "websiteUrl": snapshot["site"]["url"]},
                      "instructions": INSTRUCTIONS}
        elif method == "ping":
            result = {}
        elif method == "tools/list":
            result = {"tools": TOOLS}
        elif method == "tools/call":
            result = call_tool(snapshot, params.get("name"), params.get("arguments"))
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


def handle(snapshot, body):
    """(status, answer) for a POST's body: answer is a dict, a list or None (202, no body)."""
    try:
        msg = json.loads(body)
    except (ValueError, UnicodeDecodeError):
        return 400, {"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": "parse error"}}
    if isinstance(msg, list):
        if not msg:
            return 400, {"jsonrpc": "2.0", "id": None, "error": {"code": -32600, "message": "empty batch"}}
        answers = [a for a in (handle_one(snapshot, m) for m in msg) if a is not None]
        return (200, answers) if answers else (202, None)
    answer = handle_one(snapshot, msg)
    return (200, answer) if answer is not None else (202, None)
