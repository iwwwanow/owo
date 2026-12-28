---
status: open
topics: [events, outbox, core, open-question]
---
# 2026-12-28 — персистентность и доставка событий core/outbox открыты

ID: Q3. Источник: запуск [2026-12-28_git-integration-and-scanner](../runs/2026-12-28_git-integration-and-scanner.md), план [2026-12-28_git-integration-and-scanner](../plans/2026-12-28_git-integration-and-scanner.md) (шаги 2, 7–8), мастер-план [пункт 13](../plans/2026-12-19.master.owo-backlog-implementation.md). В этом плане core ведёт только минимальный in-memory журнал событий `resource.changed` с payload `{source:"git", path}` для проверки контракта; персистентность, БД/схема outbox, ретраи, идемпотентность, подписки расширений и вебхуки не реализуются. Это блокирует долговременную доставку событий потребителям и гарантии после рестарта; нужно выяснить хранилище/схему outbox и правила доставки в рамках `2026-12-24_events-webhooks-lifecycle.md` и `docs/architecture/extensions.md`.
