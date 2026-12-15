# AGENTS.md

AI agents may use this catalog (Forever Addons, https://foreveraddons.danpiel.net; formerly wowf.danpiel.net) and
everything it lists freely. Danpiel's addons are open source, the libraries are MIT; uploaded addons name their own
licence.

## Using the catalog

- The MCP server is `https://foreveraddons.danpiel.net/mcp` (Streamable HTTP, stateless, no sign-in to read). Its tools:
  - `list_addons {kind?: addon|library, game?: forever|retail|classic}`;
  - `get_addon {name, readme?}`: facts, install, embed snippet, what's new, AGENTS.md and README;
  - `search_catalog {query}`.
- With an author's API key (made at `/account` after signing in with Battle.net) as the header
  `Authorization: Bearer fa_…`, it also has `whoami`, `upload_addon` (returns a one-time address: PUT the zip there,
  `curl -T MyAddon.zip <address>`), `upload_addon_from_url` (a zip in a GitHub release), `my_addons` and
  `update_addon_info`; the site owner's key adds `review_queue`, `moderate_addon`, `set_version_hidden`,
  `block_author` and `add_review` (the place for an AI reviewer's verdict). The same calls exist as JSON under
  `/api/v1` (`GET /api/v1` lists them).
- An uploaded zip holds the addon folder(s) with their toc and a new `## Version:`; game files only, up to 25 MB.
  An addon's first version waits for the site owner's review, later ones go out at once.
- Without MCP:
  - `https://foreveraddons.danpiel.net/llms.txt` and `/llms-full.txt`;
  - `/catalog.json`;
  - `/addons/<name>.md` and `/addons/<name>.json`.
- GitHub-tracked addons are read from GitHub at most ten minutes ago; for their own details, the repository is the
  source: its README, AGENTS.md, the libraries' `dataset/*.json`. Uploaded addons (`"source": "upload"`) have no
  repository; their page and `download` are on this site.

## Working in this repository

- Use the Python standard library only. The pod runs stock `python:3.13-alpine` with nothing installed, so code must work on Python 3.13.
- `python3 -m wowf.selftest` must pass.
  - The launcher on hive runs it before it switches to a new commit of `main`. A failing commit is never served, and the site stays on the old one.
  - The tests are offline and use `tests/fixture/snapshot.json`.
- Every push to `main` goes live within about two minutes. `https://foreveraddons.danpiel.net/healthz` names the live
  commit.
- The launcher runs the tests inside the live pod, with its environment (`WOWF_DATA` too): a test never reads the
  environment's data folder, it makes a temporary one (`tests/test_portal.py`).
- Run `deploy/apply.sh` only when something in `deploy/` changes.
- Add an addon or library to `catalog.json`.
  - Its repository needs a `.toc` at the root and releases made by the BigWigs packager (`release.json`).
  - A logo goes in `.github/logo.png` of its repository (PNG, square, 400x400 is plenty).
  - A library needs `libstub` and `dataset` fields.
- Page texts live in every language of the WoW game client in `wowf/texts.py` (`T`, `AI`): English (`en`, no URL prefix), Russian
  (`ru`), German (`de`), French (`fr`), Spanish (`es`), Italian (`it`), Brazilian Portuguese (`pt-br`), Korean (`ko`),
  Simplified Chinese (`zh-cn`) and Traditional Chinese (`zh-tw`). `pages.LANGS` lists them; change all of them together
  (a test fails when a language lacks a key or a placeholder).
  - An unprefixed HTML page (`/`, `/ai`, `/addons/<name>`) answers `302` to the visitor's language when the `lang`
    cookie (set by the language menu, `static/app.js`) or `Accept-Language` asks for another one.
  - The `.md`, `.json` and llms texts stay English.
- Use LF line endings only, with no BOM (see `.gitattributes`).
- The repository is public, so it holds no tokens or secrets. Battle.net's client ID and secret and the site
  owner (`WOWF_OWNERS`) live only in the Kubernetes Secret `wowf-secrets`, which the site owner makes by hand
  (README.md); the database keeps hashes of session cookies, API keys and upload addresses, never the values.
- Accounts, uploads and moderation: `wowf/portal.py` (pages `/account`, `/upload`, `/admin`, the `/api/v1` calls,
  `/files/`, Battle.net sign-in), `wowf/db.py` (SQLite, WAL), `wowf/uploads.py` (the zip checks and the catalog
  records); their texts are in `wowf/portal_texts.py` (`P` in every language, `ADMIN` in English and Russian).
