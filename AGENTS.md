# AGENTS.md

Guidance for coding agents working in this repository.

## Product boundaries

- **Core owo and the admin panel are separate services.** The admin panel is an
  optional sidecar module in this repository, deployed as a separate container. Core
  owo must keep working with the admin panel absent.
- **Every capability must be available through files/SFTP/CLI/HTTP.** The admin panel
  is only an optional UI over the same contracts; no core feature may depend on the
  admin panel. Diagnostics, errors, aliases, previews, script/module management and
  tokens need a headless path.
- **Check independence and responsibility boundaries before changing a feature that
  spans services.** Name which service owns the behavior, data and contract; verify
  the feature still works when the other service is absent; do not leak admin
  assumptions into core or privileged core shortcuts into admin. Add or update tests
  and smoke checks for independent operation where applicable.

## Extension architecture

- Common extension contract (types, marker and manifest, events, trust,
  delivery, data, platform requirements): `docs/architecture/extensions.md`.
- Lua server modules, inline route declarations, OpenAPI and `owo.db`:
  `docs/architecture/server-modules.md`.
- Open implementation questions stay in the linked `journal/backlog/2026-12-24_*.md`
  notes.

## Planning

- Active queue and status: `journal/plans/2026-12-19.master.owo-backlog-implementation.md`.
- Journal layout: `docs/`, `journal/`, `data/` per the shared docs layout.
