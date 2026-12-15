---
status: open
topics: [architecture, testing, ci, go]
---
# 2026-12-15 — разбор архитектуры owo, целевая структура и план тестов

## Что сделано

- Разобрали текущий код (`cmd/main.go`, `internal/*.go`, ~996 строк) и сверили с community-подходами Go и плейбуком `iwwwanow_architecture`. Вывод: идти по идиомам Go (пакеты, интерфейсы у вызывающего, ручной wiring в `main`), а из плейбука брать принципы границ, надёжности и тестов; TS-дерево профиля `service` (`composition/`, баррели, eslint) в Go не переносить.
- Согласована целевая структура: `cmd/owo/main.go` + `internal/config`, `content`, `site`, `render`, `imagecache`, `server` — зафиксирована в `journal/backlog/2026-12-15_architecture-target-structure.md`. Имена env согласованы: `PUBLIC_DIR`, `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR`, `PORT`.
- Заведены отдельные backlog-заметки: `journal/backlog/2026-12-15_backup-cache-hardening.md` (авторизация и лимиты `/backup` и `/cache/clear`) и `journal/backlog/2026-12-15_swagger-api-docs.md` (OpenAPI отдельным прогоном).
- Создан план `journal/plans/2026-12-15_test-coverage-and-ci.md`: 5 фаз от разблокировки `go test` и CI job `test` до 100% coverage и порога в CI.

## Текущее состояние кода

- Тестов нет: `*_test.go` отсутствуют; `go test ./...` падает на сборке из-за vet-ошибки `internal/renderer.go:76` (`fmt.Printf(file)` — non-constant format string). В CI `.github/workflows/release.yml` только semantic-release → docker, `setup-go` и Go-тестов нет; `package.json` test = `exit 1`.
- Смешаны ответственности: `repository.go` — fs + метаданные + ресайз, `handler.go` — маппинг props + markdown + знает `UploadsDir`, `controller.go` — роуты + fs-пути + backup/cache clear, `renderer.go` парсит шаблоны на каждый запрос (`GetTemplateInstance` с `/var/www/owo/templates/*.tmpl`), хотя `NewRenderer` строит неиспользуемую map с `web/templates/*.html`.
- Пути зашиты константами (`internal/repository.go:26-28`, `/var/www/owo/{uploads,static,cache}`); `PUBLIC_DIR` из README код не читает; Dockerfile задаёт опечатку `PUBLIC_DIR=/var/www/owwo/shared`.
- `/backup` и `/cache/clear` без авторизации; `POST /cache/clear` делает `os.RemoveAll(CacheDir)` без пересоздания; static-роут не защищён от path traversal (в плане — `SafeJoin`).

## Решения и причины

- Go-идиомы vs плейбук: плейбук писался под TS; в Go пакеты сами дают барьер, интерфейсы объявляются у потребителя (совпадает с `uc-04`), wiring в `main` (адаптация `bnd-05`). Церемония `composition`/баррелей/`kebab-case` не нужна.
- Целевая структура сохраняет поведение роутов; авторизация/лимиты и swagger вынесены отдельно, чтобы не смешивать рефакторинг с изменением контракта.
- Полное покрытие = 100% statement по всем пакетам `internal/...` и `cmd/owo`, гейт в CI проверяет `total` из `go tool cover -func`. Только stdlib `testing`/`httptest`/`t.TempDir`, без новых тестовых зависимостей.
- CI: job `test` в `release.yml`, `release` с `needs: test` и только на push, `docker` зависит от `release`; PR-триггер — открытый вопрос.

## Проверки

- `go test ./...` → FAIL `internal` (build failed: vet `internal/renderer.go:76`), `[no test files]` у `cmd`.
- Проверено: последний тег `v1.12.1`, `go.mod` — `go 1.24.0`, Dockerfile — `golang:1.24.6`.
- Заметки и план сохранены через `docs-writer`, после сверки исправлена опечатка в плане; код не менялся.

## Остаток и открытые вопросы

- Открытые вопросы плана: дефолт `TEMPLATES_DIR` (рекомендован `/var/www/owo/templates`; для `air` без контейнера `TEMPLATES_DIR=web/templates`), дефолты `PUBLIC_DIR`/`STATIC_DIR`/`CACHE_DIR` и исправление опечатки в Dockerfile, PR-триггер в CI (рекомендация — `pull_request` + push).
- Начать выполнение плана с фазы 1 (vet fix + CI job `test`), затем фазы 2–5; правки только с полным покрытием.
- Отдельные задачи `backup-cache-hardening` и `swagger-api-docs` не начаты.
