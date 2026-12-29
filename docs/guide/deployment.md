# Deployment

## Docker image

The repository builds a single Alpine-based image that contains the `core`, `gateway`, `renderer` and `worker` services, the `owo` CLI, templates, static assets and an OpenSSH server for SFTP uploads. `tini` is PID 1 and `scripts/docker-entrypoint.sh` starts and supervises `sshd` and all four services, restarting any process that exits. The gateway listens on `PORT` (8080 in the image); internal gRPC services listen on loopback (`CORE_LISTEN_ADDR`/`RENDERER_LISTEN_ADDR`, defaults `127.0.0.1:9001/9002`).

Build locally:

```sh
docker build -t owo .
```

The image sets default environment values:

| Variable | Image default |
|---|---|
| `PORT` | `8080` |
| `OWO_ROOT` | `/var/www/owo` (flat groups `uploads,data,keys,extensions,logs,cache,private`) |
| `PUBLIC_DIR` | `/var/www/owo/uploads` |
| `STATIC_DIR` | `/var/www/owo/static` |
| `CACHE_DIR` | `/var/www/owo/cache` |
| `TEMPLATES_DIR` | `/var/www/owo/templates` |
| `CORE_LISTEN_ADDR` | `127.0.0.1:9001` |
| `RENDERER_LISTEN_ADDR` | `127.0.0.1:9002` |
| `CORE_ADDR` | `127.0.0.1:9001` |
| `RENDERER_ADDR` | `127.0.0.1:9002` |
| `WORKER_DB_PATH` | `/var/www/owo/data/worker.db` |
| `TZ` | `Europe/Moscow` |

`OWO_DISABLED_FEATURES` disables comma-separated feature ids for one service; when a route's feature is inactive or a dependency service is unavailable, the gateway fails closed with `404`. `FEATURE_LEASE_TTL` is read only by core; clients use the TTL returned on registration.

The container entrypoint also reads:

| Variable | Default | Description |
|---|---|---|
| `SSH_PORT` | `22` (from `configs/sshd_config`) | Port `sshd` listens on inside the container. When set, the entrypoint replaces `Port` in the runtime sshd config. |
| `PUBLIC_DIR` | `/var/www/owo/uploads` | Also rendered into the runtime `ForceCommand internal-sftp -d "$PUBLIC_DIR"` SFTP root. |

The entrypoint renders `/tmp/owo_sshd_config` from `/etc/ssh/sshd_config` and starts `sshd -f` with it; `/etc/ssh/sshd_config` itself is never modified, so a read-only config mount works (for example a production config with `Port 2222`).

The container exposes ports `8080` (HTTP) and `22` (SSH). Styles come from the [`iwwwanow/uiu`](https://github.com/iwwwanow/uiu) submodule at `web/static/uiu`; initialize it after cloning (`git submodule update --init`) before building.

## Installer

`scripts/install.sh` is a POSIX `sh` installer for a clean directory. Run it as root (or with write access to `./owo` and Docker):

```sh
curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
```

It creates `./owo/{uploads,data,keys,extensions,logs,cache,private}`, `./owo/authorized_keys`, `./owo/ssh_keys/ssh_host_rsa_key[.pub]` and a managed `./docker-compose.yml`, then runs `docker compose pull` and `docker compose up -d`. `./owo/data` holds the worker SQLite database (`worker.db`, `WORKER_DB_PATH=/var/www/owo/data/worker.db`); `keys` and `private` are created `0700`. `./owo/authorized_keys` is appended with deduplication (existing keys are kept); keys are taken from positional arguments (key strings or files), `SSH_PUBLIC_KEY`/`SSH_PUBLIC_KEY_FILE`, an existing `./owo/authorized_keys`, `/root/.ssh/authorized_keys` of the host, `~/.ssh/*.pub` or a `/dev/tty` prompt. The RSA host key is generated once (4096 bits) and kept on update. Existing installations with the old `./owo/owo.data` layout are not migrated: move `uploads` and rerun `update` to create the flat layout; core creates `OWO_ROOT` groups with `0700` for `keys`/`private` when missing (bind-mount ownership remains that of the installer/root).

Options and environment:

- `update` — alias for an idempotent rerun (pull + recreate the container, keeping uploads, keys and fingerprint);
- `--version TAG`/`OWO_VERSION` — image tag (default `latest`, or pin a release);
- `OWO_IMAGE` — image repository (default `ghcr.io/iwwwanow/owo`), `OWO_SKIP_PULL=1` skips the pull (local image);
- `HTTP_HOST_PORT` (default `8080`) and `SSH_HOST_PORT` (default `2222`) — published host ports; `SSH_PORT` (default `22`) — container SSH port.

Existing `./owo` directories created by the old `owo-init.sh` are migrated in place without changing the host key fingerprint or uploads. A non-managed `docker-compose.yml` is never overwritten.

## Production compose

`docker-compose.image.yml` runs the prebuilt `owo:latest` image:

```yaml
services:
  owo:
    image: owo:latest
    volumes:
      - ./owo/uploads:/var/www/owo/uploads
      - ./owo/data:/var/www/owo/data
      - ./owo/keys:/var/www/owo/keys
      - ./owo/extensions:/var/www/owo/extensions
      - ./owo/logs:/var/www/owo/logs
      - ./owo/cache:/var/www/owo/cache
      - ./owo/private:/var/www/owo/private
      - ./owo/authorized_keys:/root/.ssh/authorized_keys
      - ./owo/ssh_keys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key
      - ./owo/ssh_keys/ssh_host_rsa_key.pub:/etc/ssh/ssh_host_rsa_key.pub
    ports:
      - "8080:8080"
      - "${SSH_HOST_PORT:-2222}:${SSH_PORT:-22}"
    environment:
      - PORT=8080
      - TZ=Europe/Moscow
      - SSH_PORT=${SSH_PORT:-22}
```

The script `scripts/docker-compose-image.sh` starts it. The compose file uses bind mounts (`./owo/{uploads,data,keys,extensions,logs,cache,private}`, `./owo/ssh_keys`), so `docker compose down` without `-v` keeps uploads, keys, extensions, worker DB and host keys. Dev Air mounts `./tmp/owo/{data,keys,extensions,logs,cache,private}` and sets `OWO_ROOT=/var/www/owo` and `WORKER_DB_PATH=/var/www/owo/data/worker.db`. Host keys are mounted from `./owo/ssh_keys/` so the SSH fingerprint stays stable across container recreation; if no host keys are mounted, the entrypoint generates them on startup. Migration from the legacy `./owo/owo.data` layout is manual (move uploads and rerun the installer/update).

## Admin endpoints

Set `ADMIN_TOKEN` to enable the admin routes. When the variable is unset, those routes return `404`.

| Route | Method | Description |
|---|---|---|
| `/backup` | `GET` | Return a JSON index of backup groups (`uploads`, `keys`, `data`, `private`, `extensions`, `logs`) with `name`, `description`, `available`, `file_count`, `size_bytes`, `last_modified` (RFC3339). Not blocked by a running archive. |
| `/backup/{group}` | `GET` | Stream a zip archive of one group with paths prefixed `<group>/...`. SQLite files are snapshotted consistently (`VACUUM INTO`); `.db-wal`/`.db-shm`, `cache/`, `.owo.tmp`, invalid/external/directory symlinks and plaintext `.env`/`.env.*` are excluded (private `.env.encrypted` is included). Unknown/unavailable group returns `404`; limits return `413`; a concurrent archive returns `429`. |
| `/backup/all` | `GET` | Stream a zip archive of all groups with the same rules as `/backup/{group}`. |
| `/cache/clear` | `POST` | Clear and recreate the image resize cache; returns `204 No Content`. |
| `/admin/extensions` | `GET` | List extensions discovered in uploads with status, params and revision |
| `/admin/extensions/catalog` | `GET` | List available extensions in `native` or `community` catalog at a pin (`?source=native|community&pin=<tag-or-commit>`); requires `gateway.script-library` |
| `/admin/extensions/item/{path}` | `GET`, `PATCH` | Get status or patch owner config (`enabled`, `trusted`, `allowlist`, `params`; missing fields unchanged, `params.<name>: null` resets to default) |
| `/admin/extensions/install` | `POST` | Install a source (`{"path","sourceKind":"local|native|community","location","pin"}`); remote `location` is a `<name>` under `extensions/` in the catalog and `pin` is required; existing target returns `409` |
| `/admin/extensions/update` | `POST` | Update an existing extension from a source while preserving owner config; remote sources require `pin` |

All admin routes require `Authorization: Bearer <ADMIN_TOKEN>`. When the token is unset they return `404`; an inactive gateway feature also returns `404` (checked before method/auth); the catalog route additionally requires `gateway.script-library` (`404` if inactive). A missing or invalid token returns `401` with `WWW-Authenticate: Bearer`; a wrong HTTP method returns `405` with `Allow`. Extension routes map invalid/manifest errors to `400`, conflicts to `409`, not found to `404`, limit to `413`, internal errors to `500`; install/update/list/catalog/status extend the write deadline beyond the default `30s`. Native extensions are installed with `trusted: true` by default; community/local extensions are untrusted by default; the owner can change trust with `set`/PATCH; browser sandboxing for untrusted client scripts is not implemented yet and is deferred. Community catalog URL and archive limits are configured with `OWO_COMMUNITY_CATALOG_URL` and `CATALOG_*` variables (see [Configuration](./configuration.md)). Exceeding `BACKUP_MAX_BYTES` or `BACKUP_MAX_FILES` returns `413`; a backup filesystem or snapshot failure returns `500` (fail-closed before archive headers). Backup archives are plain zips protected by Bearer auth/TLS; passphrase protection for `keys`/`private` is not implemented in v1.

```sh
curl -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8080/backup
curl -H "Authorization: Bearer $ADMIN_TOKEN" -o uploads.zip http://localhost:8080/backup/uploads
curl -H "Authorization: Bearer $ADMIN_TOKEN" -o backup.zip http://localhost:8080/backup/all
curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8080/cache/clear
curl -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8080/admin/extensions
```

`GET /openapi.json` (feature `gateway.api`) returns the merged OpenAPI 3.1 document: the generated static gateway contract plus operations of active loaded server modules when `gateway.server-modules` is active and core responds; otherwise module operations are omitted and the static contract is returned. `owo openapi [--base file]` prints the same merged document through the CLI.

## Server modules

Server modules are Lua extensions stored in `<scope>/.meta/{config.yaml,index.lua}`; routes are served under `/<scope>/...` without the admin panel. Install and manage them through files/SFTP, `owo extensions ...` or `/admin/extensions*`; set `trusted: true` in `config.yaml` for `owo.http`, `owo.events.emit` and `owo.env` (permission `secrets.read`). The owner puts `.env` in `uploads/<scope>/`; the worker (feature `worker.private`, requires `core.server-modules`) mirrors directories into `private/` and encrypts `.env` to `private/<scope>/.env.encrypted` using `keys/secrets.key`, removing plaintext after success. Module data is stored in `data/<scope>/module.db`; module logs go to `logs/<scope>/module.jsonl`. See [Server modules](../architecture/server-modules.md) and [Content and `.meta`](./content.md#server-modules).

CLI equivalents (gRPC to core, `CORE_ADDR` default `127.0.0.1:9001`):

```sh
owo extensions list [--json]
owo extensions status <path>
owo extensions install <path> <location> [--source local|native|community] [--pin PIN]
owo extensions update <path> <location> [--source local|native|community] [--pin PIN]
owo extensions catalog --source native|community --pin PIN [--json]
owo extensions enable|disable <path>
owo extensions set <path> --enabled bool --trusted bool --allowlist host1,host2 --param name=value --reset-param name
owo openapi [--base file]
```

## Image cache

Resized images are stored at `CACHE_DIR/{W}x{H}/{path}`. Supported formats: JPEG, PNG, GIF, BMP, WebP. Resizing is limited to three concurrent operations; GIF files are served as-is. The `worker` service clears the cache every `CACHE_CLEANUP_INTERVAL` (default `120h`) through core `ClearCache`; cleanup is skipped with a log when `worker.cache-cleanup` or `core.cache` is inactive, and cleanup errors are logged while the periodic loop continues. Manual `POST /cache/clear` remains available.

## Reverse proxy

When owo runs behind a reverse proxy, set `PUBLIC_URL` (or `SITE_URL`) to the public origin so canonical URLs, Open Graph metadata, `robots.txt` and `sitemap.xml` use it. Otherwise owo falls back to the request `Host` and the `X-Forwarded-Proto` header (valid values `http`/`https`) or TLS state.

## Smoke test and CI

The repository uses GitHub Actions in `.github/workflows/release.yml`. On push to `master`, the `Test` job runs `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` and enforces `total: (statements) 100.0%`. Semantic Release publishes a GitHub release; when a release is created, a Docker job builds multi-platform images and pushes `ghcr.io/iwwwanow/owo:<version>` and `:latest`.

`scripts/smoke-container.sh [image]` exercises a built image end to end (HTTP routes, `?api`, resize, admin endpoints including backup index/groups, SEO tags, SFTP uploads, symlink aliases, service restarts, fail-closed gateway without core/renderer, graceful stop and host key persistence). Container smoke checks are not run on every change. See [Infrastructure](./infrastructure.md#local-verification).

## Development

```sh
# Run with hot reload (docker-compose.yml, Air)
docker-compose up air

# Run all services locally without the container
./scripts/dev.sh

# Build all service binaries
go build -o ./tmp/bin/ ./cmd/core ./cmd/gateway ./cmd/renderer ./cmd/worker ./cmd/cli
```

To edit `uiu` styles against owo without touching the submodule, create a gitignored `docker-compose.override.yml`:

```yaml
services:
  air:
    volumes:
      - ../iwwwanow_uiu:/var/www/owo/static/uiu
```

When a new `uiu` release is ready, update the submodule and commit the pointer:

```sh
git -C web/static/uiu fetch --tags
git -C web/static/uiu checkout vX.Y.Z
git add web/static/uiu
```
