---
status: done
topics: [backlog, scripts, lua, sandbox, session]
---
# 2026-12-21 — сессия: backlog — Lua для серверных скриптов в песочнице

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD `8ec68149` (`docs(journal): add item 8 implementation session diary`). Изменений кода нет; менялись только файлы журнала. Личный репозиторий: `git add`/`git commit` не выполнялись (правило personal repos), новый файл `journal/backlog/2026-12-21_lua-sandbox-scripts.md` остался untracked.
- Пользователь спросил, есть ли в бэклоге записи про возможность для пользователей размещать свой бэкенд-код в песочнице. Проверен бэклог: посвящённая запись одна — `journal/backlog/2026-12-20_js-server-scripts.md` (status: open, JS server scripts в песочнице: кастомные роуты, взаимодействие с другими ручками owo, CRUD-влияние на данные; фича размыта, планировать отдельно ближе к реализации после текущего цикла фич); она связана с `journal/backlog/2026-12-20_admin-panel.md` и `journal/backlog/2026-12-20_community-js-scripts.md`. Также в мастер-плане `journal/plans/2026-12-19.master.owo-backlog-implementation.md` есть пункт 16 про js-server-scripts.
- По просьбе пользователя (`/log-backlog-note`) добавлена backlog-заметка `journal/backlog/2026-12-21_lua-sandbox-scripts.md`: `status: open`, `topics: [scripts, lua, sandbox]`, заголовок «Lua для пользовательских скриптов в песочнице». Суть: нужно изучить Lua как язык для встраиваемых пользовательских серверных скриптов в песочнице; кажется, Lua — наиболее подходящий язык для встраиваемых систем; детально изучить ближе к делу. В заметке ссылки на `journal/backlog/2026-12-20_js-server-scripts.md` и `journal/backlog/2026-12-20_community-js-scripts.md`.
- Запись делегирована субагенту `docs-writer`; результат прочитан и сверен с фактами.

## Решения и причины

- Пользователь считает Lua перспективным кандидатом для встраиваемых серверных скриптов; детальное изучение отложено ближе к реализации, конкретных решений по реализации и выбору языка (Lua vs JS) не принято, вопрос остаётся открытым.

## Проверки

- Только чтение и поиск по файлам журнала (`rg`/`ls`/чтение заметок); тесты Go не запускались — изменения только в markdown-файлах журнала.

## Подводные камни

- Личный репозиторий на git-sync — не делать `git add`/`git commit` без явной просьбы; новый файл `journal/backlog/2026-12-21_lua-sandbox-scripts.md` пока untracked.

## Остаток

- Изучить Lua детальнее ближе к делу; мастер-план (`journal/plans/2026-12-19.master.owo-backlog-implementation.md`) в этой сессии не обновлялся — в пункте 16 пока нет ссылки на Lua-заметку; сделать это при необходимости.
