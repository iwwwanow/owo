---
status: open
topics: [scripts, lua, sandbox]
---
# 2026-12-21 — Lua для пользовательских скриптов в песочнице

Нужно изучить Lua как язык для встраиваемых пользовательских серверных скриптов в песочнице. Кажется, Lua — наиболее подходящий язык для встраиваемых систем; детально изучить его ближе к делу. Связано с JS server scripts (`journal/backlog/2026-12-20_js-server-scripts.md`) и community JS scripts (`journal/backlog/2026-12-20_community-js-scripts.md`).

## Решение 2026-12-24 — Lua выбран

Рантайм серверных модулей — Lua (владелец определился 2026-12-24). JS-вариант (`journal/backlog/2026-12-20_js-server-scripts.md`) не выбран. Серверные модули в целом — `journal/backlog/2026-12-24_server-modules-runtime.md`.

Форма модуля, которая понравилась владельцу: маршрут объявляется прямо в Lua через `owo.route{...}`, запись данных — через API owo (`owo.db`), сам модуль SQLite не открывает.

```lua
local notes = owo.db.table("notes")

owo.route{
  method  = "GET",
  path    = "/notes/{id}",
  summary = "Get a note",
  tags    = { "notes" },
  params  = { id = { type = "string", required = true } },
  responses = {
    [200] = { description = "Note", schema = {
      type = "object",
      properties = {
        id   = { type = "string" },
        text = { type = "string" },
      },
      required = { "id", "text" },
    }},
    [404] = { description = "Not found" },
  },
  handler = function(req)
    local row = notes.get(req.params.id)
    if not row then return owo.error(404, "not found") end
    return row
  end,
}
```

- Типизация и `openapi.json`: типы (JSON Schema-подмножество) живут в декларации маршрута; из готового Lua-кода они не выводятся. Хост при загрузке модуля регистрирует маршруты, валидирует вход/ответ по этим схемам и сливает операции в `openapi.json` вместе со статической частью от `swag`. Манифест рядом с кодом обсуждался, но выбран inline-вариант в Lua.
- Запись в БД — через API owo (фасад хоста вида `owo.db.table("notes")`), прямое открытие SQLite из Lua не даём.
- Открыто: версия спецификации (сейчас Swagger 2.0, для модулей удобнее OpenAPI 3.1), момент генерации (`owo openapi`/CI или рантайм), лимиты и песочница — `journal/backlog/2026-12-24_extension-security-and-limits.md`.
