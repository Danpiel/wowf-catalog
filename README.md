# wowf-catalog

[![test](https://github.com/Danpiel/wowf-catalog/actions/workflows/test.yml/badge.svg)](https://github.com/Danpiel/wowf-catalog/actions/workflows/test.yml)

The catalog of Danpiel's World of Warcraft: Forever addons and libraries: **https://wowf.danpiel.net** (English and
[Russian](https://wowf.danpiel.net/ru/)). Each addon has its page with the newest release, the zip, install notes,
what's new and the README. Each library also shows how to embed it.

## For AI clients

Everything here is free to use, by people and by AI agents, with no sign-in.

| What | Where |
|---|---|
| MCP server (Streamable HTTP) | `https://wowf.danpiel.net/mcp`: tools `list_addons`, `get_addon`, `search_catalog`, plus resources |
| llms.txt | https://wowf.danpiel.net/llms.txt and the full text in https://wowf.danpiel.net/llms-full.txt |
| One addon as markdown or JSON | `https://wowf.danpiel.net/addons/<name>.md`, `.json` |
| The whole catalog as JSON | https://wowf.danpiel.net/catalog.json |
| How to connect | https://wowf.danpiel.net/ai |

```
claude mcp add --transport http wowf https://wowf.danpiel.net/mcp
```

## How it works

[`catalog.json`](catalog.json) lists the GitHub repositories. The server (`wowf/`, Python standard library only)
reads each one again every ten minutes, without the GitHub API and without a token:

- the `.toc`, README.md, AGENTS.md, LICENSE and the logo `.github/logo.png` (a PNG up to 1 MB; `"logo"` in `catalog.json` names another path, `false` none) from raw.githubusercontent.com. The site serves the logo itself at `/logos/<name>.png`, and an addon without one gets a tile with its initial;
- the newest release from the repository's `releases.atom`;
- the zip's name from the `release.json` that the BigWigs packager attaches to each release.

The last good read is kept on disk. If GitHub does not answer, the site keeps showing it.

To add an addon, add it to `catalog.json` and push.

## Run it locally

```
python3 -m wowf.server --port 8080                 # reads GitHub
python3 -m wowf.server --offline tests/fixture/snapshot.json
python3 -m wowf.selftest                           # the offline tests
```

Python 3.13 or newer.

## Deploy

The site runs on the hive cluster in the namespace `wowf`:

- [`deploy/k8s/wowf.yaml`](deploy/k8s/wowf.yaml) defines the deployment, the ingress and the TLS certificate from cert-manager;
- external-dns makes the DNS record.

The pod runs stock `python:3.13-alpine` with [`deploy/launcher.py`](deploy/launcher.py), so no image is built and CI holds no credentials. The launcher checks `main` every two minutes. On a new commit it:

1. downloads it;
2. runs `python3 -m wowf.selftest`;
3. starts the new server beside the old one on the same port;
4. stops the old server once the new one is ready.

A commit that fails its tests is never served. `https://wowf.danpiel.net/healthz` shows the commit that is live.

Run `deploy/apply.sh` (kubectl context `hive`) once, and again only when something in `deploy/` changes.

## Licence

MIT, see [LICENSE](LICENSE). Each addon has its own licence; its page names it.
