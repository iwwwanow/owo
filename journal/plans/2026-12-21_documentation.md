---
status: open
topics: [docs, openapi, swag, vitepress, redoc, pages, ci]
---
# 2026-12-21 — документация owo: VitePress, OpenAPI из swag-аннотаций, GitHub Pages

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 11)

## Порядок работ

1. [ ] Закоммитить в `master` журнальные правки planning-сессии (этот план, ссылку в мастер-плане, правки roadmap/backlog/планов; чужие untracked-файлы не трогать) отдельным `docs(journal)`-коммитом после решения владельца — чужие untracked-файлы не добавлены; приёмка: ветка `feat/documentation` ветвится от чистого `origin/master`.
2. [ ] Развернуть VitePress в `docs/` (конфиг `base: '/owo/'`, английский, скрипты в корневом `package.json`, `dist` в `.gitignore`) — `pnpm docs:build`; приёмка: статический HTML собирается, ссылки/ассеты с `/owo/`.
3. [ ] Пересмотреть `docs/styling-guide.md`, перенести актуальное пользовательское в английские страницы VitePress (быстрый старт, конфиг uploads, `.meta`, деплой/Docker, SSH/SFTP и инфраструктура, стилизация, API) — проверка фактов гайда по текущим `uiu`/шаблонам; приёмка: устаревшего про `uiu`/старые классы нет, старый русский файл удалён/заменён.
4. [ ] Описать HTTP-API swag-аннотациями (общая информация, схемы ответов из Go-структур, роуты/параметры/статусы/security, включая `?api`, `?static`, `/backup`, `/cache/clear`, `/robots.txt`, `/sitemap.xml`, статусы `401`/`404`/`405`/`413`/`429`) и генерировать только `openapi.json` — `swag init --outputTypes json`; приёмка: JSON валиден, все роуты описаны, Go-пакет не генерируется.
5. [ ] Добавить Go-тесты на контракт (покрытие роутов/параметров спекой, валидация спеки, проверка ответов `?api` и ошибок по схемам) — `go test -race -coverprofile=coverage.out ./...` из корня; приёмка: `total: (statements) 100.0%`, забытая аннотация/параметр валит тест.
6. [ ] Добавить в VitePress страницу `/api/` с Redoc (`redoc.standalone.js` рядом в `public/`, custom element или обёртка `Redoc.init()`, тема/лого) — `pnpm docs:build`; приёмка: собранная страница читает `openapi.json` офлайн, ссылка из навигации работает.
7. [ ] Настроить CI документации: генерация/сверка `openapi.json` (swag закреплённой версии), тесты контракта, сборка VitePress, деплой GitHub Pages на `master` и проверка на PR — workflow зелёный; приёмка: Pages включён владельцем до merge, сайт обновляется автоматически, устаревшая спека/сборка валит CI.
8. [ ] Прокинуть `info.version` из последнего релизного тега в `openapi.json` при сборке в CI (после проверки `git diff --exit-code`, перед `pnpm docs:build`; `fetch-depth: 0`/tags; локальный fallback) — проверить артефакт; приёмка: версия в спеке совпадает с тегом, ручная цифра не поддерживается.
9. [ ] Обновить `README.md`/`CLAUDE.md` ссылкой на документацию, backlog-заметки и ссылку в пункте 11 мастер-плана, дневник; влить ветку `--no-ff` и запушить — `git diff --check`, CI зелёный; приёмка: `origin/master` актуален, рабочее дерево чистое.

## Цель и приёмка

Цель: единая публичная документация owo на GitHub Pages: VitePress-страницы из `docs/*.md` на английском (руководство, конфиг uploads, `.meta`, деплой/Docker, SSH/SFTP и инфраструктура, стилизация) и интерактивный API-референс Redoc, построенный из swag-аннотаций в Go-коде.

Приёмка:

- `docs/` содержит исходники VitePress и английские страницы; `docs/styling-guide.md` пересмотрен и перенесён/заменён, актуальное из него попало в новую документацию;
- HTTP-API описан swag-аннотациями; `docs/public/openapi.json` генерируется `swag init --outputTypes json` (без генерации Go-пакета), закоммичен и проверяется CI на актуальность; все роуты owo покрыты;
- `info.version` в спеке берётся из последнего релизного тега в CI, не поднимается руками; префикс версии к роутам (`/v1`) не добавляется;
- Go-тесты проверяют соответствие кода и спеки (роуты/параметры, схемы ответов `?api`/ошибок), `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` и `total: (statements) 100.0%` зелёные;
- страница `/api/` на Redoc встроена в VitePress и работает в собранном статическом сайте;
- GitHub Actions собирает доки на PR (проверка) и деплоит на GitHub Pages при push в `master` (`https://iwwwanow.github.io/owo/`); в настройках репо Pages source = GitHub Actions (включает владелец);
- `README.md`/`CLAUDE.md` ссылаются на документацию; план, backlog и мастер-план обновлены; ветка влита в `master` и запушена.

## Контекст и ограничения

- Репозиторий кода: `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD и `origin/master` на `393aed91` (`docs(journal): note admin panel SFTP client requirements`). В рабочем дереве на момент планирования есть незакоммиченные правки журнала этой planning-сессии: `journal/plans/2026-12-21_documentation.md` (новый), `journal/plans/2026-12-19.master.owo-backlog-implementation.md` (ссылка в пункте 11 и решения), `journal/plans/2026-12-15_backlog-implementation-roadmap.md`, `journal/plans/2026-12-15_desktop-client.md`, `journal/backlog/2026-12-15_swagger-api-docs.md`, `journal/backlog/2026-12-15_owo-docs-publishing.md`, заметки `journal/backlog/2026-10-10_*prerender*.md`/`2026-10-10_owo-services-architecture-draft.md`; чужие untracked-файлы (`journal/backlog/2026-12-21_publication-channel.md`, дневники `2026-12-21_session-backlog-seo-preview*.md`) — их не смешивать с фичевой веткой и не коммитить без решения владельца. Перед ветвлением эти journal-правки коммитятся отдельным `docs(journal)`-коммитом в `master` (фаза 0, по решению владельца).
- Сегодня 2026-12-21 (Europe/Moscow).
- Хранилище журнала — сам репозиторий (`docs/` — reference-документация проекта, `journal/` — хронология). `docs/styling-guide.md` сейчас единственный файл в `docs/`; он на русском, написан для пользователей/ИИ-агентов и частично устарел: внутренние стили и источник правды переехали в `iwwwanow/uiu` (`web/static/uiu`, `owo.css`), но пользовательские разделы (`.meta/index.css`, CSS-переменные, примеры, алиасы-симлинки, FAQ) актуальны и должны быть пересмотрены и перенесены в английскую документацию.
- Существующие открытые заметки по теме: `journal/backlog/2026-12-15_swagger-api-docs.md`, `journal/backlog/2026-12-15_owo-docs-publishing.md`, `journal/backlog/2026-12-15_api-routes.md` (там же открытый вопрос про breaking `?static` → `/uploads/{path}`, который в эту задачу не входит).
- Текущие HTTP-роуты (по `README.md`/`CLAUDE.md` и коду `internal/server`): `/{path}` (HTML страницы; `?api` — JSON page items; `?static` — сырой файл; `?static&width=&height=` — ресайз), `/static/{path}`, `/backup` (Bearer `ADMIN_TOKEN`, лимиты, 401/413, 429 при параллельном архиве, 404 при незаданном токене), `POST /cache/clear` (Bearer, 204/401/404), `/robots.txt` и `/sitemap.xml` (только GET/HEAD, иначе 405). Точные поля JSON-контракта `?api` и коды ошибок брать из кода и тестов при написании аннотаций.
- CI `.github/workflows/release.yml`: push в `master` → `Test` (`go vet`, `go build`, `go test -race -coverprofile=coverage.out ./...`, гейт `total: (statements) 100.0%`) → `Release` (semantic-release) → `Docker` при новом релизе. GitHub-репо `iwwwanow/owo`; проект-site на GitHub Pages будет доступен по `https://iwwwanow.github.io/owo/` (отсюда `base: '/owo/'` в VitePress), кастомного домена сейчас нет.
- Правила git из общих правил: ветка от свежего `master`; при расхождении вливать `origin/master` merge-ом, не rebase; force push только в исключительном случае и с отдельным явным одобрением; merge в `master` после завершения и push; на desktop-hyper неинтерактивным git для подписи/push может требоваться `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`.
- Границы: `iwwwanow_infrastructure` не трогать; `iwwwanow/uiu` и сабмодуль `web/static/uiu` не менять; breaking `?static` → `/uploads/{path}`, пререндер/shared-скрипты, desktop-клиент и `@owo-ui` не входят (пункты 19–20 мастер-плана, `@owo-ui` исключён); `docs/` — новая документация на английском, `journal/` — русский append-only.

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| Сайт документации — VitePress в `docs/`; контент — английский markdown | выбран владельцем 2026-12-21 как самый user-friendly и лёгкий среди красивых; Node/pnpm уже есть в репо (prettier); markdown версионируется с кодом | MkDocs Material (Python-стек), Docusaurus (тяжелее/React), Starlight, mdBook, минимальный скрипт, Docsify (клиентский рендер) |
| API-контракт — swag-аннотации в Go → `openapi.json`; генерируется только JSON, без `docs.go` | контракт живёт рядом с кодом и схемами Go-структур; отсутствие сгенерированного Go-пакета сохраняет гейт 100% coverage | рукописный `openapi.yaml`; swaggo с генерацией Go-пакета; huma/fuego/ogen (перестройка роутинга) |
| API-страница — Redoc, встроенный в VitePress как custom element (`redoc.standalone.js`, `<redoc spec-url>` или обёртка с `Redoc.init()`; в конфиге VitePress `isCustomElement`/компонент) | выбран владельцем; Redoc даёт готовый UI API-референса, встраивается в общую навигацию VitePress | Swagger UI (классический UI), Scalar, Stoplight Elements; отдельный интерфейс без docs-сайта |
| Публикация — GitHub Pages, сборка в CI из репо; ручные команды деплоя/инфраструктуры — в `docs/*.md`, версионируются с кодом | владелец предпочёл Pages; нет отдельного хостинга/сервиса; автоматизация API-контракта приоритетнее ручного ведения | GitHub Wiki (отдельный git-репо, токен для записи, риск затирания ручных страниц), Redocly Realm/Mintlify (hosted), всё в Redoc через `info.description` |
| Версия API = версия кода (последний релизный тег) в CI; префикс `/v1` к роутам не добавляем | owo — один сервер и пользовательские URL-страницы; `/v1` сломал бы ссылки и зарезервировал имя в uploads; отдельное версионирование контракта — только при осознанном breaking | `/v1/...` для всех роутов; ручной `@version`; отдельная версия API без необходимости |
| Контракт проверяется автоматически: тесты «роуты/параметры из кода ⊆/== спека», валидация спеки и ответов по схемам | ручная синхронизация аннотаций и поведения разойдётся; тесты ловят забытую аннотацию/параметр/изменённый ответ в рамках гейта `go test` | полагаться только на ревью и ручные тесты |
| `docs/styling-guide.md` пересматривается: актуальное пользовательское переносится в новую документацию, старое про `uiu`/классы убирается | источник правды внутренних стилей — `uiu`, но гайд по `.meta/index.css`, токенам и алиасам нужен пользователям; держать две версии на разных языках нельзя | оставить старый русский файл рядом с VitePress; удалить без переноса |

## Фазы

### 0. Коммит planning-правок журнала в `master`

- До создания ветки `feat/documentation` получить решение владельца и закоммитить в `master` отдельным `docs(journal)`-коммитом журнальные правки planning-сессии: `docs(journal)`-файлы из контекста (`journal/plans/2026-12-21_documentation.md`, правки мастер-плана, roadmap, desktop-плана, prerender-заметок, `journal/backlog/2026-12-15_swagger-api-docs.md`, `journal/backlog/2026-12-15_owo-docs-publishing.md`). Не добавлять чужие untracked-файлы (`2026-12-21_publication-channel.md`, дневники SEO-сессии).
- Команды: `git add` перечисленных файлов, `git commit -m "docs(journal): ..."`, `git fetch origin`, `git push origin master`, затем `git switch -c feat/documentation origin/master`.
- Проверка: `git status` чистый, кроме чужих untracked-файлов (если они остались); ветка от свежего `origin/master`. Push journal-коммита в `master` запускает `release.yml` Test-джобу (гейт 100% на неизменённом коде проходит) — это ожидаемо.
- Откат: до пуша — `git reset --soft HEAD~1`; после пуша — revert этого docs-коммита и push (force push запрещён).
- Если владелец решит не коммитить правки в `master`, правки `journal/backlog/2026-12-15_swagger-api-docs.md` и `journal/backlog/2026-12-15_owo-docs-publishing.md` из фазы 7 делаются отдельным journal-коммитом после влития фичи, а не в фичевой ветке.

### 1. Каркас VitePress и навигация

- В корневом `package.json` добавить `vitepress` (закрепить версию) и скрипты `docs:dev`/`docs:build`/`docs:preview`; обновить `pnpm-lock.yaml` через `pnpm install`.
- Создать `docs/.vitepress/config.mts` (title owo, `base: '/owo/'`, `srcExclude`/ignore для `.meta` при необходимости, локальный поиск, навигация/сайдбар по разделам) и `docs/index.md` (лендинг/оглавление).
- Добавить `docs/.vitepress/dist` и `docs/.vitepress/cache` в `.gitignore` (корневой уже игнорирует `**/dist`, проверить cache).
- Проверка: `pnpm docs:build` создаёт `docs/.vitepress/dist/index.html` со ссылками `/owo/...`; `pnpm docs:preview` отдаёт сайт; Go-гейт не затронут.
- Откат: revert коммита фазы.

### 2. Контент и пересмотр `docs/styling-guide.md`

- Составить структуру разделов: Getting started/Quick start, Configuration (env, uploads `config.json|yaml`, `hide-items`), Content and `.meta` (маркеры `.`/`!`/`#`/`_`, header/footer, алиасы-симлинки, симлинки и безопасность), Deployment/Docker (env, `/backup`, `/cache/clear`, volumes, smoke), SSH/SFTP и инфраструктурный сетап (авторизация, host keys, порты, развёртывание — по README/`scripts/`/`Dockerfile`), Styling and customization, API reference (ссылка на `/api/`).
- Источники фактов: `README.md`, `CLAUDE.md`, `internal/content`/`internal/server`/`internal/site`, `scripts/` — без выдумывания поведения; всё на английском.
- Пересмотреть `docs/styling-guide.md`: проверить CSS-переменные/классы против текущего `uiu` (`owo.css` v0.11.x) и шаблонов; оставить пользовательские примеры (`.meta/index.css`, токены, карточки/шапка, тёмная тема, FAQ, алиасы), убрать/поправить устаревшее; перенести в `docs/styling.md` (или раздел `docs/guide/styling.md`) на английском; старый файл удалить после переноса (docs — reference, переписывается на месте).
- Проверка: `pnpm docs:build`; пройти все страницы и ссылки (внутренние ссылки относительные/с `/owo/`, битых нет); сверить таблицу классов/токенов гайда (`.wrapper`, `.card__wrapper`, `.card__img`, `.card__text-header`, `.header`/`header h5`, `--GRID-GAP` и т.п.) с текущими шаблонами `web/templates/` и `uiu/owo.css` — расхождения исправлены в английской версии; `rg "sync-owo\.sh|@owo-ui" docs/ README.md CLAUDE.md` пуст (исторические записи в `journal/` не считать).
- Откат: revert коммита фазы.

### 3. OpenAPI-контракт из swag-аннотаций

- Общие аннотации (`@title`, `@version`, `@description`, `@BasePath`) — в `cmd/owo/main.go` или отдельном docs-файле; закрепить версию swag (например, `go install github.com/swaggo/swag/cmd/swag@<version>`) и записать команду генерации в `README`/план/скрипт.
- Аннотировать все HTTP-роуты и параметры: `/{path}` (`?api`, `?static`, `width`, `height`), `/static/{path}`, `/backup`, `POST /cache/clear`, `/robots.txt`, `/sitemap.xml`; статусы/ошибки (`200`, `204`, `401`, `404`, `405`, `413`, `429` — по фактическому коду/тестам), Bearer-security для админ-роутов, Content-Type, схемы JSON из `internal/site` (page items, секции, демотед/скрытые) и структуры ошибок. Если swag не разбирает `internal` — включить `--parseInternal` и/или вынести docs-only DTO; сгенерированный Go-код не коммитить.
- Генерация: `swag init --outputTypes json --output docs/public --parseInternal ...` (точные флаги подобрать, чтобы получился `docs/public/openapi.json` без `docs.go`); закоммитить `openapi.json`.
- Проверка: JSON парсится, содержит все роуты; `git diff --exit-code` после повторного `swag init`; спека открывается в Redoc/Swagger-валидаторе.
- Откат: revert коммита фазы (спека и аннотации).

### 4. Автоматические проверки контракта

- В Go-тестах (пакет `internal/server` или новый тестовый файл без новых не-тестовых statements) читать закоммиченный `docs/public/openapi.json` (из пакета путь `../../docs/public/openapi.json`; запуск проверять `go test ./...` из корня репозитория): проверять, что каждый известный роут/метод/параметр из маршрутизации и хендлеров есть в спеке и наоборот (таблицу роутов/параметров держать в тесте рядом с кодом); валидировать структуру спеки (`kin-openapi` или аналог) и схемы ответов.
- Для `GET /{path}?api` и JSON-ошибок — валидировать реальные ответы тестовых запросов против схем спеки; для `/backup`, `/cache/clear` — коды 401/404/413/429/204 и security; для `robots.txt`/`sitemap.xml` — метод/405.
- Проверка: `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — `total: (statements) 100.0%`; временно удалить аннотацию/параметр — тест падает (проверить и вернуть).
- Откат: revert коммита фазы; гейт 100% не снижать.

### 5. Redoc-страница `/api/` в VitePress

- Положить pinned `redoc.standalone.js` в `docs/public/` (или подключить из закреплённого пакета при сборке — без CDN); сделать страницу `docs/api.md` (или `docs/api/index.md`) с `layout: page`/без лишнего сайдбара, которая монтирует `<redoc spec-url="/owo/openapi.json">` (путь с учётом `base`) или обёртку-компонент с `Redoc.init()`. Учесть, что Vue считает тег `<redoc>` (без дефиса) компонентом: в конфиге VitePress добавить `vue.template.compilerOptions.isCustomElement` для `redoc` или использовать обёртку, подключающую `redoc.standalone.js` и вызывающую `Redoc.init()`. Опционально тема/лого/`hide-hostname`.
- Связать страницу с навигацией VitePress; проверить, что VitePress не ломает кастомный script/компонент при сборке.
- Проверка: `pnpm docs:build && pnpm docs:preview` — `/api/` открывается, подгружает спеку, рисует операции/схемы; офлайн-сборка без внешних CDN; мобильная/тёмная тема не критичны, но не ломают страницу.
- Откат: revert коммита фазы.

### 6. CI и деплой на GitHub Pages

- Добавить workflow `.github/workflows/docs.yml`: на `push` в `master` (и `pull_request` для проверки) — checkout с `fetch-depth: 0`/`fetch-tags` (нужен `git describe --tags`), Go (для swag и тестов), pnpm/node, `go install` закреплённого swag, генерация `openapi.json` и `git diff --exit-code` на актуальность, `go test`/контрактные проверки, `pnpm docs:build`; на push в `master` — `actions/upload-pages-artifact` + `actions/deploy-pages` с `permissions: pages: write, id-token: write`, concurrency без параллельных деплоев и явным guard `if: github.event_name == 'push'` (или `github.ref == 'refs/heads/master'`) для деплой-джобы, чтобы PR не пытался деплоить.
- На PR проверять сборку/спеку без деплоя; не ломать текущий `release.yml` (там свои jobs и релизный триггер).
- Владелец один раз включает в настройках репозитория Pages → Source: GitHub Actions **до merge в `master`** (в фазе 6/7, не после), чтобы первый push в `master` не дал красный деплой; если настройка недоступна владельцу — остановиться и решить до merge (запасной путь: только upload artifact без deploy до включения, но это меняет приёмку по согласованию).
- Проверка: workflow зелёный на PR; после merge и push в `master` — workflow зелёный, сайт доступен по `https://iwwwanow.github.io/owo/`, `/api/` работает. Версия в `openapi.json` — из фазы 7, не этой.
- Откат: revert workflow; при необходимости отключить деплой в настройках Pages (владелец).

### 7. Версия в спеке, документация репо и закрытие

- В workflow перед сборкой доков подставить `info.version` из последнего git-тега (например, `git describe --tags --abbrev=0` после `fetch --tags`, fallback `dev`/`0.0.0`; проставить `jq` в `docs/public/openapi.json` или на этапе временного артефакта, не коммитить тег-версию). Порядок: сначала `git diff --exit-code` проверки свежести сгенерированного `openapi.json`, потом подстановка версии, потом `pnpm docs:build`. Убедиться, что локальная генерация не конфликтует с CI-версией.
- Проверить, что в пункте 11 мастер-плана стоит ссылка `План: journal/plans/2026-12-21_documentation.md` (уже внесена в фазе 0, здесь только сверить); обновить `README.md`/`CLAUDE.md` ссылкой на документацию, backlog-заметки, создать дневник `journal/diary/2026-12-21_documentation.md` (`status: done`, `topics: [docs, openapi, vitepress, redoc, pages, ci]`).
- Проверка: `gofmt -l cmd internal` пусто, `git diff --check` чисто, `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` (100%), `pnpm docs:build`, `bash -n scripts/*.sh` при изменениях; workflow зелёный; ветка `feat/documentation` влита в `master` `--no-ff` и запушена; рабочее дерево чистое (чужие untracked-файлы не тронуты).
- Откат: revert merge-коммита и push; релизные теги не переписываются.

## Риски и открытые вопросы

- **swag и `internal`/встроенные хендлеры:** текущая маршрутизация — один `processRequest` в `internal/server`; swag может не увидеть аннотации/типы без `--parseInternal` или потребует вынести аннотации на отдельные функции/экспортированные DTO. Решение: проверить на маленьком прототипе в фазе 3, при необходимости минимальные docs-DTO в отдельном пакете/файле без логики (или отдать спецификацию из рукописного `openapi.yaml` только если swag не справится — пересмотреть решение с владельцем).
- **swag 2.0 vs OpenAPI 3:** swag по умолчанию может генерировать Swagger 2.0; Redoc рендерит оба, но для новых аннотаций проверить версию и документацию swag; закрепить версию в CI.
- **100% Go coverage:** генерация `docs.go` или не-тестовый код для проверок сломает гейт; генерировать только `openapi.json`, проверки класть в `_test.go`; если понадобится Go-код вне тестов — покрыть тестами.
- **VitePress в CI:** Node/pnpm уже есть для prettier, но VitePress добавит зависимости и время сборки; закрепить версии в `pnpm-lock.yaml`; не ломать существующий `release.yml` (отдельный workflow).
- **GitHub Pages:** проект-site живёт под `/owo/` (`base`), при переезде на кастомный домен нужно поменять `base`; Pages source=GitHub Actions включает владелец до merge в `master`, иначе первый push даст красный деплой.
- **Порядок проверок в CI:** `git diff --exit-code` актуальности `openapi.json` должен идти до подстановки `info.version` из тега, иначе diff всегда будет красным; `git describe --tags` требует `fetch-depth: 0`/`fetch-tags` в checkout.
- **Vue и `<redoc>`:** тег без дефиса Vue воспринимает как компонент; нужен `isCustomElement`/обёртка с `Redoc.init()`, проверить сборку `pnpm docs:build`.
- **Redoc офлайн:** `redoc.standalone.js` и `openapi.json` должны быть в артефакте Pages; если подключать с CDN — страница сломается без сети/в ограничениях CSP; закрепить локальный файл и проверить сборку.
- **Контент `docs/`:** не выдумывать поведение и не дублировать `CLAUDE.md`/`README.md` целиком; при расхождении источника истины — код/тесты. `docs/styling-guide.md` на русском, после переноса на английский удалить; старые ссылки на него в журнале остаются историческими.
- **Открытые вопросы:** отдельно решить, где будет жить страница со Swagger/Scalar-альтернативой, если Redoc не понравится (не блокирует); нужно ли подключать `PUBLIC_URL`/домен для docs — нет, Pages URL фиксирован; кастомный домен документации — на будущее. Перед стартом нужно согласие владельца на фазу 0 (коммит journal-правок в `master`) и включение Pages source=GitHub Actions до merge.

## Ревью 2026-12-21

Раунд 1: «готов с правками». Приняты блокеры: инвентарь незакоммиченных journal-правок и фаза 0 (`docs(journal)`-коммит плана/мастер-плана/backlog-правок в `master` до ветвления, чужие untracked не трогать; альтернатива — править два backlog-файла отдельным коммитом после влития). Приняты вопросы/края: `429` для параллельного `/backup` в маршрутах и тестах; убран неверный `ssh-agent.socket` для desktop; Redoc custom element/isCustomElement; порядок `git diff --exit-code` → подстановка версии → `docs:build` и `fetch-depth: 0`; путь `../../docs/public/openapi.json` и запуск `go test ./...` из корня; проверка фактов гайда против шаблонов/`uiu` вместо `rg`; Pages включается владельцем до merge. Непроверяемое локально (swag-флаги, настройки Pages, поведение Redoc в VitePress) осталось рисками и проверяется в фазах. Вердикт раунда 1: блокеры исправлены в плане, перепроверка — раунд 2.

Раунд 2: «готов», блокеров нет. Приняты точечные правки без нового раунда: убрано дублирование подстановки `info.version` из фазы 6 (остаётся в фазе 7/пункте 8 порядка работ); добавлен явный guard деплой-джобы на `push`; `.card__header` исправлен на `.card__text-header`; уточнены приёмка фазы 0 (чистый `git status` кроме чужих untracked) и откат `reset --soft`/revert; фаза 7 только сверяет ссылку в мастер-плане; отмечено, что push journal-коммита запускает Test-джобу `release.yml`.
