---
status: done
topics: [errors, templates, server]
---
# 2026-12-20 — HTML-страницы ошибок

## Что сделано

- Ветка `feat/error-pages` от свежего `origin/master` (`c1694a33`, docs-коммит с зафиксированным контрактом API уже в `master`). Влита `--no-ff` в `master`, запушена, удалена.
- `web/templates/pages/error.page.html.tmpl`: новый шаблон `error_page` в общем layout (head/header/footer), статус, сообщение, экранированный путь и ссылка на `/`, без новых CSS-классов.
- `internal/site/model.go`: тип `ErrorPageData` (Header, Page, StatusCode, StatusText, Message, Path).
- `internal/render/renderer.go`: `error.page.html.tmpl` добавлен в `templateFiles`, метод `RenderErrorPage` через `ExecuteTemplate(&buf, "error_page", page)` с буфером (при ошибке — пустой результат).
- `internal/server/respond.go`: `writeHTMLStatus(w, status, html)` с заданным статусом; `writeHTML` теперь вызывает его с 200.
- `internal/server/errors.go`: `renderErrorPage` формирует `404 Not Found`/`Page not found.` или `500 Internal Server Error`/`Internal server error.`, рендерит шаблон; при ошибке рендера логирует через `slog` и отдаёт plain-text fallback `500 internal server error`.
- `internal/server/resource.go`: отсутствующий ресурс (`page.Resource.Type == ""`) отдаёт 404 HTML; ошибка рендера страницы логируется и отдаёт 500 HTML без `err.Error()` в теле.
- `internal/server/server.go`: traversal на page-роуте отдаёт 404 HTML (`?static` traversal остаётся plain 404); `trackingResponseWriter` и panic recovery отдают 500 HTML через `renderErrorPage`, не дописывают ответ, если заголовок или тело уже отправлены.
- `/static/*`, `?static`, resize и admin-роуты не менялись; ошибки конфига uploads по-прежнему warning + defaults; пустой `empty.link` остаётся 200, отсутствующий `.link` — 404 HTML.
- Тесты: `internal/render/renderer_test.go` (`RenderErrorPage` с layout/экранированием, ошибка выполнения); `internal/server/server_test.go` (404 отсутствующего ресурса/`.link`/traversal в layout, экранирование пути, 500 при ошибке рендера без текста ошибки, 500 panic в HTML, panic после уже записанного заголовка/тела без дозаписи, plain fallback при сломанном шаблоне ошибки, plain 404 у `?static` traversal); синхронизирован `testTemplateFiles` в `internal/server/helpers_test.go`.
- Документация и smoke: `README.md` (раздел URL/ошибки), `CLAUDE.md` (пакет `server`), `scripts/smoke-container.sh` (проверка 404 и HTML layout на несуществующем пути).

## Решения и причины

- Текст ошибок согласован владельцем 2026-12-20: короткие английские статусы, путь на 404 экранирован, `err.Error()` в тело не попадает.
- Fallback при сломанном шаблоне ошибки — plain 500 `internal server error`; частично записанный ответ при panic не дописывается.

## Проверки

- `go test -race -coverprofile=coverage.out ./internal/site ./internal/render ./internal/server` — 100% по каждому пакету.
- `go vet ./...`, `go build ./...`, полный `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок.

## Остаток

- API-ручка (`feat/page-items-api`) по согласованному контракту: `GET /{path}?api`, JSON-объект с `page`, `resources`, `sections`, `demotedResources`, `hiddenResources`, 404 JSON, `?static` важнее `?api`.
