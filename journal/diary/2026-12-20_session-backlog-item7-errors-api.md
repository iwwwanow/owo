---
status: done
topics: [errors, api, session]
---
# 2026-12-20 — сессия: пункт 7 мастер-плана (ошибки и API)

## Что сделано

- Пункт 7 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md` закрыт по плану `journal/plans/2026-12-20_errors-and-api.md` (`status: done`, все шаги `[x]`). Ссылка `План: journal/plans/2026-12-20_errors-and-api.md` в пункте 7 мастер-плана на месте, чекбокс `[ ]` мастер-плана не изменён. Каждая подфича — отдельная ветка от свежего `origin/master`, влита `--no-ff` в `master`, запушена, локальная ветка удалена.
- Решения владельца 2026-12-20 до кода API: `GET /{path}?api` (query-параметр, не резервирует корневое имя `api` в uploads); JSON-объект `page{title,description,cover}`, `resources`, `sections[{label,slug,resources,demoted}]`, `demotedResources`, `hiddenResources`; поля айтема `id`, `path`, `title`, `description`, `cover`, `coverIsVideo`, `isDir`, `badge`, `expanded`, `dividerBefore`; ошибки — 404 JSON `{"error":"not found"}`; `?static` важнее `?api`; альтернативы `/api/...`, `Accept: application/json`, `/{path}.json` отклонены. Текст 404/500: короткие английские статусы, путь на 404 экранирован, `err.Error()` в тело не попадает. Решение зафиксировано в плане docs-коммитом `c1694a33 docs(journal): clarify page items API contract` до ветки API.
- `feat/error-pages`: коммит `4498a0d4 feat(server): render HTML error pages`, merge `1ce3daa8`. Шаблон `web/templates/pages/error.page.html.tmpl` (`error_page`) в общем layout, `site.ErrorPageData`, `render.RenderErrorPage`, `renderErrorPage`/`writeHTMLStatus`, `trackingResponseWriter`; отсутствующий ресурс, отсутствующий `.link` и traversal на page-роуте — 404 HTML в layout с экранированным путём; ошибка рендера и panic — 500 HTML без `err.Error()` в теле (детали в `slog`); panic после уже записанного заголовка/тела ответ не дописывает; при сломанном шаблоне ошибки — plain 500 `internal server error`. `/static/*`, `?static`, resize и admin-роуты, ошибки конфига uploads и `empty.link` 200 не менялись. Подробности — `journal/diary/2026-12-20_error-pages.md`.
- `feat/page-items-api`: коммит `6c3bdd5c feat(api): expose page items as JSON`, merge `1982e364`. Явные DTO в `internal/server/api.go` поверх `site.Service.ResourcePage` (группировка, порядок, `.`/`!`/`#`/`_`-секции и `hide-items` совпадают с HTML), пустые группы `[]`, `Content-Type: application/json; charset=utf-8`, 404 JSON для отсутствующего ресурса/traversal; `.link`-редиректы и `?static` раньше API; `/backup`, `/cache/clear`, `/static/*` не менялись; HTML без `?api` прежний. Подробности — `journal/diary/2026-12-20_page-items-api.md`.
- Документация: `README.md` и `CLAUDE.md` описывают 404/500 и `GET /{path}?api` (URL, поля, ошибки, приоритеты, зарезервированные пути); `scripts/smoke-container.sh` проверяет 404 HTML в layout, `/?api` 200 с `resources`/директорией и `/does-not-exist?api` 404 JSON; `journal/backlog/2026-12-15_api-routes.md` дополнен датированным блоком `Обновление 2026-12-20 — API-ручка айтемов страницы` в конец (старый текст и вопрос `?static` → `/uploads/{path}` не переписаны).

## Решения и причины

- 404/500 HTML только на обычном page-роуте; машинные/статические/admin-контракты не ломались.
- API строится поверх единой модели `site.PageData`, но с явным DTO, чтобы не утекали `Markdown`, `Html/Css/Js`, `ContentPath` и внутренние поля.
- `json.NewEncoder(w).Encode` с игнорированием ошибки записи — как и у существующих `Write`; иначе ветка ошибки marshal из простых DTO недостижима и ломает 100% покрытие.
- Breaking `?static` → `/uploads/{path}` не согласован и в пункт 7 не входил; отдельное решение владельца.

## Проверки

- По подфичам: `go test -race -coverprofile=coverage.out ./internal/site ./internal/render ./internal/server` — 100% по пакетам; `go test -race -coverprofile=coverage.out ./internal/server` — 100%; `coverage.out` удалялся.
- Финальный набор на `master`: `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `docker build -t owo .` — успешно; `./scripts/smoke-container.sh owo:latest` — все проверки прошли (tini, host keys, HTTP/static/owo.css, resize, backup, `/cache/clear`, 404 HTML, API, SFTP, отсутствие зомби, рестарты sshd/server, graceful stop, перенос ключей). Сабмодуль `web/static/uiu` инициализирован на `20c9cca50af569e734d4821e794312d839068ff2`, указатель не изменялся.
- CI на `master` (GitHub Actions): `50617871277` (merge `feat/error-pages`, `1ce3daa8`) — success; `50618160745` (merge `feat/page-items-api`, `1982e364`) — success; `50617686152` (docs-коммит контракта `c1694a33`) — success.

## Подводные камни

- Добавление шаблона требует синхронизации `templateFiles` в `internal/render` и `testTemplateFiles` в `internal/server/helpers_test.go`.
- `writeTemplateSet` в тестах пишет пустые файлы для непереопределённых шаблонов, поэтому для проверки 500 HTML в тесте рендер-ошибки ошибка-шаблон переопределяется явно, а для fallback — ломается намеренно.
- `http.ServeMux` сам редиректит `../` в request line (307); traversal в тестах API проверяется через `processRequest`, как и в существующем тесте traversal.
- Дочерние ресурсы `_section` в API сохраняют путь с префиксом `_section/...` (как в `ChildResource` HTML-модели).
- `feat`-коммиты запускают semantic-release/Docker-сборку в CI; теги не переписывались.

## Остаток

- Breaking `?static` → `/uploads/{path}` — отдельное решение владельца (`journal/backlog/2026-12-15_api-routes.md`, вопрос оставлен открытым).
- Пункты мастер-плана 8+ не начаты; пункт 8 (git, header/footer) в этой сессии не трогались. Backlog про оповещение об ошибках конфига uploads (`journal/backlog/2026-12-19_uploads-config-error-notification.md`) остаётся отдельной задачей. `iwwwanow_infrastructure`, `uiu`/сабмодуль и старые dropped-записи не изменялись. Открытых вопросов по пункту 7 нет.
