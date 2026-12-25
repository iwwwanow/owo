---
status: open
topics: [diagnostics, logs, jsonl, ui, cli]
---
# 2026-12-25 — диагностика и логи по путям (`owo.logs/`)

Тип: идея (владелец, 2026-12-25).

Диагностику/ошибки (ошибки загрузки модулей, конфига uploads, git pull, лимитов и т.п.) хранить в директории `owo.logs/path-to-dir/file-name.ext.jsonl` (целевая раскладка `owo.<group>`/`<instance>.<group>` — `docs/architecture/extensions.md#instance-layout`; ранее предлагалось `<install>/logs/...`; формат jsonl/jsonc не согласован). Путь логов повторяет путь каталога/файла ресурса. Централизованно: у карточки файла/директории в левом углу показывать иконку; при наведении — тултип (как git-бейдж/тултип, можно вести централизованно). Через CLI это должно вытаскиваться в удобочитаемом виде; админка не обязательна (core без админки).

Открытые вопросы: jsonl или jsonc, схема записей, ротация/retention, кто пишет (core/gateway/renderer/worker), как путь ресурса маппится в путь лога (корень, расширения), точный вид иконки/тултипа и когда он показывается, команда CLI; логи при одном контейнере отложены — `journal/backlog/2026-12-25_service-logs-single-container.md`. Связано с `journal/backlog/2026-12-24_observability-and-diagnostics.md`, `journal/backlog/2026-12-24_admin-independent-core-contract.md`, `journal/backlog/2026-12-24_git-integration-options.md`, `journal/backlog/2026-12-25_worker-service-boundaries.md`.
