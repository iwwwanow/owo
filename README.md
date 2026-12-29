# owo

file-based portfolio builder

<img src="assets/output/cover-cropped.png" width="480" alt="owo" />

_Kirill Ivanov 2026 Moscow_

---

**owo** is a self-hosted web server that turns a directory of files into a portfolio website. Drop in images, text, markdown, or any other files — owo renders them automatically with a clean UI, no configuration required.

Full documentation: **https://iwwwanow.github.io/owo/**

- [Getting started](https://iwwwanow.github.io/owo/guide/getting-started.html)
- [Configuration](https://iwwwanow.github.io/owo/guide/configuration.html)
- [Content and `.meta`](https://iwwwanow.github.io/owo/guide/content.html)
- [Deployment](https://iwwwanow.github.io/owo/guide/deployment.html)
- [Infrastructure](https://iwwwanow.github.io/owo/guide/infrastructure.html)
- [Styling and customization](https://iwwwanow.github.io/owo/guide/styling.html)
- [API reference](https://iwwwanow.github.io/owo/api/)

## Features

- **File-first** — no database, no CMS. The filesystem is the content model
- **Markdown and media** — `.md` files are rendered as HTML; images and videos render inline
- **Per-directory metadata** — `.meta/` holds page text, CSS, JS, header/footer content and covers
- **Resource aliases** — symlinks in `PUBLIC_DIR` expose files or directories under another name
- **Git repositories** — declare `originUrl` in the uploads config; the optional worker scans changes and pulls asynchronously with a `git` badge and `git pull failed` status
- **Docker-native** — default single container with the HTTP gateway, core, renderer, worker and SSH/SFTP uploads; an optional admin sidecar image adds a GUI over the same headless contracts
- **HTTP API and docs** — `?api`, raw files, resizing and an OpenAPI reference
- **Optional admin sidecar** — separate `owo-admin` image (SolidJS UI over SFTP, gateway and core registry) with file editing, symlink aliases, saved-page preview and extension management; core works without it

## Development

Initialize the styles submodule after cloning:

```sh
git submodule update --init
```

Run the dev server with Docker Compose (Air):

```sh
docker-compose up air
```

Run locally without the container:

```sh
./scripts/dev.sh
```

Build and test:

```sh
go build ./...
go test -race ./...
```

Build or preview the documentation:

```sh
pnpm install
pnpm docs:build
pnpm docs:preview
```

Regenerate the OpenAPI spec from Go annotations:

```sh
./scripts/generate-openapi.sh
```
