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
- **Docker-native** — single container with the HTTP server and SSH/SFTP uploads
- **HTTP API and docs** — `?api`, raw files, resizing and an OpenAPI reference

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
TEMPLATES_DIR=web/templates PUBLIC_DIR=./test/uploads STATIC_DIR=./web/static CACHE_DIR=./tmp/cache go run ./cmd/owo
```

Build and test:

```sh
go build -o ./tmp/main ./cmd/owo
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
