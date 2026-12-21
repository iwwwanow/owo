# owo

file-based portfolio builder

<img src="assets/output/cover-cropped.png" width="480" alt="owo" />

_Kirill Ivanov 2026 Moscow_

---

**owo** is a self-hosted web server that turns a directory of files into a portfolio website. Drop in images, text, markdown, or any other files — owo renders them automatically with a clean UI, no configuration required.

## Features

- **File-first** — no database, no CMS. The filesystem is the content model
- **Markdown support** — `.md` files are rendered as HTML
- **Per-directory metadata** — add `index.md`, `index.css`, `index.js`, optional header/footer content, or a cover image via `.meta/` subfolder
- **Resource aliases** — symlinks in `PUBLIC_DIR` expose files or directories under another name without duplicating bytes
- **Docker-native** — single container, minimal footprint
- **SSH key auth** — upload files via `scp` or `rsync` with your own SSH key

## Quick start

Initialize owo data directory on your host:

```sh
curl -sSL https://raw.githubusercontent.com/iwwwanow/owo/master/scripts/owo-init.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'
```

Then run with Docker:

```sh
docker run -d \
  -p 3000:3000 \
  -e PUBLIC_DIR=/var/www/owo/uploads \
  -v /var/www/owo:/var/www/owo \
  ghcr.io/iwwwanow/owo:latest
```

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `3000` | HTTP server port |
| `PUBLIC_DIR` | `/var/www/owo/uploads` | Path to uploads directory |
| `STATIC_DIR` | `/var/www/owo/static` | Path to application static files |
| `CACHE_DIR` | `/var/www/owo/cache` | Path to image resize cache |
| `TEMPLATES_DIR` | `/var/www/owo/templates` | Path to page templates |
| `PUBLIC_URL` | — | Public base URL for canonical/OG URLs, `robots.txt` and `sitemap.xml` (for example `https://iwwwanow.ru`); falls back to `SITE_URL`, then to the request `Host` and `X-Forwarded-Proto`/TLS |
| `TZ` | `Europe/Moscow` | Timezone |
| `ADMIN_TOKEN` | — | Bearer token for `GET /backup` and `POST /cache/clear`; routes return `404` when unset |
| `BACKUP_MAX_BYTES` | `1073741824` | Maximum uncompressed uploads size for `/backup`; larger returns `413` |
| `BACKUP_MAX_FILES` | `10000` | Maximum file count for `/backup`; more returns `413` |
| `CACHE_CLEANUP_INTERVAL` | `120h` | Interval for periodic full image cache cleanup (Go duration); empty uses default, invalid or non-positive fails startup |

## Directory structure

Each portfolio item is a directory under `PUBLIC_DIR`. Optionally add a `.meta/` subfolder:

```
uploads/
└── my-project/
    ├── photo.jpg
    ├── video.mp4
    └── .meta/
        ├── index.md      # description, rendered as HTML
        ├── index.css     # custom styles
        ├── index.js      # custom scripts
        └── cover.jpg     # directory cover image (falls back to the first image)
```

## Naming conventions

The first character of a file or directory name controls how owo lists it:

| Prefix | Effect |
|---|---|
| `.` | Hidden; listed in the bottom hidden block unless `hide-items: true` |
| `!` | Pinned to the top with an expanded card (`card--span-2`) |
| `#` | Moved to the bottom with a compact card; in manual URLs write `%23` |
| `_` (directory) | Rendered as a labeled section on the parent page; its own page lists children as hidden |

Markers only apply as the first character. `!` and `#` are stripped from card titles, while URLs and card IDs keep the original path (percent-encoded). Directories are listed before files, separated by a horizontal rule; directory cards keep the `directory` badge. Text files (`.md`, `.css`, `.js`, `.txt`, `.json`, `.html`, etc.) show their lowercase extension without the dot as a card badge (for example `md`, `css`, `js`).

## Aliases (symlinks)

A symbolic link inside `PUBLIC_DIR` is a resource alias: it behaves as a normal resource under the alias name (HTML page, `?api`, `?static` serve the target content without redirect), without copying the target bytes. Files and directories can be aliased. The alias name/path defines the card title, URL, ID, and markers (`.`/`!`/`#`/`_`, `hide-items`); kind, content, cover, description, and badge come from the target. Targets must resolve inside `PUBLIC_DIR` (`filepath.EvalSymlinks`); external, broken, and cyclic symlinks are hidden with a warning, and backup skips invalid/external symlinks and does not recurse into directory symlinks. `.link` files and `.meta/index.link` are no longer special — they are ordinary files, and previous redirects are removed.

Create aliases with the SFTP CLI, for example `sftp> symlink target alias` (paths relative to uploads). SFTP GUI file explorers often cannot create symlinks; SSH shell access is closed (`internal-sftp`), and an admin-panel UI is planned.

## Uploads config

Optional `config.json`, `config.yaml`, or `config.yml` in the root of `PUBLIC_DIR` controls global behavior. If several exist, the first in order `config.json` > `config.yaml` > `config.yml` is used. Config files are not shown as cards in the root listing.

```yaml
# config.yaml
hide-items: true
header:
  extend-content: true
footer:
  extend-content: true
```

| Key | Default | Description |
|---|---|---|
| `hide-items` | `false` | Do not render `.`-prefixed resources in the hidden resources block |
| `header.extend-content` | `false` | Include `.meta/header.md` / `.meta/header.html` on the directory's own page |
| `footer.extend-content` | `false` | Include `.meta/footer.md` / `.meta/footer.html` on the directory's own page |

Only the kebab-case keys `hide-items`, `header.extend-content`, and `footer.extend-content` are accepted; unknown keys and wrong value types are config errors. A missing or empty config uses defaults. On a parse or validation error the server logs a warning and serves pages with defaults; edits apply on the next request without a restart. The effective config is available to page templates as `.Config`; default templates do not render it.

## URL and query parameters

| URL pattern | Description |
|---|---|
| `GET /{path}` | Render owo page for resource at path |
| `GET /{path}?api` | Return page items as JSON (same groups and ordering as the HTML page) |
| `GET /{path}?static` | Serve raw file from uploads (no page render) |
| `GET /{path}?static&width=W` | Serve resized image (preserves aspect ratio) |
| `GET /{path}?static&height=H` | Serve resized image (preserves aspect ratio) |
| `GET /{path}?static&width=W&height=H` | Serve resized image (exact dimensions) |
| `GET /robots.txt` | Allow crawling and point to `/sitemap.xml` |
| `GET /sitemap.xml` | Sitemap of visible pages using transliterated URLs |
| `GET /backup` | Download zip archive of all uploads (Bearer `ADMIN_TOKEN`; only one at a time, `429`) |
| `POST /cache/clear` | Clear and recreate image resize cache (Bearer `ADMIN_TOKEN`, `204`) |

`/backup` and `/cache/clear` require `Authorization: Bearer <ADMIN_TOKEN>`; when `ADMIN_TOKEN` is unset both routes return `404`. Missing or invalid token returns `401`, wrong method returns `405`.

Missing resources and invalid paths on the page route return `404 Not Found` as an HTML page in the site layout (the requested path is shown escaped). Page render errors and recovered panics return a generic `500 Internal Server Error` HTML page without internal error details; details are logged. If the error page template itself cannot be rendered, the response falls back to plain-text `500 internal server error`. `/static/*`, `?static`, resize and admin routes keep their existing plain responses.

### Page items API

`GET /{path}?api` returns the page metadata and all item groups as JSON (`Content-Type: application/json; charset=utf-8`). It uses the same grouping, ordering, markers (`.`/`!`/`#`/`_` sections) and `hide-items` behavior as the HTML page:

```json
{
  "page": {"title": "", "description": "", "cover": "cover.jpg"},
  "resources": [
    {
      "id": "card-projects",
      "path": "projects",
      "title": "projects",
      "description": "",
      "cover": "projects/.meta/cover.jpg",
      "coverIsVideo": false,
      "isDir": true,
      "badge": "",
      "expanded": false,
      "dividerBefore": false
    }
  ],
  "sections": [{"label": "docs", "slug": "docs", "resources": [], "demoted": []}],
  "demotedResources": [],
  "hiddenResources": []
}
```

Missing resources and invalid paths return `404` JSON `{"error":"not found"}`. `?static` takes priority over `?api`; `/backup`, `/cache/clear` and `/static/*` are handled before the page/API route. Empty groups are encoded as `[]`.

```sh
GET /projects?api
```

Resize cache is stored at `CACHE_DIR/{W}x{H}/{path}`. Supported formats: JPEG, PNG, GIF, BMP, WebP.

Video files (`.mp4`, `.webm`, `.mov`) play on resource pages and cards; a video can also be used as `.meta/cover.*`. Width/height parameters apply to images only — video requests return the original file with its video `Content-Type` and `Range` support.

The resize cache is fully cleared in the background every `CACHE_CLEANUP_INTERVAL` (default `120h`); cleanup errors are logged and the periodic loop continues. Manual `POST /cache/clear` remains available.

```sh
# examples
GET /projects/cover.jpg?static
GET /projects/cover.jpg?static&width=240&height=200
GET /avatar.png?static&width=96
```

## .meta/ customization

Each directory can override its page layout and behavior via a `.meta/` subfolder:

| File | Description |
|---|---|
| `index.md` | Markdown description injected above the file grid; also the source of the directory's meta description excerpt |
| `index.html` | Raw HTML injected into the page (iframe) |
| `index.css` | Custom CSS loaded for this directory's page |
| `index.js` | Custom JS loaded for this directory's page (deferred) |
| `header.md` / `header.html` | Optional header content included inside `<header>` after the site title when `header.extend-content: true` |
| `footer.md` / `footer.html` | Optional footer content included inside `<footer>` after the divider and before `owo builded` when `footer.extend-content: true` |
| `cover.jpg` / `cover.png` / etc. | Cover shown on the parent directory's card; if absent, the first visible direct image in the directory is used |

Scripts, styles, and header/footer content are injected only on the directory's own page, not on parent or error pages; header/footer inheritance is not supported yet. Header/footer `.md` files are rendered like Markdown, `.html` files are embedded inline as trusted raw HTML without sanitizing, and when both exist `.md` is rendered first. Separate header/footer CSS/JS files do not exist — use `index.css` / `index.js`.

Inside `index.js`, card links are available as `a[href$=".mp4"]`, `a[href$=".png"]` etc. — append `?static` to the href to get the raw file URL.

## SEO and link previews

HTML pages include `<title>`, a meta description (directories use a plain-text excerpt of `.meta/index.md`), `link rel="canonical"`, Open Graph and Twitter Card tags, JSON-LD (`WebSite` plus `CreativeWork`/`VisualArtwork` for the resource), and `og:video` for video resources/video covers. Raster covers are exposed as a 1200×630 `og:image` through the existing resize endpoint; GIF/WebP covers keep the original URL without resize dimensions. Error pages return `noindex` and omit OG/JSON-LD.

`/robots.txt` allows crawling and references `/sitemap.xml`; the sitemap lists visible transliterated URLs, skips `.`-hidden resources, and does not recurse into directory symlinks. Both root paths are reserved routes and shadow same-named files in `uploads` (like `backup`). Canonical and OG URLs use `PUBLIC_URL`/`SITE_URL` when set, otherwise the request host and `X-Forwarded-Proto`/TLS. `llms.txt` and Markdown alternates are not implemented.

## Development

Styles come from the [`iwwwanow/uiu`](https://github.com/iwwwanow/uiu) repository, included as the `web/static/uiu` git submodule and pinned to a release tag. After cloning, initialize it:

```sh
git submodule update --init
```

Run the dev server:

```sh
docker-compose up air
```

To edit `uiu` styles and see them in owo without committing to the submodule, create a gitignored `docker-compose.override.yml` (it mounts the sibling `iwwwanow_uiu` checkout over the pinned copy):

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

Run locally without the container (uses local development paths):

```sh
TEMPLATES_DIR=web/templates PUBLIC_DIR=./test/uploads STATIC_DIR=./web/static CACHE_DIR=./tmp/cache go run ./cmd/owo
```

Build:

```sh
go build -o ./tmp/main ./cmd/owo
```
