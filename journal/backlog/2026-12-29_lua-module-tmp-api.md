---
status: open
topics: [lua, modules, tmp, api]
---
# 2026-12-29 — API Lua-модулей для работы с tmp-директорией

Идея владельца (вне текущего плана/итерации): добавить для Lua-модулей метод взаимодействия с tmp-директорией.

Открыто: имя и форма метода, границы каталога, жизненный цикл/очистка, лимиты и связь с `.owo.tmp`.

Ссылки: `journal/backlog/2026-12-24_server-modules-runtime.md`, `journal/backlog/2026-12-29_module-scope-and-events-delivery.md`.

## Обновление 2026-12-29

- В обсуждении структуры private появились `private/tmp` и `public/tmp` с соответствующими SDK для клиента и сервера; связь с tmp-API Lua-модулей и `.owo.tmp` открыта, см. `journal/backlog/2026-12-29_private-directory-groups.md`.

## Обновление 2026-12-29 (2)

- Расширение идеи про tmp: `private/tmp`/`public/tmp` и SDK для клиента/сервера вынесены в `journal/backlog/2026-12-29_private-public-tmp-and-sdk.md`, не в этой итерации.
