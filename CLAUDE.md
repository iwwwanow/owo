# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Product boundaries and service independence rules are in @AGENTS.md.

## Commands

**Build:**
```bash
go build ./...
# or all service binaries locally (admin is optional):
go build -o ./tmp/bin/ ./cmd/core ./cmd/gateway ./cmd/renderer ./cmd/worker ./cmd/admin ./cmd/cli
```

**Run (development):**
```bash
./scripts/dev.sh
docker-compose up air
# or directly with air:
air -c .air.toml
```

**Test:**
```bash
go test -race ./...
```

**Format templates:**
```bash
pnpm prettier
```

**Production build:**
```bash
docker build -t owo .
docker-compose -f docker-compose.image.yml up
# optional admin sidecar SPA/image:
pnpm --dir web/admin install --frozen-lockfile && pnpm --dir web/admin build
docker build -f Dockerfile.admin -t owo-admin .
```

**Install/update (host):**
```bash
curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
```
Creates `./owo/{uploads,data,keys,extensions,logs,cache,private,authorized_keys,ssh_keys}` and a managed `./docker-compose.yml`; rerun or pass `update` to pull and recreate without touching data or host keys (`OWO_VERSION`/`--version` pins the image).

## Documentation

User documentation lives in `docs/` (VitePress, English) and is published at https://iwwwanow.github.io/owo/. Build with `pnpm docs:build`, preview with `pnpm docs:preview`. The static HTTP API contract is OpenAPI 3.1 generated from declarative Go descriptions in `internal/packages/openapi31`; `./scripts/generate-openapi.sh` regenerates `docs/public/openapi.json` and embedded `internal/packages/openapi31/gateway.json`, and `internal/apps/gateway/openapi_contract_test.go` enforces the contract. At runtime `GET /openapi.json` merges active module operations into the static document.

## Architecture

**owo** is a file-based portfolio web server written in Go. It reads a directory of uploaded files and renders them as a dynamic website.

### Services and packages

The system runs as four default services (`core`/`gateway`/`renderer`/`worker`) plus an optional `admin` sidecar and shared packages:

- **core** (`cmd/core`, `internal/apps/core`) — platform engine and state owner: file `Store` (`internal/apps/core/content`), page model (`internal/apps/core/site`), image cache (`internal/apps/core/imagecache`), in-memory feature registry and lease/TTL (`internal/apps/core/registry`), in-memory git projections/pull queue (`internal/apps/core/gitstate`), durable events catalog/outbox (`internal/apps/core/events`, `data/events.db`), extension manager/revision store and script catalog sources (`internal/apps/core/extensions`), Lua server module runtime/sandbox/API/SQLite/routing (`internal/apps/core/modules`, `gopher-lua`, `data/<scope>/module.db`), shared layout/manifest/key store (`internal/packages/{layout,extensions,keystore}`) plus `secretbox`/`diaglog`, gRPC `Core`, `ServiceRegistry`, `ExtensionManager` and `ServerModules`; owns `OWO_ROOT` layout groups, backup index/groups/snapshots, module/event limits, catalog source/limit env (`OWO_COMMUNITY_CATALOG_URL`, `CATALOG_*`), `FEATURE_LEASE_TTL`, `GIT_PULL_TTL`/`GIT_PULL_BACKOFF_MIN`/`GIT_PULL_BACKOFF_MAX` and core features (`core.git`, `core.extensions`, `core.server-modules`, `core.events`, `core.script-library`)
- **renderer** (`cmd/renderer`, `internal/apps/renderer`) — parses templates once from `TEMPLATES_DIR`, renders HTML/error/sitemap/robots, builds SEO (`title/description`, canonical, OG/Twitter, JSON-LD, `noindex` on errors); gRPC `Renderer`, no durable state, no filesystem reads
- **gateway** (`cmd/gateway`, `internal/apps/gateway`) — thin HTTP facade: routing, handlers, Bearer admin auth, recovery, feature gate via core `ListFeatures` (fail-closed 404), OpenAPI 3.1 static/merged endpoint (`/openapi.json`), module route dispatch (`gateway.server-modules`), backup index/groups (`GET /backup`, `/backup/{group}`, `/backup/all`), maps gRPC/stream errors; serves `/assets` from `STATIC_DIR`; uploads via `http.ServeContent` adapter; `.env`/`.env.*` hidden from all HTTP paths/listings/aliases; `?static` wins over `?api`, reserved routes win over modules, resize symlinks rejected outside uploads; backup skips invalid/external symlinks, directory symlinks, `cache`/`.owo.tmp`/`.db-wal`/`.db-shm` and plaintext `.env*`; `GET /{path}?api` returns page items JSON (`page`, `resources`, `sections`, `demotedResources`, `hiddenResources`, item fields `id/path/title/description/cover/coverIsVideo/isDir/badge/expanded/dividerBefore/isGit/gitFailed`, page fields `title/description/cover/isGit/gitFailed`, 404 JSON); `robots.txt`/`sitemap.xml` routes; base URL from `PUBLIC_URL`/`SITE_URL` or request `Host` + `X-Forwarded-Proto`/TLS
- **worker** (`cmd/worker`, `internal/apps/worker`) — background tasks: periodic cache cleanup through core `ClearCache` (`worker.cache-cleanup`, `CACHE_CLEANUP_INTERVAL`), git scanner/queue (`worker.git`, requires `core.git`): initializes declared repos from ready remotes, reconciles stat snapshots `(mtime_ns, ctime_ns, size, inode, mode)` in SQLite `WORKER_DB_PATH` (`data/worker.db` under `OWO_ROOT`), uses fsnotify only as a debounced hint with full rescan on errors/overflow, claims `git pull --ff-only` commands from core (TTL/backoff/singleflight), reports `resource.changed`/`resource.deleted` events with `source: "git"` and `path`; private mirror (`worker.private`, requires `core.server-modules`) mirrors uploads directories into `private/` without deleting private-only files and encrypts `.env` to `private/<scope>/.env.encrypted` with `keys/secrets.key`; skipped with a log when its feature is inactive
- **admin** (`cmd/admin`, `internal/apps/admin`, optional sidecar) — owner GUI over existing headless contracts only: Go SSH/SFTP client using `golang.org/x/crypto/ssh` + `github.com/pkg/sftp` with `known_hosts` host key check, own symlink/path resolver and root confinement (`SFTP_ROOT` = core `PUBLIC_DIR`), safe file backend (list/stat/read/atomic write/mkdir/rename/delete/streaming upload/download/symlink aliases, `.owo-admin-tmp-*` temp cleanup, `.owo.tmp`/`.git` hidden/rejected, optimistic mtime/size conflicts), HTTP API/static SPA on own origin (`ADMIN_PORT` 3001), gateway proxy (`/admin/extensions*`, `/backup`, `/cache/clear` with server-side `ADMIN_TOKEN`), preview URL from `PREVIEW_BASE_URL` + transliterated path, same-origin/CSRF checks, CSP/security headers and fail-closed feature gating via core `ListFeatures`; registers service `admin` with `admin.panel` (requires `core.content`) and `admin.extensions` (requires `gateway.extensions`); no built-in login (private network/VPN/reverse proxy external auth). Frontend `web/admin` is SolidJS + `@opencode/ui` 2.7.0 + Tailwind CSS/Kobalte + CodeMirror 6, built with Vite into `web/admin/dist`, served by `ADMIN_STATIC_DIR` (`/app/web`), no Node at runtime. Container image `Dockerfile.admin` runs non-root UID/GID `10001`, mounts only key/known_hosts read-only; default image/compose/install unchanged
- **domain** (`internal/packages/domain`) — pure models and rules without I/O; **text** (`internal/packages/text`) — transliteration; **contracts** (`internal/packages/contracts`) — generated protobuf/gRPC from `proto/owo/v1`
- **serviceclient** (`internal/packages/serviceclient`) — shared gRPC clients/converters and `Registrar` registration/heartbeat/re-registration with lease TTL from core
- **config** (`internal/packages/config`, per-service `cmd/<service>/config.go`) — shared parsing helpers and feature flag primitives; per-service loaders `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker`/`LoadAdmin` in `cmd/<service>`; each service reads only its variables and validates `OWO_DISABLED_FEATURES` for its own feature ids
- **cmd/cli** — `owo` CLI (`help`/`version`, `extensions list|status|install|update|catalog|enable|disable|set` gRPC client, `--source`/`--pin`, `openapi [--base file]` merged OpenAPI 3.1 output, `CORE_ADDR`, `--json`)
- **gateway** admin extension routes — `/admin/extensions` (list), `/admin/extensions/catalog` (GET, `gateway.script-library`), `/admin/extensions/item/{path}` (GET/PATCH), `/admin/extensions/install` and `/admin/extensions/update` (POST, `local|native|community`), Bearer `ADMIN_TOKEN`, features `gateway.extensions` (requires `core.extensions`) and `gateway.script-library` (requires `gateway.extensions` and `core.script-library`); gateway and CLI use OpenAPI 3.1 generated by `internal/packages/openapi31` with module operations merged at runtime

### Data flow

HTTP request → gateway → (gRPC) core / renderer → HTTP response; opening a git repository page or its `?api` may enqueue an async pull in core; worker pulls/clears cache and pushes git projections, events and pull results to core on schedule/queue. Optional admin serves its SPA/API separately and talks to core over gRPC/SFTP and gateway over HTTP; stopping admin leaves core/gateway/renderer/worker/SFTP unaffected.

The container entrypoint (`scripts/docker-entrypoint.sh`) under `tini` supervises `sshd` and `core`, `renderer`, `gateway`, `worker`, restarting any process that exits and stopping all gracefully on `TERM`/`INT`; gateway listens on `PORT` (8080 in the image), internal services use loopback `127.0.0.1:9001/9002`.

### File system conventions

Portfolio items live under `PUBLIC_DIR` (production: `/var/www/owo/uploads`, dev: `./test/uploads`). Each directory can have a `.meta/` subfolder with:
- `index.html`, `index.css`, `index.js`, `index.md` — static assets injected into the page
- `header.md`/`header.html` and `footer.md`/`footer.html` — optional trusted header/footer content included on the directory's own page only when `header.extend-content`/`footer.extend-content` is true in the root uploads config (`.md` rendered by `MarkdownToHTML`, `.html` inline raw, md before html; no inheritance, error pages unchanged)
- `cover.png` / `cover.jpg` / etc. — directory cover image; takes priority over the fallback, which picks the first visible direct image in the directory (no recursive lookup, hidden `.` files skipped) when `.meta/cover.*` is absent
- `index.lua` + `config.yaml` — server module stored in `<target-dir>/.meta/` with logical scope `<target-dir>`; routes under `/<scope>/...`, data in `data/<scope>/module.db`, logs in `logs/<scope>/module.jsonl`; examples in `examples/server-modules/`

Symlinks in `PUBLIC_DIR` are resource aliases: alias name/path/title and markers/`hide-items` apply to the alias, while kind/content/cover/description/badge come from the target; targets must resolve inside `PUBLIC_DIR` (external/broken/cyclic symlinks hidden with warning); `.link`/`.meta/index.link` are ordinary files (no redirects).

Name prefixes work only as the first character: `.` hides, `!` pins/expands (`card--span-2`), `#` demotes/compacts (`grid--hidden`), `_directory` renders a section on the parent page. Resource lists put directories before files with an HR divider; `hide-items` hides `.`-prefixed children on every page. Text cards (`KindText`) show their lowercase extension without the dot as a `card__dir-badge border_dashed` badge; directories keep `directory`, other kinds get no badge. Git repositories declared in the root uploads config `git` map (`path: {originUrl}` per directory; strict path/URL validation; `.git` service directory never listed) get `card--git`, an inverted `card__git-badge` reading `git` (white on black) replacing the directory/extension badge, `<body class="git-repository">` with `.git-banner` on their page, and fixed `git pull failed` (`.card__git-error`) on init/remote/pull errors; without active `worker.git` no git classes/badges/errors render (`?api` keeps boolean `isGit`/`gitFailed` false). Videos (`.mp4`, `.webm`, `.mov`) render with `<video>` on pages and cards and can be `.meta/cover.*`; `?static&width/height` returns the original video (no resize).

### Styles (`web/static/`)

Styles come from the `web/static/uiu` submodule (`iwwwanow/uiu`, pinned to a release tag); `web/static/css/index.css` imports `/assets/uiu/owo.css` and owns the small owo-level git additions (`.card--git`, `.card__git-badge`, `.card__git-error`, `.git-banner`, `.git-repository`); `uiu` itself is not modified by git integration. Initialize the submodule after cloning with `git submodule update --init`. For local `uiu` edits, create gitignored `docker-compose.override.yml` mounting `../iwwwanow_uiu:/var/www/owo/static/uiu` into the `air` service (see README).

### Templates (`web/templates/`)

- `pages/resource` — main page template
- `fragments/` — head, header, content, footer partials
- `components/` — card, iframe, html, image, code, hr

Templates are loaded from `TEMPLATES_DIR` (`/var/www/owo/templates` by default). Local runs without the container use `TEMPLATES_DIR=web/templates`.

### Key environment variables

| Variable | Service | Default | Description |
|---|---|---|---|
| `PORT` | gateway | `3000` | HTTP server port |
| `STATIC_DIR` | gateway | `/var/www/owo/static` | Application static files served under `/assets/` |
| `PUBLIC_URL` | gateway | — | Public base URL for canonical/OG URLs, `robots.txt` and `sitemap.xml` (falls back to `SITE_URL`, then request host/scheme) |
| `ADMIN_TOKEN` | gateway, admin | — | Bearer token for `GET /backup`/`/backup/{group}`, `POST /cache/clear` and `/admin/extensions*`; gateway returns `404` and admin proxy routes fail closed when unset; never sent to browser |
| `CORE_ADDR` | gateway, renderer, worker, admin | `127.0.0.1:9001` | Core gRPC address |
| `RENDERER_ADDR` | gateway | `127.0.0.1:9002` | Renderer gRPC address |
| `CORE_LISTEN_ADDR` | core | `127.0.0.1:9001` | Core gRPC listen address |
| `OWO_ROOT` | core, worker | `/var/www/owo` | Flat instance layout root (`uploads,data,keys,extensions,logs,cache,private`) |
| `PUBLIC_DIR` | core, worker | `$OWO_ROOT/uploads` | Path to uploads directory |
| `DATA_DIR` | core | `$OWO_ROOT/data` | Instance/module data directory |
| `KEYS_DIR` | core, worker | `$OWO_ROOT/keys` | Key store directory (`secrets.key` for `.env` encryption) |
| `EXTENSIONS_DIR` | core | `$OWO_ROOT/extensions` | Installed extension revisions |
| `LOGS_DIR` | core | `$OWO_ROOT/logs` | Diagnostics logs directory |
| `CACHE_DIR` | core | `$OWO_ROOT/cache` | Path to image resize cache |
| `PRIVATE_DIR` | core, worker | `$OWO_ROOT/private` | Private instance files directory (`.env.encrypted`, private-only files) |
| `BACKUP_MAX_BYTES` | core | `1073741824` | Maximum uncompressed backup size for `/backup/{group}`/`/backup/all` (`413` above) |
| `BACKUP_MAX_FILES` | core | `10000` | Maximum file count for `/backup/{group}`/`/backup/all` (`413` above) |
| `OWO_COMMUNITY_CATALOG_URL` | core | — | Community catalog GitHub repository URL (`https://github.com/<owner>/<repo>`) |
| `CATALOG_ARCHIVE_MAX_BYTES` / `CATALOG_EXTRACTED_MAX_BYTES` / `CATALOG_MAX_FILES` | core | `67108864` / `134217728` / `10000` | Catalog archive download/extraction/file limits (`413` above) |
| `CATALOG_HTTP_TIMEOUT` | core | `2m` | Catalog archive download timeout (Go duration) |
| `FEATURE_LEASE_TTL` | core | `30s` | Feature registration lease TTL (clients take it from the registration response) |
| `GIT_PULL_TTL` | core | `5m` | TTL for enqueued/attempted git pulls (Go duration) |
| `GIT_PULL_BACKOFF_MIN` / `GIT_PULL_BACKOFF_MAX` | core, worker | `5m` / `1h` | Min/max exponential backoff for git pull/init failures; max must be >= min |
| `RENDERER_LISTEN_ADDR` | renderer | `127.0.0.1:9002` | Renderer gRPC listen address |
| `TEMPLATES_DIR` | renderer | `/var/www/owo/templates` | Path to page templates |
| `CACHE_CLEANUP_INTERVAL` | worker | `120h` | Interval for periodic cache cleanup via core |
| `WORKER_DB_PATH` | worker | `$OWO_ROOT/data/worker.db` | Worker SQLite snapshot database |
| `SCAN_INTERVAL` | worker | `15m` | Periodic full stat walk of declared git repositories |
| `GIT_PULL_TIMEOUT` | worker | `2m` | Timeout for one git operation/pull |
| `GIT_WATCH_DEBOUNCE` | worker | `1s` | fsnotify dirty debounce |
| `WORKER_POLL_INTERVAL` | worker | `2s` | Queue poll interval for git pulls |
| `PRIVATE_SCAN_INTERVAL` | worker | `30s` | Private mirror/`.env` encryption scan interval |
| `EVENT_MAX_ATTEMPTS` | core | `5` | Max event delivery attempts before dead-letter |
| `EVENT_POLL_INTERVAL` | core | `1s` | Event outbox poll interval |
| `MODULE_REQUEST_TIMEOUT` | core | `5s` | Lua call timeout |
| `MODULE_MAX_INSTRUCTIONS` | core | `1000000` | Lua instruction limit per call |
| `MODULE_MAX_REQUEST_BYTES` | core, gateway | `1048576` | Module request body limit (`413`); gateway caps before buffering |
| `MODULE_MAX_RESPONSE_BYTES` | core | `1048576` | Module response body limit (`413`) |
| `MODULE_MAX_DATA_BYTES` | core | `10485760` | Per-module SQLite data quota |
| `MODULE_HTTP_TIMEOUT` | core | `5s` | Outbound module HTTP timeout |
| `MODULE_HTTP_MAX_BYTES` | core | `1048576` | Outbound module HTTP response limit |
| `OWO_DISABLED_FEATURES` | all | — | Comma-separated feature ids disabled for this service; ids of other services are ignored, unknown ids fail startup |
| `ADMIN_PORT` | admin | `3001` | Admin HTTP port (own origin) |
| `ADMIN_PUBLIC_URL` | admin | — (required) | Browser-visible admin origin without path/query (same-origin/CSRF and CSP) |
| `PREVIEW_BASE_URL` | admin | — (required) | Browser-visible public owo origin for preview iframe and CSP `frame-src` |
| `GATEWAY_URL` | admin | `http://127.0.0.1:8080` | Internal gateway origin for admin proxy |
| `SFTP_ADDR` / `SFTP_USER` | admin | required / `root` | Core SFTP `host:port` and SSH user |
| `SFTP_KEY_PATH` / `SFTP_KNOWN_HOSTS` | admin | required | Unencrypted client key and known_hosts (`[host]:port` supported), readable by UID `10001` |
| `SFTP_ROOT` | admin | `/var/www/owo/uploads` | Uploads root; must match core `PUBLIC_DIR` |
| `ADMIN_MAX_EDIT_BYTES` / `ADMIN_MAX_UPLOAD_BYTES` / `ADMIN_SFTP_TIMEOUT` | admin | `2097152` / `1073741824` / `15s` | Text edit limit, streaming upload limit and SFTP timeout |
| `ADMIN_STATIC_DIR` | admin | `/app/web` | Built SPA directory in admin image |
| `TZ` | all | `Europe/Moscow` | Timezone |

The Docker entrypoint also reads `SSH_PORT` (runtime `Port` in `/tmp/owo_sshd_config`; default from `/etc/ssh/sshd_config`, `22`) and `PUBLIC_DIR` (rendered into `ForceCommand internal-sftp -d`). It starts `sshd -f /tmp/owo_sshd_config`, leaving `/etc/ssh/sshd_config` untouched; the entrypoint generates RSA host keys if missing and preserves mounted host keys. Compose and the installer use bind mounts for `./owo/{uploads,data,keys,extensions,logs,cache,private}`, `./owo/authorized_keys` and `./owo/ssh_keys/ssh_host_rsa_key[.pub]`; dev Air mounts `./tmp/owo/{data,keys,extensions,logs,cache,private}` with `OWO_ROOT=/var/www/owo` and `WORKER_DB_PATH=/var/www/owo/data/worker.db` (`scripts/dev.sh` uses `OWO_ROOT=tmp/owo`, `PUBLIC_DIR=test/uploads`, `WORKER_DB_PATH=$OWO_ROOT/data/worker.db`). Legacy `./owo/owo.data` layouts are not migrated automatically; move uploads and rerun the installer.

### Deployment

Push to `master` triggers GitHub Actions: Semantic Release → Docker multi-platform build → push to GHCR → Dokku deploy to production; the independent `docker-admin` job publishes the optional `ghcr.io/iwwwanow/owo-admin` image when a release exists, and Test/Docs jobs build `web/admin` before release. `scripts/install.sh` installs or updates a host installation and writes a managed `docker-compose.yml`; `docker-compose.admin.yml` is an optional sidecar example with a private compose network (`CORE_LISTEN_ADDR=0.0.0.0:9001` inside the network, port 9001 not published) and only read-only key/known_hosts mounts for admin; `scripts/smoke-admin.sh [core-image] [admin-image]` checks it end to end and verifies service independence.
