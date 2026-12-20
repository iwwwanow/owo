---
status: done
topics: [covers, content, tests]
---
# 2026-12-20 — fallback-обложка первой картинкой

## Что сделано

- Ветка `feat/cover-fallback` от свежего `origin/master` (`acc3283a`; план `journal/plans/2026-12-20_covers-and-media.md` и ссылка в пункте 6 мастер-плана уже в `master` коммитом `03109e67`, чужая заметка `journal/backlog/2026-12-20_directory-card-styles-markdown.md` в `acc3283a` не трогалась). Ветка влита `--no-ff` в `master`, запушена, локальная ветка удалена.
- `internal/content/meta.go`: `setDirectoryStatic` больше не возвращается рано при отсутствии `.meta` — чтение `index.html/css/js/md` выполняется только при существующем `.meta`, а `CoverPath` определяется независимо: сначала явный `.meta/cover.*` через прежний `findDirectoryCover` (приоритет и список расширений включая видео не менялись), затем новый `findFirstDirectoryImage`. Fallback читает `os.ReadDir(resource.FullPath)` (байтовая сортировка), пропускает директории, имена с ведущей `.` и не-картинки, берёт первый файл с расширением `.jpg/.jpeg/.png/.webp/.gif/.bmp` (без учёта регистра) и возвращает `filepath.Join(resourcePath, file.Name())`; вложенные директории не обходятся, `!`/`#`-картинки участвуют. Если `.meta` — файл, fallback всё равно работает.
- `.link`-наследование в `content.Store.Children` не менялось: собственная fallback-обложка остаётся приоритетной, иначе наследуется обложка цели (включая fallback-цель); `KindImage`/`KindVideo` и `CoverIsVideo` без изменений.
- Тесты: `internal/content/meta_test.go` (`TestDirectoryCoverFallback`: первая картинка без `.meta` и с `.meta` без cover, явные `cover.png`/`cover.mp4` важнее, `.meta`-файл не блокирует, `!`-картинка, скрытые/вложенные/не-картинки, ошибка `ReadDir`); `internal/content/store_test.go` (`.link`-директория наследует fallback цели, собственная fallback-обложка важнее цели); `internal/render/renderer_test.go` (карточка с обложкой содержит resize `src`/`srcset`); `internal/server/cover_fallback_test.go` (GET `/` содержит resize-варианты fallback-обложки и явной `.meta/cover.png`, скрытая картинка не выбирается, GET `/dir` отдаёт 200).
- `README.md` и `CLAUDE.md` кратко дополнены про приоритет `.meta/cover.*` и fallback первой видимой непосредственной картинки.

## Решения и причины

- Fallback только для `KindDir` и только по непосредственным видимым файлам-картинкам в порядке `os.ReadDir`; явная обложка (включая видео) всегда важнее; формат `.meta` и поведение файлов-картинок/видео не менялись.
- `Page.Cover` для директории может теперь заполняться fallback-путём, но дефолтные шаблоны его не используют — поведение страницы не меняется.

## Проверки

- `go test -race -coverprofile=coverage.out ./internal/content ./internal/site ./internal/render ./internal/server` — 100% по каждому пакету, `total: (statements) 100.0%`; `coverage.out` удалён.
- `go vet ./...`, `go build ./...`, полный `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`.
- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.

## Подводные камни

- Ранний `return` в `setDirectoryStatic` при отсутствии `.meta` скрывал бы fallback для таких директорий; `.meta`-файл формально проходит `os.Stat`, поэтому проверки `index.*` просто не находят файлов, а `findDirectoryCover` падает на `ReadDir` и передаёт выбор fallback.
- Скрытые ресурсы `.`-префикса не становятся обложкой; `!`/`#`-картинки — видимые ресурсы и могут.

## Остаток

- Следующие подфичи плана: бейджи md/css/js, завершение видео, периодическая чистка кэша; финальная проверка и закрытие плана.
