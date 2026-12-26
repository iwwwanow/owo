---
status: done
topics: [services, domain, refactor, diary]
---
# 2026-12-26 — переезд сервисов owo: фазы 1–2

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`, создана от локального `master` (HEAD `08e375d8`). В ветку входит локальный docs-коммит `bbfdf711` «docs(journal): add services setup migration plan» (план `journal/plans/2026-12-25_services-setup-migration.md` и ссылка в пункте 13 мастер-плана). `git fetch origin`: `origin/master` остался `4bf4fc84`, `master` является предком HEAD. Merge/push не выполнялись.
- План переезда: `journal/plans/2026-12-25_services-setup-migration.md`. Сделаны только фазы 1–2.
- Коммит фазы 2: `d8f0c977` `refactor(domain): extract shared content models and text helpers`. Предыдущий коммит: `bbfdf711` docs(journal): add services setup migration plan.
- Создан `internal/domain`: `Resource`, `Kind` и константы `KindImage`/`KindVideo`/`KindText`/`KindDir`/`KindOther`, `Meta`, `Static`, `Extension` (пути статики), `PageExtension` (Markdown/HTML-расширения); `Classify(filename string, isDir bool) Kind` без `os.FileInfo`; `IsVideoExt`; имена мета/конфиг-файлов (`MetaDirName`, `PreviewMaxLength`, `Static*Name`, `ConfigFileJSON/YAML/YML`), `ConfigFileNames`, `IsConfigFile`. Импорты domain — только stdlib (`path/filepath`, `strings`, `slices`), без I/O и сервисных пакетов.
- Создан `internal/text`: `TransliterateToLatin` и `TransliteratePathSegments` на `github.com/mozillazg/go-unidecode`; сетевого/файлового I/O нет.
- `internal/content` переведён на domain/text: модели и константы — совместимые type/const alias, `Classify`/`IsVideoExt` — тонкие обёртки старого API, `IsConfigFile`/`Transliterate*` — совместимые ссылки на функции; `Store` использует `domain.Classify(filepath.Base(fullPath), info.IsDir())` и `domain.IsConfigFile`; пути используют `text.TransliterateToLatin`.
- `internal/site`, `internal/render`, `internal/server` и их тесты переведены на domain/text (`Resource`/`Kind`/`Static`/`Extension`/`Meta`/константы, transliteration, `IsConfigFile`/`IsVideoExt`); `site.Extension` — type alias на `domain.PageExtension`; `render.extensionToProps` принимает `domain.PageExtension`. Страничные read-model и SEO пока оставлены на месте до фазы 5 по плану.
- Тесты новых пакетов: `internal/domain/domain_test.go` (`Classify`, `IsVideoExt`, `ConfigFileNames`/`IsConfigFile`), `internal/text/transliterate_test.go` (обе функции транслитерации); старые тесты content сохранены для совместимого API.

## Решения и причины

- `domain` — чистый пакет сущностей/правил, только stdlib, без I/O: его может импортировать любой сервис.
- Транслитерация вынесена в отдельный чистый `internal/text` из-за зависимости `go-unidecode`, чтобы не тянуть её в `domain`.
- Конфликт имён `Extension` разведён: `domain.Extension` для путей статики, `domain.PageExtension` для markdown/HTML.
- В фазе 2 переносятся только content-модели и чистые правила, страничные read-model и SEO — в фазе 5.
- Старый API `content` сохранён алиасами/обёртками для совместимости.
- Каждая фаза оставляет сборку и тесты зелёными; 100% statement gate сохранён.

## Проверки

- `gofmt -w internal`; `go vet ./...` — зелёный; `go build ./...` — зелёный; `go test -race -coverprofile=coverage.out ./...` — все пакеты 100.0%, итог по `go tool cover -func` после фильтра `*.pb.go`: total: (statements) 100.0% (generated `*.pb.go` ещё нет). Рабочее дерево после коммита фазы 2 чистое.

## Подводные камни

- Две разные сущности `Extension` (пути статики vs страницы) при переносе легко перепутать — разведены именами `domain.Extension` / `domain.PageExtension`.
- `go-unidecode` нельзя втягивать в `domain` из-за чистоты пакета — вынесена в `internal/text`.
- Generated `*.pb.go` (фаза 3) нужно фильтровать в покрытии, иначе сломается гейт 100% statement.
- Ограничения из плана: не реализовывать git/worker-сканер, не менять namespaced-раскладку инстанса и installer, не выбирать окончательно модель A/D и не делать DinD, не трогать auth/identity, Lua-модули, админку; не менять публичный HTTP-контракт (кроме осознанного обновления swag definitions `server.*`→`gateway.*`); не снижать гейт 100% statement.

## Остаток

- Не выполнено: фазы 3–11 плана (proto/gRPC-контракты, реестр фич, разделение core/renderer, gateway, worker/cmd, конфиги, деплой, полный гейт, итоги/merge/push/CI). Дневник/backlog/мастер-план по плану обновляются в фазе 11 (кроме этой записи дневника по запросу). Никаких merge/rebase/force push не было.
- Следующий шаг: фаза 3 плана — proto-файлы `proto/owo/v1` (`ServiceRegistry`, `Core`, `Renderer`), generated-код в `internal/contracts`, закреплённые grpc/protobuf-зависимости, совместимые с Go 1.24, `scripts/generate-proto.sh` с закреплёнными плагинами через временный `GOBIN`, проверкой точной версии protoc (`libprotoc 37.0`), опциями `--go_opt=module=github.com/iwwwanow/owo` и `--go-grpc_opt=module=github.com/iwwwanow/owo`, фильтрация `*.pb.go` в CI/локальной приёмке; приёмка — `./scripts/generate-proto.sh` без diff и полный гейт с фильтром `*.pb.go` даёт total 100.0%.
- Мастер-план: `journal/plans/2026-12-19.master.owo-backlog-implementation.md` (пункт 13). Связанные заметки: `journal/backlog/2026-12-25_worker-service-boundaries.md`, `journal/backlog/2026-12-25_deployment-models-services-and-containers.md`. Другие репозитории (в т.ч. `iwwwanow_infrastructure`) не трогать.

```text
Продолжаем переезд сервисов owo: фаза 3 (proto/gRPC-контракты).

Контекст:
- Репо: /home/iwwwanow/Projects/iwwwanow_owo, ветка feat/services-setup
- Дневник: /home/iwwwanow/Projects/iwwwanow_owo/journal/diary/2026-12-26_services-setup-phase-1-2.md — там решения, подводные камни, остаток

Сделано: фазы 1–2 плана journal/plans/2026-12-25_services-setup-migration.md — создан internal/domain (чистый пакет сущностей/правил, только stdlib) и internal/text (транслитерация на go-unidecode), internal/content переведён на domain/text с сохранением старого API алиасами/обёртками, site/render/server и тесты переведены на domain/text; коммит d8f0c977 refactor(domain): extract shared content models and text helpers (предыдущий bbfdf711 docs(journal): add services setup migration plan); проверки зелёные: gofmt, go vet ./..., go build ./..., go test -race -coverprofile=coverage.out ./... с total (statements) 100.0% после фильтра *.pb.go. Merge/push не выполнялись.
Остаток: фазы 3–11 плана (proto/gRPC, реестр фич, разделение core/renderer, gateway, worker/cmd, конфиги, деплой, полный гейт, итоги/merge/push/CI).

Следующий шаг: фаза 3 — proto-файлы proto/owo/v1 (ServiceRegistry, Core, Renderer), generated-код в internal/contracts, закреплённые grpc/protobuf-зависимости, совместимые с Go 1.24, scripts/generate-proto.sh с закреплёнными плагинами через временный GOBIN, проверкой точной версии protoc (libprotoc 37.0), опциями --go_opt=module=github.com/iwwwanow/owo и --go-grpc_opt=module=github.com/iwwwanow/owo, фильтрация *.pb.go в CI/локальной приёмке; приёмка — ./scripts/generate-proto.sh без diff и полный гейт с фильтром *.pb.go даёт total 100.0%.
```
