---
status: done
topics: [services, grpc, gateway, worker, deploy, session]
---
# 2026-12-28 — сессия: переезд сервисов owo (фазы 6–11)

## Что сделано

- Сессия запущена через `start-plan` 2026-12-28 по плану `journal/plans/2026-12-25_services-setup-migration.md` (фазы 6–11): обычный режим (не force), согласован лимит 8 ч (`started 16:05:53+03:00`, deadline `2026-12-29T00:05:53+03:00`), изменение кода/конфигов/тестов/документации, локальные тесты, локальные коммиты в ветке, записи журнала и временные исследовательские инструменты; Docker-стенд отдельно согласован перед фазой 9; push `master` и финальный docs-push отдельно согласованы владельцем после локального merge. Затрачено ~30 минут. Запись запуска: `journal/runs/2026-12-28_services-setup-migration.md` (`status: done`). Итоговый дневник переезда: `journal/diary/2026-12-28_services-setup-migration.md`; подробности по фазам 1–5 ранее — `journal/diary/2026-12-26_services-setup-phase-1-2.md`, `2026-12-26_services-setup-phase-3.md`, `2026-12-26_services-setup-phase-4.md`, `2026-12-28_services-setup-phase-5.md`.
- Репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`; работа шла в ветке `feat/services-setup` от `master` `bbfdf711`; затем ветка влита fast-forward в `master` (`a38906c3`) и запушена в `origin/master`. Финальный HEAD `6ecead37` совпадает с `origin/master`; тег `v2.14.0` создан semantic-release. В рабочем дереве остались только две незакоммиченные пользовательские заметки: `journal/backlog/2026-12-28_internal-app-pkg-structure.md` и `journal/backlog/2026-12-28_spec-first-http-go.md`; они не трогались и в коммиты не входили.
- Фаза 6 (gateway), коммиты `c7ab3369` (код/тесты/OpenAPI) и `319af4bf` (дневник/run): создан `internal/gateway` (HTTP-фасад поверх gRPC core/renderer через `serviceclient`: роутинг, recovery, Bearer-auth, гейтинг фич через core `ListFeatures` без кэша и fail-closed plain 404, выбор ветки `?static`→`?api`→pages до проверки фичи, `/assets` из `STATIC_DIR` без core-пакетов, `http.ServeContent`-адаптер `uploadSeeker` для uploads с Range/HEAD/Last-Modified, маппинг gRPC-ошибок `FailedPrecondition`→404, `AlreadyExists`→429, `OutOfRange`→413, `Internal`→500, backup write deadline 10 минут, SEO-маршруты), `cmd/gateway`; `scripts/generate-openapi.sh` переведён на `./cmd/gateway,./internal/gateway`; `docs/public/openapi.json` изменён только переименованием `definitions` `server.*`→`gateway.*` (пути/методы/параметры/ответы/security без изменений); тесты gateway против in-process стека core+renderer+registry, покрытие 100%.
- Фаза 7 (worker и cmd), коммит `75c6cc65`: `internal/worker` (`Run` по `CACHE_CLEANUP_INTERVAL`, `CleanupOnce`: проверка фичи `worker.cache-cleanup`, пропуск с логом при ошибке/отсутствии/неактивной фиче, `ClearCache`, `FailedPrecondition` как пропуск); `cmd/core`, `cmd/renderer`, `cmd/worker`, `cmd/cli` (`owo` help/version); удалены `cmd/owo`, `internal/server`, `internal/render`, `internal/content`, `internal/imagecache`, `internal/site` и совместимые обёртки; контрактный тест OpenAPI перенесён в `internal/gateway/openapi_contract_test.go`; добавлены проверки алиасов/симлинков в gateway.
- Фаза 8 (конфиги сервисов), коммит `080d7167`: `internal/config` разведён на `LoadCore`, `LoadGateway`, `LoadRenderer`, `LoadWorker` со своими структурами и env-переменными; каждый сервис читает только свои переменные; `FEATURE_LEASE_TTL` читает только core; `OWO_DISABLED_FEATURES` валидируется по своим id; адреса по умолчанию `127.0.0.1:9001/9002`; тесты конфигов 100%.
- Фаза 9 (переходный деплой и dev), коммит `eb4a40b9`: `Dockerfile` собирает `/app/core`, `/app/gateway`, `/app/renderer`, `/app/worker`, `/app/owo` и задаёт loopback-дефолты; `scripts/docker-entrypoint.sh` — супервизор `sshd` + 4 сервисов (перезапуск каждого, graceful stop всех, сохранён sshd-контракт); `scripts/smoke-container.sh` проверяет наличие всех пяти процессов, перезапуск `sshd` и каждого сервиса с восстановлением HTTP, отдельный fail-closed контейнер `gateway` с недоступными core/renderer (404 на `/`, `/assets/css/index.css`, `/backup`), остальные проверки сохранены; dev: `scripts/dev.sh`, `scripts/dev-run.sh`, `.air.toml`, обновлён `docker-compose.yml` (Air); обновлены `README.md`, `CLAUDE.md`, `docs/guide/{configuration,deployment,infrastructure,getting-started}.md`.
- Фаза 10 (полный гейт), коммит `ec51d33c` (дневник/run): код не менялся; проверки зелёные.
- Фаза 11 (журнал/merge/push/CI): журнал/дневник/backlog/мастер-план обновлены коммитом `a38906c3`; fast-forward merge в `master`; push; Release CI run `52304205738` зелёный (Test, Release, Build and Push Docker Image), semantic-release создал тег `v2.14.0`. Docs CI run `52304205559` упал на coverage-гейте без фильтра `*.pb.go` (61.1%); исправлен `.github/workflows/docs.yml` (тот же фильтр, что в `release.yml`), коммит `ed1d523b`, push; Docs run `52305442013` и Release run `52305442162` зелёные. Финальный журнальный коммит `6ecead37` («docs(journal): mark services setup migration complete») запушен; Docs run `52305761098` и Release run `52305761183` зелёные.
- Итог в backlog: `journal/backlog/2026-12-25_worker-service-boundaries.md` (добавлено «Обновление 2026-12-28»). Мастер-план `journal/plans/2026-12-19.master.owo-backlog-implementation.md`: пункт 13 остаётся `[ ]`, отмечено, что переезд сетапа выполнен, пункт открыт до git-интеграции. План переезда: `journal/plans/2026-12-25_services-setup-migration.md` (`status: done`).

## Решения и причины

- Gateway отвечает fail-closed plain 404 при ошибке/неактивной фиче/недоступности core; проверка фичи выбранной ветки (`?static` приоритетнее `?api`) до обработки запроса; `/backup` и `/cache/clear` проверяют фичу до `ADMIN_TOKEN`/метода/авторизации — чтобы не отдавать маршруты и данные недоступной фичи.
- `/assets` обслуживается gateway локально из `STATIC_DIR` с локальной проверкой симлинков, без импорта core-пакетов; uploads/резолв путей остаются в core.
- Uploads отдаются через `http.ServeContent`-адаптер, переоткрывающий gRPC-поток со смещением при seek, чтобы сохранить Range/HEAD/Last-Modified/MIME.
- После переноса контрактного теста в gateway старые `cmd/owo`/`internal/server` и обёртки удалены; оставшиеся пакеты держат 100% покрытие.
- Конфиги разведены по сервисам; `FEATURE_LEASE_TTL` читает только core, остальные берут TTL из ответа регистрации.
- Entrypoint сохраняет переходную модель одиночного контейнера: супервизор `sshd` + `core`/`renderer`/`gateway`/`worker` с перезапуском каждого и graceful stop; модель развёртывания A/D не выбиралась.
- В `docs.yml` добавлен фильтр generated `*.pb.go` в coverage-гейт, как в `release.yml`, иначе Docs CI не мог быть зелёным при 0% у `internal/contracts`.
- Push и Docker-стенд выполнялись только после отдельного явного согласования владельца; force push не использовался.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.
- `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -count=1 -coverprofile=... ./...` + фильтр `*.pb.go` — `total: (statements) 100.0%`; все рукописные пакеты 100.0% (`cmd/*`, `config`, `core`, `core/content`, `core/imagecache`, `core/registry`, `core/site`, `domain`, `gateway`, `renderer`, `serviceclient`, `text`, `worker`).
- `./scripts/generate-proto.sh` — без diff; `./scripts/generate-openapi.sh` — без diff.
- Границы импортов (`go list`): `domain` только stdlib (`path/filepath`, `slices`, `strings`, `time`), без I/O/внешних/сервисных пакетов; `core` не импортирует renderer/gateway/worker; `renderer` и `gateway` не импортируют core-пакеты; `gateway` не читает uploads; `worker` — только domain/grpc status.
- `sh -n scripts/docker-entrypoint.sh scripts/dev.sh scripts/dev-run.sh`, `bash -n scripts/smoke-container.sh` — чисто.
- С согласия владельца: `docker build -t owo .` — образ собран; `./scripts/smoke-container.sh owo:latest` — `container smoke passed` (все процессы, перезапуски `sshd`/`gateway`/`renderer`/`core`/`worker`, восстановление HTTP, fail-closed 404, SFTP, host keys, compose persistence).
- CI на GitHub Actions после push: Release run `52304205738` success (Test/Release/Build and Push Docker Image), тег `v2.14.0`; после фикса `docs.yml` — Docs `52305442013` success, Release `52305442162` success; после финального docs-коммита `6ecead37` — Docs `52305761098` success, Release `52305761183` success. `master` == `origin/master` (`6ecead37`).

## Подводные камни

- У Docs workflow был свой coverage-гейт без фильтра `*.pb.go` (в отличие от `release.yml`), поэтому после появления generated `internal/contracts` Docs CI упал с 61.1%; исправлено отдельным коммитом.
- В фазе 3 `renderer.proto` фактически отсутствовал до фазы 5 — контракт renderer и поля `PageResource` добавлены в фазе 5, чтобы renderer строил прежний SEO без файлового I/O.
- Generated `*.pb.go` не редактировать руками и исключать из coverage-гейта фильтром `\.pb.go:`; `internal/contracts` остаётся 0.0% в отчёте.
- Для неинтерактивного git/push на desktop-hyper может требоваться `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`.
- Пользовательские незакоммиченные заметки `2026-12-28_internal-app-pkg-structure.md` и `2026-12-28_spec-first-http-go.md` не трогались.

## Остаток

- Причина остановки: успех; блокирующих вопросов нет. План переезда `status: done`, запуск `status: done`, `master` запушен, CI зелёный.
- Пункт 13 мастер-плана остаётся открытым до git-интеграции + worker-сканера/SQLite/очереди; также вне плана: серверные модули (14), библиотека скриптов (15), админка (16), модель развёртывания A/D, namespaced-раскладка инстанса, объединение OpenAPI модулей core и gateway.
- Открытые пользовательские заметки на обсуждение после итерации: `journal/backlog/2026-12-28_internal-app-pkg-structure.md`, `journal/backlog/2026-12-28_spec-first-http-go.md`.
- Точка продолжения: пункт 13 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md` — отдельный дочерний план на git-интеграцию и worker-сканер (либо обсуждение заметок `internal-app-pkg-structure` / `spec-first-http-go`).
