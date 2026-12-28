# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Product boundaries and service independence rules are in @AGENTS.md.

## Commands

**Build:**
```bash
go build ./...
# or all service binaries locally:
go build -o ./tmp/bin/ ./cmd/core ./cmd/gateway ./cmd/renderer ./cmd/worker ./cmd/cli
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
```

**Install/update (host):**
```bash
curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
```
Creates `./owo/{uploads,cache,authorized_keys,ssh_keys}` and a managed `./docker-compose.yml`; rerun or pass `update` to pull and recreate without touching data or host keys (`OWO_VERSION`/`--version` pins the image).

## Documentation

User documentation lives in `docs/` (VitePress, English) and is published at https://iwwwanow.github.io/owo/. Build with `pnpm docs:build`, preview with `pnpm docs:preview`. The HTTP API is described by swag annotations in Go; `./scripts/generate-openapi.sh` regenerates `docs/public/openapi.json`, and `internal/apps/gateway/openapi_contract_test.go` enforces the contract.

## Architecture

**owo** is a file-based portfolio web server written in Go. It reads a directory of uploaded files and renders them as a dynamic website.

### Services and packages

The system runs as four services plus a shared client package:

- **core** (`cmd/core`, `internal/apps/core`) — platform engine and state owner: file `Store` (`internal/apps/core/content`), page model (`internal/apps/core/site`), image cache (`internal/apps/core/imagecache`), in-memory feature registry and lease/TTL (`internal/apps/core/registry`), gRPC `Core` and `ServiceRegistry`; owns `PUBLIC_DIR`, `CACHE_DIR`, backup limits, `FEATURE_LEASE_TTL` and core features
- **renderer** (`cmd/renderer`, `internal/apps/renderer`) — parses templates once from `TEMPLATES_DIR`, renders HTML/error/sitemap/robots, builds SEO (`title/description`, canonical, OG/Twitter, JSON-LD, `noindex` on errors); gRPC `Renderer`, no durable state, no filesystem reads
- **gateway** (`cmd/gateway`, `internal/apps/gateway`) — thin HTTP facade: routing, handlers, Bearer admin auth, recovery, feature gate via core `ListFeatures` (fail-closed 404), HTTP contract and swag/OpenAPI annotations; maps gRPC/stream errors; serves `/assets` from `STATIC_DIR`; uploads via `http.ServeContent` adapter; `?static` wins over `?api`, resize symlinks rejected outside uploads; backup skips invalid/external symlinks and directory symlinks; `GET /{path}?api` returns page items JSON (`page`, `resources`, `sections`, `demotedResources`, `hiddenResources`, item fields `id/path/title/description/cover/coverIsVideo/isDir/badge/expanded/dividerBefore`, 404 JSON); `robots.txt`/`sitemap.xml` routes; base URL from `PUBLIC_URL`/`SITE_URL` or request `Host` + `X-Forwarded-Proto`/TLS
- **worker** (`cmd/worker`, `internal/apps/worker`) — background tasks; currently periodic cache cleanup every `CACHE_CLEANUP_INTERVAL` through core `ClearCache`, skipped with a log when `worker.cache-cleanup`/`core.cache` is inactive
- **domain** (`internal/packages/domain`) — pure models and rules without I/O; **text** (`internal/packages/text`) — transliteration; **contracts** (`internal/packages/contracts`) — generated protobuf/gRPC from `proto/owo/v1`
- **serviceclient** (`internal/packages/serviceclient`) — shared gRPC clients/converters and `Registrar` registration/heartbeat/re-registration with lease TTL from core
- **config** (`internal/packages/config`, per-service `cmd/<service>/config.go`) — shared parsing helpers and feature flag primitives; per-service loaders `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker` in `cmd/<service>`; each service reads only its variables and validates `OWO_DISABLED_FEATURES` for its own feature ids
- **cmd/cli** — minimal `owo` CLI (`help`/`version`)

### Data flow

HTTP request → gateway → (gRPC) core / renderer → HTTP response; worker → core `ClearCache` on schedule.

The container entrypoint (`scripts/docker-entrypoint.sh`) under `tini` supervises `sshd` and `core`, `renderer`, `gateway`, `worker`, restarting any process that exits and stopping all gracefully on `TERM`/`INT`; gateway listens on `PORT` (8080 in the image), internal services use loopback `127.0.0.1:9001/9002`.

### File system conventions

Portfolio items live under `PUBLIC_DIR` (production: `/var/www/owo/uploads`, dev: `./test/uploads`). Each directory can have a `.meta/` subfolder with:
- `index.html`, `index.css`, `index.js`, `index.md` — static assets injected into the page
- `header.md`/`header.html` and `footer.md`/`footer.html` — optional trusted header/footer content included on the directory's own page only when `header.extend-content`/`footer.extend-content` is true in the root uploads config (`.md` rendered by `MarkdownToHTML`, `.html` inline raw, md before html; no inheritance, error pages unchanged)
- `cover.png` / `cover.jpg` / etc. — directory cover image; takes priority over the fallback, which picks the first visible direct image in the directory (no recursive lookup, hidden `.` files skipped) when `.meta/cover.*` is absent

Symlinks in `PUBLIC_DIR` are resource aliases: alias name/path/title and markers/`hide-items` apply to the alias, while kind/content/cover/description/badge come from the target; targets must resolve inside `PUBLIC_DIR` (external/broken/cyclic symlinks hidden with warning); `.link`/`.meta/index.link` are ordinary files (no redirects).

Name prefixes work only as the first character: `.` hides, `!` pins/expands (`card--span-2`), `#` demotes/compacts (`grid--hidden`), `_directory` renders a section on the parent page. Resource lists put directories before files with an HR divider; `hide-items` hides `.`-prefixed children on every page. Text cards (`KindText`) show their lowercase extension without the dot as a `card__dir-badge border_dashed` badge; directories keep `directory`, other kinds get no badge (no uiu/CSS changes). Videos (`.mp4`, `.webm`, `.mov`) render with `<video>` on pages and cards and can be `.meta/cover.*`; `?static&width/height` returns the original video (no resize).

### Styles (`web/static/`)

Styles come from the `web/static/uiu` submodule (`iwwwanow/uiu`, pinned to a release tag); `web/static/css/index.css` only imports `/assets/uiu/owo.css`. Initialize the submodule after cloning with `git submodule update --init`. For local `uiu` edits, create gitignored `docker-compose.override.yml` mounting `../iwwwanow_uiu:/var/www/owo/static/uiu` into the `air` service (see README).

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
| `ADMIN_TOKEN` | gateway | — | Bearer token for `GET /backup` and `POST /cache/clear`; routes return `404` when unset |
| `CORE_ADDR` | gateway, renderer, worker | `127.0.0.1:9001` | Core gRPC address |
| `RENDERER_ADDR` | gateway | `127.0.0.1:9002` | Renderer gRPC address |
| `CORE_LISTEN_ADDR` | core | `127.0.0.1:9001` | Core gRPC listen address |
| `PUBLIC_DIR` | core | `/var/www/owo/uploads` | Path to uploads directory |
| `CACHE_DIR` | core | `/var/www/owo/cache` | Path to image resize cache |
| `BACKUP_MAX_BYTES` | core | `1073741824` | Maximum uncompressed uploads size for `/backup` (`413` above) |
| `BACKUP_MAX_FILES` | core | `10000` | Maximum file count for `/backup` (`413` above) |
| `FEATURE_LEASE_TTL` | core | `30s` | Feature registration lease TTL (clients take it from the registration response) |
| `RENDERER_LISTEN_ADDR` | renderer | `127.0.0.1:9002` | Renderer gRPC listen address |
| `TEMPLATES_DIR` | renderer | `/var/www/owo/templates` | Path to page templates |
| `CACHE_CLEANUP_INTERVAL` | worker | `120h` | Interval for periodic cache cleanup via core |
| `OWO_DISABLED_FEATURES` | all | — | Comma-separated feature ids disabled for this service; ids of other services are ignored, unknown ids fail startup |
| `TZ` | all | `Europe/Moscow` | Timezone |

The Docker entrypoint also reads `SSH_PORT` (runtime `Port` in `/tmp/owo_sshd_config`; default from `/etc/ssh/sshd_config`, `22`) and `PUBLIC_DIR` (rendered into `ForceCommand internal-sftp -d`). It starts `sshd -f /tmp/owo_sshd_config`, leaving `/etc/ssh/sshd_config` untouched; the entrypoint generates RSA host keys if missing and preserves mounted host keys. Compose and the installer use bind mounts for `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys` and `./owo/ssh_keys/ssh_host_rsa_key[.pub]`.

### Deployment

Push to `master` triggers GitHub Actions: Semantic Release → Docker multi-platform build → push to GHCR → Dokku deploy to production. `scripts/install.sh` installs or updates a host installation and writes a managed `docker-compose.yml`.
