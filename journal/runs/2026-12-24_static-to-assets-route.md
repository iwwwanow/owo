---
topics: [static, assets, routes, run]
status: done
mode: force
started_at: 2026-12-24T19:55:00+03:00
deadline: 2026-12-24T21:25:00+03:00
finished_at: 2026-12-24T20:09:00+03:00
---
# 2026-12-24 — запуск: переименование `/static/` в `/assets/`

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 22)
Активный план: journal/plans/2026-12-21_static-to-assets-route.md

## Полномочия и границы

- Согласовано владельцем 2026-12-24: все 8 пунктов плана, режим force, оценка 45 мин, лимит 90 мин (Europe/Moscow, дедлайн 2026-12-24T21:25:00+03:00).
- Разрешено: записи в журнал (runs, план, backlog-заметка, дневник), локальные тесты в изолированном worktree (gofmt, vet, build, `go test -race`, `generate-openapi.sh`, `docker build` и smoke-контейнер), правки кода и документации в объёме плана, локальные коммиты в ветке задачи, merge в `master` и push после зелёных проверок.
- Запрещено/исключено: новые исследовательские инструменты, отдельный стенд вне smoke-контейнера, нагрузочные прогоны, прод-доступ (проверка коллизий uploads только локально), force push, правки сабмодуля `web/static/uiu` и несвязанных файлов.

## Репозитории и ветки

- `/home/iwwwanow/Projects/iwwwanow_owo` (основное дерево занято параллельным запуском P4: ветка `feat/p4-ssh-config`, незакоммиченные правки, включая `scripts/smoke-container.sh`).
- `worktree`: `/home/iwwwanow/Projects/iwwwanow_owo.worktrees/feat-static-to-assets-route`, ветка `feat/static-to-assets-route` от `origin/master` `7973b325`.
- `web/static/uiu` инициализирован на `20c9cca50af569e734d4821e794312d839068ff2`.

## Шаги плана

1. [x] Дождаться влития `feat/documentation` и создать ветку от свежего `origin/master` — предусловие выполнено, ветка создана в отдельном worktree.
2. [x] Переключить маршрутизацию статики на `/assets/`
3. [x] Обновить ссылки в шаблонах и стилях
4. [x] Обновить аннотации, спецификацию и тесты
5. [x] Обновить smoke и документацию
6. [x] Локальные проверки и ручной smoke
7. [x] Ревью диффа
8. [x] Merge в `master`, push, CI и итоговые записи

## Прогресс

- 2026-12-24T19:55+03:00 — запуск согласован, worktree и ветка созданы от `origin/master` `7973b325`, подмодуль инициализирован. Обнаружен параллельный запуск P4 в основном дереве (меняет `scripts/smoke-container.sh`); наш worktree изолирован, его файлы не трогаем.
- 2026-12-24T19:57+03:00 — фазы 1–4 выполнены четырьмя коммитами в ветке `feat/static-to-assets-route`: маршрут `/assets/`, шаблоны и CSS, аннотации + перегенерированная `docs/public/openapi.json`, тесты, smoke-скрипт и документация. `/static/` в кодовой части и документации не осталось (только внутренние пути `web/static/...` и `STATIC_DIR`).
- 2026-12-24T19:58+03:00 — проверки зелёные: `gofmt -l cmd internal` пусто, `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — все пакеты 100.0%, `total: (statements) 100.0%`; `docker build -t owo:static-to-assets-route .` и `./scripts/smoke-container.sh owo:static-to-assets-route` прошли. Ручные проверки: `/assets/css/index.css` 200 `text/css`, `/assets/uiu/owo.css` 200 `text/css`, `/assets/favicon/black/favicon.ico` 200, `/assets/css/index.css?api` 200 `text/css`, `/static/css/index.css` 404 `text/html` (страница ошибки в layout), `/static/css/index.css?api` 404 JSON `{"error":"not found"}`; рендер страницы содержит только `/assets/...`, `/static/` — 0. Локально в `test/uploads` каталогов `assets`/`static` на верхнем уровне нет (есть только `.meta/assets`).
- 2026-12-24T20:00+03:00 — ревью `code-reviewer` завершено: блокеров нет. Учтено: добавлены регрессионные проверки 404 старого префикса в `static_test.go` и `smoke-container.sh`; проверка прод-uploads исключена владельцем (только локально), риск зафиксирован в итогах; старый URL в README сабмодуля `uiu` — вне scope.
- 2026-12-24T20:01+03:00 — `origin/master` ушёл вперёд из-за параллельного P4 (`5aafeff0`); влит в ветку merge-коммитом `62987612` без конфликтов (`scripts/smoke-container.sh` авто-объединён). После merge повторно зелёные: gofmt/vet/build, `go test -race` 100.0%, `docker build` и `./scripts/smoke-container.sh` (включая сценарии P4 container C и compose persistence).
- 2026-12-24T20:02+03:00 — ветка влита в `master` merge-коммитом `611b7b02` (без переписывания истории) и запушена в `origin/master`. CI на `611b7b02`: Docs и Release зелёные, Semantic Release создал тег `v2.12.0`.
- 2026-12-24T20:08+03:00 — итоговые записи (новая backlog-заметка `journal/backlog/2026-12-24_static-to-assets-route.md`, дневник `journal/diary/2026-12-24_static-to-assets-route.md`, `status: done` плана, пункт 22 мастер-плана и закрытие запуска) оформлены отдельным docs-коммитом на `master` и запушены.

## Итог и причина остановки

- Задача выполнена полностью; ограничение: проверка коллизий uploads на прод-инстансах исключена владельцем (проверено только локально, верхнеуровневых `assets`/`static` нет), риск зафиксирован в итоговой заметке и дневнике.
- Итоговая backlog-заметка: `journal/backlog/2026-12-24_static-to-assets-route.md`.
- Дневник: `journal/diary/2026-12-24_static-to-assets-route.md`.
- Точка продолжения: открытых обязательных пунктов нет; опционально — проверка прод-uploads перед деплоем, обновление README сабмодуля `uiu` в его репозитории, решение о редиректе для старых внешних ссылок.
