---
status: done
topics: [admin, ui, spec, opencode-web, frontend, stack]
---
# 2026-12-29 — спецификация интерфейса админки и данные по стэку opencode-web

Тип: спецификация/исследование к пункту 16 мастер-плана (`journal/plans/2026-12-19.master.owo-backlog-implementation.md`). План пункта 16: `journal/plans/2026-12-29_admin-panel-sidecar.md`. Реализация пункта 16 отложена владельцем 2026-12-29; стек выбран: **SolidJS + `@opencode/ui` (Tailwind CSS + Kobalte)**. Этот документ фиксирует требования к интерфейсу и данные по вариантам `opencode-web`.

## Часть I. Спецификация интерфейса админки

### 1. Назначение и границы

- Админка — опциональный sidecar на отдельном субдомене, UI поверх существующих headless-контрактов owo; не единственный способ управления (файлы/SFTP/CLI/HTTP работают без неё).
- Никаких секретов в браузере: `ADMIN_TOKEN` и SFTP-ключ остаются на сервере админки; браузер общается только с API админки на том же origin.
- Вход/роли/identity — вне этого интерфейса (отдельная низкоприоритетная заметка `journal/backlog/2026-12-24_identity-and-permissions.md`); доступ снаружи — reverse proxy/VPN (Q2 отложен).
- Desktop-first веб-интерфейс; минималистичный dashboard; доступность с клавиатуры, фокус-ловушки в диалогах, читаемый контраст, понятные состояния загрузки/ошибок; адаптация под узкий экран (стек панелей).
- Стек/фреймворк не предопределён этим разделом; часть требований (iframe preview, DOM-доступность) зависит от выбора стека (см. часть II).

### 2. Информационная архитектура и экраны

Маршруты client-side (глубокие ссылки на пути uploads):

- `/` — **Обзор/статус**: состояние админки, core/gateway/SFTP, активные фичи/зависимости, быстрые ссылки (Files, Extensions, публичный сайт), предупреждения о недоступных зависимостях; без секретов.
- `/files/<path?>` — **Файлы**: дерево/листинг uploads, действия с ФС, создание/удаление/переименование, upload/download, создание алиасов; опциональная боковая панель предпросмотра.
- `/edit/<path>` — **Редактор**: открытый файл, метаданные, изменения, сохранение, переход к предпросмотру.
- `/preview/<path?>` — **Предпросмотр** (или правая панель в Files/Editor): публичная страница owo в iframe/отдельном окне.
- `/extensions` — **Расширения** (опциональный раздел по Q3): список расширений/модулей/скриптов и управление поверх headless-маршрутов 14/15.
- В будущем при необходимости — отдельные маршруты для backup/cache (не в базовом объёме; Q3 отложен).

### 3. Оболочка (shell) и навигация

- **Верхняя полоса**: название `owo admin`, ссылка на публичный сайт, компактные индикаторы состояния (admin/core/gateway/SFTP, активные/неактивные фичи), без отображения токенов/ключей.
- **Левая навигация**: Files, Extensions (если включён), Status; коллапс на узких экранах.
- **Основная область**:
  - Files: дерево/листинг слева (260–320 px) + рабочая область (список/редактор/предпросмотр); split-view с ресайзом/переключателем панелей.
  - Editor: хлебные крошки + метаданные + редактор + панель предпросмотра (опционально).
- **Статусная строка**: текущий uploads-relative путь, тип/размер, состояние сохранения (saved/dirty), статус соединения SFTP, короткое сообщение об ошибке без секретов.
- Тема: светлая/тёмная по системной настройке (минимум — одна читаемая тема; токены дизайна; фреймворк/UI-библиотека не навязываются до выбора стека).
- Глобальные уведомления (toast/banner): успех/ошибка/предупреждение, авто-скрытие не для ошибок; подтверждения для удаления/необратимых действий.

### 4. Файловый менеджер (SFTP-клиент)

- **Дерево/листинг**: ленивая загрузка по запросу (без обхода всего uploads), хлебные крошки, фильтр/поиск по текущему каталогу, обновление.
- **Отображение записей**: имя, иконка типа (директория, текст/код, md, изображение, видео, прочее, symlink), размер, mtime, для симлинка — цель и признак битого/внешнего; директории/файлы разделены и сортируются.
- **Скрытие/запреты**: корневой `.owo.tmp` и любой сегмент `.git` не показываются и недоступны для операций; `.meta/` и корневые `config.json|yaml|yml` видны и редактируемы; служебные `.owo-admin-tmp-*` не показываются; скрытые/внешние/битые симлинки отображаются как предупреждение, но не дают выйти за uploads.
- **Действия** (контекстное меню/панель): открыть/редактировать текст/код, открыть предпросмотр, создать файл, создать каталог, переименовать/переместить, удалить (файл; каталог с подтверждением рекурсии), загрузить (upload, потоково, с прогрессом/ошибкой), скачать (download), копировать путь, создать симлинк-алиас, удалить симлинк (только ссылку).
- **Ограничения**: абсолютные пути, `.`/`..`, пустые сегменты, `\`, NUL и выход за uploads/SFTP_ROOT отклоняются сервером; UI показывает ошибку 400/403/404/409/413/502/503 понятным текстом. Большие файлы не грузятся целиком в редактор; для скачивания/загрузки — поток.
- **Drag-and-drop upload** (желательно, но не блокирует базовый сценарий) — с прогрессом и без перезаписи без подтверждения.
- Пустое состояние («uploads пуст»), состояние загрузки, ошибка соединения SFTP с кнопкой «Повторить».

### 5. Редактор файлов

- Поддерживает текстовые/кодовые файлы (md, json, yaml/yml, js, lua, html, css, txt и т.п.): моноширинный шрифт, номера строк, подсветка синтаксиса (например CodeMirror 6 либо аналог, совместимый с выбранным стеком), поиск по файлу (желательно), табуляция/отступы.
- **Сохранение**: ручное (Ctrl/Cmd+S) с индикатором dirty; серверная атомарная запись (temp+`PosixRename`, проверка mtime/size); при конфликте mtime/size — диалог «файл изменён извне: перезагрузить / перезаписать» (последний писатель побеждает — задокументированное ограничение).
- **Ограничения**: `ADMIN_MAX_EDIT_BYTES` (по умолчанию 2 MiB) — при превышении/бинарном файле сообщение и предложение скачать; пустой файл допустим; новые файлы создаются через диалог имени/пути.
- **Навигация**: возврат к списку, предпросмотр сохранённой страницы, перезагрузка с сервера; предупреждение о несохранённых изменениях при уходе со страницы/закрытии.
- Ошибки сохранения (лимит/конфликт/сеть/SFTP) показываются у редактора и не теряют введённый текст.

### 6. Предпросмотр страницы

- По умолчанию — предпросмотр **сохранённой** публичной страницы owo: путь uploads → транслитерированный URL (через серверный `internal/packages/text.TransliteratePathSegments`) → iframe/новая вкладка на `PREVIEW_BASE_URL` (публичный origin gateway).
- Управление: обновить, открыть в новой вкладке, свернуть/развернуть панель, переключить предпросмотр выбранного пути.
- Состояние недоступности: если gateway/публичный origin недоступен или фича неактивна — понятная ошибка/ссылка, остальная админка работает; не падать.
- Черновик несохранённых изменений в предпросмотр не попадает (без нового preview-контракта gateway/core; Q4 отложен).
- Если выбранный стек не поддерживает DOM iframe (например Rune/WebGPU), нужен явный fallback: открытие публичного URL в новой вкладке/встроенная browser pane; отметить при выборе стека.

### 7. UI симлинков-алиасов

- В дереве/листинге симлинки визуально отличаются: badge `symlink`, цель, предупреждение для битой/внешней цели.
- Диалог «Создать алиас»: выбор цели внутри uploads (файл/директория) + uploads-relative путь алиаса (по умолчанию рядом с текущим каталогом); валидация на сервере: цель существует и внутри uploads, не является предком/самим алиасом, нет циклов, путь алиаса не существует; target сохраняется относительным от каталога алиаса.
- Удаление алиаса — только удаление симлинка (не цели) с подтверждением; переименование/перемещение симлинка допустимо как ФС-операция.
- Ошибки core/gateway (`скрыт/невалиден/вне uploads`) показываются понятно; headless-способ остаётся SFTP CLI (`sftp symlink`).

### 8. Раздел расширений (опционально, по Q3)

- Список установленных расширений/модулей/скриптов из существующего headless-контракта (после merge 14/15): path, name, version, type, apiVersion, enabled/trusted, params (default/owner value/effective), HTTP allowlist, revision metadata, error.
- Действия через прокси существующих контрактов: включить/выключить, изменить owner-конфиг (trusted/allowlist/params), install/update локального пути (если поддержано контрактом), показ ошибок манифеста/загрузки.
- Запрещено дублировать валидацию манифеста/ревизий в браузере и придумывать новые core-контракты; preview скриптов/модулей — опционально позже.
- При неактивной/отсутствующей зависимости раздел скрыт/недоступен (fail-closed), а не пустая таблица.

### 9. Статус и диагностика

- Показывает статусы сервиса/зависимостей (`admin.panel`, `admin.extensions`, `core.content`, `gateway.*` и т.п.), состояние SFTP-подключения/корня, наличие `ADMIN_TOKEN` (только факт настроенности, без значения), ошибки соединения и причины неактивных фич.
- Никаких токенов, ключей, приватных путей хоста и полных стектрейсов в UI; ссылки на документацию/headless-команды (CLI/SFTP/HTTP) для операций без админки.

### 10. Состояния, ошибки, доступность, безопасность UI

- Загрузка (skeleton/spinner), пусто (empty state с действием), ошибка (текст + retry), недоступная зависимость (banner с причиной), успех (toast/строка статуса).
- API-коды: 400 — неверный ввод/путь; 401/403 — доступ/CSRF (сообщение); 404 — путь/фича не найдены; 409 — конфликт/уже существует; 413 — лимит размера; 502/503 — gateway/SFTP/core недоступны; ошибки не раскрывают секреты.
- Мутации уходят с same-origin заголовками; UI не хранит `ADMIN_TOKEN`/ключи; внешние ссылки — `rel="noopener noreferrer"`; содержимое файлов не рендерится как доверенный HTML в оболочке админки (предпросмотр — только через публичный gateway/iframe).
- Клавиатура: навигация по дереву/списку, Enter/открыть, Esc/закрыть диалог, Ctrl/Cmd+S сохранить; видимый фокус; диалоги с aria-ролями и возвратом фокуса; контрастные цвета; уважать `prefers-reduced-motion`.
- Адаптивность: десктоп — 3 панели; планшет — 2; узкий экран — последовательные панели/вкладки; базовые операции (просмотр/редактирование/upload) доступны.

### 11. Карта зависимостей UI от контрактов

- Files/Editor: админ-API поверх SFTP (`list`, `read`, `write`, `mkdir`, `rename`, `delete`, `upload`, `download`, `symlink`) → core SFTP/internal-sftp.
- Preview: `PREVIEW_BASE_URL` + `internal/packages/text` (публичная страница gateway).
- Extensions: прокси `GET/PATCH /admin/extensions`, `POST /admin/extensions/{install,update}` (и контракты 14/15 после merge) с серверным Bearer `ADMIN_TOKEN`.
- Status: read-only `ListFeatures` (core registry), health SFTP/gateway.
- Никаких новых core/gateway-контрактов только ради UI.

### 12. Вне объёма интерфейса (на текущее согласование)

- Вход/регистрация/роли/passkey/QR/Telegram/YC-style auth; управление пользователями.
- Живой предпросмотр несохранённого черновика и новый preview-эндпоинт.
- Терминал/шелл, запуск команд, git-операции, консоль модулей, просмотр логов/диагностики, backup/cache UI (если не решено иначе), управление квотами/master-режимом.
- Мобильное приложение и офлайн-редактирование.

### 13. Приёмочные сценарии UI (ручной smoke)

1. Войти через внешний proxy/VPN → `/` показывает статус без секретов.
2. Files: лениво открыть uploads, создать/переименовать/удалить файл и каталог, загрузить/скачать файл, увидеть его через SFTP/HTTP.
3. Editor: открыть md/json/lua, изменить, сохранить; конфликт mtime/size показывает диалог; большой/бинарный файл не открывается в редакторе.
4. Aliases: создать симлинк на файл/каталог внутри uploads, увидеть доступность через публичный URL/?api/?static, удалить алиас — цель осталась; попытка выхода за uploads/на предка/цикл отклонена.
5. Preview: сохранённая страница отображается; при недоступном gateway показывается ошибка; другие разделы работают.
6. Extensions (если включено): список/статус, изменение enabled/trusted/params, ошибка манифеста отображается; при выключенной зависимости раздел недоступен.
7. Навигация с клавиатуры, диалоги с фокусом, отсутствие секретов в DOM/логах/ошибках.

## Часть II. Данные по стэку opencode-web (проверено 2026-12-29)

### Источники и дата

- Официальный репозиторий `https://github.com/anomalyco/opencode`, ветка `dev`, коммит `321578d79f7cd818f0b6d6f5b6e2594979e88859` (2026-12-29), версия корневого `package.json` `2.7.0`, `packageManager: bun@1.4.4`. Ссылки: `https://github.com/anomalyco/opencode/tree/dev/packages/desktop`, `https://raw.githubusercontent.com/anomalyco/opencode/dev/packages/desktop/ARCHITECTURE.md`, `https://raw.githubusercontent.com/anomalyco/opencode/dev/packages/desktop/README.md`, `https://raw.githubusercontent.com/anomalyco/opencode/dev/packages/desktop/AGENTS.md`, `https://raw.githubusercontent.com/anomalyco/opencode/dev/packages/ui/package.json`, `https://raw.githubusercontent.com/anomalyco/opencode/dev/services/site/package.json`.
- Официальная документация OpenCode V2: `https://opencode.ai/docs/`, `https://opencode.ai/docs/cli/web/`.

### Вариант A. Официальный OpenCode (Rune) Web UI — текущий V2 `opencode web`

- В V2 официальный веб-клиент — это **тот же Rust/Rune app**, что и desktop, собранный под `wasm32`/WebGPU; не DOM/HTML и не JS-фреймворк вроде React/Svelte/Solid.
- Исходники: `packages/desktop/apps/web` (crate `opencode-web`, описание: «OpenCode (Rune) in a browser: thin wasm32/WebGPU entry over opencode-desktop»), зависит от `opencode-desktop` как библиотеки и Rust-крейтов `opencode-ui`, `opencode-kit`, `opencode-storage`, `opencode-i18n`; фактически «тонкая» точка входа (`src/lib.rs`: `mod browser_history; mod icons; mod web; pub use web::start;`) в общий desktop-код.
- UI-стек: Rust-крейт `rune` (репозиторий `https://github.com/anomalyco/rune`, в `packages/desktop/Cargo.toml` закреплён rev `ec7aade8c856af229a291162ddd38b85c564b8e7`), Rust toolchain `1.99.1` (`packages/desktop/rust-toolchain.toml`). Рендеринг WebGPU с fallback на CPU canvas; шрифты/иконки/темы/локали/плагины загружаются как ассеты; `opencode-ui` — нижний слой дизайн-системы (`palette`, `themes`, `style`, `dialog`, `scroller`, `sheet`, `popover`, `keymap`, `widgets`, etc.).
- Архитектура `packages/desktop` (см. ARCHITECTURE.md): Tier 1 `plugins/` — встроенные Psychoscript JS-плагины (CommonJS, hot reload, typed via plugin spec); Tier 2 `features/*` — отдельные Rust-крейты фич без cross-feature зависимостей, явные state machines; Tier 3 `crates/*` — kernel/UI/runtime/platform/storage/search/i18n/plugin-runtime и embeddable `session-view`/`opencode-code-view`/`opencode-kit`/`rune-parts`/`terminal`/`browser-pane`/`office-preview`; Tier 4 `apps/*` — `desktop`, `web`, installer. Правила: строгие слои зависимостей, запрет unsafe в core crates, лимит 800 строк на `.rs` в apps/features/crates, диалоги через `opencode_ui::dialog::DialogSize` пресеты, ноль автоматических тестов в `packages/desktop` (проверка — запуск приложения/истории, `--snap`/`--tree`/`--script`, guardrails-скрипты).
- Сборка web: `packages/desktop/scripts/web.ps1` (PowerShell; на Linux/macOS требуется `pwsh`; также `-Check`, `-NoServe`, и т.д.) + JS-скрипты `web-*.mjs` (нужен Bun или Node.js 18+). Требуется Rust target `wasm32-unknown-unknown`, `wasm-bindgen-cli` версии из Cargo.lock, опционально Binaryen `wasm-opt` (release); release-сборка даёт `app_bg.wasm` (бюджет по умолчанию 35 MiB raw / 10.75 MiB Brotli-11 в скрипте) и статические ассеты; есть `web-serve.ts` для локальной отдачи. Playground/фикстуры — opt-in.
- Клиент/сеть/состояние: `opencode-kit` — HTTP/SSE/WS клиент и локальное обнаружение сервиса; на `wasm32` storage — `localStorage`/IndexedDB (`opencode-storage`); SSE/WS — через браузер; авторизация сервера — пароль/сессионная cookie по `opencode pair`/`opencode serve` (в документации `cli/web`), либо Basic auth для внешних HTTP-клиентов.
- Плюсы для owo-админки (если рассматривать): высокая производительность/малый рантайм в перспективе (desktop+web общий код, нет Electron/Chromium; WebGPU), готовые Rust-крейты дизайн-системы/редактора/файлового дерева (но они заточены под OpenCode UI и требуют Rune), MIT-лицензия.
- Ограничения/риски для owo-админки:
  - Это Rust/WebGPU-стек, а не HTML/CSS/JS DOM; **iframe для предпросмотра страницы owo** в таком клиенте напрямую не сделать (нужна отдельная browser pane/CEF-сайдкар, как в desktop, либо открывать публичный сайт в новой вкладке). Доступность/textarea/forms/clipboard/скринридеры реализуются Rune-виджетами, а не обычным DOM.
  - Очень высокая стоимость входа: Rust 1.99.1 + wasm32 + wasm-bindgen + Binaryen + git-зависимость Rune (pinned rev) + PowerShell-скрипты сборки + большой WebGPU/WASM бандл (бюджет 35 MiB raw) + ноль автотестов в upstream (проверка только запуском/story). Для админки-сайдкара в Go-репозитории это отдельный технологический стек, а не просто фронтенд.
  - Сильная связь с upstream OpenCode: `opencode-desktop` и Rune-крейты развиваются под OpenCode; встраивание в owo потребует либо форка/своего Rune-приложения, либо использования embeddable-крейтов (`opencode-kit`, `opencode-ui`, `opencode-code-view`, `session-view`) с отдельным Rust-хостом; готового «opencode-web как библиотека для произвольного админ-UI» нет.
  - Нет встроенной документации/стабильного публичного API для сторонних админок; версии/rev закреплены внутри монорепо OpenCode (на 2026-12-29 dev быстро меняется — 2.7.0, коммиты в день просмотра).
  - `packages/desktop` не использует `packages/ui` (SolidJS) в web-сборке; это отдельный слой токенов/примитивов/иконок, на который ссылаются для совместимости UX.

### Вариант B. SolidJS-стек OpenCode (`packages/ui`, сайт и старый V1 web)

- `packages/ui` (`@opencode/ui` 2.7.0) — публичная npm-библиотека компонентов на **SolidJS + Tailwind CSS + Kobalte** (`solid-js ^1.9.8`, `@kobalte/core`, `@solid-primitives/*`, `solid-sonner`, `vite-plugin-solid`, `@pierre/diffs`, `marked`, `katex`), MIT; опубликована в npm как `@opencode/ui@2.7.0` (`https://registry.npmjs.org/@opencode/ui/2.7.0`, tarball `ui-2.7.0.tgz`, peerDependencies `solid-js ^1.9.8`, `@solidjs/meta ^0.29.0`; `exports` указывают на TSX-исходники `./src/**/*.tsx` и CSS). Содержит компоненты/токены/темы/иконки/файловое дерево (`file-tree.css`), code/diff, dialogs, etc. Предназначена для Solid-приложений (исторически V1 web/desktop `packages/app` — SolidJS + Vite + TanStack Query + `@opencode/ui`, ныне заменён на Rune).
- `services/site` (сайт opencode.ai) — SolidStart (`@solidjs/start`), SolidJS, Nitro, Vite, Cloudflare deploy, Bun; использует `@opencode/ui`; в зависимостях также `react`/`react-dom` 19 и `@textjs/react`.
- Практический смысл для owo: можно взять `@opencode/ui`/SolidJS как обычный DOM-фронтенд (iframe/CSP/доступность работают), но это не официальный V2 web и компоненты заточены под интерфейс OpenCode (сессии/редактор кода), а не под файловый менеджер/админку owo; плюс отдельный бандл SolidJS/Tailwind/Kobalte.

### Вариант C. Community-проекты `opencode-web`

- Например, `https://github.com/jdormit/opencode-web` — альтернативный mobile-first веб-клиент для OpenCode 2: **TanStack Start + React Router + Bun**, подключается к локальному shared background service OpenCode 2; не официальный клиент.
- Другие проекты того же имени (например `AKTheKnight/opencode-web`, `webboty/opencode-web`) — тоже TanStack Start + React Router + Bun, проксируют OpenCode Server (v1/2) и Serve фронтенд; это отдельные сторонние клиенты, не официальный стек OpenCode и не библиотека компонентов.

### Сводное сравнение для выбора (без решения владельца)

| Вариант | Стек | DOM/iframe preview | Стоимость входа | Риски/замечания |
| --- | --- | --- | --- | --- |
| A. Официальный OpenCode V2 (Rune) | Rust 1.99.1, wasm32/WebGPU, Rune (git rev), Bun/Node+PowerShell сборка | Нет нативного DOM/iframe; нужен браузерный pane/внешняя вкладка | Очень высокая: Rust/wasm/Rune/GPU-пайплайн, pinned git rev | Нет публичного API для сторонних админок; upstream без тестов; большой WASM; сильная связь с OpenCode |
| B. `@opencode/ui` / Solid (выбрано 2026-12-29) | SolidJS, Tailwind, Kobalte, Vite | Да | Средняя: JS-сборка, компоненты OpenCode | Это UI-библиотека/старый V1, не V2 web; компоненты не под задачи админки; пакет публикует TSX/CSS-исходники |
| C. Community `opencode-web` | TanStack Start + React + Bun | Да | Средняя/высокая: React/Bun/SSR (или SPA) | Не официальный; код/поддержка сторонние |
| D. Базовый вариант плана (SvelteKit static + Go) | SvelteKit/Svelte + Go API | Да | Низкая/средняя: Node только на сборке, Go-бэкенд уже есть | Не `opencode-web`; не выбран |

### Решение Q1 (2026-12-29): выбран `@opencode/ui` (SolidJS + Tailwind + Kobalte)

- Владелец выбрал вариант B: стек `@opencode/ui` — SolidJS + Tailwind CSS + Kobalte; использовать `@opencode/ui` в админке.
- Интеграционные факты пакета `@opencode/ui` 2.7.0 (MIT): `peerDependencies`: `solid-js ^1.9.8`, `@solidjs/meta ^0.29.0`; зависимости включают `@kobalte/core`, `solid-sonner`, `@pierre/diffs`, `@pierre/highlights`, `marked`, `katex`, `@solid-primitives/*`, `fuzzysort`, `solid-list`, `knobs`; `exports` указывают на TSX-исходники (`./src/**/*.tsx`) и CSS (`@opencode/ui/styles`, токены/темы, отдельные CSS вроде `file-tree.css`), готового JS-бандла нет — потребителю нужен Vite + `vite-plugin-solid` + Tailwind CSS (в upstream: `vite` 7.3.7, `tailwindcss`/`@tailwindcss/vite` 4.1.11, `solid-js` 1.9.17, `@solidjs/router` 1.0.0, `@solidjs/start` 2.1.0) и проверка импорта стилей/провайдеров/тем.
- Компоненты/стили, доступные для использования (проверить фактические экспорты при реализации): `styles`/`styles/tokens`/`theme`, `button`, `icon-button`, `dialog`, `text-input`, `textarea`, `toast`, `tabs`, `menu`, `tooltip`, `select`, `checkbox`, `switch`, `field`, `badge`, `loader`, `icon`, `file-tree.css`, `document-surface.css` и др.; свои минимальные компоненты допустимы там, где готовых нет (файловое дерево/список/предпросмотр).
- DOM-стек: iframe-предпросмотр страницы, доступность, формы и clipboard работают штатно; без React, Svelte, Rust/Rune и без Node/Bun runtime в продакшене (статика отдаётся Go-сервером админки).
- План `journal/plans/2026-12-29_admin-panel-sidecar.md` обновлён: Q1 решён, фазы 4–6/CI переписаны под Vite/Solid/`@opencode/ui` (Tailwind/Kobalte); реализация по-прежнему отложена до отдельного решения о старте и merge пунктов 14/15. При реализации проверить фактическую сборку `@opencode/ui` из npm (TSX/CSS, версии peer-зависимостей, Tailwind v4, CSP).

## Ссылки

- План пункта 16: `journal/plans/2026-12-29_admin-panel-sidecar.md`
- Мастер-план: `journal/plans/2026-12-19.master.owo-backlog-implementation.md` (пункт 16)
- Backlog админки: `journal/backlog/2026-12-20_admin-panel.md`, `journal/backlog/2026-12-24_admin-panel-boundaries.md`, `journal/backlog/2026-12-24_admin-independent-core-contract.md`
- Identity/auth: `journal/backlog/2026-12-24_identity-and-permissions.md`

## Обновление 2026-12-29 — пункт 16 реализован

Спецификация реализована в пункте 16 по плану `journal/plans/2026-12-29_admin-panel-sidecar.md`: админка как опциональный sidecar `cmd/admin` с SFTP-файловым менеджером, редактором, предпросмотром, UI симлинков и расширений на Vite + SolidJS + `@opencode/ui`, отдельный образ `owo-admin` и smoke; итог — `journal/backlog/2026-12-29_admin-panel-sidecar-result.md`, запуск — `journal/runs/2026-12-29_admin-panel-sidecar.md`, дневник — `journal/diary/2026-12-29_admin-panel-sidecar.md`. Пункт влит в `master` `0343b104` (тег `v2.19.0`), CI зелёный. Фразы выше о том, что реализация отложена, исторические; заметка закрыта, дальнейшие доработки (identity/вход, code-splitting бандла, браузерные UI-тесты, предпросмотр черновика) — отдельные задачи.
