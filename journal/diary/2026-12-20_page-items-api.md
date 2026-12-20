---
status: done
topics: [api, routes, json, server]
---
# 2026-12-20 — JSON-ручка айтемов страницы

## Что сделано

- Ветка `feat/page-items-api` от свежего `origin/master` после вливания ветки ошибок (`1ce3daa8`). Влита `--no-ff` в `master`, запушена, удалена.
- Контракт согласован владельцем 2026-12-20 и зафиксирован в плане `journal/plans/2026-12-20_errors-and-api.md` docs-коммитом `c1694a33` до кода: `GET /{path}?api`; JSON-объект `page{title,description,cover}`, `resources`, `sections[{label,slug,resources,demoted}]`, `demotedResources`, `hiddenResources`; item-поля `id`, `path`, `title`, `description`, `cover`, `coverIsVideo`, `isDir`, `badge`, `expanded`, `dividerBefore`; ошибки — 404 JSON `{"error":"not found"}`; `?static` важнее `?api`.
- `internal/server/api.go`: явные DTO (`apiPage`, `apiItem`, `apiSection`, `apiPageItems`, `apiError`), маппинг из `site.PageData` (`newPageItemsResponse`/`toAPIItems`) без внутренних полей (`Markdown`, `Html/Css/Js`, `ContentPath`), пустые группы всегда `[]`; `writeJSON` с `Content-Type: application/json; charset=utf-8`; `writeAPINotFound` отдаёт 404 JSON.
- `internal/server/resource.go` и `internal/server/server.go`: при `?api` отсутствующий ресурс и traversal отдают 404 JSON; существующий ресурс отдаёт JSON по `site.PageData`; `.link`-редиректы и `?static` обрабатываются раньше API; зарезервированные `/backup`, `/cache/clear`, `/static/*` не менялись; HTML без `?api` не изменился.
- Тесты `internal/server/api_test.go`: маппинг DTO и точный набор ключей (без утечки внутренних полей), корень/директория/файл, `!`/`#`/`.`/`_`-секции, `hide-items` true/false и невалидный конфиг (warning + defaults), `badge`, `coverIsVideo`, кириллица/транслит, отсутствующий ресурс и `.link` — 404 JSON, traversal — 404 JSON, `?static&api` и `?api&static` отдают сырой файл, `?api` на `.link`/`internal.link` — 302, `/backup?api`/`/cache/clear?api`/`/static/style.css?api` обрабатываются прежними роутами, HTML без API-параметра прежний.
- Документация и smoke: `README.md` (строка таблицы URL, раздел `Page items API` с примером JSON, ошибками, приоритетами и зарезервированными путями), `CLAUDE.md` (пакет `server`), `scripts/smoke-container.sh` (проверки `/?api` 200 + JSON и `/does-not-exist?api` 404 JSON); `journal/backlog/2026-12-15_api-routes.md` дополнен датированным блоком в конец без переписывания старого текста и вопроса `?static` → `/uploads/{path}`.

## Решения и причины

- URL и контракт — рекомендация владельца без изменений; `?api` не резервирует корневое имя `api` в uploads, по аналогии с `?static`.
- Ответ строится поверх `site.Service.ResourcePage`/`site.PageData`, чтобы группировка, порядок и `hide-items` совпадали с HTML; DTO явный, чтобы не утекали внутренние поля и не ломать контракт при изменении модели.
- `json.NewEncoder(w).Encode` с игнорированием ошибки записи (как и у существующих `Write`) — иначе ветка ошибки marshal недостижима для DTO из простых типов и ломает 100% покрытие.

## Проверки

- `go test -race -coverprofile=coverage.out ./internal/server` — 100%; `go vet ./...`, `go build ./...`, полный `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок.

## Остаток

- Финальная проверка и закрытие пункта 7 (шаг 4 фазы плана): полный набор, `docker build`/smoke, итоговый дневник, план `status: done`; breaking `?static` → `/uploads/{path}` остаётся отдельным решением владельца.
