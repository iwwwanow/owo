# Server modules

Lua is the selected runtime for owo server modules (decision of 2026-12-24);
the JS sandbox is not chosen. Server modules work without the admin panel.

## Layout and configuration

- A module lives in a directory in the instance uploads (`<instance>.uploads/`
  in the target layout) and has the entry file `index.lua`.
- `config.yaml` next to `index.lua` holds the manifest and detailed configuration
  of the module and its extensions, including per-module `permissions`, an
  outbound HTTP allowlist (explicit hosts), and owner-edited trust flags
  (`trusted`). Trust from downloaded files/archives is ignored, and install/update
  must preserve the owner's `config.yaml`. Module/webhook secrets are planned
  via the `.env.encrypted` idea, which remains open
  (`journal/backlog/2026-12-25_secrets-env-encrypted.md`).
- Lua code uses only the `owo.*` host API and cannot use `os`, `io`, `package`,
  `debug`, `loadfile` or `dofile`.
- `apiVersion` in the manifest is integer `1` (host contract version).
- Implementation sequence: supported use cases are written first (a graffiti
  wall and the publication "meeting with goddess of flowers 2" for all network
  users), then module code, then the owo implementation
  (`journal/backlog/2026-12-24_server-modules-runtime.md`,
  `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`).
- Limits are configurable: a bytes quota per module is checked by the API and
  errors are logged; numeric defaults remain open and metrics are desired
  (`journal/backlog/2026-12-24_extension-security-and-limits.md`).
- Diagnostics logs are proposed per path under `owo.logs/` in
  `journal/backlog/2026-12-25_per-path-diagnostics-logs.md`.
- Routes are declared in code and are relative to the module directory: route
  `route-name` is reachable at `<instance-host>/<dir>/route-name`. Core reserved
  routes stay in front of modules.

## Route declarations and OpenAPI

Routes are declared inline in Lua, together with their parameter and response
schemas (a JSON Schema subset):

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

- On module load the host registers declared routes, validates input and output
  against the declared schemas, and owns the module OpenAPI part (route
  descriptors and schemas generated from route declarations). The owo-api
  service owns the OpenAPI contract of its own HTTP API (static `swag` part);
  how the two specs are merged/published is open. Types come from route
  declarations; they are not inferred from Lua code.
- Data is read and written through the owo host API (`owo.db.table(...)`); Lua
  code does not open SQLite directly. Storage selected: a separate SQLite file
  per module under `<instance>.data/<module-path>/` (for example
  `iwwwanow.data/<module-path>/`), namespaced by the module directory path
  without a separate extension id; it is encrypted at rest and intended for
  instance backup (current `/backup` still archives uploads only; backup belongs
  to core and includes `owo.keys/` as a streaming archive —
  `journal/backlog/2026-12-25_backup-core-streaming-keys.md`). Encryption keys
  are auto-generated and live in `owo.keys/`; key scope remains open. Only the
  worker DB (`owo.data/worker.db`) is fixed so
  far; module DB file name, other instance DBs, tables and services remain open
  (`journal/backlog/2026-12-25_worker-service-boundaries.md`,
  `journal/backlog/2026-12-24_extension-security-and-limits.md`). See the
  instance layout in [Extension architecture](./extensions.md#instance-layout).
- OpenAPI 3.1 is the project standard; Swagger 2.0 is dropped. Module routes
  belong to core; the owo-api service owns its own API spec. Publication/merge
  of the two remains open.
- Open questions: generation moment (`owo openapi`/CI or runtime), whether the
  module OpenAPI part can be generated dynamically/lazily from Lua, and how the
  core module spec and owo-api spec are merged
  (`journal/backlog/2026-12-24_server-modules-runtime.md`); sandbox and limits —
  `journal/backlog/2026-12-24_extension-security-and-limits.md`.

See also: [Extension architecture](./extensions.md), [Services and boundaries](./services.md).
