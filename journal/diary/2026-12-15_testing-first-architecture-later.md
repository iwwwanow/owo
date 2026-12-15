---
status: open
topics: [testing, ci, architecture, go]
---
# 2026-12-15 — сначала тесты, архитектура позже

## Что сделано

- Ветка `refactor/test-coverage-ci` (от `master`, последний тег `v1.12.1`): исправлена vet-ошибка `internal/renderer.go:76` — удалён debug-вывод `fmt.Printf(file)` (non-constant format string в Go 1.24).
- В `.github/workflows/release.yml`: триггер только `push` в `master`; job `test` (`actions/checkout@v4.3.1`, `actions/setup-go@v5` с `go-version-file: go.mod`, `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, гейт `total = 100.0%` через `go tool cover -func=coverage.out`, выгрузка `coverage.out` через `actions/upload-artifact@v4`); job `release` получил `needs: test` и `if: github.event_name == 'push'`; `docker` остаётся `needs: release`.
- Написаны характеризующие тесты текущего поведения: `internal/transliterate_test.go`, `repository_test.go`, `handler_test.go`, `renderer_test.go`, `controller_test.go`, `utils`-кейсы в `renderer_test.go`, `cmd/main_test.go`; покрытие 100.0% statement по `cmd` и `internal`, `go test -race` зелёный. Для тестопригодности без смены поведения пути `UploadsDir`/`StaticDir`/`CacheDir` и `templatesDir` стали переменными, в `cmd/main.go` добавлены подменяемые `newRenderer`/`getServerPort`/`launchServer`/`rootMux`, в `controller.go` — `filepathRel` для проверки недостижимой ошибки `filepath.Rel`.
- Попытка преждевременного архитектурного переезда откачена: созданные `internal/config/config.go` и `internal/content/{resource,classify,paths,meta,store}.go` удалены вместе с директориями; архитектурных изменений в коде не осталось.
- План `journal/plans/2026-12-15_test-coverage-and-ci.md` обновлён (фазы 1–7 выполнены, остался выпуск версии); в `journal/backlog/2026-12-15_architecture-target-structure.md` добавлен раздел «Решения (2026-12-15)». Коммиты: `5f353dd5` (CI job + vet-fix), `7013aed4` (журнал), поверх — коммит с тестами и CI-гейтом.

## Решения и причины

- Порядок работ: 1) покрыть тестами весь текущий функционал (100% statement по `internal` и `cmd/main.go`); 2) довести тестирование в CI (job `test` уже добавлен; порог 100% coverage и `go build ./...` — после появления тестов); 3) выпустить новую версию с тестами; 4) архитектуру менять в новой ветке, коммиты как breaking change (`!`/`BREAKING CHANGE`), выпуск мажорной версии через semantic-release. Причина: владелец не хочет смешивать тесты и CI с переездом архитектуры, тесты должны сначала зафиксировать текущее поведение. Отклонено вести тесты и переезд одним планом.
- Триггер CI — только push в `master`; `pull_request` не добавляем, владелец разрабатывает один и пушит прямо в `master`; `if` на `release` оставлен.
- Дефолты env подтверждены: `PORT=3000`, `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`; при архитектурном переезде исправить опечатку `PUBLIC_DIR=/var/www/owwo/shared` в Dockerfile; для локального `air` без контейнера нужен `TEMPLATES_DIR=web/templates`.
- Архитектурный рефакторинг не начат и в этой ветке не делается; зафиксирован в backlog.

## Проверки

- `go vet ./...` — проходит.
- `go build ./...` — проходит.
- `go test -race -coverprofile=coverage.out ./...` — зелёный, `cmd` и `internal` — 100.0% statements, `total: (statements) 100.0%`.
- `grep -Rni '\bbeta\b' . --exclude-dir=.git` — совпадений нет.
- Директории `internal/config` и `internal/content` отсутствуют после отката.

## Подводные камни

- Смешивание покрытия тестами с переносом пакетов привело к преждевременному архитектурному рефакторингу; правильный порядок — сначала тесты текущего кода, CI и релиз, затем отдельная ветка с breaking change.
- В `internal/renderer.go` остались debug-выводы `fmt.Println("log on renderer")` и `fmt.Println("convertMDToHTML")` — в этой сессии не трогали.
- В `internal/controller.go` ветка ошибки `filepath.Rel` недостижима через `filepath.Walk`; она оставлена и покрыта через подменяемый `filepathRel`, чтобы не менять поведение и достичь 100% statement.
- `archive/zip` буферизует запись через `bufio.Writer`, поэтому ошибка `zw.Create` в backup проявляется только при переполнении буфера на множестве файлов — кейс покрыт 300 файлами и падающим `ResponseWriter`.

## Остаток

- Влить `refactor/test-coverage-ci` в `master` и запушить, чтобы semantic-release выпустил версию с тестами (фаза 8 плана); затем отдельной веткой — архитектурный рефакторинг как breaking change (мажорный релиз).
- Отдельные задачи `backup-cache-hardening` и `swagger-api-docs` остаются в backlog.
