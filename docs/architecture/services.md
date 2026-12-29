# Services and boundaries

Agreed boundary model for owo services and shared code (2026-12-25). Open
implementation and deployment questions stay in the linked backlog notes.

## Code layout

- `internal/packages/domain` is a shared pure Go package: entities, invariants, types and
  rules without I/O. Any service may import it; it depends on nothing.
- Each service has its own package under `internal/apps/` (`core`, `gateway`,
  `renderer`, `worker`, optional sidecar `admin`) and entrypoint in `cmd/`;
  shared code lives under `internal/packages/`. The CLI lives in `cmd/cli` and
  is built as the `owo` binary (`owo init master`, backup and diagnostics).
- Internal contracts use gRPC (shared protobuf package in
  `internal/packages/contracts`); domain stays an ordinary Go package.

## Services

- **core** — platform engine and owner of state: instance config and storage,
  versioned events catalog, durable SQLite outbox and delivery (`data/events.db`),
  extension manifests/permissions/trust, in-process Lua server module runtime
  (`gopher-lua`) and module data API (`data/<scope>/module.db`), module OpenAPI
  part, keys and secrets, diagnostics, service feature registry, and the
  in-memory git repository projections and pull command queue. It does not
  serve public HTTP, render HTML or own background jobs beyond the event
  dispatcher/module reloader.
- **gateway** — thin HTTP facade: public HTTP contract and its own OpenAPI 3.1
  document (static part generated from Go declarations in
  `internal/packages/openapi31`), auth, HTTP-level routing/validation,
  translation to core gRPC calls, module route dispatch and OpenAPI merge,
  grouped backup endpoints, streaming responses. It holds no business logic,
  state or database. Admin extension management routes live under the reserved
  `/admin/extensions` prefix (`GET /admin/extensions`,
  `GET /admin/extensions/catalog`, `GET|PATCH /admin/extensions/item/{path}`,
  `POST /admin/extensions/install`, `POST /admin/extensions/update`) and reuse
  Bearer `ADMIN_TOKEN`; the catalog route additionally requires
  `gateway.script-library`. List, catalog, install, update and status extend the
  write deadline through `http.NewResponseController` (the response writer
  wrapper supports `Unwrap`). Gateway checks reserved routes before
  `?static`/`?api` and dispatching to active server modules; `.env`/`.env.*` are
  hidden everywhere.
- **renderer** — HTML presentation: templates, markdown, SEO/head, client
  scripts and optional rendering of features. It has no durable state.
- **admin** (`cmd/admin`, `internal/apps/admin`, optional sidecar) — owner GUI
  over existing headless contracts only: Go SSH/SFTP client and confined file
  backend (list/read/atomic write/mkdir/rename/delete/streaming upload and
  download/symlink aliases), HTTP API and static SolidJS + `@opencode/ui` SPA on
  its own origin/port (`ADMIN_PORT`, default 3001), gateway proxy for
  `/admin/extensions*`, `/backup` and `/cache/clear` with server-side Bearer
  `ADMIN_TOKEN`, preview URL from `PREVIEW_BASE_URL` and transliterated paths,
  same-origin/CSRF checks, security headers/CSP and fail-closed feature gating
  via core `ListFeatures`. It registers service `admin` in core and publishes
  `admin.panel` (requires `core.content`) and `admin.extensions` (requires
  `gateway.extensions`); without core no admin features are listed, without
  gateway only `admin.panel` is active. The container mounts no uploads/data/
  keys/extensions/logs/private volumes — only the dedicated SFTP client key and
  known_hosts read-only; SFTP root must equal core `PUBLIC_DIR`. The admin
  sidecar is never required by core, gateway, renderer, worker or SFTP; there
  is no built-in login (access is restricted by private network/VPN/reverse
  proxy with external authentication) and legacy admin `.link`/server
  assumptions never leak into core.
- **worker** — background work: periodic uploads scanner and git status/pull
  queue, private directory mirror and `.env` encryption. It owns `data/worker.db`
  (`OWO_ROOT/data/worker.db`) and does not serve public HTTP or own the content
  model. The git worker initializes declared repositories from ready remotes,
  reconciles stat snapshots `(mtime_ns, ctime_ns, size, inode, mode)` in SQLite,
  uses `fsnotify` only as a latency hint with full rescan on errors/overflow,
  claims queued pulls from core, and pushes projections/events and
  `resource.changed`/`resource.deleted` batches with `source: "git"` and `path`.
  Features: `worker.cache-cleanup` (requires `core.cache`), `worker.git`
  (requires `core.git`) and `worker.private` (requires `core.server-modules`,
  mirrors uploads directory structure into `private/` and encrypts
  `uploads/<scope>/.env` to `private/<scope>/.env.encrypted` with
  `keys/secrets.key`); conservative defaults are configurable (`SCAN_INTERVAL`,
  `PRIVATE_SCAN_INTERVAL`, `GIT_PULL_TIMEOUT`, `GIT_PULL_TTL`,
  `GIT_PULL_BACKOFF_MIN/MAX`, watcher debounce and poll interval). Uploads are
  treated as owner-trusted configuration for git with hooks/fsmonitor disabled
  and protocols restricted; untrusted uploads, private-repo auth and default
  tuning after load measurements remain open
  (`journal/backlog/2026-12-28_git-auth-open-question.md`,
  `journal/backlog/2026-12-28_git-untrusted-uploads-open-question.md`,
  `journal/backlog/2026-12-28_git-defaults-open-question.md`).
- `domain` is not a service.
- **CLI (`cmd/cli`, binary `owo`)** — gRPC client for core operations:
  `owo extensions [--json] list|status|install|update|catalog|enable|disable|set`
  (feature-gated by `core.extensions` and `core.script-library`, `CORE_ADDR`
  default `127.0.0.1:9001`); `install`/`update` accept `--source
  local|native|community` and `--pin`, `catalog` accepts `--source
  native|community --pin PIN`; `owo openapi [--base file]` prints the merged
  OpenAPI 3.1 document using the embedded static gateway spec by default.
- **Extension manager (core)** — owns the extension contract: strict
  `config.yaml` manifest/owner config, `OWO` marker, local/upload and remote
  catalog source validation (`native` from `iwwwanow/owo`, `community` from
  `OWO_COMMUNITY_CATALOG_URL`), archive download/extraction with redirect,
  path and size limits, catalog listing, revision store under `extensions/`
  (schema A) with an active-revision pointer under `extensions/state/`,
  staging/backup in `uploads/.owo.tmp`, generic `KeyStore` under `keys/`, and
  the gRPC `ExtensionManager` service. Shared contracts live in
  `internal/packages/layout` and `internal/packages/extensions`; key handling is
  in `internal/packages/keystore`. Features `core.extensions`,
  `gateway.extensions`, `core.script-library`, `gateway.script-library`,
  `core.server-modules`, `core.events`, `gateway.server-modules` and
  `worker.private` are active; the optional service `admin` publishes
  `admin.panel` (requires `core.content`) and `admin.extensions` (requires
  `gateway.extensions`) only when it registers. Browser sandboxing of untrusted
  client scripts is deferred to a separate task and not implemented here.

## Dependencies and ownership

- gateway, renderer and worker may call core; core does not depend on them.
- worker registers itself in core, publishes features/heartbeats/read models and
  events, and pulls queued commands from core. Core does not call worker for
  per-request health checks: business use cases read the feature registry and
  projections through ports, and domain stays free of I/O.
- OpenAPI split: core owns the module OpenAPI fragment (operations generated
  from active loaded Lua route declarations); gateway owns the static OpenAPI
  3.1 gateway document generated by `internal/packages/openapi31`. Gateway
  `GET /openapi.json` and CLI `owo openapi` merge the active module fragment
  into the static document; disabled/unavailable modules are omitted.
- Backup belongs to core; gateway exposes `GET /backup` (JSON group index) and
  `GET /backup/{group}`/`/backup/all` (streaming zip with SQLite snapshots).
  Core owns group selection, exclusions, limits and one-at-a-time protection;
  gateway maps errors and holds no backup state.
- Storage layout and groups are in
  [Extension architecture](./extensions.md#instance-layout).

## Service features and optional setup

- Every service is independently runnable and publishes a versioned list of
  features: feature id, contract version, `requires` and runtime status
  (`active`/`inactive` with a reason).
- A feature is active only when enabled by config and all its dependencies are
  active. Services start independently; missing dependencies disable only the
  dependent features. Behavior is fail-closed: renderer does not render an
  unavailable feature and gateway does not expose its routes or data; there is
  no silent degradation with empty or stale data.
- Worker registration uses a service record plus heartbeat/lease TTL and
  unregister; core computes feature availability. Features are activated after
  registration and deactivated when the lease expires.
- Git features (`core.git`, `worker.git`) follow the same fail-closed model:
  when `worker.git` is inactive or absent, core returns no git flags and
  creates no pull queue, renderer renders no git badge/classes/error, and
  gateway JSON `isGit`/`gitFailed` remain `false` (keys stay in the schema).
- The feature registry, dependency gating, feature-absent behavior and ownership
  boundaries must be covered by tests.

## Packaging and deployment

- Service entrypoints are separate binaries; the preferred packaging is a
  separate image per service. The default core image keeps the supervised
  single-container layout; the admin sidecar has its own `Dockerfile.admin`
  image (`ghcr.io/iwwwanow/owo-admin`), non-root UID/GID `10001`, static SPA,
  and talks to core over gRPC/SFTP and to gateway over HTTP. In a sidecar
  compose network core listens on `CORE_LISTEN_ADDR=0.0.0.0:9001` inside the
  private network (port 9001 is not published), admin uses `CORE_ADDR=<core>:9001`;
  the core image default stays `127.0.0.1:9001`.
- Candidate A: one container runs the service processes under a supervisor
  (no inner Docker), sharing one rootfs, localhost/UDS, one cgroup and one
  `ROOT_DIR`; `docker ps` inside shows no containers.
- Candidate D: an outer container (`owo` or `owo-master`) runs a nested
  Docker/Podman daemon or orchestrator; the host sees only the outer container,
  while inner `docker ps` shows service containers (normal install) or instance
  containers such as `owo_iwwwanow` (master).
- Both candidates are preserved for a decision closer to platform
  implementation, including how per-service images fit candidate A, nested
  runtime privileges, ports, image delivery, logs and updates
  (`journal/backlog/2026-12-25_deployment-models-services-and-containers.md`).
- Logs for the single-container candidate are deferred
  (`journal/backlog/2026-12-25_service-logs-single-container.md`).
- A release artifact with an embedded docker-compose is a separate idea
  (`journal/backlog/2026-12-25_service-bundle-compose-image.md`).
