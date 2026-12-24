---
status: done
topics: [static, assets, routes, session]
---
# 2026-12-24 — переименование маршрута /static/ в /assets/

## Что сделано

- Работа в отдельном worktree `/home/iwwwanow/Projects/iwwwanow_owo.worktrees/feat-static-to-assets-route` (репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`), ветка `feat/static-to-assets-route` от `origin/master` `7973b325`; worktree создан, потому что основной checkout был занят параллельным прогоном P4 с грязными изменениями.
- Код: `internal/server/server.go` — префикс диспетчера `static/` → `assets/`; `web/templates/fragments/head.fragment.html.tmpl` — все 8 URL на `/assets/`; `web/static/css/index.css` — импорт `/assets/uiu/owo.css`; `internal/server/static.go` — аннотации `@Router /assets/{path}`, параметр и описание.
- Спецификация: `docs/public/openapi.json` регенерирован только через `./scripts/generate-openapi.sh`.
- Тесты обновлены: `internal/server/static_test.go`, `internal/server/api_test.go`, `internal/server/openapi_contract_test.go`, `cmd/owo/main_test.go`; `scripts/smoke-container.sh` проверяет `/assets/...` и grep импорта.
- Документация репозитория: `CLAUDE.md`, `docs/guide/content.md`, `docs/guide/styling.md` обновлены (в README ссылок на маршрут не было).
- Ревью `code-reviewer` блокеров не нашло; добавлены негативные регрессионные проверки старого `/static/css/index.css` → 404 в `static_test.go` и в smoke-скрипте.
- Коммиты в ветке: `8788112a feat(server): serve application assets at /assets/`, `6e083ecf feat(web): point templates and styles to /assets/`, `bdd7887b feat(api): move static route to /assets/ in spec and tests`, `1c0f2a26 docs: update smoke checks and docs for /assets/`, `0d2e2394 docs(journal): record static-to-assets progress`, `501c2515 test: assert old /static/ route returns 404`.
- Ветка влита merge-ом в свежий `origin/master` (`5aafeff0`) merge-коммитом `62987612` (включает параллельные изменения P4, `scripts/smoke-container.sh` слился чисто), затем в `origin/master` merge-коммитом `611b7b02` и запушена. CI Docs и Release зелёные, Semantic Release создал тег `v2.12.0`.

## Решения и причины

- Переименован только публичный URL; алиас/редирект совместимости не делался.
- `?static`-флаг, `STATIC_DIR`, каталог `web/static/`, Docker-монтирования и подмодуль `web/static/uiu` не менялись.
- Спецификация генерируется только скриптом; документация репозитория обновлена в той же ветке.
- Владелец одобрил force-прогон 2026-12-24 с проверкой uploads только локально (прод-инстансы исключены), локальные коммиты, merge и push.

## Проверки

- Все проверки — после слияния со свежим `origin/master`: `gofmt -l cmd internal` пустой; `go vet ./...`; `go build ./...`; `go test -race -coverprofile=coverage.out ./...` — все пакеты 100.0%, `total: (statements) 100.0%`; `./scripts/generate-openapi.sh`; `docker build -t owo:static-to-assets-route .`; `./scripts/smoke-container.sh owo:static-to-assets-route` пройден (включая сценарии P4 контейнера C и compose persistence).
- Ручной HTTP: `/assets/css/index.css` 200 `text/css`, `/assets/uiu/owo.css` 200 `text/css`, `/assets/favicon/black/favicon.ico` 200, `/assets/css/index.css?api` 200 `text/css`, `/static/css/index.css` 404 `text/html` (страница ошибки в общем layout), `/static/css/index.css?api` 404 JSON `{"error":"not found"}`; отрендеренная страница ссылается только на `/assets/...` и не содержит `/static/`.

## Подводные камни

- Кэшированные открытые страницы со ссылками `/static/...` теряют стили приложения и favicon до перезагрузки; внешние закладки и старые ссылки возвращают 404.
- Риск коллизии uploads на проде не проверялся: если в `PUBLIC_DIR` есть верхнеуровневый `assets`, его содержимое перекрывается static-маршрутом; если есть `static`, он становится доступным и приёмка «старый URL — 404» там не выполняется. В локальном `test/uploads` нет ни того, ни другого, только `.meta/assets`.
- README подмодуля `web/static/uiu` до сих пор упоминает старый URL — вне объёма (отдельный репозиторий).
- По правилу `log-backlog-note`/docs-layout исходная backlog-заметка не дописывалась; результат записан в новой итоговой заметке `journal/backlog/2026-12-24_static-to-assets-route.md`.

## Остаток

- Блокирующей работы нет. План `journal/plans/2026-12-21_static-to-assets-route.md` — статус `done`, пункт 22 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md` закрыт; запись прогона — `journal/runs/2026-12-24_static-to-assets-route.md`.
- Опциональные продолжения: проверить верхнеуровневые каталоги prod-uploads перед деплоем, обновить README `uiu`-подмодуля в его собственном репозитории, решить, нужен ли редирект для старых внешних ссылок.
