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
| `PUBLIC_DIR` | `/var/www/owo/uploads` |
| `STATIC_DIR` | `/var/www/owo/static` |
| `CACHE_DIR` | `/var/www/owo/cache` |
| `TEMPLATES_DIR` | `/var/www/owo/templates` |
| `CORE_LISTEN_ADDR` | `127.0.0.1:9001` |
| `RENDERER_LISTEN_ADDR` | `127.0.0.1:9002` |
| `CORE_ADDR` | `127.0.0.1:9001` |
| `RENDERER_ADDR` | `127.0.0.1:9002` |
| `WORKER_DB_PATH` | `/var/www/owo/owo.data/worker.db` |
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

It creates `./owo/uploads`, `./owo/cache`, `./owo/owo.data`, `./owo/authorized_keys`, `./owo/ssh_keys/ssh_host_rsa_key[.pub]` and a managed `./docker-compose.yml`, then runs `docker compose pull` and `docker compose up -d`. `./owo/owo.data` holds the worker SQLite database (`worker.db`, `WORKER_DB_PATH`). `./owo/authorized_keys` is appended with deduplication (existing keys are kept); keys are taken from positional arguments (key strings or files), `SSH_PUBLIC_KEY`/`SSH_PUBLIC_KEY_FILE`, an existing `./owo/authorized_keys`, `/root/.ssh/authorized_keys` of the host, `~/.ssh/*.pub` or a `/dev/tty` prompt. The RSA host key is generated once (4096 bits) and kept on update.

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
      - ./owo/cache:/var/www/owo/cache
      - ./owo/owo.data:/var/www/owo/owo.data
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

The script `scripts/docker-compose-image.sh` starts it. The compose file uses bind mounts (`./owo/uploads`, `./owo/cache`, `./owo/owo.data`, `./owo/ssh_keys`), so `docker compose down` without `-v` keeps uploads, authorized keys and host keys. Dev Air mounts `./tmp/owo.data` instead, with `WORKER_DB_PATH=/var/www/owo/owo.data/worker.db`. Host keys are mounted from `./owo/ssh_keys/` so the SSH fingerprint stays stable across container recreation; if no host keys are mounted, the entrypoint generates them on startup.

## Admin endpoints

Set `ADMIN_TOKEN` to enable the admin routes. When the variable is unset, both routes return `404`.

| Route | Method | Description |
|---|---|---|
| `/backup` | `GET` | Download a zip archive of all uploads. Only one backup runs at a time; a concurrent request returns `429`. Skips invalid/external symlinks and directory symlinks. The response uses `Content-Disposition: attachment; filename="owo-backup-YYYYMMDD-HHMMSS.zip"`. |
| `/cache/clear` | `POST` | Clear and recreate the image resize cache; returns `204 No Content`. |

Both require `Authorization: Bearer <ADMIN_TOKEN>`. A missing or invalid token returns `401` with `WWW-Authenticate: Bearer`; a wrong HTTP method returns `405` with `Allow`. Exceeding `BACKUP_MAX_BYTES` or `BACKUP_MAX_FILES` returns `413`; a backup filesystem failure returns `500`.

```sh
curl -H "Authorization: Bearer $ADMIN_TOKEN" -o backup.zip http://localhost:8080/backup
curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8080/cache/clear
```

## Image cache

Resized images are stored at `CACHE_DIR/{W}x{H}/{path}`. Supported formats: JPEG, PNG, GIF, BMP, WebP. Resizing is limited to three concurrent operations; GIF files are served as-is. The `worker` service clears the cache every `CACHE_CLEANUP_INTERVAL` (default `120h`) through core `ClearCache`; cleanup is skipped with a log when `worker.cache-cleanup` or `core.cache` is inactive, and cleanup errors are logged while the periodic loop continues. Manual `POST /cache/clear` remains available.

## Reverse proxy

When owo runs behind a reverse proxy, set `PUBLIC_URL` (or `SITE_URL`) to the public origin so canonical URLs, Open Graph metadata, `robots.txt` and `sitemap.xml` use it. Otherwise owo falls back to the request `Host` and the `X-Forwarded-Proto` header (valid values `http`/`https`) or TLS state.

## Smoke test and CI

The repository uses GitHub Actions in `.github/workflows/release.yml`. On push to `master`, the `Test` job runs `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` and enforces `total: (statements) 100.0%`. Semantic Release publishes a GitHub release; when a release is created, a Docker job builds multi-platform images and pushes `ghcr.io/iwwwanow/owo:<version>` and `:latest`.

`scripts/smoke-container.sh [image]` exercises a built image end to end (HTTP routes, `?api`, resize, admin endpoints, SEO tags, SFTP uploads, symlink aliases, service restarts, fail-closed gateway without core/renderer, graceful stop and host key persistence).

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
