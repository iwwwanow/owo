# Getting started

owo is a self-hosted file-based portfolio web server. It turns a directory of files into a website: every folder is a page, images and videos are shown inline, and Markdown or plain text files are rendered as content. There is no database or CMS — the filesystem is the content model.

## Quick start

owo runs as a single Docker container with the HTTP gateway, core, renderer and worker services, plus an SSH/SFTP server for uploads.

1. Install and start owo with the installer. Pass the SSH public key that will be allowed to upload:

   ```sh
   curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
   ```

   The POSIX `sh` installer creates `./owo/uploads/`, `./owo/cache/`, `./owo/authorized_keys`, an RSA host key in `./owo/ssh_keys/` and a managed `./docker-compose.yml`, pulls `ghcr.io/iwwwanow/owo:latest` and starts the container. Without a key argument it reuses the existing `./owo/authorized_keys`, `/root/.ssh/authorized_keys` of the host or `~/.ssh/*.pub`; `SSH_PUBLIC_KEY`/`SSH_PUBLIC_KEY_FILE` and `/dev/tty` are also supported. Run it as root (or with write access to `./owo` and Docker); re-running it updates the image and container without touching uploads, keys or the host fingerprint. Use `OWO_VERSION` or `--version TAG` to pin the image, and `HTTP_HOST_PORT`/`SSH_HOST_PORT` to change published ports.

2. Or run the container manually / with the bundled compose file:

   ```sh
   docker run -d \
     -p 8080:8080 \
     -p 2222:22 \
     -e PORT=8080 \
     -v "$PWD/owo/uploads:/var/www/owo/uploads" \
     -v "$PWD/owo/data:/var/www/owo/data" \
     -v "$PWD/owo/keys:/var/www/owo/keys" \
     -v "$PWD/owo/extensions:/var/www/owo/extensions" \
     -v "$PWD/owo/logs:/var/www/owo/logs" \
     -v "$PWD/owo/cache:/var/www/owo/cache" \
     -v "$PWD/owo/private:/var/www/owo/private" \
     -v "$PWD/owo/authorized_keys:/root/.ssh/authorized_keys" \
     -v "$PWD/owo/ssh_keys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key" \
     -v "$PWD/owo/ssh_keys/ssh_host_rsa_key.pub:/etc/ssh/ssh_host_rsa_key.pub" \
     ghcr.io/iwwwanow/owo:latest
   ```

   The generated `docker-compose.yml` and `docker-compose.image.yml` mount `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys` and host keys, and expose HTTP on `8080` and SSH on `2222` (`SSH_HOST_PORT`/`SSH_PORT` override the SSH mapping):

   ```sh
   docker compose -f docker-compose.image.yml up -d
   ```

3. Upload files over SFTP (or `scp`/`rsync`) to the container. The SFTP session starts in `PUBLIC_DIR` (the uploads directory); see [Infrastructure](./infrastructure.md) for SSH details.

4. Open `http://localhost:8080/` (or the `HTTP_HOST_PORT`/port you configured).

## Directory layout

Each portfolio item is a directory under `PUBLIC_DIR`:

```text
uploads/
└── my-project/
    ├── photo.jpg
    ├── video.mp4
    └── .meta/
        ├── index.md      # description, rendered as HTML
        ├── index.css     # custom styles
        ├── index.js      # custom scripts
        └── cover.jpg     # directory cover image
```

Files at the root (`photo.jpg`, `project/`, `notes.md`) appear as cards on the home page. A directory can carry its own page content, styles, scripts and cover through a `.meta/` subfolder.

## Next steps

- [Configuration](./configuration.md) — environment variables and uploads config.
- [Content and `.meta`](./content.md) — naming markers, metadata files, aliases and SEO.
- [Deployment](./deployment.md) — Docker image, volumes, admin endpoints and backups.
- [Infrastructure](./infrastructure.md) — SSH/SFTP uploads, host keys and CI releases.
- [Styling and customization](./styling.md) — CSS tokens, classes and examples.
- [API reference](../api/) — HTTP routes, query parameters and JSON response.
