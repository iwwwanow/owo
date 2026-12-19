---
status: done
topics: [naming, ordering, templates, tests]
---
# 2026-12-19 — нейминг и порядок

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 5)

## Что сделано

- В начале сессии: owo `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD и `origin/master` на `da546cc3` (`docs(journal): log backlog item 4 session diary`), рабочее дерево чистое; последний тег `v2.3.0`; пункт 4 закрыт, `web/static/uiu` — сабмодуль на `v0.11.1`.
- Создан дочерний план `journal/plans/2026-12-19_naming-and-order.md` через `log-work-plan` без `master` (строка `Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 5)`, в пункт 5 мастер-плана добавлена ссылка `План: journal/plans/2026-12-19_naming-and-order.md`, чекбокс `[ ]` не тронут). План прошёл 2 раунда `plan-reviewer`: раунд 1 «готов с правками» (percent-encoding ID маркеров `!`→`%21`, `#`→`%23`, формулировка `hide-items` — скрывает `.`-детей на любой странице, а не только в корне; сброс `Expanded` на `_`-странице; тест страницы только с `#`; README про `%23` и первый символ маркера; откат после push только новым коммитом), раунд 2 «готов» (подтверждены encoding/маршрутизация, uiu классы, ссылка в мастер-плане; приняты байтовый порядок `os.ReadDir` в тестах и тест `_!x`/`!.x`). План `status: done`, все 10 шагов `[x]`.
- Ветка `feat/naming-order` от свежего `origin/master` (`git fetch origin && git switch -c feat/naming-order origin/master`); коммиты: `7fa392fc docs(journal): add naming and order plan`, `4b4dedcf feat(site): support naming markers and resource ordering`; коммит дневника — следующим docs-коммитом в ветке.
- `internal/site/model.go`: `ChildResource.Expanded` (класс `card--span-2` для `!`), `ChildResource.DividerBefore` (HR перед первым обычным файлом), `Section.Demoted []ChildResource`, `PageData.DemotedResources []ChildResource`.
- `internal/site/service.go`: `resourceGroups` (`boosted`, `dirs`, `files`, `demoted`, `newResourceGroups`, `add`, `visible`). Маркер — только первый символ имени: `.` по-прежнему в `HiddenResources` (при `HideItems` не добавляется на любой странице; `.`-внуки секций пропускаются безусловно); `_`-директория — прежняя секция (label без `_`, дети секции сортируются теми же группами, `#` — в `Section.Demoted`, `.` пропускаются); `!` — boosted (`Title` без одного `!`, `Expanded: true`, `Path`/`ID` с маркером), `#` — demoted (`Title` без одного `#`, `Path`/`ID` с маркером), остальное — `dirs`/`files`; `.link` сохраняет обрезку суффикса `.link` (`!a.link` → `a`). `visible()` собирает `boosted + dirs + files` (порядок внутри групп — исходный `os.ReadDir`), копирует `files` и ставит `DividerBefore` первому обычному файлу при наличии обычных директорий; пустые срезы инициализированы. Для `_`-страницы `Resources` и `DemotedResources` переносятся в `HiddenResources` (порядок: уже собранные `.`-скрытые, затем `Resources`, затем `DemotedResources`), у переносимых сбрасывается `Expanded`, видимые списки очищаются.
- `internal/render/renderer.go`: `pageProps`/`RenderResourcePage` пробрасывают `DemotedResources` (и `Section.Demoted` через `Sections`).
- `web/templates/components/card.component.html.tmpl`: `card__wrapper border_light` + ` card--span-2` при `.Expanded`.
- `web/templates/fragments/content.fragment.html.tmpl`: `{{ template "hr" "" }}` при `.DividerBefore` в основном списке и внутри секции; после каждой секции при `.Demoted` — `div#grid-{{ .Slug }}-demoted.grid.grid--hidden`; после секций при `.DemotedResources` — `div#grid-demoted.grid.grid--hidden`; `grid-hidden` остаётся последней; при отсутствии видимых `Resources` `grid-common` не выводится.
- Тесты: `internal/site/service_test.go` — существующие проверки инициализации срезов дополнены `DemotedResources`; новые `TestResourcePageNamingMarkersAndOrdering` (`!` файл/директория/`.link`/`!.dotname`, `#` файл/директория/`.link`, порядок `!` → dirs → files, `Expanded`, `DividerBefore`, очистка Title, Path/ID percent-encoded, скрытый `.hidden`), `TestResourcePageDividerOnlyBetweenDirsAndFiles` (files-only/dirs-only без разделителя, mixed с разделителем), `TestResourcePageSectionMarkersAndSeparation` (`_!x` — label `!x`, boosted/dirs/files/Divider, `Section.Demoted`, пропуск `.skip.txt`, пустая секция с инициализированными срезами), `TestResourcePageUnderscoreMovesDemotedAndResetsExpanded` (порядок hidden: `.hidden`, `top`, `note`, `bottom`; `Expanded` сброшен), `TestResourcePageMarkersWithHideItems` (оба состояния конфига с `!`/`#`/`.`); `internal/render/renderer_test.go` — проверка отсутствия лишнего `<hr text="footer" />` без файлов, `TestRenderResourcePageNamingMarkers` (класс `card--span-2`, 2 разделителя, порядок секций/demoted/hidden, id demoted-сеток), `TestRenderResourcePageOnlyDemoted` (нет `grid-common`, есть `grid-demoted`); `internal/server/naming_test.go` — `TestNamingMarkersPageRendering`: temp uploads с `!top.txt`, `#bottom.txt`, `.hidden.txt`, `plain.txt`, `folder/`, проверка HTML-порядка и классов/ID (`card-%21top.txt`, `card-%23bottom.txt`), HR между `card-folder` и `card-plain.txt`, прямые URL `/%21top.txt?static`, `/%23bottom.txt?static`, страницы `/%21top.txt`, `/%23bottom.txt`, `hide-items: true` скрывает только `.hidden.txt` и сохраняет `!`/`#`/порядок.
- `README.md`: раздел `Naming conventions` (`.`, `!`, `#`, `_`-директория; маркер только первый символ; `#` в ручном URL — `%23`; директории перед файлами с HR, бейдж `directory`); `CLAUDE.md`: в file system conventions добавлены правила префиксов, разделения директорий/файлов и `hide-items` на любой странице.
- Журнал: план переведён в `status: done` и шаги `[x]`; создан дневник реализации; ссылка в пункте 5 мастер-плана есть, чекбокс не менялся.

## Решения и причины

- Маркер — только первый символ имени; приоритет `.` > `_`-секция (только директория) > `!` > `#` > обычный dir/file; комбинированные маркеры не поддерживаются (`!.dotname` — boosted с заголовком `.dotname`, не скрыт; `_!x` — секция с label `!x`). Это продолжает существующие правила `.` и `_` без неявных цепочек.
- Для `!`/`#` очищается один ведущий маркер в `Title`, `Path`/`ID` сохраняют фактический путь (percent-encoded через `TransliteratePathSegments`), как путь `_`-директорий сохраняет `_`; маршрутизация и уникальные ID не ломаются.
- Порядок: `!` (boosted) первыми, затем обычные директории, затем обычные файлы (внутри групп исходный порядок `os.ReadDir`), `_`-секции на прежнем месте после основного списка, `#` — в `DemotedResources` после секций, `.` — в `HiddenResources` последней сеткой. `DividerBefore` ставится первому обычному файлу только при наличии обычных директорий (boosted-директории считаются отдельной верхней группой).
- `!` использует существующий класс uiu `card--span-2`; `#` рендерится в отдельной сетке с существующим `grid grid--hidden` (высота 80px); стили/uiu и пункт 3 не менялись, релиз uiu не требовался.
- `_`-страницы сохраняют прежнее поведение (все дети в hidden-сетке) и переносят туда же `#`; `Expanded` сбрасывается, чтобы `card--span-2` не растягивал 80px-строку `grid--hidden`.
- `hide-items` (пункт 4) не меняется: при `true` `.`-дети не добавляются на любой странице, `_`-внуки с `.` пропускаются как раньше; `!`/`#` не затрагиваются.
- Ветка от свежего `master`, Conventional Commits, merge `--no-ff` и push; инфраструктура, uiu/пункт 3, пункт 4 и старые dropped-записи не трогаются.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%` (все пакеты 100%); `coverage.out` удалён.
- `code-reviewer` по диффу: блокеров нет; low-замечания приняты/задокументированы: разделитель только при обычных директориях (boosted — отдельная группа, так в плане), `DividerBefore` на перенесённых `_`-страницей карточках не рендерится, `_!x` label/slug `!x` по правилу первого символа, старые шаблоны без `DemotedResources` потеряли бы `#` (шаблоны поставляются в образе вместе с кодом; в этом репозитории обновлены). Ревьюер не смог запустить тесты (ограничения прав), прогон выполнен родителем.
- HTTP-smoke локальным сервером на временных uploads (`PORT=18082`, `TEMPLATES_DIR=web/templates`): в отданном HTML `card-%21top.txt` (с `card--span-2`) до `card-folder` до `card-plain.txt`, `<hr text="footer" />` между `card-folder` и `card-plain.txt`, затем `grid-demoted` с `card-%23bottom.txt`, затем `grid-hidden` с `card-.hidden.txt`; порядок индексов проверен скриптом.
- Визуальный GUI/headless-computed smoke не запускался; классы `card--span-2` и `grid--hidden .card__wrapper` подтверждены статически в `web/static/uiu/owo.css` (v0.11.1).
- Merge в `master`, push, CI и тег релиза фиксируются в дневнике сессии.

## Подводные камни

- `url.PathEscape` кодирует `!` → `%21` и `#` → `%23`, поэтому ID карточек и `href` содержат `%21`/`%23`; `net/http` декодирует `r.URL.Path`, и `ResolveTransliteratedPath` находит исходные имена — прямые URL `/%21...`/`/%23...` работают (покрыто серверным тестом). В ручных ссылках `#` без `%23` браузер примет за фрагмент.
- `os.ReadDir` сортирует имена в байтовом порядке; группы сохраняют исходный порядок, а не пересортировывают по категориям внутри (группы задают категории: `!`, dirs, files, `#`).
- `visible()` копирует `g.files`, чтобы выставить `DividerBefore` только в результирующем срезе и не мутировать исходную группу.
- На `_`-странице `Expanded` сбрасывается в копии элемента цикла (`for _, item := range ...`), иначе `card--span-2` попал бы в `grid--hidden`.
- Шаблоны из `TEMPLATES_DIR` должны соответствовать коду: старый `content.fragment` молча не выведет `DemotedResources` (в образе шаблоны обновляются вместе с кодом).
- Старый план/дневник пункта 4 и dropped-записи не переписывались; config uploads не менялся.

## Остаток

- Пункты 6–12 мастер-плана не начаты; следующий — пункт 6 P1 (обложки и медиа, дочерний план с разбиением на подфичи).
- `iwwwanow_infrastructure` не менялась, прод остаётся на `1.12.0` до отдельной инфраструктурной задачи; открытые вопросы мастер-плана не решались.
