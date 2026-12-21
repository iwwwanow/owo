---
status: done
topics: [seo, preview, session]
---
# 2026-12-21 — сессия: SEO и превью

## Что сделано

- Реализован пункт 10 мастер-плана по плану `journal/plans/2026-12-21_seo-and-preview.md` в ветке `feat/seo-preview` от `master` (`9f43861e`); план переведён в `status: done`, шаги отмечены `[x]`. Перед веткой planning-правки этой сессии закоммичены в `master` docs-коммитом `9f43861e docs(journal): update SEO plan and cycle backlog notes` (незакоммиченная пользовательская правка `journal/backlog/2026-12-20_admin-panel.md` не включалась).
- Подсистема SEO: в `site` добавлены отдельные `SEO`-поля (`Title`, `Description`, `CanonicalURL`, `SiteName`, `Locale`, `ImageURL`, `ImageAlt`, `VideoURL`, `VideoType`, `Noindex`, `JSONLD`) в `PageData`/`ErrorPageData`; `site.Page.Title`/`Description` и `?api`-контракт не менялись. Title — явный `Meta.Title`, иначе имя ресурса без ведущего маркера (`!/#/_/.`), для корня/пустого — хост; description для директорий — plain-text excerpt из `.meta/index.md` (до 200 рун), иначе meta-описание ресурса; canonical — из `PUBLIC_URL`/`SITE_URL` (приоритет `PUBLIC_URL`, валидация `http://`/`https://` в конфиге) либо из запроса (`Host` + первый элемент `X-Forwarded-Proto`/TLS, локально `http`) + транслитерированный путь ресурса; алиас канонизируется на свой URL.
- Head-шаблон `web/templates/fragments/head.fragment.html.tmpl`: `<title>`, `meta description`, `canonical`, `noindex` (error), Open Graph (`og:title/description/type/url/site_name/locale/image/image:alt/video:url/video:secure_url/video:type`), Twitter Card, JSON-LD (`<script type="application/ld+json">`). `og:image` — только растровая обложка через `/path?static&width=1200&height=630`, для GIF/WebP — исходный `?static`; `og:image:width/height` не выводятся (чтобы не врать для GIF/WebP/битых файлов); видео — `og:video` + `og:video:secure_url` только для https; error-страницы — title/description/noindex без OG/JSON-LD. `card.component` — `alt` из title; `resource.page`/`error.page` — `<main style="display: contents">`, визуальная вёрстка сохранена.
- JSON-LD: `WebSite` (`name` = хост, `url` = base + `/`) и для не-корневых ресурсов `CreativeWork` (для изображений `VisualArtwork`) с `name`, `url`, `description`, `image`; сериализация `encoding/json` с экранированием `<` (`template.JS`); `Person` не добавлялась — источник имени/соцсетей не согласован.
- Сервер: `GET /robots.txt` (allow all + `Sitemap`) и `GET /sitemap.xml` (лёгкий обход uploads через `os.ReadDir` без чтения содержимого файлов, транслитерированные URL, `lastmod` из mtime, `.`-скрытые и config-файлы пропускаются, внешние/битые симлинки пропускаются, директории-симлинки не обходятся, лимит `sitemapMaxURLs=50000`), только GET/HEAD (иначе 405); `PUBLIC_URL` добавлен в `config.Config` и `server.New`; `cmd/owo/main.go` прокидывает его.
- Тесты: `internal/site/seo_test.go`, `internal/server/seo_test.go`, дополнения `internal/config/config_test.go`, `internal/render/renderer_test.go`; покрытие 100% statements. Обновлены `README.md`, `CLAUDE.md`, `scripts/smoke-container.sh` (проверки title/canonical/OG/Twitter/JSON-LD, `og:image`, `noindex` на 404, `robots.txt`, `sitemap.xml`).
- Ревью плана: `plan-reviewer` 2 раунда (раунд 1 «готов с правками», раунд 2 «готов»); замечания влиты (отдельные SEO-поля, транслитерация sitemap, self-canonical алиасов, GIF/WebP/`.mov`, PUBLIC_URL/XFP, error title, откаты). Код прошёл `code-reviewer`; исправлены его находки: sitemap не читает содержимое файлов + лимит, симлинк `PUBLIC_DIR` как корень, валидация `PUBLIC_URL`/`SITE_URL`, multi-hop `X-Forwarded-Proto`, нормализация canonical (транслитерация/слэш), убраны `og:image:width/height`, `secure_url` только для https, 405 для robots/sitemap, fenced code/images в markdown-описании, `lastmod` в sitemap.

## Решения и причины

- `iwwwanow.ru` не трогали: домен уже проксируется Caddy на `127.0.0.1:8080`; `github link preview` уточнён как badge git-репозитория и перенесён в пункт 13 (`journal/backlog/2026-12-20_git-integration.md`).
- `llms.txt`/Markdown-альтернативы отложены: Google их игнорирует, для статичного портфолио ценность неясна, добавляются отдельно; AEO/GEO-хаки и WebMCP не внедрялись.
- Постер из первого кадра для видео не делали: `og:image` не может быть видео; заведена отдельная задача `journal/backlog/2026-12-21_video-first-frame-poster.md` с кэшированием.
- `og:image:width/height` убраны из шаблона вместо проверки декодирования обложки: для GIF/WebP/битых растровых файлов resize-ветка отдаёт оригинал, и размеры были бы ложными.
- Canonical строится из пути ресурса, а не из сырого request-пути: raw-кириллица и `/page/` нормализуются к `/fail.txt` и `/page`, совпадая с sitemap и внутренними ссылками.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- Локальный HTTP-smoke (`go run ./cmd/owo` на `test/uploads`) — HTML с title/description/canonical/OG/Twitter/JSON-LD/og:image, `/robots.txt`, `/sitemap.xml` корректны.
- `docker build -t owo:seo-preview .` и `./scripts/smoke-container.sh owo:seo-preview` — прошли после фиксов code-review (контейнерный HTTP/SFTP smoke зелёный).
- Внешняя валидация Telegram/Rich Results Test/opengraph-валидаторов не проведена: локальный адрес недоступен публично; требуется после деплоя/на публичном URL.

## Подводные камни

- `site.Config` получил `BaseURL`; прямой рендер без SEO-полей (старые тесты/кастомные вызовы) падает на fallback `Page.Title`/`Page.Description`, canonical/OG не выводятся без `SEO`.
- `PUBLIC_URL`/`SITE_URL` на прод-инстансах не заданы в `iwwwanow_infrastructure`; без них canonical/og:url зависят от запрошенного хоста (`iwwwanow.ru`/`www.iwwwanow.ru`, `ev-ix.ru`/`www.ev-ix.ru`), а прямой запрос на `:8080` может подменить self-URL. Рекомендация — задать `PUBLIC_URL=https://iwwwanow.ru` (и для ev-ix) отдельной инфраструктурной задачей.
- `/robots.txt` и `/sitemap.xml` — зарезервированные корневые маршруты, затеняют одноимённые файлы uploads (как `backup`).
- `sitemap.xml` генерируется на каждый запрос обходом ФС (без чтения содержимого) с лимитом 50000 URL; при росте дерева/нагрузке стоит добавить кэш.
- Маршруты `robots`/`sitemap` и раньше не имели method-check; теперь только GET/HEAD.

## Остаток

- Проверить прод/Telegram/Rich Results после деплоя.
- Задать `PUBLIC_URL` на прод-инстансах отдельной инфраструктурной задачей (при согласовании).
- Отложено: `llms.txt`/Markdown-альтернативы, постер первого кадра видео (`journal/backlog/2026-12-21_video-first-frame-poster.md`), JSON-LD `Person` (нужен согласованный источник имени/соцсетей), `og:image` дефолтная картинка.
- Merge ветки `feat/seo-preview` в `master` и push требуют SSH-агента (`ssh-add`), сейчас push не выполнялся.
