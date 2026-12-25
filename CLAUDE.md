# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Product boundaries and service independence rules are in @AGENTS.md.

## Commands

**Build:**
```bash
go build -o ./tmp/main ./cmd/owo
```

**Run (development):**
```bash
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

User documentation lives in `docs/` (VitePress, English) and is published at https://iwwwanow.github.io/owo/. Build with `pnpm docs:build`, preview with `pnpm docs:preview`. The HTTP API is described by swag annotations in Go; `./scripts/generate-openapi.sh` regenerates `docs/public/openapi.json`, and `internal/server/openapi_contract_test.go` enforces the contract.

## Architecture

**owo** is a file-based portfolio web server written in Go. It reads a directory of uploaded files and renders them as a dynamic website.

### Packages (`internal/`)

- **config** (`config.go`) — reads env once, applies defaults and validates values
- **content** — `Resource`/`Kind`/`Meta`/`Static` model, file `Store`, uploads root config (`config.json`/`config.yaml`/`config.yml`, `hide-items`, nested `header.extend-content`/`footer.extend-content`), classification, `.meta`, symlink alias validation (`filepath.EvalSymlinks` inside `PUBLIC_DIR`), transliteration and safe path resolution
- **site** — page model and `Service` through its `Reader` port; builds separate SEO fields (`SEO`: title/description, canonical, site name/locale, `og:image`/`og:video` URLs, JSON-LD) without changing the `?api` page fields
- **render** — parses templates once from `TEMPLATES_DIR`, converts markdown to HTML, renders pages and head metadata (`title/description`, canonical, OG/Twitter, JSON-LD, `noindex` on errors)
- **imagecache** — image resize, disk cache, semaphore, `Clear` and periodic `RunCleanup`
- **server** — HTTP routing, handlers, Content-Type, backup, cache clear and `slog` logging; missing page resources and traversal return HTML 404 in the shared layout, render errors and panics return generic HTML 500 (plain-text fallback if the error template fails), while static, `?static`, resize and admin routes keep plain responses; `?static`/resize reject symlinks resolving outside `PUBLIC_DIR`; backup skips invalid/external symlinks and directory symlinks; `GET /{path}?api` returns page items JSON (`page`, `resources`, `sections`, `demotedResources`, `hiddenResources`, item fields `id/path/title/description/cover/coverIsVideo/isDir/badge/expanded/dividerBefore`, 404 JSON, `?static` wins over `?api`); `GET /robots.txt` and `GET /sitemap.xml` are reserved routes generated from uploads (visible transliterated URLs, no `.`-hidden, no directory-symlink recursion); base URL comes from `PUBLIC_URL`/`SITE_URL` or request `Host` + `X-Forwarded-Proto`/TLS
- **cmd/owo/main.go** — config loading, component wiring, `http.Server` timeouts and graceful shutdown

### Data flow

HTTP request → server → site (through `content.Store`) → render → HTTP response; image resize → imagecache.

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

| Variable | Default | Description |
|---|---|---|
| `PORT` | `3000` | HTTP server port |
| `PUBLIC_DIR` | `/var/www/owo/uploads` | Path to uploads directory |
| `STATIC_DIR` | `/var/www/owo/static` | Path to application static files |
| `CACHE_DIR` | `/var/www/owo/cache` | Path to image resize cache |
| `TEMPLATES_DIR` | `/var/www/owo/templates` | Path to page templates |
| `PUBLIC_URL` | — | Public base URL for canonical/OG URLs, `robots.txt` and `sitemap.xml` (falls back to `SITE_URL`, then request host/scheme) |
| `TZ` | `Europe/Moscow` | Timezone |
| `ADMIN_TOKEN` | — | Bearer token for `GET /backup` and `POST /cache/clear`; routes return `404` when unset |
| `BACKUP_MAX_BYTES` | `1073741824` | Maximum uncompressed uploads size for `/backup` (`413` above) |
| `BACKUP_MAX_FILES` | `10000` | Maximum file count for `/backup` (`413` above) |
| `CACHE_CLEANUP_INTERVAL` | `120h` | Interval for periodic full `imagecache` cleanup (Go duration); empty uses default, invalid or non-positive fails startup |

The Docker entrypoint also reads `SSH_PORT` (runtime `Port` in `/tmp/owo_sshd_config`; default from `/etc/ssh/sshd_config`, `22`) and `PUBLIC_DIR` (rendered into `ForceCommand internal-sftp -d`). It starts `sshd -f /tmp/owo_sshd_config`, leaving `/etc/ssh/sshd_config` untouched; the entrypoint generates RSA host keys if missing and preserves mounted host keys. Compose and the installer use bind mounts for `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys` and `./owo/ssh_keys/ssh_host_rsa_key[.pub]`.

### Deployment

Push to `master` triggers GitHub Actions: Semantic Release → Docker multi-platform build → push to GHCR → Dokku deploy to production. `scripts/install.sh` installs or updates a host installation and writes a managed `docker-compose.yml`.
