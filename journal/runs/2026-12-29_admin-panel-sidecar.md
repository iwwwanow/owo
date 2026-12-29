---
topics: [admin, sidecar, sftp, frontend, services, run]
status: done
mode: default
started_at: 2026-12-29T22:45:00+03:00
deadline: 2026-12-30T12:40:00+03:00
finished_at: 2026-12-29T23:25:00+03:00
---
# 2026-12-29 — запуск пункта 16: админка как опциональный sidecar

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 16)
Активный план: journal/plans/2026-12-29_admin-panel-sidecar.md

## Полномочия и границы

- Согласовано владельцем 2026-12-29 формой запуска (~22:45 MSK): объём — все 10 шагов плана; режим обычный (не force); оценка оптимистично ~5 ч, ожидаемо 8–9 ч; лимит 14 ч, абсолютный дедлайн `2026-12-30T12:40:00+03:00` (Europe/Moscow).
- Разрешено: запись журнала (run, план, решения/вопросы, дневник, backlog, мастер-план); локальные тесты и проверки в изоляции (`go vet/build/test`, `pnpm install/build`, `pnpm docs:build`, shell syntax checks, генерации в рамках плана); изменение кода, конфигов, тестов и документации в рамках плана; Docker-сборка core и admin (`docker build`), контейнерные smoke `scripts/smoke-container.sh` и `scripts/smoke-admin.sh` (multi-platform/buildx локально — при необходимости); локальные коммиты в ветке `feat/admin-panel`, merge `origin/master` merge-ом (не rebase), финальный merge `--no-ff` в `master` в основном checkout `/home/iwwwanow/Projects/iwwwanow_owo` и `git push origin master` после зелёного полного гейта/CI; дождаться зелёного CI и публикации admin-образа.
- Решения владельца: Q1 — SolidJS + `@opencode/ui` 2.7.0 + Tailwind CSS + Kobalte; Q2 — без собственного входа в пункте 16, доступ снаружи (reverse proxy/VPN/внешняя аутентификация), `ADMIN_TOKEN` только server-to-gateway, заметка `journal/backlog/2026-12-29_admin-access-and-auth-boundary.md`; Q3 — минимальный UI расширений/скриптов поверх существующих `/admin/extensions*` gateway (list/status/config/install/update/catalog), без backup/cache-кнопок и preview скриптов/модулей; Q4 — отдельный `Dockerfile.admin`/`owo-admin`, только опциональный compose/документация, без изменений `install.sh`/`docker-compose.image.yml`/`iwwwanow_infrastructure`, preview — сохранённая публичная страница через `PREVIEW_BASE_URL` без нового контракта/черновика; Q5 — разрешены docker build и контейнерные smoke-проверки.
- Запрещено/исключено: создание вспомогательных инструментов исследования (только разовые команды в `/tmp`), нагрузочные замеры, force push, правка `iwwwanow_infrastructure`/`iwwwanow_uiu`, расширение объёма, новые вопросы владельцу через блокирующее ожидание в цикле.

## Репозитории и ветки

- `/home/iwwwanow/Projects/iwwwanow_owo.worktrees/feat/admin-panel`, ветка `feat/admin-panel`, исходный HEAD `7c30808f`; `origin/master` `796bd84e` (merge пунктов 14 `48478d41` и 15 `c6ed38fb`); основной checkout `/home/iwwwanow/Projects/iwwwanow_owo` на `master` `796bd84e`.
- Соседние worktree `feat/server-modules`, `feat/script-library` не изменяются; `iwwwanow_infrastructure` и `iwwwanow_uiu` не трогаются.
- Исходное состояние: planning-файлы этой сессии (план, заметка по стеку, правка мастер-плана) не закоммичены; реализации пункта 16 ещё нет.

## Шаги плана

1. [ ] Подготовить ветку `feat/admin-panel` (planning-коммит, merge `origin/master`, сверка контрактов 14/15)
2. [ ] Сервис `admin`, конфиг, регистрация фич и клиент `ListFeatures`
3. [ ] SFTP-клиент и безопасный файловый backend
4. [ ] HTTP API админки, прокси gateway и preview URL
5. [ ] SolidJS-фронтенд на `@opencode/ui` (`web/admin`)
6. [ ] `Dockerfile.admin`, compose/прокси пример, `.dockerignore`/`.gitignore`, CI
7. [ ] Smoke-проверки админки и независимости сервисов (`scripts/smoke-admin.sh`)
8. [ ] Документация и журнал
9. [ ] Полный гейт, `code-reviewer`, итоговые записи
10. [ ] Merge в `master`, push, зелёный CI и публикация admin-образа

## Прогресс

- 2026-12-29T22:45+03:00 — запуск согласован; созданы запись запуска и заметка Q2; решения Q2–Q5 внесены в план, planning-файлы закоммичены (`e6c168f5`), `origin/master` влит merge-коммитом `d0b6be4a` с разрешением конфликта мастер-плана (пункты 14/15 влиты, пункт 16 со ссылкой на план).
- 2026-12-29T22:55+03:00 — контракты 14/15 сверены: `gateway.script-library`, `/admin/extensions/catalog`, OpenAPI 3.1; `admin.panel` активирована (`requires core.content`), добавлена `admin.extensions` (`requires gateway.extensions`), обновлены тесты `domain`/`registry`.
- 2026-12-29T23:00+03:00 — реализованы `cmd/admin` (конфиг только env, fail-fast SFTP-файлы, `ListFeatures`/регистратор, best-effort ResolveRoot/CleanupTemps, без коротких Read/WriteTimeout) и `internal/apps/admin` (SFTP-клиент Go SSH/SFTP, собственный резолвер симлинков Lstat/ReadLink, path-валидация, атомарная запись temp+PosixRename, upload/download, симлинки, HTTP API/прокси/static/CSP/same-origin). `go test -race` по `cmd/admin`/`internal/apps/admin`/`domain`/`registry` — 100.0%, `go mod tidy` сохранил `go 1.24.0` (`pkg/sftp v1.13.10`, `x/crypto v0.47.0`).
- 2026-12-29T23:05+03:00 — фронтенд `web/admin` (SolidJS + `@opencode/ui` 2.7.0 + Tailwind/Kobalte/CodeMirror 6): `pnpm --dir web/admin install` и `build` зелёные, `dist/index.html` без inline-скриптов/eval; используются `@opencode/ui/styles` и `@opencode/ui/button`. Далее: `Dockerfile.admin` (multi-stage Node на `$BUILDPLATFORM` + Go cross-build, non-root UID/GID `10001`, без Node в runtime), `docker-compose.admin.yml` (private network, `CORE_LISTEN_ADDR=0.0.0.0:9001` без публикации 9001, только read-only key/known_hosts у admin), `.dockerignore`/`.gitignore`, CI (`test`/`docs` собирают `web/admin`, отдельный `docker-admin` job публикует `ghcr.io/iwwwanow/owo-admin`).
- 2026-12-29T23:10+03:00 — `scripts/smoke-admin.sh` написан и пройден на `owo:latest` + `owo-admin:latest`: health/фичи, security headers, файловые операции/атомарная запись/upload/download, симлинки, отказы traversal/резерва, SFTP+HTTP видимость, preview, extensions proxy с escaped path, остановка admin не ломает core, fail-closed без core/токена/gateway, core-only `admin.panel` active / `admin.extensions` inactive, UID `10001`/нет node/fail-fast. Core image собирается после `git submodule update --init web/static/uiu`; admin image собирается.
- 2026-12-29T23:12+03:00 — документация обновлена (`services.md`, `extensions.md`, `deployment.md`, `configuration.md`, `infrastructure.md`, `content.md`, `README.md`, `CLAUDE.md`), `pnpm docs:build` зелёный. Полный Go гейт (`gofmt`, `git diff --check`, `go vet/build/CGO_ENABLED=0`, `go test -race`, coverage 100.0% после фильтра `*.pb.go`) и `pnpm --dir web/admin install --frozen-lockfile && build` зелёные. Запущено ревью `code-reviewer`; следующий шаг — разобрать замечания, финализировать журнал, merge/push/CI.
- 2026-12-29T23:20+03:00 — `code-reviewer` завершён; blocker по target симлинка (фронтенд теперь отправляет uploads-relative target, backend строит relative-симлинк; добавлен nested-alias smoke), major по дедлайнам upload/download/прокси (продление на каждое чтение/запись через `deadlineReader`/`deadlineResponseWriter`), minor: лимит `ADMIN_MAX_UPLOAD_BYTES`/413, удалён `json_eval`, переименован temp-каталог smoke; CSP `style-src 'unsafe-inline'` оставлен под CodeMirror/`@opencode/ui` (без `unsafe-eval`). Все исправления покрыты тестами.
- 2026-12-29T23:25+03:00 — после исправлений повторный полный гейт зелёный: `go test -race` + `total: 100.0%`, `pnpm --dir web/admin install --frozen-lockfile && build`, `pnpm docs:build`, `docker build -f Dockerfile.admin`, `docker build -t owo .`, `scripts/smoke-admin.sh` и `scripts/smoke-container.sh` пройдены. Журнал: итог `journal/backlog/2026-12-29_admin-panel-sidecar-result.md`, дневник `journal/diary/2026-12-29_admin-panel-sidecar.md`; следующий шаг — коммит ветки, merge в `master` в основном checkout, push и ожидание CI/публикации admin-образа.
- 2026-12-29T23:23+03:00 — ветка `feat/admin-panel` влита `--no-ff` в `master` в основном checkout коммитом `0343b104` и запушена в `origin/master`; CI Release run `52605063909` (Test с `web/admin`, 100.0% coverage, Release, core Docker, admin Docker) и Docs run `52605063716` — success; semantic-release создал тег `v2.19.0`; образ `ghcr.io/iwwwanow/owo-admin` опубликован. Журнал закрыт в `master`; причина остановки — успех.

## Итог

- Результат: `journal/backlog/2026-12-29_admin-panel-sidecar-result.md`; дневник: `journal/diary/2026-12-29_admin-panel-sidecar.md`; план: `journal/plans/2026-12-29_admin-panel-sidecar.md` (`status: done`, 10/10); мастер-план пункт 16 `[x]`.
- Затрачено: ~40 минут активной работы (старт 22:45 MSK, завершение 23:25 MSK, лимит 14 ч до 2026-12-30T12:40+03:00).
