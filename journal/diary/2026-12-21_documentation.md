---
status: done
topics: [docs, openapi, vitepress, redoc, pages, ci]
---
# 2026-12-21 — сессия: документация owo

## Что сделано

- Реализован пункт 11 мастер-плана по плану `journal/plans/2026-12-21_documentation.md` в ветке `feat/documentation` от свежего `master` (`4bfeb02e`); ветка влита `--no-ff` (`fcac20cb`) и запушена в `origin/master`. План переведён в `status: done`, шаги отмечены `[x]`. Чужие untracked-файлы (`journal/backlog/2026-12-21_static-to-assets-route.md`, `journal/plans/2026-12-21_static-to-assets-route.md`) не включались.
- VitePress (`vitepress@1.6.4`) в `docs/`: `base: '/owo/'`, локальный поиск, навигация/сайдбар Guide + API, лендинг `docs/index.md`, скрипты `docs:dev`/`docs:build`/`docs:preview` в корневом `package.json`, `vitepress cache/dist` в `.gitignore` (коммиты `b8f491b3`, `a6815579`).
- Английская документация в `docs/guide/`: getting-started, configuration, content (маркеры, `.meta`, алиасы, медиа, SEO, ошибки), deployment (Docker, compose, admin-роуты, кэш, smoke, CI), infrastructure (SSH/SFTP, host keys, lifecycle контейнера, релизы), styling. `docs/styling-guide.md` пересмотрен по текущим `uiu/owo.css` и шаблонам (добавлены `--CARD-HEIGHT`, `--js`/`--css`, актуальные классы, исправлен смысл `--DARK`, убран устаревший редирект `.link`) и удалён после переноса.
- OpenAPI: swag-аннотации на все роуты (`/`, `/{path}`, `/static/{path}`, `/backup`, `POST /cache/clear`, `/robots.txt`, `/sitemap.xml`) с параметрами/статусами/security и моделями `internal/server`; общая информация и `BearerAuth` в `cmd/owo/main.go`. `scripts/generate-openapi.sh` запускает закреплённый `swag v1.16.6` через `go run`, генерирует только JSON и кладёт `docs/public/openapi.json` (Swagger 2.0, без `docs.go`) (`089a277f`).
- Контрактные тесты `internal/server/openapi_contract_test.go`: таблица роутов/методов/параметров/статусов/security и двусторонняя сверка со спекой, валидация Swagger 2.0 (`go-openapi/validate`), проверка схем и набора ключей реальных ответов `?api` и JSON-ошибок, коды `401/405/413/429/204/404` и заголовки `/backup`/`/cache/clear`, `GET/HEAD/405` для `robots.txt`/`sitemap.xml`, реальные ответы `/static/*` и `/backup` 200. Версии `go-openapi/*` закреплены совместимыми с Go 1.24.0 (коммиты `02275680`, `c52b6117`).
- Страница `/api/`: Redoc 3.4.2 (`docs/public/redoc.standalone.js`, MIT, локально, без CDN), компонент `RedocViewer.vue` динамически импортирует ESM-модуль и вызывает `Redoc.init('/owo/openapi.json', { disableTelemetry: true }, ...)`; тема VitePress с `layout: page` без сайдбара (`85860bdb`).
- CI `.github/workflows/docs.yml`: на PR — установка pnpm/Go, генерация спеки, `git diff --exit-code` на актуальность, `go vet`/`go build`/`go test -race` с гейтом 100.0%, подстановка `info.version` из последнего тега `v[0-9]*` (сейчас `2.10.0`, fallback `dev`), `pnpm docs:build`; на push в `master` — upload/deploy Pages с guard `if` и job-правами `pages: write`, `id-token: write` (`5ec2cf3f`, `26f678ab`).
- README сокращён до введения, ссылок на документацию и команд разработки/сборки; ссылка на документацию добавлена в `CLAUDE.md`; backlog-заметки `2026-12-15_swagger-api-docs.md` и `2026-12-15_owo-docs-publishing.md` закрыты (`b59d0743`, `53d953dd`, `eb7c1b3d`).
- Владелец включил Pages → Source: GitHub Actions до merge. После push в `master` Docs workflow зелёный (сборка + деплой), Release workflow зелёный (Docker-джоба пропущена — релиза нет). Опубликованы `https://iwwwanow.github.io/owo/`, `/owo/api/`, `/owo/openapi.json` (HTTP 200, `info.version = 2.10.0`), `/owo/guide/styling.html`.

## Решения и причины

- Генерация только `openapi.json` без Go-пакета: сохраняет гейт 100% покрытия; аннотации размещены на существующих хендлерах, без новых не-тестовых statements.
- `scripts/generate-openapi.sh` через `go run swag@v1.16.6` пишет во временный каталог и переименовывает `swagger.json` → `openapi.json`: swag не умеет задавать имя выходного файла; так в репозиторий не попадают `docs.go` и `swagger.yaml`.
- Redoc v3 standalone — ESM-бандл: подключается динамическим `import()` с `@vite-ignore` по пути с учётом `base`; `disableTelemetry: true` и проверка офлайн в headless Chromium подтвердили отсутствие внешних CDN.
- Документация фиксирует только GET для страницы/статики, при этом в описаниях спеки явно отмечено, что сервер не отклоняет другие методы и что параметр `path` может содержать вложенные сегменты (ограничение Swagger 2.0 path-шаблона).
- Code review ветки (`code-reviewer`) нашёл: хардкод восстановления `backupMaxFiles`/`adminToken` в тесте (исправлено сохранением исходных значений), отсутствие проверок реальных ответов `/backup` 200 и `/static/*` (добавлено), хрупкий `git describe` без фильтра тегов (добавлен `--match 'v[0-9]*'`). Остаточные риски: транзитивные зависимости `go run swag` не пиннятся в `go.sum`; предупреждение Node.js 20 в используемых Actions (как и в `release.yml`).

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/*.sh` — ок.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`.
- `./scripts/generate-openapi.sh` + `git diff --exit-code -- docs/public/openapi.json` — спека детерминирована и актуальна; временное удаление параметра `api` из спеки валит контрактный тест.
- `pnpm docs:build` зелёный; локальная эмуляция версии из тега даёт `info.version = 2.10.0`; headless Chromium с заблокированными внешними хостами рендерит Redoc-страницы тегов `pages`/`admin`/`seo`/`static` и схемы.
- PR #30: Docs workflow зелёный (deploy пропущен на PR). После merge: Docs workflow зелёный на push в `master`, сайт и `/api/` отвечают 200, `openapi.json` с версией `2.10.0`; Release workflow зелёный.

## Подводные камни

- `swag init` по умолчанию пишет `swagger.json` и требует `--parseInternal` для `internal/server`; путь `path` в Swagger 2.0 обязан быть `required: true` (валидатор спеки это проверяет).
- `go get github.com/go-openapi/...@latest` поднимает `go 1.26.0` в `go.mod` и ломает сборку на образе `golang:1.24.6`; использованы версии `validate v0.24.0`, `loads v0.22.0`, `strfmt v0.23.0`, `spec v0.21.0`, директива `go 1.24.0` сохранена.
- CI-подстановка версии обязана идти после `git diff --exit-code` и до `pnpm docs:build`, иначе freshness-проверка всегда красная; checkout с `fetch-depth: 0` и `fetch-tags: true` нужен для тега.
- `docs/public/redoc.standalone.js` — большой (2.5 МБ) vendor-файл, закреплён версией в шапке; при смене домена документации нужно поменять `base` в VitePress и пути в workflow/README.

## Остаток

- Обновить используемые Actions при переходе на Node.js 24 (отдельно, касается и `release.yml`).
- При добавлении нового роута/параметра обновлять таблицу `contractRoutes` в `internal/server/openapi_contract_test.go` и swag-аннотацию (тест упадёт при расхождении).
- Отдельно рассмотреть закрепление `swag` с зависимостями (например, отдельный `tools`-модуль с `go.sum`), если понадобится усилить воспроизводимость генерации.
