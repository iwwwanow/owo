---
status: done
topics: [docs, openapi, api]
---
# 2026-12-15 — Swagger/OpenAPI для owo

Добавить Swagger/OpenAPI-описание API owo отдельным прогоном, не в рефакторинге архитектуры. Описание роутов уже ведётся в `journal/backlog/2026-12-15_api-routes.md`, а решение по OpenAPI отложено в `journal/backlog/2026-12-15_owo-docs-publishing.md` до выбора способа публикации документации. В отдельной задаче выбрать способ описания (аннотации swaggo/swag в Go или отдельный `openapi.yaml`) и способ публикации (эндпоинт сервера или статика на хосте), и учесть служебные роуты из `journal/backlog/2026-12-15_backup-cache-hardening.md`.

Обновление 2026-12-21: решение принято — swag-аннотации в Go → `openapi.json` (без генерации Go-пакета), API-референс на Redoc в VitePress, публикация на GitHub Pages; версия спеки берётся из релизного тега, префикс `/v1` к роутам не добавляется. План: `journal/plans/2026-12-21_documentation.md` (пункт 11 мастер-плана).

Обновление 2026-12-21: задача закрыта по плану `journal/plans/2026-12-21_documentation.md` (ветка `feat/documentation`, дневник `journal/diary/2026-12-21_documentation.md`). HTTP-роуты и параметры описаны swag-аннотациями; `scripts/generate-openapi.sh` с закреплённым `swag v1.16.6` генерирует только `docs/public/openapi.json` (Swagger 2.0, без `docs.go`); контракт проверяют `internal/server/openapi_contract_test.go` (таблица роутов/параметров/статусов/security, валидация схем `?api` и ошибок на реальных ответах, коды `/backup`/`/cache/clear`), Go coverage остаётся 100.0%. В CI `.github/workflows/docs.yml` сверяет актуальность спеки и подставляет `info.version` из последнего релизного тега перед сборкой доков; ручного версионирования нет.
