---
status: done
topics: [badges, cards, templates, tests]
---
# 2026-12-20 — бейджи типов файлов md/css/js

## Что сделано

- Ветка `feat/file-type-badges` от свежего `origin/master` (`cac19a3f`), влита `--no-ff` в `master`, запушена, удалена.
- `internal/site/model.go`: в `ChildResource` добавлено поле `Badge string`.
- `internal/site/service.go`: в `toChildResource` для `resource.Kind == content.KindText` заполняется `Badge` — расширение без ведущей точки в нижнем регистре (`strings.ToLower(strings.TrimPrefix(filepath.Ext(resource.Name), "."))`); для пустого расширения и остальных видов (`directory`, изображения, видео, `.link`, прочие) — пусто. `ID`/`Path`/`Title`/`IsDir` и маркеры `.`/`!`/`#` не менялись.
- `web/templates/components/card.component.html.tmpl`: для директорий остаётся `<h6 class="card__dir-badge border_dashed">directory</h6>`; для не-директории с `.Badge` выводится `<h6 class="card__dir-badge border_dashed">{{ .Badge }}</h6>`. Стили `uiu` и сабмодуль не затронуты, новые классы не заводились.
- Тесты: `internal/site/service_test.go` (`TestResourcePageBadges`: `md`/`css`/`js`/`txt`/`json`/`html`, скрытый/`#`/`!` текстовые файлы, пустое расширение, директория/картинка/видео/`.link`/бинарник); `internal/render/renderer_test.go` (`TestRenderResourcePageBadges`: бейджи, `directory`, отсутствие бейджа без `Badge`, `card--span-2` и обложка не сломаны); `internal/server/badges_test.go` (GET `/`: бейджи `md`/`css`/`js`, `directory`, у картинки бейджа нет, URL карточек прежние).
- `README.md` (раздел Naming conventions: бейдж-расширение у текстовых карточек) и `CLAUDE.md` (file system conventions: `KindText` → `card__dir-badge`, без uiu) обновлены.

## Решения и причины

- Текстовый бейдж-расширение через существующий класс `card__dir-badge border_dashed` — решение владельца 2026-12-20; без изменений `uiu` и релиза сабмодуля. Отклонены цветная плитка с новым классом и Nerd Font/иконки.
- Бейдж не отдельная часть модели `content`: вычисляется в `site.toChildResource` по имени, покрывает все `KindText` (`.md/.css/.js/.txt/.csv/.json/.xml/.html`).

## Проверки

- `go test -race -coverprofile=coverage.out ./internal/content ./internal/site ./internal/render ./internal/server` — 100% по пакетам, `total: (statements) 100.0%`; `coverage.out` удалён.
- `go vet ./...`, `go build ./...`, полный `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`.
- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.

## Подводные камни

- Скрытые (`.hidden.md`) и маркерные (`!top.js`, `#old.css`) текстовые ресурсы тоже получают бейдж по расширению; заголовок маркерных карточек по-прежнему без `!`/`#`.
- Шаблоны `*.html.tmpl` не покрыты `.prettierrc`, форматировались вручную в стиле существующих.

## Остаток

- Следующие подфичи плана: завершение видео, периодическая чистка кэша; затем финальная проверка и закрытие пункта 6.
