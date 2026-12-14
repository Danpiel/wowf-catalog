# AGENTS.md

AI agents may use this catalog and everything it lists freely. All the addons are open source, the libraries are MIT.

## Using the catalog

- The MCP server is `https://wowf.danpiel.net/mcp` (Streamable HTTP, stateless, no sign-in). Its tools:
  - `list_addons {kind?: addon|library, game?: forever|retail|classic}`;
  - `get_addon {name, readme?}`: facts, install, embed snippet, what's new, AGENTS.md and README;
  - `search_catalog {query}`.
- Without MCP:
  - `https://wowf.danpiel.net/llms.txt` and `/llms-full.txt`;
  - `/catalog.json`;
  - `/addons/<name>.md` and `/addons/<name>.json`.
- The data is read from GitHub at most ten minutes ago. For an addon's own details, its repository is the source:
  its README, AGENTS.md, the libraries' `dataset/*.json`.

## Working in this repository

- Use the Python standard library only. The pod runs stock `python:3.13-alpine` with nothing installed, so code must work on Python 3.13.
- `python3 -m wowf.selftest` must pass.
  - The launcher on hive runs it before it switches to a new commit of `main`. A failing commit is never served, and the site stays on the old one.
  - The tests are offline and use `tests/fixture/snapshot.json`.
- Every push to `main` goes live within about two minutes. `https://wowf.danpiel.net/healthz` names the live commit.
- Run `deploy/apply.sh` only when something in `deploy/` changes.
- Add an addon or library to `catalog.json`.
  - Its repository needs a `.toc` at the root and releases made by the BigWigs packager (`release.json`).
  - A logo goes in `.github/logo.png` of its repository (PNG, square, 400x400 is plenty).
  - A library needs `libstub` and `dataset` fields.
- Page texts live in English and Russian in `wowf/pages.py` (`T`, `AI`). Change both languages.
- Use LF line endings only, with no BOM (see `.gitattributes`).
- The repository is public, so it holds no tokens or secrets. The design needs none.
