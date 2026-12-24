# Configuration

owo is configured by environment variables and by an optional config file in the uploads root.

## Environment variables

Environment variables are read once at startup. Invalid values fail startup instead of producing a misconfigured server.

| Variable | Default | Description |
|---|---|---|
| `PORT` | `3000` | HTTP server port (the Docker image sets `PORT=8080`) |
| `PUBLIC_DIR` | `/var/www/owo/uploads` | Path to the uploads directory |
| `STATIC_DIR` | `/var/www/owo/static` | Path to application static files |
| `CACHE_DIR` | `/var/www/owo/cache` | Path to the image resize cache |
| `TEMPLATES_DIR` | `/var/www/owo/templates` | Path to page templates |
| `PUBLIC_URL` | — | Public base URL for canonical/OG URLs, `robots.txt` and `sitemap.xml`, for example `https://example.com`. Falls back to `SITE_URL`, then to the request `Host` and `X-Forwarded-Proto`/TLS |
| `TZ` | `Europe/Moscow` | Timezone |
| `ADMIN_TOKEN` | — | Bearer token for `GET /backup` and `POST /cache/clear`; both routes return `404` when unset |
| `BACKUP_MAX_BYTES` | `1073741824` | Maximum uncompressed uploads size for `/backup`; larger returns `413` |
| `BACKUP_MAX_FILES` | `10000` | Maximum file count for `/backup`; more returns `413` |
| `CACHE_CLEANUP_INTERVAL` | `120h` | Interval for periodic full image cache cleanup (Go duration); empty uses the default, invalid or non-positive fails startup |

`PUBLIC_URL` and `SITE_URL` must start with `http://` or `https://`. `PORT` must be an integer between 1 and 65535. `BACKUP_MAX_BYTES` and `BACKUP_MAX_FILES` must be positive integers.

The Docker entrypoint additionally reads `SSH_PORT` (port `sshd` listens on inside the container; default from `/etc/ssh/sshd_config`, `22`) and uses `PUBLIC_DIR` to render `ForceCommand internal-sftp -d "$PUBLIC_DIR"` into `/tmp/owo_sshd_config`. The source `/etc/ssh/sshd_config` is never modified. The installer's compose template uses `HTTP_HOST_PORT` (default `8080`) and `SSH_HOST_PORT` (default `2222`) for published ports; see [Deployment](./deployment.md).

## Uploads config

An optional `config.json`, `config.yaml` or `config.yml` in the root of `PUBLIC_DIR` controls global behavior. If several exist, the first in order `config.json` > `config.yaml` > `config.yml` is used. Config files are not shown as cards in the root listing.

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

Only the kebab-case keys `hide-items`, `header.extend-content` and `footer.extend-content` are accepted; unknown keys and wrong value types are config errors. A missing or empty config uses defaults. On a parse or validation error the server logs a warning and serves pages with defaults. Edits apply on the next request without a restart.

The effective config is available to page templates as `.Config`; default templates do not render it.
