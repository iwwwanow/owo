---
status: done
topics: [aliases, symlinks, content, server]
---
# 2026-12-20 — алиасы ресурсов на симлинках, удаление `.link` (пункт 8, фазы 5–7)

## Что сделано

- Реализованы симлинки-алиасы и удалён `.link`-костыль по плану `journal/plans/2026-12-20_extensible-header-footer-aliases.md` (фазы 5–7).
- `internal/content`: удалены `KindLink`, `LinkTarget`, `StaticLinkName`, `ResourceLink`, `FileLinkTarget` и обработка `.link` (`.link` классифицируется как обычный файл `KindOther`); в `Resource` добавлено `TargetName` — имя цели для бейджа, при этом `Name`/`Path` остаются алиасом; `Store` получил `SetLogger` и предупреждает о невалидных симлинках; `ResolveWithinRoot` через `filepath.EvalSymlinks` проверяет, что реальная цель остаётся внутри root, возвращает цель относительно root и отклоняет симлинки на собственный предок/каталог (self-loop/`up -> ..`), чтобы не было бесконечных URL/кэша; алиас загружает метаданные/статику/тип цели, но сохраняет имя, путь и `FullPath` алиаса; внешние, битые и циклические симлинки скрываются из `Resource`/`Children` с warning; `.link` больше не спец-формат.
- `internal/site`: убрана специальная обработка `KindLink`; бейдж текстового ресурса берётся из `TargetName` (цели), заголовок/путь/ID и маркеры (`.`/`!`/`#`/`_`, `hide-items`) — от имени алиаса.
- `internal/server`: удалён `redirectLink`; `?static`/resize проверяют реальную цель через `ResolveWithinRoot` и отдают цель без 302 (включая Content-Type по расширению цели); `handleResource`/API/HTML работают через `Store.Resource`; backup пропускает битые и внешние симлинки с warning, не спускается в симлинк-директории, а валидный внутренний симлинк-файл кладёт в архив содержимое цели под именем алиаса; `Store` получает logger сервера.
- Удалены старые `.link`-редиректы и тесты; в `internal/server/helpers_test.go` вместо `.link`-фикстур созданы симлинк-алиасы файла и директории. Новые тесты: `internal/content` (валидные алиасы файла/директории/без расширения/self-loop, цель внутри root, внешние/битые/циклы, метаданные/обложка/бейдж/описание от цели, `.link` — обычный файл, `ResolveWithinRoot`), `internal/site` (маркеры, `TargetName`-бейдж), `internal/server` (`aliases_test.go`: HTML/API/`?static`/resize без редиректа, директория-алиас с `.meta`, маркеры/hide-items на алиасах, недоступность внешних/битых/циклов с warning, `.link`/`.meta/index.link` как обычные файлы, backup без выхода за root); покрытие 100%.
- `scripts/smoke-container.sh`: создаёт `.link`/`.meta/index.link` и симлинк через SFTP CLI `symlink`, проверяет HTML/API/`?static` алиаса без редиректа, совпадение байтов с целью и отсутствие редиректов у `.link`; smoke на собранном образе пройден.
- Документация: `README.md` (раздел `Aliases (symlinks)`, SFTP CLI, удаление `.link`-редиректов), `CLAUDE.md` (контент/сервер/симлинки), `docs/styling-guide.md` (раздел `index.link` заменён на симлинки-алиасы на русском).
- Код-коммит ветки `feat/resource-aliases` — `feat(content): support symlink resource aliases`; ветка влита в `master` merge-ом `--no-ff` и запушена.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `bash -n scripts/smoke-container.sh` — ок.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `docker build -t owo:item8-aliases .` и `./scripts/smoke-container.sh owo:item8-aliases` — успешно (включая SFTP `symlink`, alias HTML/API/static и `.link` без редиректа).
- Ревью субагентом `code-reviewer`: блокирующих замечаний нет; исправлено замечание о симлинках на предок/`.` (теперь отклоняются как цикл с warning, тесты `self-loop`/`nested/up` и backup), остальные замечания (дублирование байтов алиасов в backup, ограничение симлинков и для `STATIC_DIR`, TOCTOU, лишние syscalls) признаны не блокирующими для контролируемой ФС/владельца.

## Подводные камни

- `os.Stat`/`http.ServeFile` следуют по симлинкам, поэтому все точки чтения (`Store`, `?static`, resize, backup) проверяют реальную цель через `filepath.EvalSymlinks` и `filepath.Rel`; симлинк-директории в backup не обходятся.
- `Resource.TargetName` нужен, потому что `Name`/`Path` должны остаться алиасом (заголовок, ID, маркеры), а `Kind`/`Static`/`Meta` и бейдж — прийти от цели; для обычных ресурсов `TargetName` совпадает с `Name`.
- `Store.SetLogger` вызывается в `server.New`, поэтому предупреждения о невалидных симлинках идут в лог сервера; при тестах, меняющих `s.logger`, нужно обновлять и `s.store.SetLogger`.
- `filepath.Walk` не спускается в симлинк-директории, но мог бы открыть цель симлинк-файла; backup теперь резолвит цель, пропускает внешние/битые и каталоги-симлинки с warning.
- `filepath.EvalSymlinks` не считает циклом симлинк на `.` или каталог-предок; `ResolveWithinRoot` дополнительно сверяет реального родителя: такие алиасы отклоняются, иначе `/_loop/_loop/...` плодил бы бесконечные URL и записи resize-кэша.
- SFTP GUI file explorer не умеет создавать симлинки; в smoke и документации используется SFTP CLI `symlink target alias` (SSH shell закрыт `internal-sftp`).

## Остаток

- Финальная проверка пункта 8 и закрытие плана/пункта 8 — фаза 7 (шаг 8): `gofmt`, `git diff --check`, `go vet`, `go build`, `go test -race -coverprofile=coverage.out ./...`, `docker build -t owo .`, `./scripts/smoke-container.sh owo:latest`, итоговый дневник, план `status: done`, шаги `[x]`, ссылка в пункте 8 мастер-плана и нетронутый чекбокс `[ ]`.
- Git-интеграция (пункт 13), админка/community-js-scripts/js-server-scripts (14–16), наследование header/footer, breaking `?static` → `/uploads/{path}`, оповещение об ошибках конфига uploads — не затрагивались.
