# API reference

owo exposes a small HTTP API alongside the rendered website. The interactive OpenAPI reference is rendered with Redoc on this page.

## Routes

| URL pattern | Description |
|---|---|
| `GET /{path}` | Render the owo page for the resource at path |
| `GET /{path}?api` | Return page items as JSON (same groups and ordering as the HTML page) |
| `GET /{path}?static` | Serve the raw file from uploads (no page render) |
| `GET /{path}?static&width=W` | Serve a resized image (preserves aspect ratio) |
| `GET /{path}?static&height=H` | Serve a resized image (preserves aspect ratio) |
| `GET /{path}?static&width=W&height=H` | Serve a resized image (exact dimensions) |
| `GET /robots.txt` | Allow crawling and point to `/sitemap.xml` |
| `GET /sitemap.xml` | Sitemap of visible pages using transliterated URLs |
| `GET /backup` | Download a zip archive of all uploads (Bearer `ADMIN_TOKEN`; one at a time, `429`) |
| `POST /cache/clear` | Clear and recreate the image resize cache (Bearer `ADMIN_TOKEN`, `204`) |

`/backup` and `/cache/clear` require `Authorization: Bearer <ADMIN_TOKEN>`; when `ADMIN_TOKEN` is unset both routes return `404`. Missing or invalid token returns `401`, wrong method returns `405` (`Allow` header set), backup limits return `413`, and a concurrent backup returns `429`.

## Page items API

`GET /{path}?api` returns the page metadata and all item groups as JSON (`Content-Type: application/json; charset=utf-8`). It uses the same grouping, ordering, markers (`.`/`!`/`#`/`_` sections) and `hide-items` behavior as the HTML page:

```json
{
  "page": { "title": "", "description": "", "cover": "cover.jpg" },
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
  "sections": [{ "label": "docs", "slug": "docs", "resources": [], "demoted": [] }],
  "demotedResources": [],
  "hiddenResources": []
}
```

Missing resources and invalid paths return `404` JSON `{"error":"not found"}`. `?static` takes priority over `?api`; `/backup`, `/cache/clear` and `/static/*` are handled before the page/API route. Empty groups are encoded as `[]`.

Static application files are served under `/static/{path}` with content types for CSS, JavaScript, images and videos.

## Resize endpoint examples

```sh
GET /projects/cover.jpg?static
GET /projects/cover.jpg?static&width=240&height=200
GET /avatar.png?static&width=96
```
