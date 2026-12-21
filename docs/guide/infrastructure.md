# Infrastructure

## SSH/SFTP uploads

The container runs OpenSSH with the configuration in `configs/sshd_config`:

- public key authentication only (`PasswordAuthentication no`, `PubkeyAuthentication yes`);
- `root` login is allowed with keys from `/root/.ssh/authorized_keys`;
- `ForceCommand internal-sftp -d /var/www/owo/uploads` closes shell access and starts SFTP in the uploads directory;
- the only SSH host key configured is RSA at `/etc/ssh/ssh_host_rsa_key`.

`scripts/owo-init.sh 'YOUR_SSH_PUBLIC_KEY'` prepares the host side in `./owo/`:

```text
owo/
├── uploads/              # uploads root
├── authorized_keys       # mounted to /root/.ssh/authorized_keys
└── ssh_keys/
    └── ssh_host_rsa_key  # 4096-bit RSA host key (+ .pub)
```

Mount `./owo/authorized_keys` into the container and publish port 22 (for example `-p 2222:22`). Mount the host key pair from `./owo/ssh_keys/` to keep the host fingerprint stable. If the container starts without `/etc/ssh/ssh_host_*_key`, the entrypoint runs `ssh-keygen -A`.

### Uploading files

Use the SFTP CLI or an SFTP client that supports key authentication:

```sh
sftp -P 2222 root@example.com
sftp> put ./project/photo.jpg project/photo.jpg
sftp> symlink Grafika/_2024/web-project featured-work
```

`scp` and `rsync` over the same SSH connection also work when the client supports a forced SFTP subsystem. Confirm the host key fingerprint on first connection (`ssh-keyscan -p 2222 -t rsa example.com`).

Graphical SFTP clients often cannot create symlinks; use the SFTP CLI `symlink target alias` command for [resource aliases](./content.md#aliases-symlinks). An admin-panel UI for aliases is planned.

## Container lifecycle

`scripts/docker-entrypoint.sh` runs as the entrypoint under `tini`:

- ensures `/root/.ssh` permissions and `600` on `authorized_keys` if present;
- generates missing SSH host keys and fixes their permissions;
- starts `/usr/sbin/sshd -D` and `/app/server`;
- restarts either process if it exits;
- forwards `TERM`/`INT` to both processes with a graceful shutdown window.

## Releases and image registry

The `release.yml` workflow runs on every push to `master`:

1. `Test` — Go vet, build, tests with race detector and the 100% statement coverage gate.
2. `Release` — semantic-release creates a GitHub release and tag from Conventional Commits.
3. `Docker` — when a release is published, builds `linux/amd64` and `linux/arm64` images and pushes `ghcr.io/iwwwanow/owo:<version>` and `:latest`.

## Local verification

`scripts/smoke-container.sh` validates a built image with temporary containers:

- HTTP pages, static assets, SEO tags, image resize, `?api`, 404 layout and `robots.txt`/`sitemap.xml`;
- Bearer protection and behavior of `/backup` and `/cache/clear`;
- SFTP upload/download, symlink aliases, `.link` files, host key persistence;
- absence of zombie processes after repeated SFTP sessions and process restarts;
- graceful container stop.
