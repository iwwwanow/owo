# Configuration

owo is configured by environment variables and by an optional config file in the uploads root.

## Environment variables

Environment variables are read once at service startup. Each service reads only its own variables; invalid values fail that service's startup instead of producing a misconfigured server. `OWO_DISABLED_FEATURES` is read by every service and validated against its own feature ids (ids of other services are ignored; unknown ids fail startup).

| Variable | Service | Default | Description |
|---|---|---|---|
| `PORT` | gateway | `3000` | HTTP server port (the Docker image sets `PORT=8080`) |
| `STATIC_DIR` | gateway | `/var/www/owo/static` | Path to application static files served under `/assets/` |
| `PUBLIC_URL` | gateway | — | Public base URL for canonical/OG URLs, `robots.txt` and `sitemap.xml`, for example `https://example.com`. Falls back to `SITE_URL`, then to the request `Host` and `X-Forwarded-Proto`/TLS |
| `ADMIN_TOKEN` | gateway, admin | — | Bearer token for `GET /backup`/`/backup/{group}`, `POST /cache/clear` and `/admin/extensions*`; gateway routes return `404` when unset; admin proxy/extension routes fail closed when unset; never sent to browser |
| `CORE_ADDR` | gateway, renderer, worker, admin | `127.0.0.1:9001` | Core gRPC address |
| `RENDERER_ADDR` | gateway | `127.0.0.1:9002` | Renderer gRPC address |
| `CORE_LISTEN_ADDR` | core | `127.0.0.1:9001` | Core gRPC listen address |
| `OWO_ROOT` | core, worker | `/var/www/owo` | Flat instance layout root; groups default to `$OWO_ROOT/{uploads,data,keys,extensions,logs,cache,private}` |
| `PUBLIC_DIR` | core, worker | `$OWO_ROOT/uploads` | Path to the uploads directory |
| `DATA_DIR` | core | `$OWO_ROOT/data` | Instance/module data directory |
| `KEYS_DIR` | core, worker | `$OWO_ROOT/keys` | Key store directory (`0700` dir, `0600` key files); worker uses `secrets.key` for `.env` encryption |
| `EXTENSIONS_DIR` | core | `$OWO_ROOT/extensions` | Installed extension revisions |
| `LOGS_DIR` | core | `$OWO_ROOT/logs` | Diagnostics logs directory |
| `CACHE_DIR` | core | `$OWO_ROOT/cache` | Path to the image resize cache |
| `PRIVATE_DIR` | core, worker | `$OWO_ROOT/private` | Private instance files directory (encrypted `.env.encrypted`, private-only files) |
| `BACKUP_MAX_BYTES` | core | `1073741824` | Maximum uncompressed backup size for `/backup/{group}` and `/backup/all`; larger returns `413` |
| `BACKUP_MAX_FILES` | core | `10000` | Maximum file count for `/backup/{group}` and `/backup/all`; more returns `413` |
| `OWO_COMMUNITY_CATALOG_URL` | core | — | External community catalog repository URL (`https://github.com/<owner>/<repo>`); empty disables the community source with a clear error |
| `CATALOG_ARCHIVE_MAX_BYTES` | core | `67108864` | Maximum downloaded catalog archive size in bytes (64 MiB); larger returns `413` |
| `CATALOG_EXTRACTED_MAX_BYTES` | core | `134217728` | Maximum total extracted catalog size in bytes (128 MiB); larger returns `413` |
| `CATALOG_MAX_FILES` | core | `10000` | Maximum number of files extracted from a catalog archive; larger returns `413` |
| `CATALOG_HTTP_TIMEOUT` | core | `2m` | Timeout for one catalog archive download (Go duration) |
| `FEATURE_LEASE_TTL` | core | `30s` | Feature registration lease TTL; clients take the TTL from the registration response |
| `RENDERER_LISTEN_ADDR` | renderer | `127.0.0.1:9002` | Renderer gRPC listen address |
| `TEMPLATES_DIR` | renderer | `/var/www/owo/templates` | Path to page templates |
| `CACHE_CLEANUP_INTERVAL` | worker | `120h` | Interval for periodic full image cache cleanup through core (Go duration); empty uses the default, invalid or non-positive fails startup |
| `GIT_PULL_TTL` | core | `5m` | TTL for a queued git pull result in core (Go duration) |
| `GIT_PULL_BACKOFF_MIN` | core, worker | `5m` | Minimum backoff between git pull/init retries (Go duration); maximum must be at least the minimum |
| `GIT_PULL_BACKOFF_MAX` | core, worker | `1h` | Maximum backoff between git pull/init retries (Go duration); maximum must be at least the minimum |
| `WORKER_DB_PATH` | worker | `$OWO_ROOT/data/worker.db` | Path to the worker SQLite database (stat snapshot) |
| `PRIVATE_SCAN_INTERVAL` | worker | `30s` | Interval for mirroring uploads directories into `private/` and encrypting `.env` files (Go duration); requires active `worker.private` |
| `SCAN_INTERVAL` | worker | `15m` | Interval of the periodic full stat walk of declared git repositories (Go duration) |
| `GIT_PULL_TIMEOUT` | worker | `2m` | Timeout for one `git pull` run (Go duration) |
| `GIT_WATCH_DEBOUNCE` | worker | `1s` | Debounce for fsnotify-driven rescans (Go duration) |
| `WORKER_POLL_INTERVAL` | worker | `2s` | Interval for polling core for queued git pulls (Go duration) |
| `EVENT_MAX_ATTEMPTS` | core | `5` | Maximum delivery attempts before a module event delivery is dead-lettered |
| `EVENT_POLL_INTERVAL` | core | `1s` | Poll interval for durable event outbox delivery (Go duration) |
| `MODULE_REQUEST_TIMEOUT` | core | `5s` | Per-call Lua execution timeout (Go duration) |
| `MODULE_MAX_INSTRUCTIONS` | core | `1000000` | Maximum Lua VM instructions per call |
| `MODULE_MAX_REQUEST_BYTES` | core, gateway | `1048576` | Maximum module request body size; gateway rejects larger bodies before buffering (`413`) and core enforces it per route |
| `MODULE_MAX_RESPONSE_BYTES` | core | `1048576` | Maximum module response body size; larger returns `413` |
| `MODULE_MAX_DATA_BYTES` | core | `10485760` | Per-module SQLite data quota (`module.db` plus WAL) |
| `MODULE_HTTP_TIMEOUT` | core | `5s` | Default outbound `owo.http.request` timeout (Go duration) |
| `MODULE_HTTP_MAX_BYTES` | core | `1048576` | Maximum outbound HTTP response size read by a module |
| `ADMIN_PORT` | admin | `3001` | Admin HTTP port (separate origin from gateway) |
| `ADMIN_PUBLIC_URL` | admin | — (required) | Browser-visible admin origin `http(s)://host[:port]` without path/query; required for same-origin/CSRF checks and CSP |
| `PREVIEW_BASE_URL` | admin | — (required) | Browser-visible public owo origin for iframe preview and CSP `frame-src`; separate from internal `GATEWAY_URL` |
| `GATEWAY_URL` | admin | `http://127.0.0.1:8080` | Internal gateway origin used by admin proxy |
| `SFTP_ADDR` | admin | — (required) | Core container SSH/SFTP address `host:port` |
| `SFTP_USER` | admin | `root` | SSH user for SFTP |
| `SFTP_KEY_PATH` | admin | — (required) | Path to unencrypted SFTP client private key, readable by container UID `10001` |
| `SFTP_KNOWN_HOSTS` | admin | — (required) | Path to `known_hosts` with core host key (`[host]:port` supported) |
| `SFTP_ROOT` | admin | `/var/www/owo/uploads` | Uploads-relative root; must match core `PUBLIC_DIR` |
| `ADMIN_SFTP_TIMEOUT` | admin | `15s` | SFTP dial/handshake timeout (Go duration) |
| `ADMIN_MAX_EDIT_BYTES` | admin | `2097152` | Maximum editable/readable text file size (2 MiB); larger files are streamed for download/upload |
| `ADMIN_MAX_UPLOAD_BYTES` | admin | `1073741824` | Maximum streaming upload size (1 GiB); larger returns `413` |
| `ADMIN_STATIC_DIR` | admin | `/app/web` | Built admin SPA directory in the image |
| `TZ` | all | `Europe/Moscow` | Timezone |

`PUBLIC_URL` and `SITE_URL` must start with `http://` or `https://`. `PORT` must be an integer between 1 and 65535. Admin values are validated at startup: `ADMIN_PORT` must be 1..65535; `ADMIN_PUBLIC_URL`/`PREVIEW_BASE_URL` must be `http(s)` origins without path/query/fragment/userinfo; `GATEWAY_URL` must be an `http(s)` origin; `SFTP_ADDR` must be `host:port`; `SFTP_KEY_PATH` must contain an unencrypted private key; `SFTP_KNOWN_HOSTS` must be non-empty and parse; `SFTP_ROOT` must be an absolute non-root path; `ADMIN_MAX_EDIT_BYTES` and `ADMIN_SFTP_TIMEOUT` must be positive. The admin service reads only its own variables (including `OWO_DISABLED_FEATURES` for `admin.panel`/`admin.extensions`) and fails fast on invalid values. Its container has no mounted data volumes: it reaches core files only through SFTP, gateway routes over HTTP and core features over gRPC `ListFeatures`. `BACKUP_MAX_BYTES`, `BACKUP_MAX_FILES`, `CATALOG_ARCHIVE_MAX_BYTES`, `CATALOG_EXTRACTED_MAX_BYTES`, `CATALOG_MAX_FILES`, `EVENT_MAX_ATTEMPTS`, `MODULE_MAX_INSTRUCTIONS`, `MODULE_MAX_REQUEST_BYTES`, `MODULE_MAX_RESPONSE_BYTES`, `MODULE_MAX_DATA_BYTES` and `MODULE_HTTP_MAX_BYTES` must be positive integers; `OWO_COMMUNITY_CATALOG_URL` must be a GitHub repository URL `https://github.com/<owner>/<repo>` without credentials, query, fragment or extra path. All durations (`CATALOG_HTTP_TIMEOUT`, `EVENT_POLL_INTERVAL`, `MODULE_REQUEST_TIMEOUT`, `MODULE_HTTP_TIMEOUT`, `PRIVATE_SCAN_INTERVAL`, git-pull/scan durations) must be positive Go durations, and `GIT_PULL_BACKOFF_MAX` must be at least `GIT_PULL_BACKOFF_MIN`; invalid values fail startup.

`OWO_ROOT` defaults to `/var/www/owo`; per-group override variables win over the root-derived defaults (used for dev/tests). Existing installations with the legacy `owo.data`/`owo.keys` names are not migrated automatically: move uploads and recreate the layout with `scripts/install.sh update`. `scripts/dev.sh` uses `OWO_ROOT=$ROOT/tmp/owo` with `PUBLIC_DIR=test/uploads` and `WORKER_DB_PATH=$OWO_ROOT/data/worker.db`.

The Docker entrypoint additionally reads `SSH_PORT` (port `sshd` listens on inside the container; default from `/etc/ssh/sshd_config`, `22`) and uses `PUBLIC_DIR` to render `ForceCommand internal-sftp -d "$PUBLIC_DIR"` into `/tmp/owo_sshd_config`. The source `/etc/ssh/sshd_config` is never modified. The installer's compose template uses `HTTP_HOST_PORT` (default `8080`) and `SSH_HOST_PORT` (default `2222`) for published ports; see [Deployment](./deployment.md).

## Uploads config

An optional `config.json`, `config.yaml` or `config.yml` in the root of `PUBLIC_DIR` controls global behavior. If several exist, the first in order `config.json` > `config.yaml` > `config.yml` is used. Config files are not shown as cards in the root listing.

```yaml
# config.yaml
hide-items: true
header:
  extend-content: true
footer:
  extend-content: true
git:
  projects/example:
    originUrl: https://github.com/iwwwanow/example.git
```

| Key | Default | Description |
|---|---|---|
| `hide-items` | `false` | Do not render `.`-prefixed resources in the hidden resources block |
| `header.extend-content` | `false` | Include `.meta/header.md` / `.meta/header.html` on the directory's own page |
| `footer.extend-content` | `false` | Include `.meta/footer.md` / `.meta/footer.html` on the directory's own page |
| `git` | — | Map of uploads-relative directory path to `{originUrl: <url or local path>}` declaring git repositories the worker clones/pulls (see below) |

Only the keys `hide-items`, `header.extend-content`, `footer.extend-content`, `git` and, inside each `git` entry, `originUrl` are accepted; unknown keys and wrong value types are config errors. A missing or empty config uses defaults. On a parse or validation error the server logs a warning and serves pages with defaults; the worker gets an error from core for invalid git config and skips its cycle. Edits apply on the next request without a restart. `.env` and `.env.*` files in uploads are hidden from all HTTP routes, listings, sitemap, backup and the git scanner (including symlink aliases); see [Content and `.meta`](./content.md#server-modules).

`git` keys are directory paths relative to uploads: a non-empty slash path without leading/trailing slash, empty segments, `.`, `..`, any `.git` segment or backslashes (quote the key in YAML when it starts with `#`, e.g. a name marker). Nested or overlapping repositories (`repo` and `repo/sub`) are rejected. `originUrl` must be non-empty: `http`/`https`/`git`/`file` URLs must not carry userinfo, `ssh://` and scp-like `user@host:path` allow only a username without password/colon, and embedded credentials and `ext::`/`fd::` helpers are rejected. Local paths are allowed, except a local path containing `:`. Invalid git config is a config error.

Declared repositories are managed by the worker: a missing clone is created only when the target directory is absent or empty (hidden files count as non-empty) with `git clone --origin origin`; an existing working copy is accepted only when `.git` is a real directory inside it, with `remote.origin.url` added from `originUrl` when missing and left untouched (reported as an error) when it differs. Opening a git repository page or its `?api` enqueues an asynchronous pull in core; the worker claims it and runs `git pull --ff-only --no-rebase` with `GIT_PULL_TIMEOUT`, one command at a time, with the TTL/backoff above. Only a fixed `git pull failed` is shown on the card/page; details stay in worker logs. Do not put secrets into the uploads config: the existing `?static` policy still does not filter the root config or `.git` (see `journal/backlog/2026-12-24_raw-static-access-policy.md`).

The effective config is available to page templates as `.Config`; default templates do not render it.
