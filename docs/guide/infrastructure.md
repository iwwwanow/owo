# Infrastructure

## SSH/SFTP uploads

The container runs OpenSSH with the configuration in `configs/sshd_config`:

- public key authentication only (`PasswordAuthentication no`, `PubkeyAuthentication yes`);
- `root` login is allowed with keys from `/root/.ssh/authorized_keys`;
- the entrypoint renders `/tmp/owo_sshd_config` from `/etc/ssh/sshd_config` with `ForceCommand internal-sftp -d "$PUBLIC_DIR"` (default `/var/www/owo/uploads`) and starts `sshd -f` on it; the source config is not modified, so a read-only config mount with a custom `Port` works;
- `SSH_PORT` overrides the runtime `Port` when set (default is the config value, `22`); the source config stays untouched;
- the only SSH host key configured is RSA at `/etc/ssh/ssh_host_rsa_key`.

`scripts/install.sh` prepares the host side in `./owo/` and starts the service:

```sh
curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
```

It creates the following layout and a managed `./docker-compose.yml`:

```text
owo/
├── uploads/              # uploads root (PUBLIC_DIR)
├── data/                 # module.db per scope, worker.db, events.db
├── keys/                 # encryption keys (0700), incl. secrets.key
├── extensions/           # installed extension revisions
├── logs/                 # diagnostics logs (logs/<scope>/...jsonl)
├── cache/                # image resize cache (excluded from backups)
├── private/              # private instance files (0700), incl. .env.encrypted
├── authorized_keys       # mounted to /root/.ssh/authorized_keys
└── ssh_keys/
    └── ssh_host_rsa_key  # 4096-bit RSA host key (+ .pub)
```

Run the installer as root (or with write access to `./owo` and Docker). The container entrypoint runs as root and sets ownership of the mounted `/root/.ssh/authorized_keys`; without the needed permissions the installer stops with an ownership error. Re-running the installer (or passing `update`) pulls the image and recreates the container without touching `uploads`, `authorized_keys` or host keys. Existing `./owo` installs from the old `owo-init.sh` are reused in place with the same key layout.

SSH public keys are appended with deduplication and never overwrite existing lines. Sources in order: positional key strings or key files, `SSH_PUBLIC_KEY` / `SSH_PUBLIC_KEY_FILE`, an existing `./owo/authorized_keys` (kept), `/root/.ssh/authorized_keys` of the host, `~/.ssh/*.pub`, and a `/dev/tty` prompt. The RSA host key is generated once if absent (and the entrypoint falls back to `ssh-keygen -A` if no host keys are mounted).

Mount `./owo/authorized_keys` into the container and publish SSH. The generated compose and `docker-compose.image.yml` map host port `SSH_HOST_PORT` (default `2222`) to container port `SSH_PORT` (default `22`): `${SSH_HOST_PORT:-2222}:${SSH_PORT:-22}`. Mount the host key pair from `./owo/ssh_keys/` to keep the host fingerprint stable. If the container starts without `/etc/ssh/ssh_host_*_key`, the entrypoint runs `ssh-keygen -A`.

### Uploading files

Use the SFTP CLI or an SFTP client that supports key authentication:

```sh
sftp -P 2222 root@example.com
sftp> put ./project/photo.jpg project/photo.jpg
sftp> symlink Grafika/_2024/web-project featured-work
```

`scp` and `rsync` over the same SSH connection also work when the client supports a forced SFTP subsystem. Confirm the host key fingerprint on first connection (`ssh-keyscan -p 2222 -t rsa example.com`).

Graphical SFTP clients often cannot create symlinks; use the SFTP CLI `symlink target alias` command for [resource aliases](./content.md#aliases-symlinks). The optional admin sidecar also creates and removes aliases through its SFTP backend and UI (see [Deployment](./deployment.md#admin-sidecar)).

## Container lifecycle

`scripts/docker-entrypoint.sh` runs as the entrypoint under `tini`:

- ensures `/root/.ssh` permissions and `600` on `authorized_keys` if present;
- renders `/tmp/owo_sshd_config` from `/etc/ssh/sshd_config` with `ForceCommand internal-sftp -d "$PUBLIC_DIR"` and runtime `SSH_PORT`;
- generates missing SSH host keys and fixes their permissions;
- starts `/usr/sbin/sshd -D -f /tmp/owo_sshd_config` and `/app/core`, `/app/renderer`, `/app/gateway`, `/app/worker`;
- restarts any of those processes if it exits;
- forwards `TERM`/`INT` to all processes with a graceful shutdown window.

## Releases and image registry

The `release.yml` workflow runs on every push to `master`:

1. `Test` — Go vet, build, tests with race detector and the 100% statement coverage gate.
2. `Release` — semantic-release creates a GitHub release and tag from Conventional Commits.
3. `Docker` — when a release is published, builds `linux/amd64` and `linux/arm64` images and pushes `ghcr.io/iwwwanow/owo:<version>` and `:latest`.
4. `Docker admin` — the independent `docker-admin` job publishes the optional sidecar `ghcr.io/iwwwanow/owo-admin:<version>` and `:latest` for the same release; the `Test` and Docs jobs build `web/admin` first so frontend build failures are caught before release.

## Local verification

`scripts/smoke-container.sh` validates a built image with temporary containers:

- HTTP pages, static assets, SEO tags, image resize, `?api`, 404 layout and `robots.txt`/`sitemap.xml`;
- Bearer protection and behavior of `/backup` (JSON index and group zip), `/backup/{group}`, `/backup/all`, `/cache/clear` and `/admin/extensions`;
- SFTP upload/download, symlink aliases, `.link` files, host key persistence, `SSH_PORT` override, read-only `sshd_config` on `Port 2222` with a custom `PUBLIC_DIR`, and an existing `./owo` host key layout;
- presence and restart of `sshd`, `core`, `renderer`, `gateway` and `worker`, with HTTP recovery after each restart;
- fail-closed gateway with unreachable core/renderer (`404` on `/`, `/assets` and `/backup`);
- compose bind-mount persistence across `docker compose down`/`up`;
- absence of zombie processes after repeated SFTP sessions and process restarts;
- `.env`/`.env.*` hidden from HTTP/listings/sitemap and backup, module data/logs layout and OpenAPI endpoints;
- graceful container stop.

`scripts/smoke-admin.sh [core-image] [admin-image]` validates the optional admin sidecar with temporary containers and a private network:

- admin registration/`ListFeatures` health (`admin.panel` + `admin.extensions`), static SPA, security headers/CSP and same-origin mutations;
- SFTP backend file listing/read/atomic write/conflict, long streaming upload/download, mkdir/rename/delete, symlink aliases and traversal/reserved path rejection;
- visibility across SFTP, gateway HTTP/`?static`/`?api` and admin API, preview page, extensions proxy with escaped paths;
- stopping admin does not affect core/gateway/SFTP; admin without core, without `ADMIN_TOKEN`, with unreachable gateway, and core without gateway all fail closed with the expected feature states;
- image checks: non-root UID `10001`, no Node runtime and fail-fast missing configuration.

Admin key and known_hosts setup for a sidecar deployment:

```sh
ssh-keygen -q -t ed25519 -N "" -f ./owo/admin_key
cat ./owo/admin_key.pub >> ./owo/authorized_keys
printf '[owo]:2222 %s\n' "$(awk '{print $1 " " $2}' ./owo/ssh_keys/ssh_host_rsa_key.pub)" > ./owo/admin_known_hosts
```

Mount `./owo/admin_key` and `./owo/admin_known_hosts` read-only into the admin container only; they must be readable by UID/GID `10001` (for example `chown 10001:10001`). The private key must be unencrypted; the public key goes to core `authorized_keys`. `SFTP_ROOT` must equal core `PUBLIC_DIR`, and `known_hosts` entries must use `[host]:port` for non-standard SSH ports. The admin container mounts no `uploads/data/keys/extensions/logs/private`.
