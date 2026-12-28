---
status: open
topics: [git, worker, benchmarks, open-question]
---
# 2026-12-28 — дефолты интервалов сканера, TTL pull и backoff требуют замеров

ID: Q1. Источник: запуск [2026-12-28_git-integration-and-scanner](../runs/2026-12-28_git-integration-and-scanner.md), план [2026-12-28_git-integration-and-scanner](../plans/2026-12-28_git-integration-and-scanner.md) (шаги 3–6), мастер-план [пункт 13](../plans/2026-12-19.master.owo-backlog-implementation.md). В этом запуске нагрузочные замеры запрещены владельцем, поэтому план использует консервативные конфигурируемые дефолты: `SCAN_INTERVAL=15m`, `GIT_PULL_TTL=5m`, poll-интервал 2s, backoff 5m→60m (`GIT_PULL_BACKOFF_MIN`/`GIT_PULL_BACKOFF_MAX`); финальная настройка блокируется до предварительных замеров нагрузки на реальном uploads-дереве. Нужно выяснить: какие интервалы/TTL/backoff и лимиты параллельности оптимальны для типичного инстанса и как их валидировать после замеров (связано с `2026-12-24_fs-scanner-and-queue-service.md`).
