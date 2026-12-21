---
status: done
topics: [session, seo, preview, backlog, planning]
---
# 2026-12-21 — сессия: backlog — SEO и превью, актуализация плана

## Что сделано

- Продолжили мастер-план `journal/plans/2026-12-19.master.owo-backlog-implementation.md` после закрытого пункта 8. По решениям владельца актуализированы пункты: пункт 9 (homepage/Code/About и компоненты, включая перенесённый из пункта 10 frames-hover) пропущен агентом — владелец делает сам в конце текущего цикла фич; пункт 10 сужен до SEO и превью; отложенные P2-фичи (extended-page/перелинковка/витрина, web components/карточки, контент/домен) вынесены в новый пункт 17 — решение после всего цикла; добавлен пункт 18 — полная ревизия планов и бэклогов в конце цикла. Добавлены заметки `journal/backlog/2026-12-21_cycle-revision.md`, `journal/backlog/2026-12-21_seo-and-preview.md`, `journal/backlog/2026-12-21_video-first-frame-poster.md`; обновлены roadmap и заметки по frames-hover/homepage/git-интеграции.
- `github link preview` уточнён владельцем как badge/карточка того, что ресурс — git/GitHub-репозиторий, и перенесён в git-интеграцию (пункт 13, `journal/backlog/2026-12-20_git-integration.md`). `meta preview` объединён с og/meta-тегами. Источник title/description для директорий — имя папки + excerpt из `.meta/index.md`.
- Технические требования пересмотрены под эпоху ИИ-агентов по первоисточникам (Google AI features, OGP, llmstxt.org v2.1, sitemap/robots, web.dev agent-friendly HTML): Google AI-фичи опираются на обычный SEO и игнорируют `llms.txt`; структурированные данные полезны для rich results; `og:image` — только картинка, видео — `og:video` + постер; агентам полезны семантический HTML/landmarks/alt. Решение: `llms.txt`/Markdown-альтернативы отложить; в объём включить head-теги + canonical + OG/Twitter, JSON-LD, `robots.txt`/`sitemap.xml`, семантический HTML, `noindex` на ошибках.
- Создан и дважды отревьюен `plan-reviewer` план `journal/plans/2026-12-21_seo-and-preview.md`: раунд 1 «готов с правками» (блокер — не ломать `?api` полями `Page.Title/Description`, вынесены отдельные SEO-поля; транслитерация sitemap; self-canonical алиасов; GIF/WebP/`.mov`; `PUBLIC_URL`/`X-Forwarded-Proto`; error title; откаты), раунд 2 «готов». План переведён в `status: done`.
- Реализация в ветке `feat/seo-preview` от `master` (`9f43861e`): коммит `2cb18841 feat(seo): add page metadata, previews, JSON-LD, robots and sitemap`, merge `--no-ff` `4776ee26`. Суть: отдельные `site.SEO`-поля без изменения `site.Page`/`?api`; fallback title (meta/имя ресурса без ведущего маркера/хост), описание директорий — plain-text excerpt из `.meta/index.md` (до 200 рун); canonical из `PUBLIC_URL`/`SITE_URL` (валидация `http://`/`https://`, приоритет `PUBLIC_URL`) либо из запроса (`Host` + первый элемент `X-Forwarded-Proto`/TLS, локально `http`) + транслитерированный путь ресурса, алиас self-canonical; head-шаблон с canonical/OG/Twitter/`og:image` (растровая обложка через `?static&width=1200&height=630`, GIF/WebP — исходный `?static`, размеры `og:image:width/height` не выводятся), `og:video` для видео/видео-обложек (`secure_url` только https), JSON-LD (`WebSite` + `CreativeWork`/`VisualArtwork`), error-страницы с `noindex` и без OG/JSON-LD; `card` alt из title; `<main style="display: contents">`; `/robots.txt` и `/sitemap.xml` только GET/HEAD (иначе 405), лёгкий обход uploads через `os.ReadDir` без чтения файлов, транслитерированные URL, `lastmod`, пропуск `.`-скрытых/config/битых внешних симлинков, без рекурсии в директории-симлинки, лимит `sitemapMaxURLs=50000`.
- Ревью кода `code-reviewer` пройдено; исправлены находки: убран `ReadFile` содержимого при sitemap + лимит, симлинк `PUBLIC_DIR` как корень, валидация `PUBLIC_URL`/`SITE_URL`, multi-hop `X-Forwarded-Proto`, нормализация canonical (транслитерация/слэш), убраны `og:image:width/height`, `secure_url` только для https, 405 для robots/sitemap, fenced code/images вычищаются из markdown-описания, `lastmod` в sitemap; добавлены тесты на все найденные кейсы.
- Обновлены `README.md`, `CLAUDE.md`, `scripts/smoke-container.sh` (проверки title/canonical/OG/Twitter/JSON-LD, `og:image`, `noindex` на 404, `robots.txt`, `sitemap.xml`); обновлены план/backlog и дневник фичи `journal/diary/2026-12-21_seo-and-preview.md`. Дополнительно закоммичена и запушена пользовательская правка `journal/backlog/2026-12-20_admin-panel.md` (SFTP-клиент, редактор, предпросмотр) — `393aed91 docs(journal): note admin panel SFTP client requirements`.

## Решения и причины

- Пункт 9 и frames-hover не делаем агентом: эффект frames-hover уже есть в текущем инстансе iwwwanow, homepage/Code/About/компоненты владелец делает сам позже, в конце цикла; отложенные P2-фичи (extended-page/web components/контент) выглядят неактуальными или частично реализованными — решение после цикла (пункт 17), в конце цикла — полная ревизия (пункт 18).
- SEO-объём доверен агенту владельцем: базовые head-теги + canonical + OG/Twitter (Telegram обязателен и валидируется), JSON-LD, robots/sitemap, семантический HTML, `noindex` на ошибках. `llms.txt`/Markdown-альтернативы отложены: Google игнорирует, для статичного портфолио ценность неясна, добавляются отдельно; AEO/GEO-хаки и WebMCP не внедрялись.
- Постер из первого кадра видео не делали в SEO-ветке: `og:image` не может быть видео; для видео выводится `og:video`, а постер/кэш вынесены в `journal/backlog/2026-12-21_video-first-frame-poster.md` (ранее, 2026-12-20, постеры/кадры были исключены из пункта 6; новый запрос владельца 2026-12-21 открыл отдельную задачу).
- `og:image:width/height` убраны из шаблона вместо проверки декодирования: resize-ветка отдаёт оригинал для GIF/WebP/битых файлов, размеры были бы ложными.
- Canonical строится из пути ресурса (транслитерированного), а не из сырого request-пути: `/файл.txt` и `/page/` нормализуются к `/fail.txt` и `/page`, совпадая с sitemap/внутренними ссылками; алиас канонизируется на себя.
- `sitemap.xml` не кэшируется, но не читает содержимое файлов; добавлен лимит 50000 URL. При росте дерева/нагрузке стоит добавить кэш.
- `PUBLIC_URL`/`SITE_URL` на прод-инстансах не заданы в `iwwwanow_infrastructure`; без них canonical/og:url зависят от запрошенного хоста, а прямой запрос на `:8080` может подменить self-URL (влияет только на ответ клиенту). Задать env на обоих инстансах — отдельной инфраструктурной задачей при согласовании.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- Локальный HTTP-smoke (`go run ./cmd/owo` на `test/uploads`) — HTML с title/description/canonical/OG/Twitter/JSON-LD/og:image, `/robots.txt`, `/sitemap.xml` корректны.
- `docker build -t owo:seo-preview .` и `./scripts/smoke-container.sh owo:seo-preview` — прошли после фиксов code-review (контейнерный HTTP/SFTP smoke зелёный).
- Внешняя валидация Telegram/Rich Results Test/opengraph-валидаторов не проведена: локальный адрес недоступен публично; нужна после деплоя/на публичном URL.
- Push в `origin/master` выполнен успешно (`1f854116..393aed91`) через рабочий агент `SSH_AUTH_SOCK=/run/user/1000/ssh-agent.socket` (не `openssh_agent`); рабочее дерево чистое, ветка `feat/seo-preview` удалена. CI/релиз после push в сессии не проверялись.

## Подводные камни

- Уточнение к `journal/diary/2026-12-21_seo-and-preview.md`: там записано «push не выполнялся» — на момент закрытия сессии push уже выполнен (см. выше); старая запись не редактировалась (append-only).
- `site.Config` получил `BaseURL`; `site.Page.Title/Description` не заполняются SEO-логикой — прямой `?api` контракт сохранён. Кастомные шаблоны/вызовы без `SEO` получают fallback на `Page.Title/Description` и не выводят canonical/OG.
- `/robots.txt` и `/sitemap.xml` — зарезервированные корневые маршруты, затеняют одноимённые файлы uploads (как `backup`).
- `X-Forwarded-Proto` валидируется (`http`/`https`, берётся первый элемент списка); за Caddy ожидается `https`, но приложение доступно и напрямую на `:8080`.
- JSON-LD `Person` не добавлен: источник имени/соцсетей не согласован; сейчас `WebSite` + `CreativeWork`/`VisualArtwork`, данные только видимые на странице.
- `sitemap.xml`: директории-симлинки включаются как URL без рекурсии; внешние/битые симлинки пропускаются; лимит `sitemapMaxURLs` (50000) покрыт тестом.
- Ветка `feat/seo-preview` удалена после merge; `journal/backlog/2026-12-20_admin-panel.md` был пользовательской незакоммиченной правкой и закоммичен отдельно с разрешения «коммить и пуш».

## Остаток

- После деплоя проверить CI/релиз, живое превью в Telegram и Rich Results Test/schema.org validator; при необходимости задать `PUBLIC_URL` на прод-инстансах отдельной инфраструктурной задачей (с согласованием).
- Отложено: `llms.txt`/Markdown-альтернативы, постер первого кадра видео с кэшированием (`journal/backlog/2026-12-21_video-first-frame-poster.md`), JSON-LD `Person` (нужен согласованный источник), дефолтная `og:image` для страниц без обложки, кэширование `sitemap.xml` при росте дерева.
- Следующий активный пункт мастер-плана — 11 (P3: подготовить и согласовать подробные планы для пререндера/shared-скриптов, `@owo-ui`, desktop-клиента, документации); далее пункт 12 (P4: CI/CD и инфраструктура). Пункт 9 (homepage/Code/About и компоненты + frames-hover) — за владельцем в конце цикла; пункты 13–16 и 17 отложены, пункт 18 — полная ревизия в конце цикла.
