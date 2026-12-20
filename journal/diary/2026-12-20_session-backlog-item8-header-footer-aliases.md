---
status: done
topics: [session, templates, aliases]
---
# 2026-12-20 — сессия: пункт 8 мастер-плана (header/footer и алиасы), итог

## Что сделано

- Пункт 8 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md` закрыт по плану `journal/plans/2026-12-20_extensible-header-footer-aliases.md` (`status: done`, все 8 шагов `[x]`). Ссылка `План: journal/plans/2026-12-20_extensible-header-footer-aliases.md` в пункте 8 на месте, чекбокс `[ ]` мастер-плана не изменён; пункты 13–16 (git-интеграция, админка, community-js-scripts, js-server-scripts) и старые dropped-записи не трогались.
- `feat/extensible-header-footer`: коммиты `801a5583 feat(templates): support extensible header and footer`, `32691172 docs(journal): record header/footer implementation`; merge `--no-ff` `729698c0` (вошёл в релиз `v2.8.0`). Реализованы `.meta/header.md|html` и `.meta/footer.md|html` только для собственной страницы директории; корневой конфиг получил вложенные `header.extend-content`/`footer.extend-content` (default `false`, строгий JSON/YAML); `.md` рендерится `MarkdownToHTML`, `.html` inline без санитайзера, порядок md → html; расширения внутри `<header>` после ссылки-названия и внутри `<footer>` после разделителя перед `owo builded`; error-страницы и разметка без флагов/файлов не меняются; наследование не реализовано (backlog `journal/backlog/2026-12-20_header-footer-inheritance.md`). Подробности — `journal/diary/2026-12-20_extensible-header-footer.md`.
- `feat/resource-aliases`: коммит `19bde10f feat(content): support symlink resource aliases`; merge `--no-ff` `555034af`. Симлинки в uploads работают как алиасы ресурсов без копирования байтов: HTML/API/`?static` отдают цель без 302; имя/путь/ID/маркеры/`hide-items` — от алиаса, тип/содержимое/обложка/описание/бейдж — от цели; файлы и директории поддержаны; цель проверяется через `filepath.EvalSymlinks` внутри `PUBLIC_DIR`, внешние/битые/циклические (включая симлинки на предок/`.` ) скрываются с warning; `?static`/resize/backup проверяют реальную цель, backup пропускает внешние/битые/каталожные симлинки; `.link`, `.meta/index.link`, `KindLink`, `LinkTarget`, `StaticLinkName`, `ResourceLink`, `FileLinkTarget` и редиректы удалены, `.link` стал обычным файлом. Подробности — `journal/diary/2026-12-20_resource-aliases.md`.
- Документация: `README.md` (header/footer, флаги, раздел `Aliases (symlinks)` и SFTP CLI, удаление `.link`-редиректов), `CLAUDE.md` (конфиг, `.meta`, симлинки, серверная валидация), `docs/styling-guide.md` (раздел `index.link` заменён на симлинки-алиасы на русском). `scripts/smoke-container.sh` проверяет header/footer, SFTP `symlink`, alias HTML/API/`?static` без редиректа и `.link`/`.meta/index.link` как обычные файлы. `uiu`/сабмодуль и `iwwwanow_infrastructure` не изменялись.
- Решения владельца 2026-12-20 (из планирующей сессии) реализованы без открытых вопросов; оба diff прошли ревью субагента `code-reviewer`: для header/footer исправлены `null`-асимметрия JSON/YAML и мёртвое поле `ErrorPageData.Footer`; для алиасов добавлено отклонение симлинков на предок/`.` как циклов.

## Решения и причины

- Header/footer переиспользуют существующие `content`/`site`/`render` и шаблоны; одна точка входа CSS/JS — `index.css`/`index.js`, без новых классов/uiu-изменений и зависимостей.
- `null` во вложенных `header`/`footer` трактуется как пустой объект (`false`) в JSON и YAML одинаково; неизвестные ключи и неверные типы — ошибка парсинга конфига.
- Алиасы на симлинках заменяют `.link`-редиректы осознанным breaking-изменением: `.link`/`.meta/index.link` больше не спец-формат; старые воркспейсы переводятся на симлинки.
- Циклы-предки (`x -> .`, `up -> ..`) отклоняются в `ResolveWithinRoot`, иначе `/_loop/_loop/...` создавал бы бесконечные URL и записи resize-кэша; `filepath.Walk` в backup не обходит симлинк-директории.
- SFTP GUI file explorer не умеет создавать симлинки, SSH shell закрыт `internal-sftp`; способ создания — SFTP CLI `symlink target alias`, будущий UI — в backlog админки.

## Проверки

- Финальный набор на `master`: `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `docker build -t owo .` и `./scripts/smoke-container.sh owo:latest` — успешно (включая header/footer, SFTP `symlink`, alias HTML/API/`?static`, `.link` без редиректа и graceful stop/restart).
- CI на `master`: merge header/footer `729698c0` — run `50638122053` success (тег `v2.8.0`); merge алиасов `555034af` — run `50640287877` success (тег `v2.9.0`); финальный docs-коммит закрытия запушен (docs-only, без релиза). Локальные ветки `feat/extensible-header-footer` и `feat/resource-aliases` удалены.

## Подводные камни

- Header/footer: `.md`/`.html` читаются через `Reader.ReadFile` только при включённом флаге, ошибки чтения тихо оставляют расширение пустым; `errorPageProps` в `render` несёт нулевые расширения, чтобы error-шаблон не менялся.
- Алиасы: `Store.Resource` резолвит цель через canonical path и оборачивает её, подменяя `Path`/`FullPath`/`Name` алиасом и сохраняя `TargetName` для бейджа; `Store.SetLogger` вызывается в `server.New`; `?static`/resize отдают/резолвят canonical target с Content-Type по расширению цели.
- В smoke добавлены `.link`-файлы и `.meta/index.link` в стенд, чтобы явно проверять отсутствие старых редиректов.

## Остаток

- Git-интеграция вынесена владельцем в пункт 13 мастер-плана (`journal/backlog/2026-12-20_git-integration.md`, `journal/backlog/2026-12-20_git-integration-2.md`); админка/community-js-scripts/js-server-scripts — пункты 14–16; наследование header/footer — отдельный backlog `journal/backlog/2026-12-20_header-footer-inheritance.md`; breaking `?static` → `/uploads/{path}` — отдельное решение владельца (`journal/backlog/2026-12-15_api-routes.md`); оповещение об ошибках конфига uploads — отдельная задача. Открытых вопросов по пункту 8 нет.
