---
status: done
topics: [session, backlog, config, uploads, ci, release]
---
# 2026-12-19 — сессия: пункт 4 backlog (конфиг uploads)

## Что сделано

- В начале сессии: owo `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD и `origin/master` на `648b70ff` (`docs(journal): log backlog item 3 session diary`), рабочее дерево чистое; последний тег `v2.2.0` на `e00b3141`; пункт 3 мастер-плана закрыт, `web/static/uiu` — сабмодуль на теге `v0.11.1`.
- Создан дочерний план `journal/plans/2026-12-19_uploads-config.md` через `log-work-plan` без `master` (строка `Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 4)`, в пункт 4 мастер-плана добавлена ссылка `План: journal/plans/2026-12-19_uploads-config.md`, чекбокс `[ ]` не тронут); план `status: done`, шаги 1–9 `[x]`. План прошёл 2 раунда `plan-reviewer`: раунд 1 «готов с правками» (семантика `_`-страниц при `hide-items: true`, пустой конфиг/EOF, нечитаемый приоритетный файл без fallback, обязательные теги `json`/`yaml`, риск прямого `/config.json`, `git switch master` перед merge, пометка о незакоммиченных файлах), раунд 2 «готов с правками» → исправлены статус рабочего дерева, superseded-формулировка ключей мастер-плана, stat-приоритет и тесты; вердикт «готов». Отклонено утверждение раунда 1 о том, что план/заметка уже закоммичены (проверено `git status`: `M` мастер-план, `??` план и заметка). В плане также поправлена заметка про `yaml.v3`: при целевой десериализации в bool `yes`/`no`/`"yes"` дают `true`/`false`, неверный тип проверяется на `hide-items: 2`.
- Из истории: в удалённом `journal/planning.md` (коммит `c1e22b29^`) было уточнение `config on page (отображать текущие настройки)`; старый `docs/dev.md` содержал только пункты чеклиста, других деталей нет.
- По `@log-backlog` создана заметка `journal/backlog/2026-12-19_uploads-config-error-notification.md` (`status: open`): оповещение владельца об ошибках конфига uploads (идея — показывать при входе в админку) вынесено в отдельную фичу; до неё сервер при ошибке конфига работает с defaults и пишет `slog` warning.
- Ветка `feat/uploads-config` от свежего `origin/master`; коммиты: `fa468900 docs(journal): add uploads config plan`, `2581cbbc feat(config): read uploads root config and hide-items flag`, `eb2d5f77 docs(journal): record uploads config implementation`; merge `--no-ff` в `master` — `39dc996c`; финальный docs-коммит `0209e53a docs(journal): log uploads config merge and v2.3.0`; push `origin master`; локальная ветка `feat/uploads-config` удалена; HEAD и `origin/master` на `0209e53a`, рабочее дерево чистое.
- `internal/content/config.go`: `Config{HideItems bool}` с тегами `json:"hide-items"`/`yaml:"hide-items"`, `ConfigFileNames` (`config.json`, `config.yaml`, `config.yml`), `DefaultConfig`, `IsConfigFile`, `Store.Config`; приоритет `config.json` > `config.yaml` > `config.yml`, читается первый существующий; ошибки stat/read/parse возвращают defaults и ошибку с именем файла (без fallback на следующий формат); пустой ввод/`EOF` — defaults без ошибки; JSON разбирается через `map[string]json.RawMessage` с точной проверкой единственного ключа `hide-items` (регистр важен) и булева типа + проверка хвоста/второго значения; YAML — `gopkg.in/yaml.v3@v3.0.1`, `KnownFields(true)`, проверка хвоста/второго документа; дубликаты YAML — ошибка, JSON — последнее значение.
- `internal/content/store.go`: `Store.Children` исключает три имени конфига только для корня (`resource.Path == ""`) по имени (включая директорию с таким именем); во вложенных директориях файлы с такими именами остаются обычными ресурсами.
- `internal/site/model.go`, `internal/site/service.go`: `site.Config{HideItems bool}`, `PageData.Config`; сигнатура `Service.ResourcePage(resourcePath, hostName string, config Config)`; при `config.HideItems` `.`-дети не добавляются в `HiddenResources`; поведение `_`-страниц и секций не меняется; при `false`/без конфига поведение прежнее.
- `internal/render/renderer.go`: `pageProps.Config` прокидывает `page.Config` в шаблон (доступен как `.Config`); дефолтные шаблоны не менялись и ничего не отрисовывают (решение владельца `config on page`: на странице ничего не выводить).
- `internal/server/resource.go`: `handleResource` вызывает `cfg, err := s.store.Config()` на каждый запрос страницы; при ошибке — `s.logger.Warn("invalid uploads config, using defaults", "error", err)` и defaults; маппит в `site.Config{HideItems: cfg.HideItems}` и передаёт в `ResourcePage`; правки конфига применяются без рестарта.
- Тесты: `internal/content/config_test.go` (дефолты, приоритет, ошибки stat/read/parse, пустой/пробельный JSON/YAML, JSON/YAML/yml, `false`, неверный тип `hide-items: 2`, регистр ключей JSON `Hide-Items`/`HIDE-ITEMS`, алиасы, дубликаты, множественные значения/документы, хвост, неподдерживаемый формат, исключение корневых файлов конфига включая директорию и сохранение вложенных); `internal/site/service_test.go` (`PageData.Config`, `HideItems: true` скрывает `.`-детей во всех коллекциях, `_`-страница работает как раньше); `internal/render/renderer_test.go` (шаблон видит `.Config.HideItems`); `internal/server/config_test.go` (без конфига скрытые карточки как раньше, `hide-items: true` скрывает, `config.json` не карточка, битый конфиг 200 + warning в тестовом `slog` буфере, `false`/YAML без рестарта).
- `go.mod`/`go.sum`: добавлена `gopkg.in/yaml.v3 v3.0.1`; `go mod tidy` нормализовал существующие `require` (прямые `imaging`/`markdown`/`go-unidecode`/`yaml.v3`, косвенная `golang.org/x/image`).
- `README.md`: раздел `Uploads config` (файлы, приоритет, ключ `hide-items`, default `false`, только kebab-case, ошибки → defaults + warning в лог, `.Config` в шаблонах); `CLAUDE.md`: строка про `content` дополнена конфигом uploads.
- Журнал: создан дневник реализации `journal/diary/2026-12-19_uploads-config.md`; план `status: done`; ссылка в пункте 4 мастер-плана есть; backlog-заметка об ошибках создана.

## Решения и причины

- Решения владельца 2026-12-19: один булев флаг для скрытых `.`-ресурсов; канонический ключ только `hide-items` (kebab-case, другие написания отвергнуты); `config on page` — на странице визуально ничего не отрисовывать (эффективный конфиг передаётся в данные страницы/`.Config`); оповещение владельца об ошибках конфига через админку — отдельной backlog-заметкой, сейчас defaults + `slog` warning.
- `hide-items: true` скрывает только `.`-детей (`HiddenResources`); `_`-страницы/секции не меняются — соответствует решению владельца про `.`-ресурсы и сохраняет прежнее поведение без конфига; отклонено скрытие всего `HiddenResources` вместе с переносом `_`-страниц.
- Чтение конфига на каждый запрос в `server.handleResource` (ошибка не ломает страницу) — правки uploads применяются без рестарта; отклонены чтение один раз при старте/fail fast, кэш по mtime, 500 на странице.
- Строгая схема, только kebab-case; JSON через `map[string]json.RawMessage` для точного сравнения ключа — после ревью кода закрыта регистронезависимость `encoding/json` (`Hide-Items` больше не принимается); YAML через `yaml.v3` с `KnownFields(true)`; пустой файл/EOF → defaults без ошибки; дубликаты JSON — последнее значение, YAML — ошибка.
- Формат файлов и приоритет json > yaml > yml, первый существующий; корневые файлы конфига исключены из листинга корня, вложенные — обычные ресурсы; прямой доступ `/config.json` страницей и `?static` принят как риск (в конфиге только boolean, секретов нет).
- Ветка от свежего `master`, Conventional Commits, merge `--no-ff` в `master` и push; инфраструктура, стили/пункт 3 и `?static`/роуты/UI не менялись; подробные отклонённые варианты — в плане.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- Ревью `code-reviewer`: блокеров нет; low-замечание про регистронезависимость ключей JSON исправлено (декодирование в map с точной проверкой ключа + тесты `Hide-Items`/`HIDE-ITEMS`); прямой `/config.json`/`?static` и TOCTOU stat→read приняты/задокументированы.
- Docker build/smoke вручную в этой задаче не запускались (изменения Go/config/docs); CI run `50509726340` успешен: `Test`, `Release`, `Build and Push Docker Image` (6m26s); semantic-release выпустил `v2.3.0` (`2026-12-19T16:16:16Z`), образ запушен в GHCR; docs-only CI run `50510438172` после финального журнального коммита успешен (`Test`, `Release`; Docker пропущен, нового релиза нет).
- Рабочее дерево чистое, HEAD и `origin/master` на `0209e53a`, последний тег `v2.3.0`.

## Подводные камни

- `yaml.v3` при десериализации в bool принимает `yes`/`no` (и `"yes"`) как `true`/`false`; неверный тип проверяется на `hide-items: 2`; план и дневник реализации поправлены по факту.
- `encoding/json` при декодировании в struct сматчил бы `Hide-Items`/`HIDE-ITEMS`; поэтому JSON разбирается через `map[string]json.RawMessage` с точным сравнением ключа.
- Пустой JSON даёт `io.EOF` от `Decoder.Decode` — обработан явно как defaults без ошибки (как и пустой YAML).
- `git fetch`/commit/push в неинтерактивной сессии на desktop-hyper требуют `SSH_AUTH_SOCK=/run/user/1000/openssh_agent` (первый `git fetch origin` без него упал на `ssh_askpass`).
- `go mod tidy` переупорядочил существующие `require` (раньше все были `// indirect`), лишних зависимостей не добавлено.
- `os.Stat` + `os.ReadFile` — TOCTOU: если файл исчезнет между вызовами, срабатывает безопасный путь defaults + warning.
- Файл конфига в корне доступен напрямую (`/config.json` страницей как text-ресурс и `?static`); при появлении секретов в конфиге доступ надо будет пересмотреть.
- `plan-reviewer` в этой сессии был без shell и ошибочно счёл план/заметку уже закоммиченными; это отклонено после проверки `git status` (файлы были `M`/`??`).

## Остаток

- Пункты 5–12 мастер-плана не начаты; следующий — пункт 5 P1 (нейминг и порядок: `.` скрывает, `!` поднимает/расширяет карточку, `#` опускает/сокращает, визуальное разделение файлов и директорий; дочернего плана ещё нет — нужен `log-work-plan` без `master`, отдельная ветка от свежего `origin/master`).
- Оповещение владельца об ошибках конфига через админку — отдельная backlog-задача `journal/backlog/2026-12-19_uploads-config-error-notification.md`.
- `iwwwanow_infrastructure` не менялась, прод остаётся на `ghcr.io/iwwwanow/owo:1.12.0` (выкат 2.x — отдельная инфраструктурная задача); контейнерный smoke всё ещё не подключён к CI (пункт 12).
- Открытые вопросы мастер-плана (домен/`?static`/P3/P4 и др.) остаются в мастер-плане; пункт 4 их не решал.
