---
status: done
topics: [session, backlog, styles, uiu, submodule, ci, release]
---
# 2026-12-19 — сессия: пункт 3 backlog (стили owo через uiu)

## Что сделано

- В начале сессии: owo `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master` на `a49b6cef` (`origin/master` тот же), рабочее дерево чистое; uiu `/home/iwwwanow/Projects/iwwwanow_uiu`: локальный `master` на `e223de6` (`docs(theme-gen): zellij theme needs 0.46+`, не запушен), `origin/master` на `c82bc38` (`feat(theme-gen): gtk3 color target`), тег `v0.11.0` на `c82bc38`; ветки разошлись. В конце основной работы: owo `master` и `origin/master` на `e00b3141`, рабочее дерево чистое; uiu `master`/`origin/master` на `20c9cca`, тег `v0.11.1`, рабочее дерево чистое.
- Создан дочерний план `journal/plans/2026-12-19_styles-from-uiu.md` через `log-work-plan` без `master` (строка `Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 3)`, в пункт 3 мастер-плана добавлена ссылка `План: journal/plans/2026-12-19_styles-from-uiu.md`; чекбокс оставлен `[ ]` — блок правит человек). План прошёл 2 раунда ревью `plan-reviewer` (раунд 1 — блокеры по командам «Порядка работ», `index.css`/`theme/terminal.html`, грепу без `docs/` и проверке тега; раунд 2 — вердикт «готов»); статус плана `done`, все 10 шагов `[x]`. Ответы владельца 2026-12-19 внесены: Roboto для `p` (не удалять импорт); uiu изменения публиковать в `origin/master`, тег semantic-release закрепить в сабмодуле owo.
- uiu: синхронизирован `origin/master` merge-ом (`04e5304`), ветка `fix/owo-source-of-truth`; коммит `25000f0` `fix(styles): own owo.css source of truth and fix code, Roboto, hr`; merge в `master` — `20c9cca`; push `origin master`; CI GitHub Actions run `50502969270` (`Semantic Release`, `Deploy to GitHub Pages`) success; semantic-release выпустил `v0.11.1` на `20c9cca`; Pages задеплоен; локальная ветка удалена. Правки: `owo.css` — источник правды (шапка, импорты только Roboto Condensed и Roboto), `p` с `font-family: "Roboto", "Helvetica Neue", sans-serif`, `pre { font-size: 1.6rem }`, `code { font-size: 1em; font-family: "Roboto Condensed", "Helvetica Neue Condensed", sans-serif }`, `hr`/`.hr_fieldset` без `grid-column` + `.grid > hr, .grid > .hr_fieldset { grid-column: 1 / -1 }`, удалены Iosevka-импорт/override и весь блок `DEVIATIONS`, удалены `scripts/sync-owo.sh` и `scripts/owo-deviations.css`; Iosevka сохранена для `ai-generated.css` kbd (`@import url("assets/fonts/iosevka.css")`) и превью `theme/scale.html`/`theme/terminal.html` (`<link ... iosevka.css>`); обновлены `README.md`, `index.css`, `index.html`, `theme/palette.css`, `packages/theme-gen/test/theme.test.ts`, макет файлового дерева в `theme/terminal.html`; исторические `docs/` не переписывались.
- owo: ветка `feat/styles-from-uiu` от свежего `origin/master` (`a49b6cef`); коммиты: `547c06ea docs(journal): add styles from uiu plan`, `be6a3097 feat(styles): consume styles from uiu submodule`, `1c275c8b fix(docker): fail build when uiu submodule is missing`, `b21ea160 docs(journal): record styles from uiu`, `b7cf1185 docs(journal): note docker submodule guard`; merge `--no-ff` в `master` — `e00b3141` (`Merge branch 'feat/styles-from-uiu'`); push `origin master`; локальная ветка удалена. Подключён git submodule `web/static/uiu` (`https://github.com/iwwwanow/uiu.git`) на теге `v0.11.1` (`20c9cca50af569e734d4821e794312d839068ff2`); `web/static/css/index.css` — одна строка `@import url("/static/uiu/owo.css");`, старые CSS-файлы (`reset/scrollbar/layout/font/hr/border`, `constants/`, `fragments/`, `components/`) удалены; `.github/workflows/release.yml` — `submodules: true` в чек-аутах jobs `test`, `release` (с `fetch-depth: 0`) и `docker`; `.gitignore` — `/docker-compose.override.yml`; `scripts/smoke-container.sh` проверяет импорт `/static/uiu/owo.css` в `index.css`, непустой `/static/uiu/owo.css` и токен `--WHITE`; `README.md` (Development: `git submodule update --init`, источник стилей, пример gitignored `docker-compose.override.yml` с `../iwwwanow_uiu:/var/www/owo/static/uiu` для `air`, обновление указателя на тег) и `CLAUDE.md` (раздел Styles) обновлены; `Dockerfile` — после `COPY . .` добавлен `RUN test -s /app/web/static/uiu/owo.css` (fail-fast при неинициализированном сабмодуле, принято по ревью кода).
- Журнал: шесть backlog-заметок обновлены датированными абзацами 2026-12-19 (`uiu-source-of-truth`, `styles-from-uiu-submodule`, `dev-override-mount-uiu`, `code-font-size-compounds`, `roboto-imported-unused`, `hr-standalone-component`); создан дневник реализации `journal/diary/2026-12-19_styles-from-uiu.md`; план `status: done`; ссылка в мастер-плане есть.

## Решения и причины

- Источник правды — uiu `owo.css`; submodule на https-URL и релизном теге; uiu публикуется через `origin/master`, тег создаёт semantic-release (`v0.11.1`); Roboto назначен `p` (владелец 2026-12-19); `code` font-size исправлен встроенно (`pre 1.6rem`, `code 1em`), `code` — Roboto Condensed (решение 2026-12-15), Iosevka вне дизайн-системы owo; `hr` разделён CSS-правилом без изменения шаблона; `submodules: true` во всех трёх checkout по мастер-плану; smoke расширен без CSS-фреймворков; dev override gitignored и описан; Dockerfile fail-fast принят по ревью.
- Отклонённые варианты — см. план (sync-скрипт, CDN, npm, subtree, SSH URL, default-ветка вместо тега, удалить импорт Roboto, оставить Iosevka/deviations, менять шаблон hr, ограничиться старым smoke, force push/rebase, трогать инфраструктуру).

## Проверки

- `git diff --check` clean; в uiu греп `sync-owo.sh|copied 1:1|Roboto Mono` вне `docs/` пустой; в `owo.css` нет Iosevka/Roboto Mono; `pnpm theme:test` uiu локально не запускался (нет bun/pnpm; node v22.22.1; node_modules нет; логика theme-gen не менялась); `bash -n scripts/smoke-container.sh`; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`, `coverage.out` удалён; `docker build -t owo .` (до и после Dockerfile guard); `./scripts/smoke-container.sh owo:latest` — `container smoke passed` (оба раза).
- Computed-стили в headless Chrome на локальном сервере (`PORT=18081` с `TEMPLATES_DIR=web/templates PUBLIC_DIR=./test/uploads STATIC_DIR=./web/static CACHE_DIR=./tmp/cache`): `p` — Roboto 16px, inline `code` в `p` — 16px Roboto Condensed, `pre` — 16px, `code` в `pre` — 16px Roboto Condensed, `.grid > .hr_fieldset` — `column 1 / -1`, `.hr_fieldset`/`hr` в обычном блоке — `auto`, `css_loaded: 1`.
- Ревью `code-reviewer` — блокеров нет, принят fail-fast в Dockerfile (`1c275c8b`), остальные low/info (`.dockerignore` отсутствует, весь публичный uiu доступен под `/static/uiu/`, `.prettierignore` не добавлен, `submodules: true` в release-job оставлен по мастер-плану) — принятые/необязательные замечания.
- CI owo run `50503647808` — `Test`, `Release`, `Build and Push Docker Image` success (6m03s); semantic-release выпустил `v2.2.0` (`2026-12-19T15:16:40Z`, https://github.com/iwwwanow/owo/releases/tag/v2.2.0), образ запушен в GHCR.

## Подводные камни

- Неинтерактивному git на desktop-hyper нужен `export SSH_AUTH_SOCK=/run/user/1000/openssh_agent` для подписи коммитов и push (первый merge-коммит uiu без экспорта упал на askpass).
- uiu `master` разошёлся с origin — merge, не rebase.
- `git submodule status` показывает SHA/describe от аннотированного тега (`v0.2.0-38-g20c9cca`), фактический тег — `git -C web/static/uiu describe --tags` → `v0.11.1`.
- Без сабмодуля `docker build` раньше молча собирался без стилей — закрыто `test -s` в Dockerfile и smoke-проверкой.
- Submodule кладёт весь публичный repo uiu в образ/статику (осознанно).
- Удаление Iosevka-импорта из `owo.css` требовало сохранить kbd и theme previews.
- `.prettierignore`/`.dockerignore` не добавлены; uiu `theme-gen` тесты локально не запускались; визуальный smoke сделан computed-стилями headless Chrome.
- При switch с ветки с незакоммиченным сабмодулем git предупредил `unable to rmdir web/static/uiu`, после merge статус чистый.

## Остаток

- Пункты 4–12 мастер-плана не начаты; следующий — пункт 4 P1 (конфиг uploads, дочерний план + отдельная ветка).
- `iwwwanow_infrastructure` не менялась, прод остаётся на `ghcr.io/iwwwanow/owo:1.12.0` (выкат 2.x — отдельная инфраструктурная задача).
- Контейнерный smoke всё ещё не подключён к CI (пункт 12).
- uiu опубликован до `v0.11.1`; локальные ветки пункта удалены.
