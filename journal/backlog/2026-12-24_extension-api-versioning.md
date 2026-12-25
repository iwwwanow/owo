---
status: open
topics: [versioning, compatibility, extensions, scripts, modules]
---
# 2026-12-24 — версионирование и совместимость API расширений

Тип: мысль; детали позже.

Нужно определить версию/контракт API расширений (клиентские скрипты, серверные модули, манифест, события, данные), правила обратной совместимости и миграции при обновлении owo; иначе native/community-скрипты и модули будут ломаться при релизах. Утверждено 2026-12-24: в строгом sidecar-манифесте `config.yaml` есть отдельные поля `version` (версия расширения) и `apiVersion` (версия контракта хоста); предложения по `@timestamp`/хэшу — `journal/backlog/2026-12-24_extension-versioning-and-timestamp.md`. Правила совместимости и deprecation не согласованы; документация — `docs/architecture/extensions.md`; часть общего разбора `journal/backlog/2026-12-24_extension-architecture-design-scope.md`, связано с `journal/backlog/2026-12-24_server-modules-runtime.md` и `journal/backlog/2026-12-24_script-library-native-and-community.md`.

## Обновление 2026-12-25

- Согласовано 2026-12-25: `apiVersion` — `1` (целое), не `1.0`.
- Окно deprecation и правила совместимости пока не прорабатываем — отложено на потом.
- Если модуль не загрузился (в т.ч. несовместимая версия): предупреждение + запись в лог, остальные модули не блокируются — согласовано 2026-12-25; лог — см. `journal/backlog/2026-12-25_per-path-diagnostics-logs.md`.
