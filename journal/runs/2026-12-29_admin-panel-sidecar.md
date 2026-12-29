---
topics: [admin, sidecar, sftp, frontend, services, run]
status: running
mode: default
started_at: 2026-12-29T22:45:00+03:00
deadline: 2026-12-30T12:40:00+03:00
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

- 2026-12-29T22:45+03:00 — запуск согласован; созданы запись запуска и заметка Q2; следующий шаг — обновить решения в плане, закоммитить planning-файлы и влить `origin/master` в `feat/admin-panel` merge-ом.
