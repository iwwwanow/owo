# Server modules

Lua is the runtime for owo server modules (in-process `gopher-lua`, pure Go,
`CGO_ENABLED=0`). Server modules work without the admin panel through files,
CLI, gRPC and HTTP. Deferred follow-ups are tracked in backlog notes:
module data encryption at rest (`journal/backlog/2026-12-29_module-data-encryption-at-rest.md`),
external webhooks (`journal/backlog/2026-12-24_events-webhooks-lifecycle.md`) and
archive passphrase protection (`journal/backlog/2026-12-25_backup-core-streaming-keys.md`).

## Layout and configuration

- A module belongs to a logical scope directory in the instance uploads
  (`<target-dir>`); its files physically live in
  `<target-dir>/.meta/{index.lua,config.yaml}`. The logical path/URL base and
  data directory are `<target-dir>`; existing content in `<target-dir>` is
  preserved on install/update, hashes/revisions cover only `.meta`, and a root
  `uploads/.meta` is rejected.
- `config.yaml` holds the strict manifest and owner configuration:
  `name`, `description`, `type: server`, `version`, `apiVersion: 1`,
  `permissions`, `events`, `params`, `scope: {children}`; owner fields are
  `enabled`, `trusted`, `http.allowlist` and `params.<name>.value`. Installs and
  updates preserve owner fields; trust from downloaded packages is ignored.
- `scope.children: true` expands module scope/events to child paths of the
  logical scope (delivery of `resource.*` events).
- Use-case modules live in `examples/server-modules/`:
  `graffiti-wall` (`GET/POST /notes`, `GET/PUT/DELETE /notes/{id}`, table
  `notes`) and `flowers-comments` (`GET/POST /comments`, table `comments`),
  both with owner param `max_length` and `scope.children: false`.
- Layer: `internal/packages/extensions` (manifest/marker),
  `internal/packages/layout` (paths, `ModuleData`), `internal/apps/core/modules`
  (runtime, sandbox, API, SQLite, routing, OpenAPI part) and the core
  `owo.v1.ServerModules` gRPC service (`proto/owo/v1/modules.proto`).

## Runtime, sandbox and limits

- Each module gets its own Lua state and `LState` wrapper. Globals `os`, `io`,
  `package`, `debug`, `channel`, `coroutine`, `loadfile`, `dofile`, `load`,
  `loadstring`, `require`, `collectgarbage`, `print`, `getfenv`, `setfenv`,
  `module`, `newproxy` and `string.dump` are removed. Lua code uses only
  `owo.*`.
- Permissions: `db.read`, `db.write`, `events.subscribe`, `log.write` are
  available to untrusted modules when declared; `http.request`, `events.emit`
  and `secrets.read` require `trusted: true`. Unknown permissions fail module
  load; unknown permissions or undeclared events are denied at runtime.
- Limits come from core environment variables (positive integers/durations):
  `MODULE_REQUEST_TIMEOUT` (5s), `MODULE_MAX_INSTRUCTIONS` (1000000),
  `MODULE_MAX_REQUEST_BYTES` (1 MiB; gateway reads the same variable and rejects
  oversized bodies before buffering), `MODULE_MAX_RESPONSE_BYTES` (1 MiB),
  `MODULE_MAX_DATA_BYTES` (10 MiB), `MODULE_HTTP_TIMEOUT` (5s),
  `MODULE_HTTP_MAX_BYTES` (1 MiB). Lua instruction and request timeouts are
  enforced per call.
- A module that fails to load (bad manifest/marker/Lua/init, route conflict) is
  reported in its extension status and per-scope `logs/<scope>/module.jsonl`;
  it does not block other modules or core. Reload scans uploads periodically
  (2 s in core) and on demand, fingerprinting `.meta/config.yaml` and
  `index.lua`: unchanged modules keep their Lua state without re-running init,
  while a changed module is reloaded atomically (in-flight invocations finish
  on the previous state). A failed reload keeps the previous working version
  active and records the error; deleted or disabled modules are removed. Root
  `.meta`, reserved scopes (`worker.db`, `events.db`, any `module.db` segment,
  and first segments reserved for gateway routes such as `backup`, `admin`,
  `assets`, `cache`, `robots.txt`, `sitemap.xml`, `openapi.json`) are rejected.
- Limits bound execution time, instructions and API/body sizes. `gopher-lua`
  itself has no hard per-state memory cap, so a malicious or buggy module can
  still allocate large in-process memory despite instruction limits; this is
  the residual Q2 risk (mitigation: separate process per untrusted module later,
  see `journal/backlog/2026-12-24_extension-security-and-limits.md`).
- `owo.route{...}` is declared inline at load time. Routes are relative to the
  logical scope (`<scope>/<route>`); reserved first segments (`admin`,
  `backup`, `assets`, `cache`, `robots.txt`, `sitemap.xml`, `openapi.json`) are
  rejected. Methods: `GET`, `POST`, `PUT`, `PATCH`, `DELETE`.
- `owo.error(status, message)` returns a JSON `{error: message}` response.
  Invalid input/path/method produce 400/405 (with `Allow`), handler failures
  500/504, invalid response 500 and oversized input/output 413. The host
  validates input and response against the declared JSON Schema subset
  (`type`, `properties`, `required`, `additionalProperties`, `items`, `enum`,
  `const`, `minimum`, `maximum`, `minLength`, `maxLength`, `pattern`,
  `minItems`, `maxItems`).

## Host API

- `owo.db.table(name)` → `{get(id), list(), insert(record), update(id, patch),
  delete(id)}`; records are JSON objects. `id` is generated when absent;
  `created_at` is assigned by the host on insert and preserved on update.
- `owo.config.get(name)` returns the effective owner/default parameter value.
- `owo.env(name)` (permission `secrets.read`, trusted only) reads a key from
  `private/<scope>/.env.encrypted`; missing value returns `nil`, missing/bad key
  or corrupted file fails closed.
- `owo.log(level, message)` (permission `log.write`) appends a JSONL entry to
  `logs/<scope>/module.jsonl`; `owo.http.request{method,url,headers?,body?,timeout?}`
  (permission `http.request`, trusted only) enforces the owner `http.allowlist`
  by exact host/host:port, rejects userinfo, validates redirects against the
  allowlist (max 10), and applies timeout and response byte limits. `owo.events.on(name, handler)`
  (permission `events.subscribe`, declared event) registers an event handler
  receiving `{id, name, payload}`. `owo.events.emit(name, payload)`
  (permission `events.emit`, trusted only, declared catalog event) enqueues an
  event through the core outbox.
- Secrets flow: the owner places `.env` in `uploads/<scope>/.env`; this
  plaintext is hidden from all HTTP/listings/sitemap/backup/git scanner. Worker
  (`worker.private`, requires `core.server-modules`) mirrors directory
  structure from uploads to `private/` (no files/symlinks/`.owo.tmp`/`.git`),
  encrypts `.env` with AES-256-GCM using `keys/secrets.key` (no-clobber
  generation) into `private/<scope>/.env.encrypted`, and removes the plaintext
  only after success. Private-only files are never deleted; only empty mirrored
  directories are removed.

## Data layer

- Each module gets a separate SQLite database at
  `data/<scope>/module.db` (WAL, `busy_timeout=5000`, `PRAGMA user_version`
  host migrations). Tables `_owo_meta` and `_owo_records(table_name, id,
  payload, created_at, updated_at)` store records plaintext. The data layer is
  accessed only through `owo.db`; direct SQL is unavailable.
- A bytes quota (`MODULE_MAX_DATA_BYTES`) is checked against `module.db` and
  its WAL before writes; exceeding it logs an error and fails the call.
  Corrupt files, unsupported schema versions and quota errors are logged per
  scope. Module data is plaintext at rest by owner decision Q4; encryption is
  deferred (`journal/backlog/2026-12-29_module-data-encryption-at-rest.md`).

## Events

- Catalog v1: `resource.changed`, `resource.deleted`, `instance.started`.
  Producers: worker/git scanner and git pull results (`resource.changed` /
  `resource.deleted` with payload `{source:"git", path}`) and core after
  initial module load (`instance.started`, payload `{}`).
- Core owns a durable SQLite outbox at `data/events.db` with tables
  `events(event_id, name, payload, created_at)` and
  `deliveries(event_id, subscriber, status, attempts, next_attempt_at,
  last_error, delivered_at)`. Module subscriptions come from manifest `events`
  (sync removes/dead-letters stale subscribers). Delivery is asynchronous
  at-least-once with a stable `event_id`, exponential backoff, max attempts and
  dead-letter logging; `EVENT_MAX_ATTEMPTS` (5) and `EVENT_POLL_INTERVAL` (1s)
  configure it. Exactly-once is not promised; modules deduplicate by event id.
- `owo.events.emit` accepts only catalog events declared in the manifest and
  passes through the same outbox. Outbox retention/compaction and a payload size
  cap remain open
  (`journal/backlog/2026-12-29_events-retention-and-payload-limits.md`).
- `resource.changed`/`resource.deleted` handlers run only when the payload
  `path` equals the module's logical scope; paths below the scope are delivered
  only when `scope.children: true`. Events without a path payload
  (`instance.started`) and module-emitted events are not path-filtered.

## Route declarations and OpenAPI 3.1

Routes are declared inline in Lua with JSON Schema subsets:

```lua
local notes = owo.db.table("notes")

owo.route{
  method = "GET",
  path = "/notes/{id}",
  summary = "Get a note",
  params = { id = { type = "string", required = true } },
  responses = {
    [200] = { description = "Note", schema = { type = "object" } },
    [404] = { description = "Not found" },
  },
  handler = function(req)
    local row = notes.get(req.params.id)
    if not row then return owo.error(404, "not found") end
    return row
  end,
}
```

- Static gateway OpenAPI 3.1 is generated from declarative Go descriptions in
  `internal/packages/openapi31` by `./scripts/generate-openapi.sh` into
  `docs/public/openapi.json` and embedded `internal/packages/openapi31/gateway.json`
  (no `swag`).
- `ServerModules.GetOpenAPI` returns the paths fragment for active loaded
  modules only (disabled/failed/absent modules and unavailable
  `core.server-modules` return an empty fragment or `FailedPrecondition`).
  Gateway `GET /openapi.json` returns the merged static + active module
  document (module ops only when `gateway.server-modules` is active and core
  responds; otherwise fails closed to the static document and logs). CLI
  `owo openapi [--base file]` prints the merged document using the embedded
  static base by default.

## Backups

- `GET /backup` returns a JSON index of groups (`uploads`, `keys`, `data`,
  `private`, `extensions`, `logs`) with `name`, `description`, `available`,
  `file_count`, `size_bytes`, `last_modified` (RFC3339). `GET /backup/{group}`
  and `GET /backup/all` stream zip archives with paths prefixed `<group>/...`.
- Excluded: `cache/`, `.owo.tmp`, invalid/external/directory symlinks,
  `.db-wal`/`.db-shm`, and plaintext `.env`/`.env.*` everywhere; private
  `<scope>/.env.encrypted` is included. SQLite files (`worker.db`, `events.db`,
  `data/**/module.db` or any file with SQLite header) are snapshotted with
  `VACUUM INTO` into a `0700` temp directory outside uploads and cleaned up on
  error/cancel; snapshot errors cancel before headers (fail-closed). Symlinks
  whose resolved target is sensitive are skipped as well (including aliases to
  `.env`). Limits `BACKUP_MAX_BYTES`/`BACKUP_MAX_FILES` apply to the whole
  requested archive (including cumulative `/backup/all`); one archive runs at a
  time (concurrent returns 429) while the index stays available; missing/invalid
  groups return 404; stream write errors return an error instead of a silent
  truncated archive. Archives are plain zips behind Bearer auth/TLS; passphrase
  protection for `keys`/`private` is not implemented.

## Diagnostics

- Module/load/runtime/db/env/http/quota errors are written to
  `logs/<scope>/module.jsonl` (serialized JSONL fields `time`, `level`, `scope`,
  `kind`, `message`, no secret values) and stderr logs. Rotation/retention is
  deferred (`journal/backlog/2026-12-25_per-path-diagnostics-logs.md`).

See also: [Extension architecture](./extensions.md), [Services and boundaries](./services.md).
