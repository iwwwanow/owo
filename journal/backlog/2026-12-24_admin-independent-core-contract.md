---
status: open
topics: [architecture, admin, contracts, boundaries]
---
# 2026-12-24 — core owo не зависит от админки

Тип: вывод (решение владельца 2026-12-24).

Любая возможность owo должна быть доступна через файлы/SFTP/CLI/HTTP и работать при отсутствии админки; админка — опциональный sidecar-клиент поверх тех же контрактов, а не скрытая часть ядра. Ни одна фича (серверные модули, библиотека скриптов, git-интеграция, диагностика, алиасы, предпросмотр, управление токеном) не может зависеть от админки; ошибки конфига uploads и другие диагностические сообщения должны быть видны в логах/stderr/health/CLI/API, а не только в админке (см. `journal/backlog/2026-12-19_uploads-config-error-notification.md`). Правило проверять независимость изменения и зону ответственности сервисов зафиксировано в `AGENTS.md`; смежные заметки — `journal/backlog/2026-12-24_admin-panel-boundaries.md`, `journal/backlog/2026-12-24_server-modules-runtime.md`, `journal/backlog/2026-12-24_script-library-native-and-community.md`, `journal/backlog/2026-12-20_js-server-scripts.md`, `journal/backlog/2026-12-20_community-js-scripts.md`; документация контракта расширений — `docs/architecture/extensions.md`, `docs/architecture/server-modules.md`.
