---
status: done
topics: [architecture, go, refactor]
---
# 2026-12-15 — Целевая структура owo

Согласована целевая структура owo: `cmd/owo/main.go` собирает конфиг, конструкторы и `http.Server` с таймаутами и graceful shutdown, а внутри `internal/` выделяются `config` (единственное чтение env `PUBLIC_DIR`, `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR`, `PORT` и валидация), `content` (модель `Resource`/`Kind`/`Meta`/`Static`, файловый `Store`, классификация, `.meta`, транслитерация и безопасный резолв путей), `site` (чистая сборка страницы через порт `Reader`), `render` (однократный парсинг шаблонов и markdown→HTML), `imagecache` (ресайз, дисковый кэш, семафор, `Clear`) и `server` (роутинг, хендлеры, Content-Type, backup, cache/clear, маппинг 404/500, slog). Зависимости идут только внутрь: `server` → `site`, `render`, `imagecache`, `content`; `render` → `site`; `site` → `content` только типами через свой порт `Reader`; интерфейсы объявляются у вызывающего, конкретные типы связываются в `main`.

```
cmd/owo/main.go
internal/config/config.go
internal/content/{resource,classify,paths,meta,store}.go
internal/site/{model,service}.go
internal/render/{markdown,renderer}.go
internal/imagecache/cache.go
internal/server/{server,resource,static,backup,cache,respond}.go
```

Поведение роутов при переносе не меняется; авторизация и лимиты `/backup` и `/cache/clear` — отдельная задача (`journal/backlog/2026-12-15_backup-cache-hardening.md`), Swagger/OpenAPI — тоже отдельная (`journal/backlog/2026-12-15_swagger-api-docs.md`).

## Решения (2026-12-15)

- Порядок работ: сначала покрыть тестами текущий функционал на 100%, затем включить CI-гейт и выпустить новую версию с тестами, и только после этого делать смену архитектуры в новой ветке. В ветке тестов и CI архитектурный переезд не начинается.
- Архитектурный рефакторинг коммитится как breaking change (Conventional Commits с `!`/`BREAKING CHANGE`) и выпускается мажорной версией через semantic-release; в `master` попадает отдельной веткой после релиза с тестами.
- Дефолты env подтверждены: `PORT=3000`, `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`. Опечатка `PUBLIC_DIR=/var/www/owwo/shared` в Dockerfile исправляется при переезде; для `air` без контейнера нужен `TEMPLATES_DIR=web/templates`.
- Связанный план тестов и CI: `journal/plans/2026-12-15_test-coverage-and-ci.md`.

## Реализация (2026-12-15)

- Выполнен план `journal/plans/2026-12-15_architecture-target-structure.md` (шаги 1–10) в ветке `refactor/architecture-target-structure` от `master` (`v1.12.2`): пакеты `config`, `content`, `site`, `render`, `imagecache`, `server` и entrypoint `cmd/owo/main.go`; старые `internal/*.go` и `cmd/main.go` удалены, Dockerfile/air/compose/README/CLAUDE обновлены под env.
- Все пакеты и `cmd/owo` покрыты тестами на 100% statement; `go vet ./...`, `go build ./...` и `go test -race -count=1 -coverprofile=coverage.out ./...` зелёные. HTTP-контракт валидных роутов сохранён; `..`/абсолютные пути теперь отклоняются через safe-resolve/`SafeJoin` (404).
- Ветка влита fast-forward в `master` (`23388525..e0fc214a`) и запушена; GitHub Actions run `49616724928` прошёл все job (`Test`, `Release`, `Build and Push Docker Image`), semantic-release выпустил `v2.0.0` (`tag`/release на `e0fc214a`), образ `ghcr.io/iwwwanow/owo:2.0.0` и `:latest` запушены (digest `sha256:917372e97cc411296654f35757bf1722dee223a1494af0a0e80c3b89a41ef67f`). Локальный smoke прод-образа из GHCR пройден; подробности — `journal/diary/2026-12-15_release-v2-0-0.md`.
