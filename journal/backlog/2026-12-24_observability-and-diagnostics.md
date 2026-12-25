---
status: open
topics: [observability, diagnostics, logging, admin, errors]
---
# 2026-12-24 — наблюдаемость и диагностика без админки

Тип: мысль; детали позже.

Логи, ошибки и диагностика должны быть доступны владельцу без админки: через логи/stderr, health/diagnostics endpoint или CLI/HTTP; админка может только отображать их. Это касается ошибок конфига uploads (`journal/backlog/2026-12-19_uploads-config-error-notification.md`), ошибок git pull/расширений, логов и статуса серверных модулей/скриптов, а также debug-стенда (`journal/backlog/2026-12-22_debug-profiling-stand.md`). Конкретный набор сигналов/эндпоинтов не согласован; связано с `journal/backlog/2026-12-24_admin-independent-core-contract.md`.

## Обновление 2026-12-25

- Предложение владельца по формату/хранению диагностики и логов — новая заметка `journal/backlog/2026-12-25_per-path-diagnostics-logs.md`: `owo.logs/path-to-dir/file-name.ext.jsonl` (целевая раскладка `docs/architecture/extensions.md#instance-layout`; ранее `<install>/logs/...`), централизованная иконка/тултип у карточки файла/директории, чтение через CLI, без зависимости от админки. Открытый вопрос: детали формата и хранения — в новой заметке.
- согласовано 2026-12-25: ошибки модулей/лимитов/конфига/git — записывать в лог.
