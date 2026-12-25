---
status: open
topics: [logs, observability, containers, services, supervisor]
---
# 2026-12-25 — логи сервисов при запуске в одном контейнере

Тип: мысль (владелец, 2026-12-25).

При запуске сервисов owo (core, gateway, renderer, worker) процессами внутри одного контейнера их stdout/stderr сливается в один поток; поднять логи до уровня пода/сервиса можно структурированным JSON с полем `service` или записью в `owo.logs/`. Решение о формате, сборе, ротации и разметке логов отложено владельцем — разобраться позже; нативных отдельных лог-потоков на сервис при одном контейнере нет. Перед выбором схемы логов обсудить single-container и multi-container варианты развёртывания.

Связано: `journal/backlog/2026-12-25_worker-service-boundaries.md`, `journal/backlog/2026-12-25_per-path-diagnostics-logs.md`.
