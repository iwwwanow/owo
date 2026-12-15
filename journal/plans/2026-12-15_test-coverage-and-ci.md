---
status: open
topics: [testing, ci, go, release]
---
# 2026-12-15 — Тестовое покрытие и CI-гейт для owo

## Порядок работ

1. [x] Разблокировать Go-тесты: исправить vet-ошибку в рендерере — `go vet ./... && go test ./...`; приёмка: пакеты собираются, vet проходит.
2. [x] Покрыть тестами транслитерацию, пути, классификацию, `.meta`, ссылки и ресайз текущего кода — `go test -race -coverprofile=coverage.out ./internal`; приёмка: характеризующие кейсы, поведение совпадает с текущим.
3. [x] Покрыть тестами сборку props, markdown и рендер страниц на реальных шаблонах — `go test ./internal`; приёмка: HTML и props совпадают с текущим поведением.
4. [x] Покрыть тестами все роуты, static, редиректы, `/backup`, `/cache/clear` и `cmd/main.go` через httptest — `go test ./...`; приёмка: контракт роутов прежний.
5. [x] Добавить в CI job `test` (vet, тесты с race, coverage) перед `release` и `docker` — push в `master`; приёмка: падение теста останавливает release и docker.
6. [x] Закрыть оставшиеся непокрытые строки тестами и включить `go build ./...` в job `test` — `go test -race -coverprofile=coverage.out ./...`; приёмка: `total: (statements) 100.0%`.
7. [x] Включить порог 100% coverage в CI-гейт — `go tool cover -func=coverage.out`; приёмка: гейт краснеет при <100%, зелёный на `master`.
8. [ ] Выпустить новую версию с тестами — merge в `master`, semantic-release; приёмка: тег и docker-образ выходят только после зелёного `test`.

## Цель и приёмка

К моменту завершения плана каждый пакет `internal` и `cmd/main.go` покрыт тестами на 100% statement, `go vet ./...` и `go test -race -coverprofile=coverage.out ./...` зелёные, CI не допускает релиз и docker-сборку при падении тестов или покрытии ниже 100%, а новая версия с тестами выпущена. Поведение существующих роутов не меняется: `GET /{path}`, `?static` с ресайзом и без, `/static/*`, `GET /backup`, `POST /cache/clear` отвечают как сейчас.

Архитектурный рефакторинг в этот план не входит: он делается после релиза в отдельной ветке как breaking change для мажорного релиза — см. `journal/backlog/2026-12-15_architecture-target-structure.md`.

## Контекст и ограничения

- **Статус:** согласовано — порядок работ (сначала тесты текущего функционала, затем CI-гейт и релиз, архитектура отдельно), 100% statement, CI job `test` в `release.yml`, триггер только push в `master` без `pull_request`, `if` на `release`. Дефолты env подтверждены и записаны в `journal/backlog/2026-12-15_architecture-target-structure.md`.
- Репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`; работа идёт в ветке `refactor/test-coverage-ci` от `master`, последний тег `v1.12.1`. Vet-fix в `internal/renderer.go` и job `test` закоммичены (`5f353dd5`), журнальные файлы — `7013aed4`; попытка переезда в `internal/config` и `internal/content` откатана.
- Тесты добавлены: `internal/*_test.go` и `cmd/main_test.go` покрывают 100% statement; временные фикстуры создаются в `t.TempDir()`, тесты не опираются на `test/uploads`. Для тестопригодности без смены поведения: `UploadsDir`/`StaticDir`/`CacheDir` и `templatesDir` стали переменными с прежними значениями, в `cmd/main.go` добавлены подменяемые `newRenderer`/`getServerPort`/`launchServer`/`rootMux`, в `controller.go` — `filepathRel` для проверки недостижимой ошибки `filepath.Rel`; `package.json` test = `exit 1`.
- CI `.github/workflows/release.yml`: триггер push в `master`; job `test` (checkout, `actions/setup-go@v5` с `go-version-file: go.mod`, `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, проверка `total` из `go tool cover -func=coverage.out` на `100.0%`, выгрузка `coverage.out` артефактом), `release` получил `needs: test` и `if: github.event_name == 'push'`, `docker` зависит от `release`. Dockerfile собирает `./cmd/main.go` на `golang:1.24.6`, `go.mod` — `go 1.24.0`.
- Текущие пути зашиты константами в `internal/repository.go:26-28` (`/var/www/owo/uploads`, `/var/www/owo/static`, `/var/www/owo/cache`); `renderer.go` использует `web/templates/*.html`, а `utils.go` — жёсткий список `/var/www/owo/templates/*.tmpl`; `README.md` уже документирует `PUBLIC_DIR`, но код его не читает; Dockerfile задаёт опечатку `PUBLIC_DIR=/var/www/owwo/shared`.
- `docker-compose.yml` монтирует `./test/uploads`, `./web/static`, `./web/templates` в `/var/www/owo/{uploads,static,templates}`, Dockerfile копирует `web/static` и `web/templates` в те же `/var/www/owo/*`.
- Существующие `test/uploads` — демо-контент, тесты на него не опираются: фикстуры кладутся в `testdata` пакета или создаются в `t.TempDir()`.
- Вне области: архитектурный рефакторинг (`journal/backlog/2026-12-15_architecture-target-structure.md`), авторизация и лимиты `/backup` и `/cache/clear` (`journal/backlog/2026-12-15_backup-cache-hardening.md`), Swagger/OpenAPI (`journal/backlog/2026-12-15_swagger-api-docs.md`); их поведение в этом плане не меняется.

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| Сначала покрыть тестами текущий функционал на текущей архитектуре, без переноса пакетов | Тесты фиксируют текущее поведение и дают зелёную базу для CI и релиза; смешивание с переездом уже привело к преждевременному старту архитектурных работ | Сначала отрефакторить, потом покрыть тестами; вести тесты и переезд одним планом |
| Архитектурный рефакторинг — отдельная ветка после релиза, коммиты breaking change, мажорный релиз | Явное решение владельца: не смешивать смену структуры с тестами и CI; `!`/`BREAKING CHANGE` даёт semantic-release мажорную версию | Переезд в этой же ветке; минорный релиз с поломкой структуры |
| Полное покрытие = 100% statement по всем пакетам `internal/...` и `cmd/main.go`, гейт в CI проверяет `total` из `go tool cover -func` | Явное требование владельца; statement — стандартная метрика `go test -coverprofile` | Порог 80–95%; отчёт покрытия без падения CI |
| Только стандартная библиотека `testing`, `httptest`, `t.TempDir`, `testdata`; новых тестовых зависимостей не добавляем | Проект маленький, зависимостей в `go.mod` мало; stdlib закрывает фейки, HTTP и временные файлы | testify/gomock/testify-suite |
| В CI job `test` в существующем `release.yml`; триггер только push в `master`; `release` с `needs: test` и `if: github.event_name == 'push'`; `docker` зависит от `release` | Один файл воркфлоу, тесты физически не дают запустить semantic-release и docker build при падении; владелец пушит прямо в `master` | Отдельный workflow без связи с release; PR-триггер |
| Поведение `/backup` и `/cache/clear` и прочих роутов не меняется | Тесты и CI не должны смешивать контракт с безопасностью; для этого заведены отдельные задачи | Авторизация/лимиты/swagger в этом же плане |

## Фазы

### 1. Разблокировать тесты (сделано)

- Убрать non-constant format string в `internal/renderer.go:76`; `go vet ./...` и `go test ./...` проходят (`[no test files]`).
- В `.github/workflows/release.yml`: job `test` запускается на push в `master`, `release` ждёт `test`; порог покрытия включается после появления тестов.
- Проверка/приёмка: локально `go vet ./...` и `go test ./...` зелёные; на push job `test` предшествует `release`, при падении `release` и `docker` не стартуют.
- Откат: revert коммита фазы.

### 2. Тесты текущего функционала

- Транслитерация и пути: табличные кейсы (кириллица, латиница, кавычки, спецсимволы URL), `ResolveTransliteratedPath` на `t.TempDir()`.
- Классификация: все расширения из `getFileType` и директория; `.meta` со всеми файлами и без; cover-файлы в разном регистре и форматах; `.link` и `.meta/index.link` с наследованием cover; missing-путь.
- Ресайз и кэш: без размеров возвращается оригинал, `width`/`height` создают кэш по пути `{W}x{H}/...`, повторный вызов берёт из кэша, `.gif` не ресайзится; ошибка открытия картинки.
- Сборка props и markdown: карточки, секции `_name`, скрытые `.`/`_`, markdown-контент в тип `html`, ссылки, `hostName`; табличные markdown-кейсы; рендер полной страницы на реальных шаблонах и golden-подстроках ключевых блоков/экранирования.
- HTTP-контракт через `httptest`: `GET /{path}`, `?static` с ресайзом и без, `/static/*`, редиректы `.meta/index.link` (внутренний) и `.link` (внутренний/внешний), `GET /backup` (архив содержит файлы), `POST /cache/clear` (204 и ошибка), content-type, 404/500, `recoveryMiddleware`.
- `cmd/main.go`: получение порта, wiring, обработка ошибок без реального listen; при необходимости минимальная тестопригодность (`run(getenv, args)` или аналог) без смены архитектуры.
- Проверка/приёмка: `go test -race -coverprofile=coverage.out ./...` — 100% statement по всем пакетам; `go build ./...`; поведение роутов не изменилось.
- Откат: revert коммитов тестов/минимальных правок тестопригодности; рабочее состояние на `master` сохраняется.

### 3. CI-гейт покрытия и сборки

- В job `test` добавить `go build ./...` и проверку: `awk '/^total:/ { if ($NF != "100.0%") exit 1 }'` по `go tool cover -func=coverage.out` (или эквивалент); без `100.0%` job падает.
- Проверка/приёмка: `go test -race -coverprofile=coverage.out ./...` даёт `total: (statements) 100.0%`; на push в `master` job `test` зелёный; на временном коммите с удалённым тестом job краснеет и блокирует `release`/`docker`.
- Откат: revert порога (сначала правка тестов, не откат фазы 2); при провале всей серии — вернуться к последнему зелёному тегу `v1.12.1` через revert коммитов/merge.

### 4. Релиз с тестами

- После зелёных фаз 2–3 влить ветку в `master`; semantic-release публикует новую версию, `docker` собирает образ только после успешного `test` и `release`.
- Проверка/приёмка: новый тег и образ соответствуют коммиту с тестами; dev- и prod-запуск (air, docker-compose) отдают страницы и статику.
- Откат: откат merge-коммита в `master` или revert релизных изменений; тег не переписывать без явного согласия владельца.

### 5. Отложено: архитектурный рефакторинг

- Делается в новой ветке после релиза с тестами, коммиты breaking change с выпуском мажорной версии; целевая структура, имена env и подтверждённые дефолты — в `journal/backlog/2026-12-15_architecture-target-structure.md`.

## Риски и открытые вопросы

- Решено владельцем: дефолты env `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`, `PORT=3000` (при переезде исправить опечатку `PUBLIC_DIR` в Dockerfile; для локального `air` без контейнера нужен `TEMPLATES_DIR=web/templates`); PR-триггер не добавляется.
- 100% coverage может потребовать минимальной тестопригодности (например, `run(getenv, args)` в `main`, вынос пути шаблонов из константы) — это допустимо без смены архитектуры; если какая-то ветка окажется недостижимой, не исключать её молча, а зафиксировать в плане/тесте.
- Обновление dev/prod-конфигов и документации под новые env относится к отложенному архитектурному этапу; в этом плане меняется только CI и тесты.
