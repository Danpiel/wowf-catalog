# wowf-catalog

[![test](https://github.com/Danpiel/wowf-catalog/actions/workflows/test.yml/badge.svg)](https://github.com/Danpiel/wowf-catalog/actions/workflows/test.yml)

**Forever Addons** (https://foreveraddons.danpiel.net) is an open catalog of World of Warcraft: Forever addons and libraries.

- **Languages.** The site is in all the languages of the WoW game client: English, [Russian](https://foreveraddons.danpiel.net/ru/), German, French, Spanish, Italian, Brazilian Portuguese, Korean, Simplified and Traditional Chinese. It opens in the language of your browser.
- **Addon pages.** Each addon has its page with the newest release, the zip, install notes, what's new and the README. Each library also shows how to embed it.
- **Adding addons.** Authors sign in with Battle.net and upload their addons through the site, the API or MCP. Danpiel's own addons come from GitHub.
- **The manager.** [Forever Addons](https://foreveraddons.danpiel.net/app), the Windows addon manager, installs everything listed here.
- **The old address.** The catalog used to be wowf.danpiel.net. That address now redirects to the same path on the new one.

## For AI clients

Reading is free for people and AI agents, with no sign-in.

| What | Where |
|---|---|
| MCP server (Streamable HTTP) | `https://foreveraddons.danpiel.net/mcp`: tools `list_addons`, `get_addon`, `search_catalog`, plus resources; with an API key also the upload tools (below) |
| llms.txt | https://foreveraddons.danpiel.net/llms.txt and the full text in https://foreveraddons.danpiel.net/llms-full.txt |
| One addon as markdown or JSON | `https://foreveraddons.danpiel.net/addons/<name>.md`, `.json` |
| The whole catalog as JSON | https://foreveraddons.danpiel.net/catalog.json |
| How to connect | https://foreveraddons.danpiel.net/ai |

```
claude mcp add --transport http forever-addons https://foreveraddons.danpiel.net/mcp
```

## Publishing an addon

1. Sign in with Battle.net at https://foreveraddons.danpiel.net/account. The site gets only the account number and the BattleTag.
2. Upload the addon's zip at [/upload](https://foreveraddons.danpiel.net/upload), or from a script or an AI with an API key made on the account page.

What a zip needs:

- **Folders.** The addon's folder with its toc inside: `MyAddon/MyAddon.toc`. Several folders are fine, and so is one more folder around them. Flavour tocs such as `MyAddon_Vanilla.toc` count as tocs.
- **Version.** A new `## Version:` in the toc for each upload.
- **Size.** Up to 25 MB, 200 MB unpacked, 5000 files.
- **Contents.** Game files only: Lua, XML, textures, sounds, fonts, texts and images. The site refuses programs, scripts for the system, links, encrypted entries and paths outside the folders. It drops hidden files and `__MACOSX` and repacks the zip, so the download holds only the addon folders.

Moderation:

- The first version of a new addon waits until the site owner approves it.
- Once an addon is approved, its next versions go out at once.
- The site owner's own uploads go out at once.
- The name of an addon and each of its folders belong to the author who uploaded it first. The names in `catalog.json` belong to the site owner.

With an API key (`Authorization: Bearer fa_…`):

```
curl -H "Authorization: Bearer fa_…" --data-binary @MyAddon.zip \
  "https://foreveraddons.danpiel.net/api/v1/upload?changelog=Fixed%20tooltips"
```

`GET /api/v1` lists every call:

- `me`, `upload`, `upload-url` (a zip in a GitHub release) and `slots` (a one-time upload address);
- `addons` and `PATCH addons/<name>` (title, description, website, licence), `addons/<name>/logo` and `tokens`;
- the site owner's `admin/…` calls.

**MCP tools.** The same key, sent to the MCP server as a header, adds these tools:

- `whoami`, `upload_addon` (it returns a one-time address for `curl -T MyAddon.zip <address>`), `upload_addon_from_url`, `my_addons` and `update_addon_info`;
- for the site owner, also `review_queue`, `moderate_addon`, `set_version_hidden`, `block_author` and `add_review`.

```
claude mcp add --transport http forever-addons https://foreveraddons.danpiel.net/mcp --header "Authorization: Bearer fa_…"
```

**AI reviewer.** `add_review` (or `POST /api/v1/admin/reviews`) is where an automatic reviewer writes its verdict on an addon in the queue: `ok`, `concern`, `reject` or `note`, with the reasons. A verdict changes nothing by itself. The site owner sees it next to the addon on [/admin](https://foreveraddons.danpiel.net/admin).

## How it works

[`catalog.json`](catalog.json) lists Danpiel's GitHub repositories. The server (`wowf/`, Python standard library only)
reads each one again every ten minutes, without the GitHub API and without a token:

- **Repository files.** From raw.githubusercontent.com it reads:
  - the `.toc`, README.md, AGENTS.md and LICENSE;
  - the logo `.github/logo.png`, a PNG up to 1 MB. `"logo"` in `catalog.json` names another path, and `false` means none. The site serves the logo itself at `/logos/<name>.png`, and an addon without one gets a tile with its initial.
- **Release.** The newest release comes from the repository's `releases.atom`.
- **Zip name.** It comes from the `release.json` that the BigWigs packager attaches to each release.

The last good read is kept on disk. If GitHub does not answer, the site keeps showing it.

Uploaded addons live in a SQLite database and a folder of zips (`WOWF_DATA`, see `wowf/portal.py`, `db.py` and `uploads.py`).

- The catalog joins them with the GitHub ones. An uploaded record has `"source": "upload"`, no `repo`, and a `download` on this site under `/files/<name>/`.
- An upload by the site owner under a name from `catalog.json` gives that addon its newer version.

To add a GitHub-tracked addon, add it to `catalog.json` and push.

## Run it locally

```
python3 -m wowf.server --port 8080                 # reads GitHub
python3 -m wowf.server --offline tests/fixture/snapshot.json
python3 -m wowf.selftest                           # the offline tests
```

To try accounts and uploads without Battle.net, sign in as a made-up user (this computer only):

```
WOWF_DATA=/tmp/wowf-data WOWF_DEV_LOGIN=1 WOWF_PUBLIC_URL=http://127.0.0.1:8080 WOWF_OWNERS='Dev#1000' \
  python3 -m wowf.server --offline tests/fixture/snapshot.json
# then open http://127.0.0.1:8080/auth/dev?tag=Dev%231000&next=/account
```

Python 3.13 or newer.

## Deploy

The site runs on the hive cluster in the namespace `wowf`.

- [`deploy/k8s/wowf.yaml`](deploy/k8s/wowf.yaml) defines:
  - the deployment;
  - the volume `wowf-data` for the database and the zips;
  - the ingress for foreveraddons.danpiel.net and wowf.danpiel.net;
  - their TLS certificates from cert-manager.
- external-dns makes the DNS records.

The pod runs stock `python:3.13-alpine` with [`deploy/launcher.py`](deploy/launcher.py), so no image is built and CI holds no credentials. The launcher checks `main` every two minutes. On a new commit it:

1. downloads it;
2. runs `python3 -m wowf.selftest`;
3. starts the new server beside the old one on the same port;
4. stops the old server once the new one is ready.

A commit that fails its tests is never served. `https://foreveraddons.danpiel.net/healthz` shows the commit that is live.

Run `deploy/apply.sh` (kubectl context `hive`) once, and again only when something in `deploy/` changes.

### Accounts and uploads: one-time setup

1. Create an OAuth client at https://develop.battle.net/access/clients with the redirect URL
   `https://foreveraddons.danpiel.net/auth/battlenet/callback`.
2. Put its ID and secret, and the site owner's BattleTag, into the Secret `wowf-secrets`. It is never in this repository:
   ```
   kubectl --context hive -n wowf create secret generic wowf-secrets \
     --from-literal=WOWF_BNET_CLIENT_ID=… --from-literal=WOWF_BNET_CLIENT_SECRET=… \
     --from-literal=WOWF_OWNERS='Name#1234'
   kubectl --context hive -n wowf rollout restart deployment/wowf
   ```
   `WOWF_OWNERS` takes BattleTags or Battle.net account numbers, separated by commas. After the first sign-in, the account page shows the number. A number is safer than a BattleTag, because a BattleTag can be renamed.
3. Without the Secret, the catalog runs and sign-in is off.

## Licence

MIT, see [LICENSE](LICENSE). Each addon has its own licence; its page names it.
