---
status: done
topics: [services, config, cmd, diary]
---
# 2026-12-28 — переезд сервисов owo: фаза 8 (конфиги сервисов)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 8). Предыдущая фаза 7 — коммит `75c6cc65`, дневник `journal/diary/2026-12-28_services-setup-phase-7.md`.
- `internal/config`: единый `Config`/`Load` заменён на по-сервисные загрузчики и структуры: `LoadCore` (`CORE_LISTEN_ADDR`, `PUBLIC_DIR`, `CACHE_DIR`, `BACKUP_MAX_BYTES`, `BACKUP_MAX_FILES`, `FEATURE_LEASE_TTL`, `OWO_DISABLED_FEATURES`), `LoadGateway` (`PORT`, `STATIC_DIR`, `PUBLIC_URL`/`SITE_URL`, `ADMIN_TOKEN`, `CORE_ADDR`, `RENDERER_ADDR`, `OWO_DISABLED_FEATURES`), `LoadRenderer` (`RENDERER_LISTEN_ADDR`, `TEMPLATES_DIR`, `CORE_ADDR`, `OWO_DISABLED_FEATURES`), `LoadWorker` (`CORE_ADDR`, `CACHE_CLEANUP_INTERVAL`, `OWO_DISABLED_FEATURES`). Дефолты/env-имена прежние; адреса по умолчанию — `127.0.0.1:9001/9002`; каждый сервис читает только свои переменные; `FEATURE_LEASE_TTL` читает только core.
- `cmd/core` использует `LoadCore` и `registry.New(Options{LeaseTTL, DisabledFeatures})`; `cmd/gateway`, `cmd/renderer`, `cmd/worker` — свои загрузчики без повторного разбора env и локальных дефолтов; валидация `OWO_DISABLED_FEATURES` для своих id и ошибки старта сохранены.
- Тесты конфигов переписаны под все четыре загрузчика: дефолты, override, валидация (порт, лимиты backup, TTL/интервал, URL, неизвестные id фич) и игнорирование чужих env; тесты `cmd/*` обновлены под новые ошибки конфигов.

## Проверки

- `gofmt -l`, `git diff --check` — чисто; `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -count=1 -coverprofile=... ./...` + фильтр `*.pb.go` — `total: (statements) 100.0%`; все рукописные пакеты 100.0%.

## Остаток

- Не выполнено: фазы 9–11 плана (переходный деплой и dev, полный гейт, журнал/merge/push/CI). Merge/push не было.
- Следующий шаг: фаза 9 — Dockerfile/entrypoint-супервизор (sshd + core/gateway/renderer/worker + CLI), smoke, `.air.toml`/compose/dev, README/CLAUDE/docs guide.
