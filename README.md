# wowf-catalog

[![build](https://github.com/Danpiel/wowf-catalog/actions/workflows/build.yml/badge.svg)](https://github.com/Danpiel/wowf-catalog/actions/workflows/build.yml)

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
| MCP server (Streamable HTTP) | `https://foreveraddons.danpiel.net/mcp`: tools `list_addons`, `get_addon`, `search_catalog`, plus resources. Authors sign in at `https://foreveraddons.danpiel.net/mcp/author` for the upload tools (below) |
| llms.txt | https://foreveraddons.danpiel.net/llms.txt and the full text in https://foreveraddons.danpiel.net/llms-full.txt |
| One addon as markdown or JSON | `https://foreveraddons.danpiel.net/addons/<name>.md`, `.json` |
| The whole catalog as JSON | https://foreveraddons.danpiel.net/catalog.json |
| How to connect | https://foreveraddons.danpiel.net/ai |

```
claude mcp add --transport http forever-addons-catalog https://foreveraddons.danpiel.net/mcp
```

The name `forever-addons` is left for the MCP server of the Forever Addons program on your own computer.

## Publishing an addon

1. Sign in with Battle.net at https://foreveraddons.danpiel.net/account. The site gets only the account number and the BattleTag.
2. Upload the addon's zip at [/upload](https://foreveraddons.danpiel.net/upload), from an AI assistant that signs in (below), or from a script with an API key made on the account page.

What a zip needs:

- **Folders.** The addon's folder with its toc inside: `MyAddon/MyAddon.toc`. Several folders are fine, and so is one more folder around them. Flavour tocs such as `MyAddon_Vanilla.toc` count as tocs.
- **Version.** A new `## Version:` in the toc for each upload.
- **Size.** Up to 25 MB, 200 MB unpacked, 5000 files.
- **Contents.** Game files only: Lua, XML, textures, sounds, fonts, texts and images. The site refuses programs, scripts for the system, links, encrypted entries and paths outside the folders. It drops hidden files and `__MACOSX` and repacks the zip, so the download holds only the addon folders.

Moderation:

- The first version of a new addon waits until the site owner approves it.
- Once an addon is approved, its next versions go out at once.
- The site owner's own uploads go out at once.
- The name of an addon and each of its folders belong to the author who uploaded it first.
- The addons in `catalog.json` belong to the site owner, who is their author on the site: they are on the owner's account page and in `my_addons`. Their pages follow GitHub, so their README, toc and logo change in the repository.

With an API key (`Authorization: Bearer fa_…`):

```
curl -H "Authorization: Bearer fa_…" --data-binary @MyAddon.zip \
  "https://foreveraddons.danpiel.net/api/v1/upload?changelog=Fixed%20tooltips"
```

`GET /api/v1` lists every call:

- `me`, `upload`, `upload-url` (a zip in a GitHub release) and `slots` (a one-time upload address);
- `addons` and `PATCH addons/<name>` (title, description, website, licence), `addons/<name>/logo` and `tokens`;
- the site owner's `admin/…` calls.

**MCP tools.** An AI assistant signs in at `https://foreveraddons.danpiel.net/mcp/author`, with no key to copy:

```
claude mcp add --transport http forever-addons-catalog https://foreveraddons.danpiel.net/mcp/author
```

1. In Claude Code, run `/mcp`, pick `forever-addons-catalog` and choose Authenticate.
2. The browser opens the site. Sign in with Battle.net and allow the assistant.
3. The assistant renews its access by itself. The account page lists the signed-in assistants, and **Disconnect** signs one out.

Signed in, the server adds these tools:

- `whoami`, `upload_addon` (it returns a one-time address for `curl -T MyAddon.zip <address>`), `upload_addon_from_url`, `my_addons` and `update_addon_info`;
- for the site owner, also `review_queue`, `moderate_addon`, `set_version_hidden`, `block_author` and `add_review`.

An API key works too, for clients without OAuth: add `--header "Authorization: Bearer fa_…"` to the command.

**AI reviewer.** `add_review` (or `POST /api/v1/admin/reviews`) is where an automatic reviewer writes its verdict on an addon in the queue: `ok`, `concern`, `reject` or `note`, with the reasons. A verdict changes nothing by itself. The site owner sees it next to the addon on [/admin](https://foreveraddons.danpiel.net/admin).

## How it works

[`catalog.json`](catalog.json) lists Danpiel's GitHub repositories. The server (Go: [`cmd/wowf`](cmd/wowf) and
[`internal/`](internal)) reads each one again every ten minutes, without the GitHub API and without a token:

- **Repository files.** From raw.githubusercontent.com it reads:
  - the `.toc`, README.md, AGENTS.md and LICENSE;
  - the logo `.github/logo.png`, a PNG up to 1 MB. `"logo"` in `catalog.json` names another path, and `false` means none. The site serves the logo itself at `/logos/<name>.png`, and an addon without one gets a tile with its initial.
- **Release.** The newest release comes from the repository's `releases.atom`.
- **Zip name.** It comes from the `release.json` that the BigWigs packager attaches to each release.

The last good read is kept on disk. If GitHub does not answer, the site keeps showing it.

Uploaded addons live in a SQLite database and a folder of zips (`WOWF_DATA`, see `internal/portal`, `internal/db`
and `internal/uploads`).

- The catalog joins them with the GitHub ones. An uploaded record has `"source": "upload"`, no `repo`, and a `download` on this site under `/files/<name>/`.
- An upload by the site owner under a name from `catalog.json` gives that addon its newer version.

To add a GitHub-tracked addon, add it to `catalog.json` and push.

**Signing in AI assistants.** The site is its own OAuth 2.1 authorization server, as the MCP specification asks ([`internal/portal/oauth.go`](internal/portal/oauth.go)):

- `/mcp/author` answers `401` with `WWW-Authenticate: Bearer resource_metadata="…"` until the client sends a token. `/mcp` stays open for reading and takes the same tokens.
- Discovery: `/.well-known/oauth-protected-resource/mcp/author` (RFC 9728) and `/.well-known/oauth-authorization-server` (RFC 8414).
- Clients register themselves at `POST /oauth/register` (RFC 7591). They are public clients, so PKCE with S256 is required. A client comes back to an https address, to `http://localhost` or `127.0.0.1` on any port, or to an app's own scheme.
- `/oauth/authorize` signs in with Battle.net when needed, then asks the author to allow the client by name.
- `POST /oauth/token` gives an access token (`fao_…`, one hour) and a refresh token (`far_…`, 90 days). A refresh token works once: each refresh gives the next pair. One that comes back after two minutes was copied, and the whole sign-in ends.
- `POST /oauth/revoke` (RFC 7009) signs a client out. Blocking an author ends all of their sign-ins.
- The database keeps only hashes of the codes and tokens.

The site owner is made the author of the `catalog.json` addons that have no record yet, at each start of the server and each sign-in of the owner.

### The pages

The server renders every page in full, so they read and work without scripts, and search engines see them whole
(canonical and hreflang links, JSON-LD). Where a page has something to do, a [Preact](https://preactjs.com) island
takes over its part:

- the catalog: search, game and kind filters, newest first, kept in the address (`?q=&game=&kind=&sort=`);
- uploads: the zip goes up with a progress bar and the answer shows on the page;
- the account: API keys made and revoked in place, an addon's texts and logo saved without leaving the page (the
  signed-in AI assistants are plain forms);
- moderation: the buttons act through `/api/v1` and the lists refresh.

An island reads its data from JSON in the page (`<script type="application/json">`), so the Content-Security-Policy
allows scripts from this site only and no inline code. The islands are TypeScript in [`web/src`](web/src); Preact and
@preact/signals are vendored in `web/vendor` (MIT). `go generate ./web` bundles them into `web/static/app.js` with
esbuild's Go API, so Node.js and npm are not needed. The bundle is committed, and CI checks that it matches `web/src`.

## Run it locally

```
go run ./cmd/wowf --port 8080                      # reads GitHub
go run ./cmd/wowf --offline tests/fixture/snapshot.json
go test ./...                                      # the offline tests
go generate ./web                                  # after a change in web/src
```

To try accounts and uploads without Battle.net, sign in as a made-up user (this computer only):

```
WOWF_DATA=/tmp/wowf-data WOWF_DEV_LOGIN=1 WOWF_PUBLIC_URL=http://127.0.0.1:8080 WOWF_OWNERS='Dev#1000' \
  go run ./cmd/wowf --offline tests/fixture/snapshot.json
# then open http://127.0.0.1:8080/auth/dev?tag=Dev%231000&next=/account
```

Go 1.26 or newer. The database is SQLite through modernc.org/sqlite (pure Go), so the binary is static and needs no C
compiler.

## Deploy

The site runs on the hive cluster in the namespace `wowf`.

- [`deploy/k8s/wowf.yaml`](deploy/k8s/wowf.yaml) defines:
  - the deployment;
  - the volume `wowf-data` for the database and the zips;
  - the ingress for foreveraddons.danpiel.net and wowf.danpiel.net;
  - their TLS certificates from cert-manager.
- external-dns makes the DNS records.

No image is built and the cluster holds no credentials:

1. CI ([`build.yml`](.github/workflows/build.yml)) tests every push. For a commit of `main` it then publishes the
   release `build-<first 12 digits of the commit>`: the server and the offline tests as static Linux binaries for
   amd64 and arm64, gzipped, and `SHA256SUMS`. It keeps the newest five builds and needs only its own `GITHUB_TOKEN`.
2. The pod runs stock `alpine` with [`deploy/launcher.sh`](deploy/launcher.sh) (busybox `sh`). Every two minutes the
   launcher reads `main`'s commit from GitHub's public ref list (the one git reads; no API, no rate limit), which also
   lists the build tags. Once a newer commit has its build, the launcher:
   1. downloads it and checks it against `SHA256SUMS`;
   2. runs its tests once more, in the pod;
   3. starts the new server beside the old one on the same port (SO_REUSEPORT);
   4. stops the old server once the new one is ready.

A push to `main` is live in about five minutes. A commit whose tests fail is never served, and the site stays on the
one before. `https://foreveraddons.danpiel.net/healthz` shows the commit that is live.

Run `deploy/apply.sh` (kubectl context `hive`) once, and again only when something in `deploy/` changes.

**From the Python server to Go (once).** The Python pod's launcher cannot run the Go commit: its tests fail there,
so it keeps serving the last Python commit. After the merge to `main`, wait until CI has published the build
(the release `build-<commit>`), then run `deploy/apply.sh`: the pod restarts on alpine and the launcher pulls the Go
build. The Go server reads the same `wowf.sqlite3` on the volume `wowf-data`. To go back, apply `deploy/` from the
last Python commit.

### Accounts and uploads: one-time setup

1. Create an OAuth client at https://develop.battle.net/access/clients with the redirect URL
   `https://foreveraddons.danpiel.net/auth/battlenet/callback`.
2. Put its ID and secret, and the site owner's BattleTag, into the Secret `wowf-secrets`. It is never in this repository.
   `deploy/set-secrets.sh` asks for the three values (the secret is not shown), writes the Secret and restarts the
   catalog; `--dry-run` only lets the server check them. By hand:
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
