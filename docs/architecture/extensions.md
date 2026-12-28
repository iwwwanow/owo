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
  coexist (`owo.data` and `iwwwanow.data`).

Target layout under `<install>/`:

- `<instance>.uploads/` — user content root (currently `uploads/`);
- `<instance>.data/` — extension/module and other domain-owned data, namespaced
  by module directory path (`<instance>.data/<module-path>/`);
- `owo.cache/` — image resize cache (rebuildable, excluded from backup);
- `owo.keys/` — SSH host/auth keys and instance encryption keys (exact subpaths
  open);
- `owo.data/` — owo/service state; worker operational DB is
  `owo.data/worker.db`, other DB files and tables remain open;
- `owo.extensions/` — installed extension revisions (500 MB cap);
- `owo.logs/` — per-path diagnostics logs.

The current installer layout (`./owo/{uploads,cache,authorized_keys,ssh_keys}`)
is not migrated yet; migration to the namespaced layout is open. Backup belongs
to core and includes `owo.keys/` (without keys encrypted data cannot be
restored); it stays a streaming archive without separate backup storage.
Remaining backup scope, consistent SQLite copies, archive protection and
restore remain open
(`journal/backlog/2026-12-25_backup-core-streaming-keys.md`).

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
  `<instance>.uploads/`) at its directory path, for example
  `<instance-host>/<dir>/index.js` for a client extension or
  `<instance-host>/<dir>/index.lua` for a server module. The path defines its
  public identity.
- A server module directory contains `index.lua`; its routes are relative to the
  module directory and declared in code. For example the route `route-name`
  becomes `<dir>/route-name` on the instance host.
- Extension directories remain ordinary visible directories in the content tree;
  a separate model for private files and hiding is tracked in
  `journal/backlog/2026-12-24_private-files-and-hiding.md`.
- Core reserved routes (`robots.txt`, `sitemap.xml`, `backup`, `cache/clear`,
  `assets/`, `?api`, `?static`) always stay with core.

## Marker and manifest

- The top comment of an extension file carries the reserved marker `OWO`
  (`// OWO` in JS-like files, `-- OWO` in Lua). Files with this marker are owo
  extensions and are picked up by the community catalog/scanner.
- A strict YAML sidecar manifest `config.yaml` sits next to the entry file
  (`index.js` / `index.lua`) inside the module directory; unknown keys are
  rejected. Version 1 fields:
  - `name`, `description`;
  - `type` (`client` or `server`; `prerender` reserved);
  - `version` (extension version) and `apiVersion` (host contract version, integer `1`);
  - `permissions`;
  - `params` (schema and defaults);
  - `events` (server): list of subscribed event names.
- Routes of server modules are not in the manifest: they are declared inline in
  Lua code (`owo.route{...}`), together with their JSON Schema subsets. The host
  registers the routes on module load, validates input/output against the
  declared schemas and merges operations into `openapi.json` together with the
  static `swag` part.
- A module that fails to load produces a warning and a log entry without blocking
  other modules; per-path diagnostics logs are proposed in
  `journal/backlog/2026-12-25_per-path-diagnostics-logs.md`.

## Events

- Event names are dot-separated identifiers from a versioned core catalog, for
  example `resource.changed`, `resource.deleted`, `instance.started`.
- `process-some-action.lua` is a handler file name, not an event name. Modules
  subscribe to catalog event names declared in the manifest; handlers live in
  module code. Event subscriptions act like a permission: the host delivers and
  accepts only events declared in the manifest and rejects undeclared
  subscriptions.
- Event payload formats, delivery guarantees, retries, idempotency and external
  webhooks are open (`journal/backlog/2026-12-24_events-webhooks-lifecycle.md`).
- The scanner initially emits `resource.changed` per uploads-relative path with
  payload fields `source: "git"` and `path` (source name agreed 2026-12-25,
  replaces the working name `git_resource_changed`; the path field is the
  current implementation). Core currently records these events in memory; a
  durable outbox, delivery guarantees, retries and idempotency remain open
  (`journal/backlog/2026-12-24_events-webhooks-lifecycle.md`,
  `journal/backlog/2026-12-28_core-events-outbox-open-question.md`). Events,
  catalog and outbox belong to core, not to the api service.
- Implementation sequence: use cases first, then module code, then the owo
  implementation. Use cases include a graffiti wall and the publication
  "meeting with goddess of flowers 2" for all network users
  (`journal/backlog/2026-12-24_server-modules-runtime.md`).

## Delivery, registries and trust

- Native extensions live in the `extensions/` directory of the public
  `iwwwanow/owo` repository; repository tags/commits pin the native registry, and
  an instance keeps an installed local copy for offline runtime.
- Community extensions come from an external public catalog/registry (planned
  GitHub repository). The registry is the discovery and update source, not a
  runtime dependency.
- An instance stores an installed copy pinned by version/commit/hash, so runtime
  works offline and reproducibly, and backup and git integration capture the
  state. Installed revisions: the active copy in uploads is a copy (not a
  symlink, in `<instance>.uploads/`), all revisions are kept for now, and a
  temporary 500 MB cap applies to `owo.extensions/` with logging; the
  hash/path scheme, directory sub-layout and timestamp/content-hash question
  remain open
  (`journal/backlog/2026-12-25_extension-versioned-install-dirs.md`).
- Local and community extensions are untrusted by default and run in a sandbox.
  Trust is configured by the instance owner in `config.yaml` inside the module
  directory (`<dir>/config.yaml`). Trust from downloaded files/archives is
  ignored, and install/update must preserve the owner's config. Permissions are
  declared in the manifest, enforced by the host and deny by default. Sandbox
  mechanics and resource limits are open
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
  `.meta/index.js`. Server module enablement, parameters and trust live in
  `config.yaml` inside the module directory (see
  [Server modules](./server-modules.md)).
- Core owns storage and backup. Extension data is stored in the domain data
  group `<instance>.data/` (for example `iwwwanow.data/`), outside public
  uploads. There is no separate extension id: the namespace mirrors the module
  directory path (for example module `<instance>.uploads/somedir/` stores data
  in `<instance>.data/somedir/`). Storage selected: a separate SQLite file per
  module under `<instance>.data/<module-path>/`; the file name is open (only
  `owo.data/worker.db` is fixed so far). Backup belongs to core (api keeps
  only the HTTP route) and is a streaming archive without separate backup
  storage; `owo.keys/` is included, otherwise encrypted data cannot be restored
  (`journal/backlog/2026-12-25_backup-core-streaming-keys.md`). The current
  `/backup` endpoint still archives uploads only; exact group scope, consistent
  SQLite copies, archive protection and restore remain open. Data remains
  encrypted at rest and in backup. Encryption keys are auto-generated and live
  in `owo.keys/`; key scope (one key per instance vs per-module key) remains
  open (`journal/backlog/2026-12-24_extension-security-and-limits.md`). The
  `.env.encrypted` idea for module/webhook secrets is open
  (`journal/backlog/2026-12-25_secrets-env-encrypted.md`). Worker operational
  data lives in `owo.data/worker.db`: the current SQLite schema stores git
  repository stat snapshots (path signature, derived parent `max_mtime_ns`,
  changed-file `sha256`) and baseline markers; other DB names and tables remain
  open (see [Services and boundaries](./services.md) for service ownership).
  (`journal/backlog/2026-12-25_worker-service-boundaries.md`).

## HTTP access

- Client assets must be served to the browser; server module code and extension
  data must not be available through raw `?static`. The exact policy for
  `?static` (server/data, `config.*`, `.meta/*`) is deferred to
  `journal/backlog/2026-12-24_raw-static-access-policy.md`.

## Diagnostics

- Per-path diagnostics logs (one `.jsonl` file per path) live in `owo.logs/` and
  are proposed in `journal/backlog/2026-12-25_per-path-diagnostics-logs.md`.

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
