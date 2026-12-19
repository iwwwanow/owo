---
status: done
topics: [config, uploads, content, site, http]
---
# 2026-12-19 — конфиг uploads

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 4)

## Порядок работ

1. [x] Создать ветку от свежего `master` — `git fetch origin && git switch -c feat/uploads-config origin/master`; приёмка: ветка от `origin/master`, в ней план, backlog-заметка и ссылка в мастер-плане.
2. [x] Добавить строгий разбор конфига uploads в `internal/content` — `go test ./internal/content`; приёмка: `config.json`/`config.yaml`/`config.yml` читаются из корня uploads, ключ `hide-items` работает, ошибки и приоритет форматов покрыты, 100% coverage.
3. [x] Исключить файлы конфига из листинга корня uploads — `go test ./internal/content`; приёмка: конфиг не выводится карточкой, файлы с теми же именами во вложенных директориях не затрагиваются.
4. [x] Применить `hide-items` и передать конфиг в данные страницы — `go test ./internal/site ./internal/render`; приёмка: без конфига и при `hide-items: false` скрытые ресурсы выводятся как раньше, при `true` не выводятся; конфиг доступен шаблону, дефолтные шаблоны ничего не отрисовывают.
5. [x] Читать конфиг при рендере страницы и логировать ошибки с откатом на defaults — `go test ./internal/server`; приёмка: битый или неизвестный конфиг не ломает страницу, пишется warning в лог, правки применяются без рестарта.
6. [x] Зафиксировать YAML-зависимость и кратко обновить документацию — `go mod tidy && git diff -- go.mod go.sum README.md CLAUDE.md`; приёмка: зависимость в `go.mod`/`go.sum`, конфиг и поведение без него описаны в существующих документах.
7. [x] Обновить журнал — `git diff -- journal`; приёмка: дневник сессии и backlog-заметка созданы, план переведён в `done`, ссылка в мастер-плане есть.
8. [x] Прогнать Go-проверки — `go vet ./... && go build ./... && go test -race -coverprofile=coverage.out ./...`; приёмка: всё зелёное, `total: (statements) 100.0%`, `coverage.out` удалён.
9. [x] Влить ветку в `master`, запушить и дождаться CI — `git switch master && git merge --no-ff feat/uploads-config && SSH_AUTH_SOCK=/run/user/1000/openssh_agent git push origin master && gh run list --branch master --limit 1`; приёмка: `origin/master` актуален, рабочее дерево чистое, CI зелёный.

## Цель и приёмка

- Конфиг uploads читается из корня `PUBLIC_DIR`: поддержаны файлы `config.json`, `config.yaml`, `config.yml`; приоритет `config.json` > `config.yaml` > `config.yml`, читается первый существующий, файлы не объединяются.
- Схема строгая, только kebab-case ключ `hide-items` типа boolean. Другие написания (включая `hideItems`, `hide_items`, `show-hidden-resources`), неизвестные ключи и неверные типы — ошибка конфига. Значение по умолчанию — `hide-items: false` (поведение как раньше).
- Отсутствие файла конфига — defaults без warning (поведение прежнее). Пустой/пробельный файл конфига — тоже defaults без ошибки (решение плана: для JSON/YAML пустой ввод/`EOF` обрабатывается явно). Если приоритетный файл существует, но не читается (права, путь-директория), это ошибка и defaults, без перехода к следующему файлу. Битый синтаксис/неизвестный ключ/неверный тип — defaults и `slog` warning при запросе страницы; страница продолжает отдаваться 200, ничего не ломается.
- Конфиг читается на каждый запрос страницы (изменения в uploads применяются без перезапуска сервера).
- `hide-items: true` убирает только скрытые `.`-ресурсы: дочерние элементы с точкой (`.archive`, `.meta` и т.п.) не попадают в `HiddenResources`; поведение `_`-страниц и секций не меняется (перенос ресурсов `_`-страницы в `grid-hidden` остаётся). При `false`/без конфига поведение прежнее (скрытые ресурсы внизу в `grid-hidden`, `_`-страница переносит ресурсы туда же).
- Файлы `config.json`/`config.yaml`/`config.yml` в корне uploads не показываются как карточки (исключены из листинга корневых детей); во вложенных директориях файлы с такими именами остаются обычными ресурсами.
- `config on page`: по решению владельца 2026-12-19 на странице ничего визуально не отрисовывается, дефолтные шаблоны не меняются. Эффективный конфиг передаётся в данные страницы (`PageData.Config`, доступен шаблону как `.Config`), чтобы шаблоны/скрипты могли читать настройки.
- Оповещение владельца об ошибках конфига через админку вынесено в отдельную backlog-заметку `journal/backlog/2026-12-19_uploads-config-error-notification.md`; в этом пункте только warning в `slog`.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` зелёные, `total: (statements) 100.0%`. Ветка `feat/uploads-config` от свежего `origin/master` влита в `master` (`--no-ff`) и запушена, CI зелёный. Журнал обновлён: план `status: done` и шаги `[x]`, дневник `journal/diary/2026-12-19_uploads-config.md`, backlog-заметка об ошибках, ссылка в пункте 4 мастер-плана. `iwwwanow_infrastructure` не трогается, стили/пункт 3 не переделываются.

## Контекст и ограничения

- Репо кода: `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD и `origin/master` на `648b70ff` (`docs(journal): log backlog item 3 session diary`); в рабочем дереве незакоммичены план, backlog-заметка и ссылка в мастер-плане (коммитятся в ветке, фаза 1); последний тег `v2.2.0` на `e00b3141`. Пункт 3 мастер-плана закрыт (дневник `journal/diary/2026-12-19_session-backlog-item3-styles-from-uiu.md`), `web/static/uiu` — сабмодуль на теге `v0.11.1`.
- Мастер-план: `journal/plans/2026-12-19.master.owo-backlog-implementation.md`, пункт 4 (`P1: конфиг uploads — дочерний план, отдельная ветка; приёмка: config.json/yaml читается из корня uploads, hideItems/show-hidden-resources, config on page, без конфига поведение прежнее, 100% coverage.`). Ссылка `План: journal/plans/2026-12-19_uploads-config.md` добавляется в пункт 4; чекбокс `[ ]` не трогать.
- Источники задачи: `journal/plans/2026-12-15_backlog-implementation-roadmap.md` (строка 17 и таблица, пункт 4), удалённый `journal/planning.md` (в истории коммита `c1e22b29^`: `config.(json/yaml) в корне директории uploads`, `config on page (отображать текущие настройки)`, `параметр hideItems / show-hidden-resources`), `journal/backlog/2026-03-16_legacy-backlog.md` (`status: dropped`; строки 47 `config: добавить параметр hideItems/hide_items: boolean`, 61 `config on page`, 74 `config.(json/yaml) in root`, 76 `show-hidden-resources - config option`), `journal/plans/2026-04-01_roadmap-v2.md` (`status: dropped`; строки 73–74). В истории репозитория другой реализации конфига нет; старые `docs/dev.md` содержали только те же пункты чеклиста.
- Код сейчас: `internal/content/store.go` — `Store` с `root`, `Resource`, `Children` (читает `os.ReadDir`, ссылки, обложки), `ResourceLink`, `FileLinkTarget`, `ReadFile`; `internal/content/classify.go` — `Classify`/`IsVideoExt`; `internal/content/meta.go` — `.meta`/cover/`Static`; `internal/site/model.go` — `PageData` (`Header`, `Page`, `Resource`, `Resources`, `HiddenResources`, `Sections`); `internal/site/service.go` — порт `Reader` (`Resource`, `Children`, `ReadFile`, проверен `var _ Reader = (*content.Store)(nil)`), `Service.ResourcePage(resourcePath, hostName string) PageData`, в `mapData` дети с `.` идут в `HiddenResources`, `_dir` — в `Sections` (скрытые внуки пропускаются), ресурс с именем `_` переносит все `Resources` в `HiddenResources`; `internal/server/resource.go` — `handleResource` вызывает `s.site.ResourcePage(resourcePath, hostName)` и `s.renderer.RenderResourcePage(page)`; `internal/server/server.go` — `Server` с `logger *slog.Logger` (nil заменяется на `slog.Default()`); `internal/render/renderer.go` — `pageProps` и `resourceProps`, `RenderResourcePage`; шаблоны `web/templates/` не содержат вывода конфига; `cmd/owo/main.go` связывает `content.NewStore(cfg.PublicDir)`, `site.NewService(store)`, `render.New`, `imagecache.New`, `server.New(...)`.
- `go.mod`: `module github.com/iwwwanow/owo`, `go 1.24.0`, зависимости `imaging`, `gomarkdown/markdown`, `go-unidecode`; `gopkg.in/yaml.v3@v3.0.1` уже есть в локальном кэше модулей (`GOMODCACHE`). CI `.github/workflows/release.yml`: push в `master` запускает `Test` (`go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, гейт `total: (statements) 100.0%`), затем `Release` (semantic-release) и `Docker` при новом теге; `feat`-коммит в `master` даёт minor-релиз.
- Правила git: ветка от свежего `master`; при отставании вливать `origin/master` merge-ом, не rebase; force push только с отдельным явным одобрением; merge в `master` и push по завершении пункта; на desktop-hyper неинтерактивному git/push нужен `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`; коммиты Conventional Commits на английском (`feat(config): ...`, `docs(journal): ...`).
- Границы: `iwwwanow_infrastructure` не трогать; пункт 3 и стили `uiu` не переделывать; `?static`, роуты и UI не менять; старые датированные записи журнала не переписывать (append-only); `journal/backlog/2026-03-16_legacy-backlog.md` и `journal/plans/2026-04-01_roadmap-v2.md` помечены `dropped` и не обновляются; новых фреймворков/документов не заводить, только краткое обновление существующих README/CLAUDE где изменилось поведение.
- Решения владельца 2026-12-19 (согласовано, внесено в план): один булев флаг для скрытых `.`-ресурсов; канонический ключ только `hide-items` (kebab-case, другие написания не принимаем); `config on page` — на странице ничего не отрисовывать; оповещение владельца об ошибках конфига (идея: показывать при входе в админку) вынести в отдельный backlog (`@log-backlog`), до него при ошибке — defaults + `slog` warning. Формулировка ключей `hideItems`/`show-hidden-resources` в пункте 4 мастер-плана superseded решением владельца 2026-12-19: канонический ключ только `hide-items`, алиасы отвергнуты. Чтение конфига на каждый запрос и структура кода — решения плана, не владельца; открытых вопросов по объёму нет.

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| Файлы `config.json`/`config.yaml`/`config.yml` в корне uploads; приоритет json > yaml > yml, читается первый существующий; все три имени исключаются из листинга корня, но не из вложенных директорий | приёмка мастер-плана; однозначный выбор при наличии нескольких файлов; конфиг не должен выглядеть карточкой; вложенные файлы — обычный контент | слияние файлов; только JSON; исключать имена во всех директориях; показывать конфиг карточкой |
| Строгая схема только с `hide-items` (kebab-case boolean); теги `json:"hide-items"`/`yaml:"hide-items"` обязательны; неизвестные ключи/другие написания/неверные типы — ошибка; пустой файл (EOF/пустой документ) — defaults без ошибки; дубликаты ключей: YAML — ошибка, JSON — последнее значение (стандартное поведение `encoding/json`) | решение владельца: один флаг и только kebab-case; строгость ловит опечатки в логе; обязательные теги не дают kebab-ключу не сматчиться | алиасы `hideItems`/`hide_items`/`show-hidden-resources`; мягкий разбор; несколько флагов; ручной разбор дублей JSON |
| JSON разбирается `encoding/json` через `map[string]json.RawMessage` с точной проверкой единственного ключа `hide-items` (регистр важен) и булева типа + проверка хвоста; YAML — `gopkg.in/yaml.v3@v3.0.1` с `KnownFields(true)` и проверкой хвоста/документа; для обоих `EOF`/пустой ввод — defaults без ошибки | стандартные библиотеки, строгая валидация, зависимость уже в кэше модулей; точное сравнение ключа JSON закрывает регистронезависимость `encoding/json` (ревью кода) | `DisallowUnknownFields` (принимает `Hide-Items`/`HIDE-ITEMS`); ручной парсер подмножества YAML; нестрогий `yaml.Unmarshal`; только JSON |
| `content.Store.Config() (Config, error)` читает конфиг при каждом запросе страницы; `server.handleResource` при ошибке пишет `slog.Warn` и передаёт defaults в `site.ResourcePage`; без кэша/стартовой загрузки; ошибка чтения приоритетного файла не откатывается на следующий формат | uploads меняется по FTP/SFTP без рестарта; маленький файл; ошибка не ломает сайт; приоритет форматов однозначен | читать один раз при старте/fail fast; кэш по mtime; 500 на странице; молчаливое игнорирование; fallback на следующий файл при ошибке чтения |
| `hide-items` применяется в `site`: при `true` `.`-дети не добавляются в `HiddenResources`; `_`-страницы и секции не меняются; при `false` поведение прежнее | решение владельца: флаг управляет скрытыми `.`-ресурсами; минимальное изменение существующей логики, без конфига всё как раньше | фильтровать в шаблоне; скрывать весь `HiddenResources` вместе с переносом `_`-страниц (при `true` скрыло бы и обычные карточки `_`-страниц); менять только `_`; отдельная настройка для `_` |
| `config on page`: видимый блок/JSON/скрипт на страницу не добавляется (решение владельца); `site.PageData.Config` (`site.Config{HideItems bool}`) передаётся в шаблон как `.Config` через `render.pageProps`, дефолтные шаблоны не меняются | владелец: на странице ничего не отрисовывать; данные доступны будущим шаблонам/скриптам без разметки | видимый блок; `<script type="application/json">`; per-page override-конфиг; админ-панель сейчас |
| Оповещение об ошибках конфига через админку — отдельная backlog-заметка `journal/backlog/2026-12-19_uploads-config-error-notification.md`; сейчас только `slog` warning | владелец 2026-12-19: разработать фичу детальнее в backlog; не смешивать с пунктом 4 | админ-UI/вход в этом пункте; 500 на битом конфиге; тишина |
| Обновить существующие `README.md` (кратко: файлы конфига, ключ `hide-items`, default, ошибка → defaults+warning) и `CLAUDE.md` (строка про `content` — конфиг uploads); новых docs-файлов не создавать | документация должна отражать новое поведение, без раздувания | отдельный docs-файл; ничего не обновлять |
| Ветка `feat/uploads-config`, Conventional Commits, merge `--no-ff` в `master` и push, дождаться зелёного CI; инфраструктуру/стили/`?static` не трогать | правило мастер-плана и границы пункта; `feat` даёт minor-релиз через semantic-release | force push/rebase; правки инфраструктуры; смешивать с пунктом 3 |

## Фазы

### 1. Ветка и журнал

- `git fetch origin && git switch -c feat/uploads-config origin/master`; план, backlog-заметка и ссылка в мастер-плане сейчас не закоммичены в рабочем дереве — после создания ветки закоммитить их (`docs(journal): add uploads config plan`).
- Проверка: `git merge-base --is-ancestor origin/master HEAD`, `git status`.
- Откат: `git switch master && git branch -D feat/uploads-config` до push.

### 2. Конфиг uploads в `content`

- Новый `internal/content/config.go` (`Config` с тегами `json:"hide-items"`/`yaml:"hide-items"`, `DefaultConfig`, `ConfigFileNames`, `Store.Config`, строгий разбор JSON/YAML по расширению, явная обработка пустого ввода/`EOF` как defaults без ошибки, приоритет файлов по `os.Stat`/`os.IsNotExist`, ошибка чтения приоритетного файла без перехода к следующему, ошибки с именем файла); `Store.Children` исключает три имени конфига только для корня (`resource.Path == ""`) по имени без проверки «файл или директория»; тесты `internal/content` на все ветки: отсутствие файла, пустой файл JSON/YAML, JSON/YAML/yml, приоритет, `hide-items` true/false, неизвестный ключ/`hideItems`/`hide_items`/`show-hidden-resources`, неверный тип (например, YAML `hide-items: 2`), битый синтаксис, хвост после документа, ошибка чтения (например, путь-директория с именем `config.json` — файл считается существующим по stat, fallback на следующий формат не происходит), исключение из листинга корня (включая директорию с именем конфига) и сохранение вложенных файлов, 100% statement.
- Проверка: `go test -race -coverprofile=coverage.out ./internal/content` (100%), удалить `coverage.out`.
- Откат: revert фазы.

### 3. Site и render

- `site.Config{HideItems bool}` в `internal/site/model.go` и `PageData.Config`; `Service.ResourcePage(resourcePath, hostName string, cfg Config)`; при `cfg.HideItems` не добавлять `.`-детей в `HiddenResources`, поведение `_`-страниц и секций не менять; обновить существующие тесты site (передать `Config{}`) и добавить кейсы `HideItems: true` (`.`-дети не попадают ни в `Resources`, ни в `Sections`, ни в `HiddenResources`; комбинированный кейс `_`-страницы: обычные ресурсы всё ещё переносятся в `HiddenResources` как раньше), `PageData.Config`; в `render.pageProps` добавить `Config site.Config` и передавать `page.Config`; тест render, что шаблон видит `.Config.HideItems`, дефолтные шаблоны вывод не меняют.
- Проверка: `go test -race -coverprofile=coverage.out ./internal/site ./internal/render` (100%), удалить `coverage.out`.
- Откат: revert фазы.

### 4. Server

- `server.handleResource` вызывает `cfg, err := s.store.Config()`; при `err` — `s.logger.Warn("invalid uploads config, using defaults", "error", err)` и defaults; маппит `content.Config` в `site.Config` и передаёт в `s.site.ResourcePage`; тесты: валидный `config.json` с `hide-items: true` скрывает `.`-карточки в HTML, при отсутствии конфига/`false` скрытые карточки есть как раньше, битый конфиг отдаёт 200 и пишет warning в тестовый `slog` буфер (передать свой logger через `New`), конфиг не выводится карточкой в корне, существующие тесты зелёные.
- Проверка: `go test -race -coverprofile=coverage.out ./internal/server` (100%), удалить `coverage.out`.
- Откат: revert фазы.

### 5. Зависимость, документация, проверки

- `go get gopkg.in/yaml.v3@v3.0.1 && go mod tidy` (или `go mod tidy` после импорта; проверить diff `go.mod`/`go.sum`, не тащить лишнего); кратко обновить `README.md` (раздел про конфиг uploads: имена файлов, приоритет, ключ `hide-items`, default `false`, ошибки → defaults + warning в лог) и `CLAUDE.md` (архитектура `content`/конфиг); `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, проверить `total: (statements) 100.0%`, удалить `coverage.out`.
- Откат: revert документации/зависимости; при проблеме с зависимостью — вернуться к предыдущему `go.mod`/`go.sum` и обсудить замену библиотеки.

### 6. Журнал, merge, push, CI

- Создать `journal/diary/2026-12-19_uploads-config.md` (`status: done`, `topics: [config, uploads, content, site, http]`) с фактами реализации, решений, проверок, подводных камней и остатка; план перевести `status: done`, все шаги `[x]`; убедиться, что ссылка в пункте 4 мастер-плана есть, чекбокс не менять; закоммитить код (`feat(config): ...`) и журнал (`docs(journal): ...`); `git switch master && git merge --no-ff feat/uploads-config`, `SSH_AUTH_SOCK=/run/user/1000/openssh_agent git push origin master`, дождаться `gh run list --branch master --limit 1`/`gh run watch` (Test/Release/Docker success, ожидается minor-тег после `feat`), удалить локальную ветку.
- Проверка: `git status` чистый, `origin/master` актуален, CI зелёный.
- Откат: `git revert` merge/коммита в `master` и push (без force, теги не переписываются).

## Риски и открытые вопросы

- 100% statement покрытие: нужны тесты на все ветки разбора (ошибки чтения/парсинга/типов/ключей/хвоста, приоритет файлов, пустой файл, исключение только корня); недостижимые ветки не оставлять или делать тестопригодными.
- `go mod tidy` может переупорядочить существующие `require` (сейчас все помечены `// indirect`); проверить diff, лишние изменения не коммитить; `gopkg.in/yaml.v3@v3.0.1` есть в локальном кэше, но CI скачает его с proxy.golang.org.
- Битый конфиг пишет warning на каждый запрос — возможен шум в логах; приемлемо до отдельной админки/диагностики (backlog-заметка).
- Файл конфига в корне доступен напрямую (страница `/config.json` отдаёт его как text-ресурс, `?static` — сам файл; сейчас в нём только boolean, секретов нет); при расширении конфига секретами пересмотреть.
- При наличии нескольких файлов конфига читается только первый по приоритету, остальные игнорируются (но все три имени скрыты из листинга корня) — задокументировать в README.
- `hide-items: true` скрывает только `.`-детей; поведение `_`-страниц и секций не меняется (перенос ресурсов `_`-страницы в `grid-hidden` остаётся) — зафиксировано тестами; без конфига/`false` поведение не меняется.
- `yaml.v3` при целевой десериализации в bool принимает `yes`/`no`/`"yes"` как `true`/`false` (проверено тестом); неверный тип — например, `hide-items: 2` — ошибка → defaults + warning (покрыто тестом); для пользователя канонично `true`/`false`.
- Открытых вопросов нет: решения владельца 2026-12-19 внесены (один флаг `hide-items`, только kebab-case, на странице ничего не отрисовывать, оповещение об ошибках — отдельный backlog, defaults + slog warning).

## Ревью 2026-12-19

Раунд 1: вердикт «готов с правками», блокеров нет. Приняты: уточнение семантики `_`-страниц при `hide-items: true` (флаг скрывает только `.`-детей, перенос ресурсов `_`-страниц не меняется), пустой конфиг/`EOF` → defaults без ошибки, нечитаемый приоритетный файл без fallback, обязательные теги `json`/`yaml`, прямой доступ к `/config.json` в рисках, `git switch master` перед merge и пометка о незакоммиченных файлах в фазе 1. Отклонено: утверждение раунда 1, что план/заметка/ссылка уже закоммичены в `master` — проверено `git status`: мастер-план `M`, план и заметка `??`.

Раунд 2: спорные пункты раунда 1 подтверждены фактами; приняты оставшиеся правки (статус рабочего дерева в контексте, пометка о superseded-формулировке ключей в мастер-плане, уточнение stat-приоритета и исключения по имени в фазе 2, тесты неверного типа и отсутствия `.`-детей во всех коллекциях). Вердикт: готов. При реализации уточнено: `yaml.v3` в bool принимает `yes`/`no` как `true`/`false`, поэтому тест неверного типа использует `hide-items: 2`.

