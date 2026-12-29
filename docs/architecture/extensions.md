# Extension architecture

Agreed contract for owo extensions: client scripts, server modules and the
reserved prerender execution mode. Open implementation questions stay in the
journal backlog notes linked from the sections below.

## Boundaries

- Core owo owns the extension contract, lifecycle, permissions, storage and
  data access. An extension never patches the core.
- The admin panel is an optional sidecar over the same headless contracts
  (files/SFTP/CLI/HTTP). No extension feature may depend on it.
- Services are independently runnable and optional: core, gateway, renderer and
  worker can each be started alone, and every service publishes the list of
  features it supports; features whose dependencies are absent are disabled
  and not exposed or rendered. Boundaries, gRPC contracts, feature registry
  (covered by tests) and deployment candidates are described in
  [Services and boundaries](./services.md).
- `owo.domain` hosts owo instances and follows the same contract.

## Instance layout

Instance files are split into namespaced groups by owner:

- `owo.<group>` — owo-owned system and service data;
- `<instance>.<group>` — domain/user data of the instance (for example
  `iwwwanow.uploads`, `iwwwanow.data`), so owo-owned and domain-owned groups can
  coexist (`owo.data` and `iwwwanow.data` on the host; inside an instance they
  map to flat `data/`, `uploads/`, etc.).

Normal instances use a flat layout under `OWO_ROOT` (default `/var/www/owo`):

- `uploads/` — user content root (`PUBLIC_DIR`);
- `data/` — extension/module data, namespaced by module path
  (`data/<module-path>/module.db`); worker operations DB is `data/worker.db`;
  core events outbox is `data/events.db`;
- `keys/` — instance/extension encryption keys (owned by `KeyStore`);
- `extensions/` — installed extension revisions;
- `logs/` — per-path diagnostics logs;
- `cache/` — image resize cache (rebuildable, excluded from backup);
- `private/` — private instance files (encrypted `.env.encrypted` per module);
  worker mirrors uploads directory structure here without private-only files.

Host mapping for master mode (`~/.owo/owo.<scope>` and
`~/.owo/<instance>.<scope>` mounted into `/var/www/owo/<scope>`) is a later
iteration (`journal/backlog/2026-12-29_master-mode-instances-and-k3s.md`).

Environment overrides for dev/tests: `OWO_ROOT`, `PUBLIC_DIR`, `DATA_DIR`,
`KEYS_DIR`, `EXTENSIONS_DIR`, `LOGS_DIR`, `CACHE_DIR`, `PRIVATE_DIR`;
`WORKER_DB_PATH` overrides the worker DB path. New installs create the flat
target layout directly; old layouts are not migrated (uploads are moved
manually, `journal/backlog/2026-12-29_install-modes-and-layout-reset.md`).
Backup belongs to core and includes groups `uploads`, `keys`, `data`,
`private`, `extensions`, `logs` with consistent SQLite snapshots (`VACUUM INTO`)
and streaming zips; `cache/`, `.owo.tmp`, `.env`/`.env.*` (except
`private/**/.env.encrypted`), WAL/SHM sidecars and invalid symlinks are
excluded. `GET /backup` returns the group index, `/backup/{group}` and
`/backup/all` stream archives; archive passphrase protection and restore remain
open (`journal/backlog/2026-12-25_backup-core-streaming-keys.md`).

## Extension kinds

- **client** — browser JavaScript loaded by a page. A directory attaches its
  scripts through `.meta/index.js`; shared or library scripts are imported from
  there using absolute paths. No separate per-page extension registry or global
  enable config is required.
- **server** — Lua modules running on the server: custom routes, data/CRUD
  through the owo API and event subscriptions. Works without the admin panel.
  See [Server modules](./server-modules.md).
- **prerender** — reserved execution mode in which a client script runs on the
  server (headless browser) to apply static DOM mutations. Planned as a separate
  iteration (master plan item 19); not implemented.

## Location and naming

- An extension is placed in the instance uploads (target group
  `uploads/`) at its directory path, for example
  `<instance-host>/<dir>/index.js` for a client extension or
  `<instance-host>/<dir>/index.lua` for a server module. The path defines its
  public identity.
- A server module physically stores `index.lua` and `config.yaml` in
  `<target-dir>/.meta/`; its logical path, URL base and data directory are
  `<target-dir>`, existing target content is preserved and hashes cover only
  `.meta`. Its routes are relative to the logical scope and declared in code:
  `route-name` becomes `<dir>/route-name` on the instance host. A root
  `uploads/.meta` is forbidden.
- Extension directories remain ordinary visible directories in the content tree;
  a separate model for private files and hiding is tracked in
  `journal/backlog/2026-12-24_private-files-and-hiding.md`.
- Core reserved routes (`robots.txt`, `sitemap.xml`, `backup`, `cache/clear`,
  `assets/`, `?api`, `?static`) always stay with core.

## Marker and manifest

- Entry file: `index.js` for `client`, `index.lua` for `server`. It must be a
  regular file with no symlink component under uploads. After an optional UTF-8
  BOM, the first line must match `^// OWO(?:[ \t].*)?\r?$` (JS) or
  `^-- OWO(?:[ \t].*)?\r?$` (Lua); CRLF is allowed. Leading blank lines,
  shebangs, block comments, `// OWOfoo`, `//  OWO` and invalid UTF-8 fail.
- A strict YAML sidecar manifest `config.yaml` sits next to the entry file;
  unknown keys, wrong types, duplicate keys, multiple documents (including a
  trailing `---`), empty files, invalid UTF-8, anchors and merge keys (`<<`) are
  rejected; a UTF-8 BOM is accepted. Package fields:
  - `name` (non-empty single-line string without control characters);
  - `description` (string);
  - `type` (`client` or `server`; `prerender` is reserved and rejected);
  - `version` (non-empty string without whitespace/control characters);
  - `apiVersion` (integer `1`);
  - `permissions` (unique identifiers `^[a-z][a-z0-9-]*(\.[a-z0-9-]+)*$`);
  - `events` (unique dotted names `^[a-z][a-z0-9-]*(\.[a-z0-9-]+)+$`; only for
    `server`, empty for `client`);
  - `params` (`name` matching `^[a-z][a-z0-9_-]*$` to an object with required
    `type` `string`/`integer`/`number`/`boolean`, optional `required` boolean
    default `false`, `default`, `description`; `default` must match `type` and a
    required parameter needs a default or owner value in the final config);
  - `scope` (server only: `{children: bool}`, default `false`).
- Owner fields live in the same `config.yaml` and are validated by type but
  ignored when they arrive inside a downloaded package: `enabled` (bool, default
  `true`), `trusted` (bool, default `false`), `http.allowlist` (unique explicit
  `host` / `host:port`, no scheme/path/userinfo/wildcards; lowercase hostname or
  IP literal, port 1..65535) and `params.<name>.value` (owner value checked
  against `type`). Installs use owner defaults; updates preserve existing owner
  fields and reject incompatible parameter/allowlist changes before touching
  the active copy. Writes use `.owo.tmp` and atomic replace.
- `GET /admin/extensions` and `GET /admin/extensions/item/{path}` return each
  parameter's `name`, `type`, `required`, `default`, `description`, owner
  `value` and effective value, plus revision metadata and an extension `error`
  field; a broken extension (manifest/marker) is reported in its `error` field
  without blocking the rest of the list.
- Routes of server modules are not in the manifest: they are declared inline in
  Lua code (`owo.route{...}`), together with their JSON Schema subsets. The host
  registers the routes on module load, validates input/output against the
  declared schemas and exposes active module operations through
  `ServerModules.GetOpenAPI` / gateway `GET /openapi.json` merged with the
  statically generated OpenAPI 3.1 gateway document (`internal/packages/openapi31`).
- A module that fails to load produces a warning and a per-scope JSONL log entry
  in `logs/<scope>/module.jsonl` without blocking other modules; rotation and
  retention remain deferred
  (`journal/backlog/2026-12-25_per-path-diagnostics-logs.md`).

## Events

- Event names are dot-separated identifiers from a versioned core catalog, for
  example `resource.changed`, `resource.deleted`, `instance.started`.
- `process-some-action.lua` is a handler file name, not an event name. Modules
  subscribe to catalog event names declared in the manifest; handlers live in
  module code. Event subscriptions act like a permission: the host delivers and
  accepts only events declared in the manifest and rejects undeclared
  subscriptions.
- Catalog v1 (`resource.changed`, `resource.deleted`, `instance.started`) is
  implemented with JSON payloads in core's durable SQLite outbox
  (`data/events.db`, tables `events`/`deliveries`). Delivery is asynchronous
  at-least-once with stable `event_id`, backoff, max attempts (`EVENT_MAX_ATTEMPTS`)
  and dead-letter logs; subscriptions are synced from module manifests. The
  worker scanner/git pull emits `resource.changed`/`resource.deleted` with
  payload `{source: "git", path}`; core emits `instance.started` after initial
  module load. External webhooks remain deferred
  (`journal/backlog/2026-12-24_events-webhooks-lifecycle.md`). Events, catalog
  and outbox belong to core, not to the api service.
- Implementation sequence: use cases first, then module code, then the owo
  implementation. Use cases include a graffiti wall and the publication
  "meeting with goddess of flowers 2" for all network users
  (`journal/backlog/2026-12-24_server-modules-runtime.md`).

## Delivery, registries and trust

- Native extensions live in the `extensions/` directory of the public
  `iwwwanow/owo` repository (the repository ships extracted client scripts);
  repository tags/commits pin the native registry, and an instance keeps an
  installed local copy for offline runtime. Native catalog entries are client
  extensions with a strict `config.yaml` and `index.js` OWO marker.
- Community extensions come from an external public GitHub catalog whose
  repository URL is configured per instance with `OWO_COMMUNITY_CATALOG_URL`
  (catalog directory `extensions/`). The registry is the discovery and update
  source, not a runtime dependency; without the variable the community source
  is unavailable with a clear error.
- Remote sources (`native`/`community`) download a GitHub tar.gz archive for the
  requested tag or full commit pin over HTTPS through an injectable HTTP client.
  Redirects must stay HTTPS on `github.com`/`codeload.github.com` (at most five,
  no downgrade). Downloads stream into `uploads/.owo.tmp/`; extraction accepts
  only regular files and directories under one archive root, rejects traversal,
  symlinks/special files and duplicates, and enforces configurable limits
  (`CATALOG_ARCHIVE_MAX_BYTES` 64 MiB, `CATALOG_EXTRACTED_MAX_BYTES` 128 MiB,
  `CATALOG_MAX_FILES` 10000, `CATALOG_HTTP_TIMEOUT` 2m). Only `type: client`
  extensions are accepted from the script library. `pin` is required: a tag
  (a leading `refs/tags/` is stripped, `/` is allowed in tag segments) or a full
  40-hex commit; branch refs and unsafe pin characters are rejected. Catalog
  listing accepts `source native|community` and a pin, returns entries with a
  per-entry `error` field for broken/unsupported entries, and fails the call on
  unavailable sources or bad pins; `source=local` is rejected.
- An instance stores an installed copy pinned by version/commit/hash, so runtime
  works offline and reproducibly, and backup and git integration capture the
  state. Installed revisions live under `extensions/` using schema A:
  `<sha256(sourceURL)>/<sha256(modulePath)>/<sha256(payload)>`, with metadata
  (`source`, `location`, `pin`, `contentHash`, `installedAt`, `committedAt`,
  staged/committed status) in a sibling `.meta.json`. Source `local` keeps
  uploads-relative `location`; remote `location` is `<name>` under `extensions/`
  and is stored as `extensions/<name>` in revision metadata. The active copy in
  `uploads/<path>` is a copy, not a symlink; all revisions are kept for now. An
  active-revision pointer under `extensions/state/` selects the revision that
  matches the active content when the same payload comes from different
  sources; installs without a pointer fall back to scanning revisions, and
  `InstalledAt` is preserved. Staging and the previous active copy live in
  `uploads/.owo.tmp/` (excluded from listing/content, `?static`/OpenUpload,
  backup, git scanner, sitemap and the manager scan), are cleaned/recovered on
  startup or the next operation, and the empty `.owo.tmp` root is removed after
  operations. `Recover` ignores a non-directory `.owo.tmp` and invalid backup
  entries instead of failing core startup; OpenSSH `internal-sftp` still exposes
  the directory while it exists or if a client creates it
  (`journal/backlog/2026-12-29_service-tmp-sftp-exclusion.md`). The payload hash
  covers regular files with a normalized `config.yaml` whose owner fields are
  stripped; for server modules it covers only `.meta` files (`index.lua` +
  normalized `config.yaml`) and install/update into an existing target
  directory keeps its content. An update with the same hash and valid owner
  config reuses the revision, updates `pin`/`location` in metadata after
  successful activation, and creates no new revision; a new payload keeps the
  old revision. The 500 MiB per-instance limit belongs to master mode and is not
  enforced in the ordinary prelude iteration
  (`journal/backlog/2026-12-29_extension-revision-layout-and-limit.md`,
  `journal/backlog/2026-12-29_instance-disk-quota-scope.md`).
- Local and community extensions are untrusted by default (`trusted: false`);
  native extensions installed fresh default to `trusted: true`. Trust is
  configured by the instance owner in `config.yaml` inside the module metadata
  (`<dir>/.meta/config.yaml` for server modules; `<dir>/config.yaml` for client
  extensions). Trust from downloaded files/archives is ignored, and
  install/update must preserve the owner's config. Permissions are declared in
  the manifest, enforced by the host and deny by default; resource limits and
  request/instruction timeouts are configurable (`MODULE_*`). Browser sandbox
  mechanics for untrusted client scripts are not implemented yet: `trusted`
  defaults, owner control and explicit attachment through `.meta/index.js` are
  available, while the sandbox itself is deferred to a separate task
  (`journal/backlog/2026-12-29_community-client-sandbox-open-question.md`);
  sandbox mechanics and resource limits in general remain open
  (`journal/backlog/2026-12-24_extension-security-and-limits.md`).
- Lua modules interact with the host only through `owo.*` (no `os`, `io`,
  `package`, `debug`, `loadfile`, `dofile`); each module has its own
  permissions. Outbound HTTP is denied by default and allowed explicitly via a
  host allowlist in the module `config.yaml`. `trusted` expands permissions but
  limits still apply.

## Configuration and data

- owo configuration and extension metadata move to a single YAML format. Moving
  the uploads root config from json/yaml/yml to YAML only is a separate backlog
  item (`journal/backlog/2026-12-24_uploads-config-yaml-only.md`).
- Client scripts need no global enable section; page scripts stay in
  `.meta/index.js`.
- Core owns storage and backup. Extension data is stored in the domain data
  group `<instance>.data/` (for example `iwwwanow.data/`), outside public
  uploads. There is no separate extension id: the namespace mirrors the logical
  module path (for example module `uploads/somedir/` stores data in
  `data/somedir/module.db`). Storage is a separate SQLite file per module (WAL,
  host migrations, plaintext records via `owo.db`); encryption at rest is
  deferred by owner decision Q4
  (`journal/backlog/2026-12-29_module-data-encryption-at-rest.md`). Backup
  belongs to core (api keeps the HTTP route) and covers grouped instance state
  (`uploads`, `keys`, `data`, `private`, `extensions`, `logs`) with consistent
  SQLite `VACUUM INTO` snapshots; `GET /backup` returns the group index and
  `/backup/{group}`/`/backup/all` stream plain zip archives behind Bearer
  auth/TLS. `keys/` is included; archive passphrase protection and restore
  remain open (`journal/backlog/2026-12-25_backup-core-streaming-keys.md`).
  Module secrets use `.env` in `uploads/<scope>/` -> worker AES-256-GCM
  encryption with `keys/secrets.key` -> `private/<scope>/.env.encrypted`;
  plaintext is removed only after success and hidden everywhere meanwhile
  (`journal/backlog/2026-12-25_secrets-env-encrypted.md`). Worker operational
  data lives in `data/worker.db` (git stat snapshots and baseline markers);
  core events outbox lives in `data/events.db`. See
  [Services and boundaries](./services.md) and
  `journal/backlog/2026-12-25_worker-service-boundaries.md`.
- Server module enablement, parameters and trust live in
  `<scope>/.meta/config.yaml` (see [Server modules](./server-modules.md)).

## Key store

- `internal/packages/keystore` provides a minimal generic `KeyStore`:
  `EnsureKey(keyID)` / `KeyPath(keyID)` with injectable randomness and path
  strategy, `crypto/rand` generation of 32 bytes, atomic no-clobber publish
  (temp + hard-link/rename fallback), `0600` files in `0700` directories under
  `keys/`, validation of relative key IDs without path traversal, rejection of
  symlinks, existing keys with wider permissions or invalid length/zero content,
  and no key material in errors or logs. Envelope wrapping, master/child
  distribution and module data encryption remain open
  (`journal/backlog/2026-12-29_keys-and-secret-levels.md`).

## Management contract (prelude)

- gRPC `owo.v1.ExtensionManager` (core): `ListExtensions`, `GetExtension`,
  `InstallExtension`, `UpdateExtension`, `SetExtensionConfig`,
  `ListCatalogExtensions`; unavailable `core.extensions` returns
  `FailedPrecondition` with `FeatureUnavailable`. Script-library operations
  (native/community install/update and catalog listing) also require active
  `core.script-library`; local install/update still works with only
  `core.extensions`.
- Gateway HTTP routes under reserved prefix `/admin/extensions` (checked before
  `?static`/`?api`/content routes): `GET /admin/extensions`,
  `GET /admin/extensions/catalog?source=...&pin=...`,
  `GET|PATCH /admin/extensions/item/{path}`,
  `POST /admin/extensions/install`, `POST /admin/extensions/update`. Auth uses
  the same Bearer `ADMIN_TOKEN` as `/backup` and `/cache/clear`; order is
  feature check (404), unset token (404), method check (405 with `Allow`), token
  check (401). The catalog route additionally requires `gateway.script-library`
  (which requires `gateway.extensions` and `core.script-library`), checked
  before unset token/method/auth. `{path}` segments are URL-escaped from
  `EscapedPath`, unescaped per segment and reject `.`/`..`/empty/backslash/NUL/
  broken escapes/escapes outside uploads. Status codes: invalid/manifest 400,
  not found 404, conflict 409, limit 413, internal 500. PATCH semantics: missing
  fields stay unchanged; `allowlist: []` clears; `params.<name>: null` resets to
  the default (or drops the owner value); `params: null` and `allowlist: null`
  are 400. Install/update accept `sourceKind` `local|native|community` and a
  `pin` for remote sources; native/community resolve archives by pin.
- CLI `owo extensions [--json] list|status|install|update|catalog|enable|disable|set`
  calls core gRPC (`CORE_ADDR`, default `127.0.0.1:9001`), prints human-readable
  output or JSON and exits nonzero on errors. `install`/`update` accept
  `--source local|native|community` and `--pin`; `catalog --source
  native|community --pin PIN` lists catalog entries.
- Features: `core.extensions`, `gateway.extensions`, `core.script-library`,
  `gateway.script-library`, `core.server-modules`, `core.events`,
  `gateway.server-modules` and `worker.private` are active; optional service
  `admin` publishes active `admin.panel` (requires `core.content`) and
  `admin.extensions` (requires `gateway.extensions`) only when it registers.
  `OWO_DISABLED_FEATURES` is parsed by the admin service for its own feature
  ids before registration; without core no admin features appear in
  `ListFeatures`, and without gateway only `admin.panel` is active. Gateway and
  CLI use OpenAPI 3.1 generated by `internal/packages/openapi31`; module
  operations are merged at runtime.
- Optional admin sidecar: `admin.panel` gates Files/Preview/backup/cache proxy
  and `admin.extensions` gates the extensions UI and proxy; the admin service
  reads feature statuses fail-closed via core `ListFeatures` and never adds
  core RPCs. It proxies existing `/admin/extensions*` gateway routes with the
  server-side `ADMIN_TOKEN`, manages files/aliases only through the core
  container SFTP (`SFTP_ROOT=PUBLIC_DIR`), hides root `.owo.tmp`, every `.git`
  segment and its own `.owo-admin-tmp-*` temp files, and previews only saved
  public pages via `PREVIEW_BASE_URL` + transliterated path (no draft preview
  contract). See [Services and boundaries](./services.md) and
  `docs/guide/deployment.md`.

## HTTP access

- Client assets must be served to the browser. `.env` and `.env.*` are hidden
  from all HTTP routes/pages/`?api`, listings, sitemap, backup and git scanner
  (including symlink aliases resolving to them); `index.lua`, `config.yaml`,
  `.meta` assets and other files remain served normally. `.owo.tmp` stays
  hidden. SFTP exposure is outside this policy.

## Diagnostics

- Per-path diagnostics logs (one `.jsonl` file per path, e.g.
  `logs/<scope>/module.jsonl`) live in `logs/` and record module load/runtime
  errors, quota failures and `owo.log` output without secret values; rotation
  and retention remain deferred
  (`journal/backlog/2026-12-25_per-path-diagnostics-logs.md`).

## Compatibility and platform

- `apiVersion` is integer `1` (host contract version); compatibility and
  deprecation rules remain open, the deprecation window is postponed
  (`journal/backlog/2026-12-24_extension-api-versioning.md`).
- The `owo.domain` contract requires isolated per-instance roots (uploads,
  cache, extension code and data, using the namespaced instance layout) and
  quotas, including a hard memory limit,
  with no access between instances. Direction fixed: a separate
  process/container per instance with a cgroup hard memory limit and a separate
  volume; `owo.domain` is planned to be built on owo itself (self-hosting),
  with a possible CLI flag `owo init master`. Subdomain management remains
  open (`journal/backlog/2026-12-24_owo-domain-variants.md`).
