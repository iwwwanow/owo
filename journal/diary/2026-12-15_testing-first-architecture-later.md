---
status: open
topics: [testing, ci, architecture, go]
---
# 2026-12-15 — сначала тесты, архитектура позже

## Что сделано

- Ветка `refactor/test-coverage-ci` (от `master`, последний тег `v1.12.1`): исправлена vet-ошибка `internal/renderer.go:76` — удалён debug-вывод `fmt.Printf(file)` (non-constant format string в Go 1.24); `internal/renderer.go` — незакоммиченное изменение.
- В `.github/workflows/release.yml`: триггер только `push` в `master`; добавлен job `test` (`actions/checkout@v4.3.1`, `actions/setup-go@v5` с `go-version-file: go.mod`, `go vet ./...`, `go test -race -coverprofile=coverage.out ./...`, выгрузка `coverage.out` через `actions/upload-artifact@v4` с `if-no-files-found: ignore`); job `release` получил `needs: test` и `if: github.event_name == 'push'`; `docker` остаётся `needs: release`. Файл — незакоммиченное изменение.
- Попытка преждевременного архитектурного переезда откачена: созданные `internal/config/config.go` и `internal/content/{resource,classify,paths,meta,store}.go` удалены вместе с директориями; архитектурных изменений в коде не осталось.
- План `journal/plans/2026-12-15_test-coverage-and-ci.md` переписан под новый порядок работ; в `journal/backlog/2026-12-15_architecture-target-structure.md` добавлен раздел «Решения (2026-12-15)». Подробности — в плане и backlog; контекст разбора — `journal/diary/2026-12-15_architecture-review-and-test-plan.md`. Коммитов не делали.

## Решения и причины

- Порядок работ: 1) покрыть тестами весь текущий функционал (100% statement по `internal` и `cmd/main.go`); 2) довести тестирование в CI (job `test` уже добавлен; порог 100% coverage и `go build ./...` — после появления тестов); 3) выпустить новую версию с тестами; 4) архитектуру менять в новой ветке, коммиты как breaking change (`!`/`BREAKING CHANGE`), выпуск мажорной версии через semantic-release. Причина: владелец не хочет смешивать тесты и CI с переездом архитектуры, тесты должны сначала зафиксировать текущее поведение. Отклонено вести тесты и переезд одним планом.
- Триггер CI — только push в `master`; `pull_request` не добавляем, владелец разрабатывает один и пушит прямо в `master`; `if` на `release` оставлен.
- Дефолты env подтверждены: `PORT=3000`, `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`; при архитектурном переезде исправить опечатку `PUBLIC_DIR=/var/www/owwo/shared` в Dockerfile; для локального `air` без контейнера нужен `TEMPLATES_DIR=web/templates`.
- Архитектурный рефакторинг не начат и в этой ветке не делается; зафиксирован в backlog.

## Проверки

- `go vet ./...` — проходит.
- `go test ./...` — проходит; у `github.com/iwwwanow/owo/cmd` и `github.com/iwwwanow/owo/internal` выводится `[no test files]`.
- `grep -Rni '\bbeta\b' . --exclude-dir=.git` — совпадений нет.
- Директории `internal/config` и `internal/content` отсутствуют после отката.

## Подводные камни

- Смешивание покрытия тестами с переносом пакетов привело к преждевременному архитектурному рефакторингу; правильный порядок — сначала тесты текущего кода, CI и релиз, затем отдельная ветка с breaking change.
- В `internal/renderer.go` остались debug-выводы `fmt.Println("log on renderer")` и `fmt.Println("convertMDToHTML")` — в этой сессии не трогали.
- Правки в коде и CI в ветке пока не закоммичены; журнальные файлы в `journal/` untracked/изменены и не закоммичены.

## Остаток

- Покрыть тестами текущий функционал `internal` и `cmd/main.go` до 100% statement: транслитерация/пути, классификация, `.meta`, ссылки, ресайз/кэш, сборка props/markdown/рендер, HTTP-роуты через httptest, `/backup`, `/cache/clear`, `cmd/main.go`; при необходимости — минимальная тестопригодность без смены архитектуры.
- Добавить в job `test` `go build ./...` и порог 100% coverage по `go tool cover -func=coverage.out`.
- Выпустить новую версию с тестами; затем отдельной веткой — архитектурный рефакторинг как breaking change (мажорный релиз).
- Отдельные задачи `backup-cache-hardening` и `swagger-api-docs` остаются в backlog.
