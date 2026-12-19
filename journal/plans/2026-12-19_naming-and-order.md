---
status: done
topics: [naming, ordering, content, site, templates]
---
# 2026-12-19 — нейминг и порядок

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 5)

## Порядок работ

1. [x] Создать ветку от свежего `master` и закоммитить план со ссылкой в мастер-плане — `git fetch origin && git switch -c feat/naming-order origin/master`; приёмка: ветка от `origin/master`, в ней план и ссылка `План: journal/plans/2026-12-19_naming-and-order.md` в пункте 5.
2. [x] Расширить модель страницы полями маркеров и групп — `go test ./internal/site`; приёмка: `Expanded`, `DividerBefore`, `DemotedResources` и `Section.Demoted` добавлены, существующие тесты обновлены.
3. [x] Реализовать разбор маркеров, сортировку и разделение файлов/директорий в `site.Service` — `go test -race -coverprofile=coverage.out ./internal/site`; приёмка: `.` скрывает как раньше, `!` идёт первым и помечен expanded, регулярные директории идут перед файлами с разделителем, `#` внизу в compact-группе, `_`-секции и конфиг `hide-items` не сломаны, покрытие 100%.
4. [x] Пробросить новые поля в `render` и обновить шаблоны карточки и контента — `go test -race -coverprofile=coverage.out ./internal/render`; приёмка: `card--span-2` у `!`, разделитель между директориями и файлами, compact-сетки `grid--hidden` для `#` после секций и до скрытых, покрытие 100%.
5. [x] Добавить HTTP-тесты маркеров и проверить неизменность конфига uploads — `go test -race -coverprofile=coverage.out ./internal/server`; приёмка: порядок карточек/классы/разделители в HTML, скрытые и `hide-items` как раньше, прямые URL с маркерами работают, покрытие 100%.
6. [x] Обновить существующую документацию по новым правилам именования — `git diff -- README.md CLAUDE.md`; приёмка: правила `.`/`!`/`#`/`_` и разделение файлов/директорий кратко описаны, лишних документов нет.
7. [x] Проверить реализацию свежим ревью — `code-reviewer` по диффу; приёмка: блокеров нет, принятые замечания исправлены.
8. [x] Прогнать Go-проверки — `go vet ./... && go build ./... && go test -race -coverprofile=coverage.out ./...`; приёмка: всё зелёное, `total: (statements) 100.0%`, `coverage.out` удалён.
9. [x] Обновить журнал — `git diff -- journal`; приёмка: дневник реализации `journal/diary/2026-12-19_naming-and-order.md` создан, план `status: done` и шаги `[x]`, ссылка в мастер-плане есть.
10. [x] Влить ветку в `master`, запушить и дождаться CI — `git switch master && git merge --no-ff feat/naming-order && SSH_AUTH_SOCK=/run/user/1000/openssh_agent git push origin master && gh run list --branch master --limit 1`; приёмка: `origin/master` актуален, рабочее дерево чистое, CI зелёный.

## Цель и приёмка

- Нейминг-маркеры работают для файлов, директорий и `.link`-ресурсов по первому символу имени:
  - `.` — ресурс скрыт: попадает в `HiddenResources` как раньше; `hide-items: true` по-прежнему не добавляет `.`-детей (на любой странице, как в текущем `mapData`); `.`-внуки в `_`-секциях по-прежнему не добавляются.
  - `!` — ресурс поднимается в самое начало списка ресурсов и получает расширенную карточку (класс `card--span-2` из uiu v0.11.1).
  - `#` — ресурс опускается в конец видимого списка и получает укороченную карточку через существующий модификатор сетки `grid--hidden` (высота карточки 80px).
  - Для `!` и `#` отображаемый `Title` очищается от одного ведущего маркера (`!featured` → `featured`, `#old` → `old`, `!a.link` → `a`), `Path` и `ID` карточки сохраняют фактический путь файла/директории (включая маркер) для маршрутизации и уникальности; в `Path`/`ID` маркер percent-encoded (`!` → `%21`, `#` → `%23`), например `card-%21top.txt` и `card-%23bottom.txt`.
- Порядок в основном списке `Resources`: сначала `!`-элементы (в исходном порядке `os.ReadDir`, то есть байтовой сортировке имён), затем обычные директории, затем обычные файлы (внутри группы сохраняется исходный порядок); `_`-секции остаются отдельными блоками на прежнем месте (после основного списка ресурсов). `#`-элементы в `DemotedResources` рендерятся после секций в отдельной сетке `id="grid-demoted"` с классом `grid grid--hidden`; скрытые `.`-элементы остаются последней сеткой `id="grid-hidden"`.
- Директории и файлы визуально разделены: обычные директории всегда идут перед обычными файлами; перед первым обычным файлом, если есть хотя бы одна обычная директория, выводится разделитель существующим компонентом `hr` (без label); карточка директории сохраняет бейдж `directory`. То же правило применяется внутри `_`-секций.
- Внутри `_`-секций дети с `!`/`#` поддерживают новые правила: `Section.Resources` содержит boosted-элементы, затем директории, затем файлы; `Section.Demoted` содержит `#`-элементы и рендерится в `id="grid-{slug}-demoted"` с классом `grid grid--hidden`; скрытые `.`-внуки пропускаются как раньше.
- Страницы ресурсов с именем, начинающимся на `_`, сохраняют прежнее поведение: все видимые ресурсы (включая `DemotedResources`) переносятся в `HiddenResources` (после уже собранных `.`-скрытых), `Resources` и `DemotedResources` очищаются; при переносе флаг `Expanded` сбрасывается, чтобы `card--span-2` не попадал в `grid--hidden` (80px).
- Без маркеров поведение по скрытым ресурсам, `_`-секциям, конфигу uploads и обложкам не меняется; новый порядок «директории перед файлами с HR» применяется ко всем страницам как требуемая визуальная часть приёмки.
- Тесты покрывают `.`/`!`/`#`, порядок, очистку заголовков, класс карточки `!`, compact-сетки `#`, разделение директорий/файлов (наличие и отсутствие HR), `_`-секции, `_`-страницу, `hide-items: true/false`, ссылки `.link` с маркерами и HTTP-рендер. `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` зелёные, `total: (statements) 100.0%`, `coverage.out` удалён. Ветка `feat/naming-order` от свежего `origin/master` влита в `master` (`--no-ff`) и запушена, CI зелёный; журнал обновлён; `iwwwanow_infrastructure`, стили/пункт 3, пункт 4 и старые dropped-записи не трогаются.

## Контекст и ограничения

- Репо кода: `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD и `origin/master` на `da546cc3` (`docs(journal): log backlog item 4 session diary`), рабочее дерево чистое; последний тег `v2.3.0`. Пункт 4 мастер-плана закрыт (дневник `journal/diary/2026-12-19_uploads-config.md`, план `journal/plans/2026-12-19_uploads-config.md`), пункт 5 не начат. После создания этого плана в рабочем дереве будут незакоммичены план и правка мастер-плана; они коммитятся в ветке пункта (фаза 1).
- Мастер-план: `journal/plans/2026-12-19.master.owo-backlog-implementation.md`, пункт 5 (`P1: нейминг и порядок — дочерний план, отдельная ветка; приёмка: . скрывает, ! поднимает/расширяет карточку, # опускает/сокращает, файлы и директории разделены, тесты зелёные.`). Ссылка `План: journal/plans/2026-12-19_naming-and-order.md` добавляется в пункт 5; чекбокс `[ ]` не трогать.
- Источники задачи: `journal/plans/2026-12-15_backlog-implementation-roadmap.md` (строка 18 и таблица, пункт 5), `journal/plans/2026-04-01_roadmap-v2.md` (`status: dropped`; строки 75–79: `.` скрыты, `!` вверху/расширенная карточка, `#` внизу/укороченная карточка, визуальное разделение директорий и файлов (иконка / отступ / HR)), `journal/backlog/2026-03-16_legacy-backlog.md` (`status: dropped`; строки 25–29 «разделять директории и файлы», 42–44 маркеры), удалённый `journal/planning.md` (в истории коммита `c1e22b29^`: `! — директории и файлы в самом верху (расширенная карточка)`, `# — директории и файлы в самом низу (укороченная карточка)`, визуальное разделение). Старые dropped-записи не обновлять.
- Код сейчас:
  - `internal/content/store.go` — `Children` читает `os.ReadDir` (порядок уже алфавитный), исключает корневые файлы конфига, резолвит ссылки/обложки; маркеры в `content` не обрабатываются.
  - `internal/content/config.go` — `Config{HideItems bool}`, `Store.Config`, строгий разбор JSON/YAML (пункт 4; не менять).
  - `internal/site/model.go` — `ChildResource{ID, Path, Title, Description, Cover, CoverIsVideo, IsDir}`, `Section{Label, Slug, Resources []ChildResource}`, `PageData{Header, Page, Config, Resource, Resources []ChildResource, HiddenResources []ChildResource, Sections []Section}`.
  - `internal/site/service.go` — `ResourcePage(resourcePath, hostName string, config Config) PageData`, `mapData`: `.`-дети идут в `HiddenResources` (если не `HideItems`), `_`-директория → `Section` (label без `_`, внуки без `.`-детей), остальные — в `Resources`; страница с именем `_` переносит все `Resources` в `HiddenResources`; `toChildResource` берёт `Title` из `resource.Name` (для `.link` отрезает суффикс `.link`), `ID = "card-"+path`, `Path` транслитерирован через `content.TransliteratePathSegments`.
  - `internal/render/renderer.go` — `pageProps` и `RenderResourcePage` пробрасывают `Resources`, `HiddenResources`, `Sections`, `Config`; новых полей пока нет.
  - `web/templates/fragments/content.fragment.html.tmpl` — `div#grid-common.grid` с `hr "resources"` и карточками `Resources`; затем сетки `Sections` (`id="grid-{{ .Slug }}"`); затем `div#grid-hidden.grid.grid--hidden` с `hr "hidden"` и `HiddenResources`.
  - `web/templates/components/card.component.html.tmpl` — `<a id="{{ .ID }}" class="card__wrapper border_light" href="/{{ .Path }}">`, `card__dir-badge` при `IsDir`, обложка, `<h4>{{ .Title }}</h4>`.
  - `web/templates/components/hr.component.html.tmpl` — `{{ template "hr" "label" }}` выводит fieldset с label; `{{ template "hr" "" }}` выводит `<hr text="footer" />`.
  - Стили: `web/static/uiu` — submodule `iwwwanow/uiu` на теге `v0.11.1` (`/home/iwwwanow/Projects/iwwwanow_uiu`). В `owo.css` уже есть `.card--span-2 { grid-column: span 2 }`, `.card--span-4`, `.grid--hidden .card__wrapper { height: 80px }`, `.card__dir-badge`; отдельного класса compact-карточки нет. Изменения стилей/uiu в этом пункте не нужны: `!` использует существующий `card--span-2`, `#` — существующий `grid--hidden`.
  - Тесты: `internal/site/service_test.go` (fakeReader; `TestResourcePageBuildsProps`, `TestResourcePageRootUnderscoreMovesResourcesToHidden`, `TestResourcePageContentPaths`, `TestResourcePageHiddenItemsConfig`, `TestResourcePageTextContent`), `internal/render/renderer_test.go` (проверяет `card__dir-badge`, `grid-hidden`, `grid-section`, `.Config`), `internal/server/config_test.go` (конфиг uploads), `internal/server/helpers_test.go` (`setupServerTest`: root uploads с файлами и директориями `page`, `linked`). CLI `.github/workflows/release.yml`: push в `master` → Test (`go vet`, `go build`, `go test -race -coverprofile=coverage.out`, гейт `total: (statements) 100.0%`) → Release → Docker; коммит `feat` даёт minor-релиз.
- Правила git: ветка от свежего `master`; если `master` ушёл вперёд — вливать `origin/master` merge-ом, не rebase; force push только с отдельным явным одобрением; merge в `master` и push по завершении пункта; на desktop-hyper неинтерактивному git/push нужен `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`; коммиты Conventional Commits на английском (`feat(...)`, `docs(journal): ...`).
- Границы: `iwwwanow_infrastructure` не трогать; стили/uiu/пункт 3 не переделывать; пункт 4 (конфиг uploads, `hide-items`, `.Config`) не переделывать; `?static`/роуты/UI сверх описанного не менять; старые dropped-записи `2026-03-16_legacy-backlog.md` и `2026-04-01_roadmap-v2.md` не обновлять; новых документов/фреймворков не заводить, только кратко обновить существующие `README.md`/`CLAUDE.md`.
- Решения плана (не владельца; открытых вопросов по объёму нет): маркер только первый символ; для `!`/`#` заголовок без маркера, путь/ID с маркером; порядок `!` → обычные директории → обычные файлы → (секции) → `#` → скрытые; HR между обычными директориями и файлами; `#` через существующий `grid--hidden` без правок uiu; `!` через существующий `card--span-2`; `_`-страницы переносят и `#` в `HiddenResources`.

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| Маркер определяется первым символом имени; `.` → hidden, `_`-директория → секция, `!` → boosted/expanded, `#` → demoted/compact, остальное — обычный ресурс; комбинированные маркеры не поддерживаются (`!.x` — boosted с заголовком `.x`, не скрытый) | простое однозначное правило, совместимое с существующими `.` и `_`; нет неявных цепочек | несколько маркеров подряд; проверка маркера в любой позиции; `!`/`#` на `_`-секциях |
| Для `!` и `#` `Title` очищается от одного ведущего маркера, `Path`/`ID` остаются с фактическим именем; для `.` и `_`-файлов заголовок не меняется | пользователь видит чистое название, маршрутизация и уникальные ID не ломаются (как у `_`-директорий, где путь сохраняет `_`); минимальное изменение существующих правил `.`/`_` | переименовывать файлы/URL; менять заголовок `.`/`_`-файлов (регрессия пункта 4/существующих тестов) |
| Основной список `Resources`: `!` (в исходном порядке), затем обычные директории, затем обычные файлы; `#` — в `DemotedResources`; скрытые `.` — в `HiddenResources`; `_`-секции остаются отдельными блоками после основного списка | `!` вверху и `#` внизу, файлы/директории разделены; существующая структура секций и скрытых сохраняется | держать `#` в общем `Resources` (тогда `#` окажется выше секций/скрытых); сортировать всё по алфавиту без групп; менять порядок секций |
| Директории и файлы разделены порядком (директории раньше файлов) и горизонтальным разделителем `hr` без label перед первым обычным файлом при наличии обычных директорий; внутри `_`-секций то же правило | требование roadmap/legacy «иконка / отступ / HR»; HR уже есть в дизайн-системе, не требует новых стилей; бейдж `directory` остаётся | менять отступы/сетку CSS; отдельные label-разделители «directories»/«files»; ограничиться бейджем |
| `!` получает существующий класс `card--span-2`; `#` рендерится после секций в `id="grid-demoted"`/`id="grid-{slug}-demoted"` с существующим классом `grid grid--hidden` (80px); `PageData.DemotedResources`, `Section.Demoted`, `ChildResource.Expanded`, `ChildResource.DividerBefore` | использует уже поставляемые uiu классы, не трогает стили/пункт 3 и не требует релиза uiu; короткая карточка работает и в секциях; новые поля явно тестируются | новый CSS-класс `card--compact` в uiu + релиз/бамп сабмодуля; inline-стили; оставлять `#` в общей сетке |
| `_`-страница (имя ресурса начинается с `_`) переносит в `HiddenResources` и `Resources`, и `DemotedResources` (после существующих `.`-скрытых), очищая оба видимых списка | сохраняет существующее поведение `_`-страниц (всё содержимое в `grid-hidden`), не теряет `#`-ресурсы | оставлять `#` видимым на `_`-странице; менять семантику `_`-страниц |
| `hide-items` не меняется: при `true` `.`-дети не попадают в `HiddenResources` на любой странице (как в текущем `mapData`), `_`-внуки с `.` пропускаются как раньше; `!`/`#` не затрагиваются | пункт 4 закрыт и не переделывается; скрытие и конфиг ортогональны маркерам порядка | распространять `hide-items` на `#`/`!`; менять поведение `_`-страниц; ограничивать `hide-items` только корнем |
| Кратко обновить `README.md` (правила именования) и `CLAUDE.md` (file system conventions) без новых документов | документация должна описывать новое поведение пользователя/разработчика, без раздувания | новый docs-файл; ничего не обновлять |
| Ветка `feat/naming-order`, Conventional Commits, merge `--no-ff` в `master` и push, ожидание зелёного CI | правило мастер-плана и границы пункта; `feat` даёт minor-релиз через semantic-release | force push/rebase; смешивать с другими пунктами; трогать uiu/infrastructure |

## Фазы

### 1. Ветка и журнал

- `git fetch origin && git switch -c feat/naming-order origin/master`; в ветке закоммитить план и правку мастер-плана (`docs(journal): add naming and order plan`).
- Проверка: `git merge-base --is-ancestor origin/master HEAD`, `git status`, в пункте 5 мастер-плана есть ссылка `План: journal/plans/2026-12-19_naming-and-order.md`, чекбокс `[ ]` не тронут.
- Откат: `git switch master && git branch -D feat/naming-order` до push.

### 2. Модель и site: маркеры, порядок, разделение

- `internal/site/model.go`: добавить `Expanded bool` и `DividerBefore bool` в `ChildResource`; `Demoted []ChildResource` в `Section`; `DemotedResources []ChildResource` в `PageData`.
- `internal/site/service.go`: обработка детей по первому символу имени: `.` → `HiddenResources` (как раньше; при `HideItems` не добавлять `.`-детей на любой странице, как и текущий `mapData`); `_`-директория → `Section` (label без `_`; для внуков: `.` пропускать, `!`/`#` разбирать и сортировать, добавлять `DividerBefore` перед первым обычным файлом при наличии обычной директории, `#` — в `Section.Demoted`); `!` → boosted (Title без `!`, `Expanded: true`), `#` → demoted (`DemotedResources`, Title без `#`); обычные `IsDir`/файлы — в директории/файлы. Собирать `Resources = boosted + dirs + files`, выставлять `DividerBefore` на первом обычном файле, если `len(dirs) > 0`. Инициализировать пустые срезы (`Resources`, `DemotedResources`, `HiddenResources`, `Sections`, `Section.Resources`, `Section.Demoted`) для стабильных тестов. Для `.link` сохранять обрезку суффикса `.link` и маркера (`!a.link` → Title `a`). Для `_`-страницы переносить `Resources` и `DemotedResources` в `HiddenResources` (сначала `Resources`, затем `DemotedResources`), сбрасывая `Expanded` у переносимых карточек и очищая видимые списки. `toChildResource` не должен терять `Path`/`ID` с маркером. `hide-items` и `.`-скрытые не менять.
- Тесты `internal/site`: обновить существующие под новые поля; добавить кейсы:
  - `!` файл/директория/`.link` стоят первыми, `Expanded`, Title без `!`, Path/ID с маркером;
  - `#` файл/директория/`.link` в `DemotedResources`, Title без `#`, не в `Resources`;
  - обычные директории идут перед файлами, `DividerBefore` только у первого файла при наличии директории; без директорий разделителя нет; внутри `_`-секции то же плюс `Section.Demoted` и пропуск `.`-внуков;
  - `_`-страница переносит обычные, `!` и `#`-ресурсы в `HiddenResources` в ожидаемом порядке, у перенесённого `!` `Expanded` сброшен;
  - `HideItems: true/false` с `.`/`!`/`#` вместе; срезы инициализированы; пустая страница;
  - комбинированные имена по правилу «первый символ выигрывает»: `_!x` — секция с label `!x`, `!.x` — boosted с заголовком `.x` (не скрыт), порядок групп стабилен относительно байтового порядка входа.
- Проверка: `go test -race -coverprofile=coverage.out ./internal/site` (100%), удалить `coverage.out`.
- Откат: revert фазы.

### 3. Render и шаблоны

- `internal/render/renderer.go`: `pageProps`/`RenderResourcePage` пробрасывают `DemotedResources` и `Section.Demoted`.
- `web/templates/components/card.component.html.tmpl`: к `card__wrapper border_light` добавлять ` card--span-2` при `.Expanded`.
- `web/templates/fragments/content.fragment.html.tmpl`: в основном цикле и в цикле секции перед карточкой выводить `{{ template "hr" "" }}` при `.DividerBefore`; после каждой секции — при наличии `.Demoted` отдельная сетка `<div id="grid-{{ .Slug }}-demoted" class="grid grid--hidden">` с карточками; после всех секций — при наличии `.DemotedResources` сетка `<div id="grid-demoted" class="grid grid--hidden">` с карточками; `grid-hidden` остаётся последней. Если видимых `Resources` нет (например, на странице только `#`-ресурсы), `grid-common` не рендерится, рендерится только `grid-demoted`.
- Тесты `internal/render`: обновить существующий рендер под новые поля; добавить проверки `card--span-2`, разделителя `<hr` при `DividerBefore`, `id="grid-demoted"`/`class="grid grid--hidden"`, `id="grid-...-demoted"`, отсутствия лишних сеток/разделителя без данных, страницы только с `#`-ресурсами (нет `grid-common`, есть `grid-demoted`); убедиться, что без маркеров вывод прежний (кроме требуемого HR).
- Проверка: `go test -race -coverprofile=coverage.out ./internal/render` (100%), удалить `coverage.out`.
- Откат: revert фазы.

### 4. Server, документация, общие проверки

- Тесты `internal/server` (новый `internal/server/naming_test.go` или существующий файл): создать uploads с `!top.txt`, `#bottom.txt`, `folder/`, `plain.txt`, `.hidden.txt`; GET `/` проверяет порядок в HTML: ID карточек с percent-encoded маркерами (`card-%21top.txt` до `card-folder` до `card-plain.txt`), внизу `grid-demoted` с `card-%23bottom.txt` и `grid-hidden` с `card-.hidden.txt`; `card--span-2` у `!`, наличие HR между директорией и файлом; проверить, что `hide-items: true` скрывает `.hidden.txt` и не ломает `!`/`#`; проверить прямой GET с маркерами (`/%21top.txt?static` и `/%23bottom.txt?static`) — объяснить/покрыть фактическое поведение маршрутизации с `#`/`!` и percent-encoding.
- Кратко обновить `README.md`: правила именования `.`/`!`/`#`/`_`, визуальное разделение директорий и файлов, что маркер только первый символ имени, а `#`-ресурс в ручном URL пишется как `%23`; `CLAUDE.md`: file system conventions (маркеры, `_`-секции, `hide-items` на любой странице).
- Проверка: `go test -race -coverprofile=coverage.out ./internal/server` (100%), удалить `coverage.out`; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, `total: (statements) 100.0%`, удалить `coverage.out`; `gofmt -l cmd internal` пусто, `git diff --check` чисто.
- Откат: revert фазы.

### 5. Ревью, журнал, merge, push, CI

- Запустить `code-reviewer` по диффу ветки; проверить замечания по фактам, исправить принятые, зафиксировать отклонённые в дневнике.
- Создать дневник `journal/diary/2026-12-19_naming-and-order.md` (`status: done`, `topics: [naming, ordering, templates, tests]`) с фактами реализации, решений, проверок, подводных камней и остатка; план перевести в `status: done`, все шаги `[x]`; убедиться, что ссылка в пункте 5 мастер-плана есть, чекбокс не менять.
- Закоммитить код (`feat(site): support naming markers and resource separation` или близкий Conventional Commit) и журнал (`docs(journal): record naming and order implementation`); `git switch master && git merge --no-ff feat/naming-order`; `SSH_AUTH_SOCK=/run/user/1000/openssh_agent git push origin master`; дождаться CI (`gh run list --branch master --limit 1`, `gh run watch`), удалить локальную ветку.
- Проверка: `git status` чистый, `origin/master` актуален, CI зелёный.
- Откат: `git revert` merge/коммита в `master` и push (без force, теги не переписываются); после merge+push уже опубликованные semantic-release тег/релиз и Docker-образ остаются — откат возможен только новым коммитом, без force push.

## Риски и открытые вопросы

- 100% statement покрытие: новые ветки классификации маркеров (`!`, `#`, `.`, `_`, обычные dir/file, `.link`), `DividerBefore`, `Demoted` в секциях и перенос `#` на `_`-странице должны быть покрыты тестами; пустые срезы инициализировать, недостижимых веток не оставлять.
- Порядок страницы без маркеров меняется: директории теперь всегда идут перед файлами с HR; существующие server/render тесты проверяют в основном `strings.Contains`, но визуально проверить локальную страницу (headless/браузер) и зафиксировать в дневнике.
- Символы `!` и `#` в именах файлов и URL: `TransliteratePathSegments` кодирует путь, но `#` может восприниматься как фрагмент URL в ручных ссылках; проверить маршрутизацию в тестах и не менять `?static`/роуты сверх необходимого.
- Заголовок без маркера может совпасть с другим ресурсом; уникальность карточек обеспечивается `ID` по фактическому пути (как раньше), не по Title.
- `grid--hidden` переиспользуется для compact-сетки `#` (стиль 80px из uiu v0.11.1); отдельного `card--compact` нет — если позже появится класс в uiu, миграция будет отдельной задачей; стили/uiu не трогаем.
- `_`-страницы с `#`-детьми переносят их в `HiddenResources`; порядок `Resources` + `DemotedResources` фиксируется тестом, чтобы не потерять содержимое.
- Push в `master` с `feat` запускает semantic-release (ожидается minor-релиз) и Docker-сборку; опубликованные тег/релиз/образ после push не откатываются force-пушем — откат только новым revert-коммитом; `iwwwanow_infrastructure` не трогается, прод не меняется; старые dropped-записи не обновляются.
- Секции `_` остаются на прежнем месте (после основного списка и перед `#`/hidden); `!` и `#` не применяются к самим `_`-директориям как к маркерам секций.
- Открытых вопросов к владельцу нет: объём и критерии заданы мастер-планом и исходными заметками; решения плана приняты как минимальные и обратно совместимые.

## Ревью 2026-12-19

Раунд 1: вердикт «готов с правками», блокеров нет. Приняты: percent-encoding ожидаемых ID карточек (`card-%21top.txt`/`card-%23bottom.txt`) вместо литеральных, формулировка `hide-items` (`.`-дети скрываются на любой странице, не только в корне), сброс `Expanded` при переносе `_`-страницы в `HiddenResources`, тест страницы только с `#`-ресурсами, примечание в README про `%23` и первый символ маркера, откат после push только новым коммитом (опубликованные тег/образ остаются).

Раунд 2: блокеров нет; подтверждены percent-encoding и URL-маршрутизация, `hide-items`, uiu v0.11.1 (`card--span-2`, `grid--hidden`, `card__dir-badge`), ссылка в мастер-плане. Приняты мелочи: фиксация байтового порядка `os.ReadDir` в тексте и тестах, тест комбинированных имён `_!x`/`!.x`. Оставлено как есть: `hr` без label выводит `<hr text="footer" />` (существующий компонент, семантика атрибута `text` — прошлое наследие шаблона). Вердикт: готов.
