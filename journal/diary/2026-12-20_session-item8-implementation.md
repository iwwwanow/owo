---
status: done
topics: [session, templates, aliases]
---
# 2026-12-20 — сессия: реализация пункта 8 (header/footer и алиасы)

## Что сделано

- Пункт 8 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md` закрыт по плану `journal/plans/2026-12-20_extensible-header-footer-aliases.md`: план переведён в `status: done`, все 8 шагов отмечены `[x]`. Ссылка на план в пункте 8 мастер-плана на месте, чекбокс `[ ]` пункта 8 не менялся (по правилу мастер-плана); пункты 13–16 и старые dropped-записи не затрагивались.
- Ветка `feat/extensible-header-footer` (от `origin/master`): коммит `801a5583 feat(templates): support extensible header and footer`, docs-коммит `32691172 docs(journal): record header/footer implementation`, merge `--no-ff` `729698c0` (релиз `v2.8.0`). Реализованы `.meta/header.md|html` и `.meta/footer.md|html` только для собственной страницы директории; вложенные флаги корневого uploads-конфига `header.extend-content`/`footer.extend-content` (default `false`, строгий JSON/YAML); `.md` через `MarkdownToHTML`, `.html` inline как доверенный сырой HTML без санитайзера, порядок md → html; header-расширение внутри `<header>` после ссылки-названия, footer-расширение внутри `<footer>` после разделителя перед `owo builded`; без флагов/файлов и на error-страницах разметка прежняя; наследование не реализовано, вынесено в `journal/backlog/2026-12-20_header-footer-inheritance.md`. Подробности — `journal/diary/2026-12-20_extensible-header-footer.md`.
- Ветка `feat/resource-aliases` (от свежего `origin/master`): коммит `19bde10f feat(content): support symlink resource aliases`, merge `--no-ff` `555034af` (релиз `v2.9.0`). Симлинки в uploads — алиасы ресурсов без копирования байтов: HTML/API/`?static` отдают содержимое цели без 302; имя/путь/ID/маркеры (`.`/`!`/`#`/`_`, `hide-items`) — от алиаса, тип/контент/обложка/описание/бейдж — от цели; файлы и директории поддержаны; цель проверяется через `filepath.EvalSymlinks` внутри `PUBLIC_DIR`; внешние/битые/циклические симлинки, включая симлинки на предок/`.` (self-loop/`up -> ..`), скрываются с warning; `?static`/resize отдают canonical target с Content-Type по расширению цели; backup не выходит за root, пропускает битые/внешние/каталоговые симлинки и не обходит их рекурсивно; `.link`, `.meta/index.link`, `KindLink`, `LinkTarget`, `StaticLinkName`, `ResourceLink`, `FileLinkTarget` и редиректы удалены, `.link` стал обычным файлом. Подробности — `journal/diary/2026-12-20_resource-aliases.md`.
- Документация и smoke: `README.md` (header/footer, флаги, раздел `Aliases (symlinks)`, SFTP CLI `symlink target alias`, удаление `.link`-редиректов), `CLAUDE.md` (конфиг, `.meta`, симлинки, серверная валидация), `docs/styling-guide.md` (раздел `index.link` заменён на симлинки-алиасы на русском); `scripts/smoke-container.sh` проверяет header/footer, SFTP `symlink`, alias HTML/API/`?static` без редиректа и `.link`/`.meta/index.link` как обычные файлы.
- Ревью: оба diff прошли `code-reviewer`; для header/footer исправлены `null`-асимметрия JSON/YAML (null = пустой объект/false в обоих форматах) и мёртвое поле `ErrorPageData.Footer`; для алиасов добавлено отклонение симлинков на предок/`.` как циклов. Ревьюер отметил незакрытые неблокирующие замечания: дублирование байтов внутренних симлинк-файлов в backup и двойной учёт лимита, ограничение симлинков также для `STATIC_DIR`, TOCTOU на контролируемой ФС, лишние syscalls на больших листингах.
- Финальный docs-коммит закрытия: `a5f310d3 docs(journal): close extensible header/footer and aliases item` (создал `journal/diary/2026-12-20_session-backlog-item8-header-footer-aliases.md` и обновил план). Обе локальные ветки удалены после merge.

## Решения и причины

- Header/footer: одна точка входа CSS/JS (`.meta/index.css`/`index.js`), без новых классов/uiu-изменений и зависимостей; `.html` inline без санитайзера — uploads доверенный источник; `null` во вложенных ключах трактуется как пустой объект в JSON/YAML одинаково.
- Алиасы: симлинки вместо `.link`-редиректов — осознанное breaking-изменение, старое поведение `.link` не сохраняется; циклы-предки (`x -> .`, `up -> ..`) отклоняются в `ResolveWithinRoot`, иначе `/_loop/_loop/...` создавал бы бесконечные URL и записи resize-кэша; `filepath.Walk` в backup не обходит симлинк-директории; SFTP GUI не умеет создавать симлинки, SSH shell закрыт `internal-sftp`, создание — SFTP CLI `symlink target alias`, будущий UI — в backlog админки (`journal/backlog/2026-12-20_admin-panel.md`).

## Проверки

- Финальный набор на `master`: `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `docker build -t owo .` и `./scripts/smoke-container.sh owo:latest` — успешно (header/footer, SFTP `symlink`, alias HTML/API/`?static`, `.link` без редиректа, graceful stop/restart). До этого также собирались/проходили образы `owo:item8-header-footer` и `owo:item8-aliases`.
- CI на `master`: merge header/footer `729698c0` — run `50638122053` success, тег `v2.8.0`; merge алиасов `555034af` — run `50640287877` success, тег `v2.9.0`; финальный docs-коммит `a5f310d3` — run `50640788476` success (docs-only, без релиза).
- Окружение: репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD `a5f310d3` (`docs(journal): close extensible header/footer and aliases item`), `origin/master` совпадает, рабочее дерево чистое; последние теги `v2.9.0`, `v2.8.0`, `v2.7.0`; сабмодуль `web/static/uiu` и `iwwwanow_infrastructure` не изменялись.

## Подводные камни

- Header/footer: `.md`/`.html` читаются через `Reader.ReadFile` только при включённом флаге; ошибки чтения тихо оставляют расширение пустым; `errorPageProps` в `render` несёт нулевые расширения, чтобы error-шаблон не менялся; новые шаблоны не добавлялись, `templateFiles`/`testTemplateFiles` не менялись.
- Алиасы: `Store.Resource` резолвит цель через canonical path и оборачивает её, подменяя `Path`/`FullPath`/`Name` алиасом и сохраняя `TargetName` для бейджа; `Store.SetLogger` вызывается в `server.New`; `filepath.EvalSymlinks` не считает циклом симлинк на `.`/предка — нужна дополнительная проверка реального родителя; `os.Stat`/`http.ServeFile` следуют по симлинкам, поэтому валидация обязательна в `Store`, `?static`, resize и backup.
- Push на desktop-hyper требует `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`; docs-only push не выпускает релиз; force push запрещён.

## Остаток / следующий шаг

- Пункт 8 закрыт, открытых вопросов по нему нет.
- Следующий по мастер-плану — пункт 9 (P2: homepage, Code, About и компоненты): нужен новый датированный дочерний план со ссылкой на старый `journal/plans/2026-04-01_homepage-pages.md` (старый пометить `dropped`), согласование с владельцем до кода, затем отдельные ветки по фичам.
- Отложенные задачи: git-интеграция (пункт 13; `journal/backlog/2026-12-20_git-integration.md`, `journal/backlog/2026-12-20_git-integration-2.md`), админка (пункт 14), community-js-scripts (пункт 15), js-server-scripts (пункт 16); наследование header/footer (`journal/backlog/2026-12-20_header-footer-inheritance.md`); breaking `?static` → `/uploads/{path}` (`journal/backlog/2026-12-15_api-routes.md`); оповещение об ошибках конфига uploads — отдельная задача.
