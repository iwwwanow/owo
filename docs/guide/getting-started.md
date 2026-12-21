# Getting started

owo is a self-hosted file-based portfolio web server. It turns a directory of files into a website: every folder is a page, images and videos are shown inline, and Markdown or plain text files are rendered as content. There is no database or CMS — the filesystem is the content model.

## Quick start

owo runs as a single Docker container with the HTTP server and an SSH/SFTP server for uploads.

1. Initialize the data directory on the host. Pass the SSH public key that will be allowed to upload:

   ```sh
   curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/owo-init.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
   ```

   The script creates `./owo/uploads/`, `./owo/authorized_keys` and an RSA host key in `./owo/ssh_keys/`.

2. Run the container:

   ```sh
   docker run -d \
     -p 3000:3000 \
     -e PUBLIC_DIR=/var/www/owo/uploads \
     -v /var/www/owo:/var/www/owo \
     ghcr.io/iwwwanow/owo:latest
   ```

   Or use the bundled production compose file, which mounts `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys` and host keys, and exposes HTTP on `8080` and SSH on `2222`:

   ```sh
   docker compose -f docker-compose.image.yml up -d
   ```

3. Upload files over SFTP (or `scp`/`rsync`) to the container. The SFTP session starts in the uploads directory; see [Infrastructure](./infrastructure.md) for SSH details.

4. Open `http://localhost:3000/` (or `http://localhost:8080/` with the compose file).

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
