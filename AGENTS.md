# AGENTS.md

AI agents may use this catalog (Forever Addons, https://foreveraddons.danpiel.net; formerly wowf.danpiel.net) and
everything it lists freely. Danpiel's addons are open source, the libraries are MIT; uploaded addons name their own
licence.

## Using the catalog

- The MCP server is `https://foreveraddons.danpiel.net/mcp` (Streamable HTTP, stateless, no sign-in to read). Its tools:
  - `list_addons {kind?: addon|library, game?: forever|retail|classic}`;
  - `get_addon {name, readme?}`: facts, install, embed snippet, what's new, AGENTS.md and README;
  - `search_catalog {query}`.
- Authors add `https://foreveraddons.danpiel.net/mcp/author` instead: the client signs in with OAuth (the browser
  opens the site, the author signs in with Battle.net and allows it) and renews its access by itself
  (`claude mcp add --transport http forever-addons-catalog https://foreveraddons.danpiel.net/mcp/author`, then
  `/mcp` and Authenticate). An API key made at `/account`, sent as `Authorization: Bearer fa_…`, works as well.
  Signed in, it also has `whoami`, `upload_addon` (returns a one-time address: PUT the zip there,
  `curl -T MyAddon.zip <address>`), `upload_addon_from_url` (a zip in a GitHub release), `my_addons` and
  `update_addon_info`; the site owner also gets `review_queue`, `moderate_addon`, `set_version_hidden`,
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

- The server is Go (`cmd/wowf`, `internal/`); `go.mod` names the Go version. Keep dependencies few and pure Go
  (CGO stays off: CI builds static Linux binaries). The pages' scripts are Preact islands in TypeScript (`web/src`).
- `gofmt`, `go vet ./...` and `go test ./...` must pass; CI runs them on every push.
  - The tests are offline and live in one package, `tests/` (one test binary). They use `tests/fixture/snapshot.json`
    and the other fixtures there, embedded.
  - The launcher on hive runs that test binary again before it switches to a new build. A failing commit is never
    served, and the site stays on the one before.
  - The launcher runs the tests with an empty environment, and a test never reads the server's environment or data
    folder: it makes temporary ones (`tests/portal_test.go`).
- After a change in `web/src`, run `go generate ./web` and commit `web/static/app.js` with it (CI checks that the
  bundle matches its sources). Preact and @preact/signals are vendored in `web/vendor/node_modules`; no Node.js or
  npm is needed. Every page must read and work without the islands: the server renders it whole, and an island
  only takes over its part. An island gets its data from `<script type="application/json">` in the page; the
  Content-Security-Policy allows no inline code.
- Every push to `main` goes live within about five minutes: CI tests it and publishes the build (the release
  `build-<commit>`), and the pod's launcher (`deploy/launcher.sh`) pulls it. `https://foreveraddons.danpiel.net/healthz`
  names the live commit.
- Run `deploy/apply.sh` only when something in `deploy/` changes.
- Add an addon or library to `catalog.json`.
  - Its repository needs a `.toc` at the root and releases made by the BigWigs packager (`release.json`).
  - A logo goes in `.github/logo.png` of its repository (PNG, square, 400x400 is plenty).
  - A library needs `libstub` and `dataset` fields.
- Page texts live in every language of the WoW game client in `internal/texts/pages.json` (`T`, `AI`): English (`en`,
  no URL prefix), Russian (`ru`), German (`de`), French (`fr`), Spanish (`es`), Italian (`it`), Brazilian Portuguese
  (`pt-br`), Korean (`ko`), Simplified Chinese (`zh-cn`) and Traditional Chinese (`zh-tw`). `texts.Langs` lists them;
  change all of them together (a test fails when a language lacks a key or a placeholder).
  - An unprefixed HTML page (`/`, `/ai`, `/addons/<name>`) answers `302` to the visitor's language when the `lang`
    cookie (set by the language menu, `web/src/page.ts`) or `Accept-Language` asks for another one.
  - The `.md`, `.json` and llms texts stay English.
- Use LF line endings only, with no BOM (see `.gitattributes`).
- The repository is public, so it holds no tokens or secrets. Battle.net's client ID and secret and the site
  owner (`WOWF_OWNERS`) live only in the Kubernetes Secret `wowf-secrets`, which the site owner makes by hand
  (README.md); the database keeps hashes of session cookies, API keys, OAuth codes and tokens and upload
  addresses, never the values.
  CI needs no secret besides its own `GITHUB_TOKEN`.
- Accounts, uploads and moderation: `internal/portal` (pages `/account`, `/upload`, `/admin`, the `/api/v1` calls,
  `/files/`, Battle.net sign-in), `internal/db` (SQLite through modernc.org/sqlite, WAL; the schema the Python server
  made, read as it is), `internal/uploads` (the zip checks and the catalog records); their texts are in
  `internal/texts/portal.json` (`P` in every language, `ADMIN` in English and Russian).
- MCP clients sign in through `internal/portal/oauth.go`: OAuth 2.1 as the MCP specification has it (protected
  resource and authorization server metadata, dynamic client registration, PKCE S256, refresh tokens that rotate).
  `/mcp/author` needs a token and answers `401` with `resource_metadata`; `/mcp` stays open. The grants live in
  `internal/db/oauth.go`.
- The site owner is the author of the `catalog.json` addons on the site (`Portal.ClaimCatalog`, at start and at the
  owner's sign-in), but their pages follow GitHub: editing one answers `409`.
