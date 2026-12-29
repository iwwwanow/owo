# Content and `.meta`

## Naming conventions

The first character of a file or directory name controls how owo lists it:

| Prefix | Effect |
|---|---|
| `.` | Hidden; listed in the bottom hidden block unless `hide-items: true` |
| `!` | Pinned to the top with an expanded card (`card--span-2`) |
| `#` | Moved to the bottom with a compact card; in manual URLs write `%23` |
| `_` (directory) | Rendered as a labeled section on the parent page; its own page lists children as hidden |

Markers only apply as the first character. `!` and `#` are stripped from card titles, while URLs and card IDs keep the original path (percent-encoded). Directories are listed before files, separated by a horizontal rule; directory cards keep the `directory` badge. Text files (`.md`, `.css`, `.js`, `.txt`, `.json`, `.html`, etc.) show their lowercase extension without the dot as a card badge (for example `md`, `css`, `js`).

URLs are transliterated to Latin (`TransliteratePathSegments`), and owo resolves transliterated URL segments back to the real file names.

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
| `index.lua` + `config.yaml` | Server module (see [Server modules](#server-modules)); `index.lua` is executed by core and `config.yaml` holds the manifest and owner config |

Scripts, styles and header/footer content are injected only on the directory's own page, not on parent or error pages; header/footer inheritance is not supported yet. Header/footer `.md` files are rendered as Markdown, `.html` files are embedded inline as trusted raw HTML without sanitizing, and when both exist `.md` is rendered first. Separate header/footer CSS/JS files do not exist — use `index.css` / `index.js`.

Inside `index.js`, card links are available as `a[href$=".mp4"]`, `a[href$=".png"]` etc. — append `?static` to the href to get the raw file URL.

Cover images support `.jpg`, `.jpeg`, `.png`, `.webp`, `.gif`, `.bmp` and videos `.mp4`, `.webm`, `.mov`. For directory covers, any file in `.meta/` whose name starts with `cover` and has a supported extension is used.

## Aliases (symlinks)

A symbolic link inside `PUBLIC_DIR` is a resource alias: it behaves as a normal resource under the alias name (HTML page, `?api`, `?static` serve the target content without redirect), without copying the target bytes. Files and directories can be aliased.

- The alias name/path defines the card title, URL, ID and markers (`.`/`!`/`#`/`_`, `hide-items`); kind, content, cover, description and badge come from the target.
- Targets must resolve inside `PUBLIC_DIR` (`filepath.EvalSymlinks`). External, broken and cyclic symlinks are hidden with a warning in the logs, and backup skips invalid/external symlinks and does not recurse into directory symlinks. Aliases resolving to `.env`/`.env.*` are hidden and never served.
- `.link` files and `.meta/index.link` are no longer special — they are ordinary files, and previous redirects are removed.

Create aliases with the SFTP CLI, for example `sftp> symlink target alias` (paths relative to uploads), or through the optional admin sidecar UI/API, which creates relative targets inside uploads, rejects external/broken/ancestor/cyclic targets and removes only the symlink itself. SFTP GUI file explorers often cannot create symlinks; see [Infrastructure](./infrastructure.md). The headless SFTP/CLI path always remains available without admin.

```text
uploads/
├── featured-work -> Grafika/_2024/web-project   # alias (card on the home page)
└── Grafika/
    └── _2024/
        └── web-project/    # the real project
            └── .meta/
                └── cover.jpg
```

```text
sftp> symlink Grafika/_2024/web-project featured-work
```

## Server modules

A server module physically lives in `<target-dir>/.meta/` with `config.yaml`
(strict manifest plus owner fields `enabled`, `trusted`, `http.allowlist`,
`params`) and `index.lua` (starts with the `-- OWO` marker). Its logical scope
is `<target-dir>`, so routes declared in Lua as `/notes` are served under
`/<target-dir>/notes`; existing content in `<target-dir>` is preserved on
install/update and a root `uploads/.meta` is reserved. Modules can be installed,
enabled and configured through files/SFTP, `owo extensions ...` or the
`/admin/extensions*` HTTP routes without the admin panel. Examples live in
`examples/server-modules/graffiti-wall` and `examples/server-modules/flowers-comments`.
Module data is stored in `data/<scope>/module.db` and logs in
`logs/<scope>/module.jsonl`.

`.env` and `.env.*` files are hidden from every HTTP request (`?static`, pages,
`?api`, module routes), listings, `?api`, sitemap, backups and the git scanner,
including aliases that resolve to them. Put module secrets as `.env` inside the
module's uploads directory; the worker encrypts it to
`private/<scope>/.env.encrypted` and removes the plaintext after success.
`index.lua`, `config.yaml`, `.meta` assets and all other files remain available
through `?static` unless another rule hides them. See
[Server modules](../architecture/server-modules.md) for the Lua API and limits.

## Media and files

- **Images** (`.jpg`, `.jpeg`, `.png`, `.gif`, `.webp`, `.bmp`) render inline on resource pages and as covers on cards.
- **Videos** (`.mp4`, `.webm`, `.mov`) play on resource pages and cards; a video can also be used as `.meta/cover.*`. Width/height parameters apply to images only — video requests return the original file with its video `Content-Type` and `Range` support.
- **Text files** (`.txt`, `.md`, `.csv`, `.json`, `.xml`, `.html`, `.css`, `.js`) render as text or code content. A directory's `index.md` is rendered as HTML.
- **Other files** show as ordinary cards; raw bytes are available with `?static`.

## Git repositories

Directories declared in the root uploads config under `git:` (see [Configuration](./configuration.md)) are git repositories managed by the worker: on its parent page the card gets the `card--git` class and an inverted `card__git-badge` reading `git` instead of the normal directory/extension badge, and its own page carries `<body class="git-repository">` with a `.git-banner`. A failed init/remote/pull shows only the fixed text `git pull failed` (`.card__git-error`); details stay in worker logs. The `.git` service directory is never listed as a card, even when `hide-items: false`. When `worker.git` is inactive or the worker is absent, no git badge, classes or error are rendered; `?api` still contains the booleans `isGit` and `gitFailed` (both `false` without the worker).

## SEO and link previews

HTML pages include `<title>`, a meta description (directories use a plain-text excerpt of `.meta/index.md`, truncated to 200 characters), `link rel="canonical"`, Open Graph and Twitter Card tags, JSON-LD (`WebSite` plus `CreativeWork`/`VisualArtwork` for the resource), and `og:video` for video resources/video covers. Raster covers are exposed as a 1200×630 `og:image` through the resize endpoint; GIF/WebP covers keep the original URL without resize dimensions. Error pages return `noindex` and omit OG/JSON-LD.

`/robots.txt` allows crawling and references `/sitemap.xml`; the sitemap lists visible transliterated URLs, skips `.`-hidden resources, and does not recurse into directory symlinks. Both root paths are reserved routes and shadow same-named files in `uploads` (like `backup`). Canonical and OG URLs use `PUBLIC_URL`/`SITE_URL` when set, otherwise the request host and `X-Forwarded-Proto`/TLS. `llms.txt` and Markdown alternates are not implemented.

## Errors

Missing resources and invalid paths on the page route return `404 Not Found` as an HTML page in the site layout (the requested path is shown escaped). Page render errors and recovered panics return a generic `500 Internal Server Error` HTML page without internal error details; details are logged. If the error page template itself cannot be rendered, the response falls back to plain-text `500 internal server error`. `/assets/*`, `?static`, resize and admin routes keep their existing plain responses.
