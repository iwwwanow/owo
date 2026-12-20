---
status: done
topics: [templates, meta, render]
---
# 2026-12-20 — расширяемые header/footer (пункт 8, фазы 1–4)

## Что сделано

- Реализованы расширяемые header/footer из `.meta/` по плану `journal/plans/2026-12-20_extensible-header-footer-aliases.md` (фазы 1–4): только `.meta/header.md|html` и `.meta/footer.md|html` на собственной странице директории; наследование не реализуется (отложено в `journal/backlog/2026-12-20_header-footer-inheritance.md`), error-страницы не меняются.
- `internal/content`: константы `StaticHeaderMdName`/`StaticHeaderHtmlName`/`StaticFooterMdName`/`StaticFooterHtmlName`, модель `Extension{MdPath,HtmlPath}` в `Static.Header`/`Static.Footer`, `setDirectoryStatic` заполняет пути при наличии файлов; корневой конфиг получил вложенные `header.extend-content`/`footer.extend-content` (default `false`, строгий JSON/YAML: неизвестные ключи и неверные типы — ошибка, `null` трактуется как пустой объект в обоих форматах).
- `internal/site`: `Extension{Markdown,HTML}`, `Header.Extension`, `PageData.Footer`, флаги `Config.HeaderExtendContent`/`FooterExtendContent`; `mapData` читает файлы через `Reader.ReadFile` только при включённом флаге, ошибки чтения тихо оставляют расширение пустым (как у `index.md`).
- `internal/render` и шаблоны: `extensionToProps` переводит `.md` существующим `MarkdownToHTML`, `.html` встраивается inline как доверенный сырой `template.HTML` без санитайзера; при наличии обоих сначала `.md`, затем `.html`. `header_fragment` выводит расширение внутри `<header>` после ссылки-названия, `footer_fragment` — внутри `<footer>` после `hr`-разделителя перед `owo builded`; отдельные CSS/JS не добавлялись (только существующие `index.css`/`index.js`). Error-страницы рендерятся через `errorPageProps` с пустыми расширениями.
- `internal/server`: `handleResource` передаёт флаги конфига в `site.Config`; конфиг читается на каждый запрос без рестарта.
- Тесты: `internal/content/config_test.go` (JSON/YAML/yml флаги, default false, unknown keys, wrong types, null, ошибки парсинга), `meta_test.go` (пути расширений, отсутствие), `internal/site/service_test.go` (флаги вкл/выкл, md/html, отсутствие файлов, ошибки чтения), `internal/render/renderer_test.go` (порядок md→html, экранирование markdown, сырой HTML, дефолтная разметка), `internal/server/config_test.go` (HTTP: флаги JSON/YAML, live-смена, error-страница, нечитаемые файлы). Покрытие 100% по пакетам и суммарно.
- `scripts/smoke-container.sh`: стенд с `with-header-footer/.meta/{header,footer}.{md,html}` и корневым `config.json` с флагами; проверяется наличие всех четырёх расширений в HTML. Smoke на собранном образе пройден.
- Документация: `README.md` (`.meta` таблица, конфиг-таблица и пример, область действия, отсутствие наследования, порядок md/html, доверенный HTML) и `CLAUDE.md` (конфиг и файловые соглашения). Код-коммит ветки `feat/extensible-header-footer` — `801a5583 feat(templates): support extensible header and footer`; ветка влита в `master` merge-ом `--no-ff` и запушена.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `docker build -t owo:item8-header-footer .` и `./scripts/smoke-container.sh owo:item8-header-footer` — успешно (включая новые проверки header/footer).
- Ревью субагентом `code-reviewer`: замечания по `null` JSON/YAML (приведено к единому приёму — null = default false в обоих форматах) и мёртвому полю `ErrorPageData.Footer` (удалено) исправлены.

## Подводные камни

- `yaml.v3` не вызывает кастомный `UnmarshalYAML` для `null`; поэтому `header:`/`footer:` в YAML и `null` в JSON одинаково трактуются как пустой объект (default `false`), а не как ошибка типа.
- Шаблон `footer_fragment` получает `.` (и `pageProps`, и `errorPageProps`); оба типа обязаны иметь поле `Footer` совместимого типа. `ErrorPageData` не расширялся полем `Footer` — `RenderErrorPage` строит `errorPageProps` с нулевым расширением.
- Новых шаблонов не добавлялось, `templateFiles`/`testTemplateFiles` не менялись.

## Остаток

- Фаза 4 формально закрывается после проверки зелёного CI на `master`; далее фазы 5–7: ветка `feat/resource-aliases` (симлинки-алиасы, удаление `.link`), финальная проверка и закрытие пункта 8.
- Git-интеграция (пункт 13), админка/community-js-scripts/js-server-scripts (14–16), наследование header/footer, breaking `?static` → `/uploads/{path}`, оповещение об ошибках конфига uploads — не затрагивались.
