---
status: done
topics: [services, gate, coverage, proto, openapi, diary]
---
# 2026-12-28 — переезд сервисов owo: фаза 10 (полный гейт)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 10). Предыдущая фаза 9 — коммит `eb4a40b9`, дневник `journal/diary/2026-12-28_services-setup-phase-9.md`.
- Прогнан полный гейт и проверки границ по плану; исправлений кода не потребовалось.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.
- `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -count=1 -coverprofile=... ./...` + фильтр `*.pb.go` — `total: (statements) 100.0%`; все рукописные пакеты (cmd/*, config, core, core/content, core/imagecache, core/registry, core/site, domain, gateway, renderer, serviceclient, text, worker) — 100.0%.
- `./scripts/generate-proto.sh` — без diff; `./scripts/generate-openapi.sh` — без diff (в репозитории актуальные `docs/public/openapi.json`).
- Границы импортов (`go list`): `domain` — только stdlib (`path/filepath`, `slices`, `strings`, `time`), без I/O/внешних/сервисных пакетов; `core` не импортирует renderer/gateway/worker; `renderer` не импортирует core-пакеты (только contracts/domain/serviceclient/text); `gateway` не импортирует core-пакеты и не читает uploads; `worker` — только domain/grpc status.

## Остаток

- Не выполнено: фаза 11 плана (итоговый дневник, backlog, мастер-план, merge в `master`, push и ожидание CI). Push требует отдельного явного согласования владельца.
- Следующий шаг: фаза 11 — обновить журнал/мастер-план, слить ветку в `master`, запросить согласие на push.
