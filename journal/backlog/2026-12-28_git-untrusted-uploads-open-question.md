---
status: open
topics: [git, security, trust, open-question]
---
# 2026-12-28 — граница доверия для uploads и существующего `.git` не определена

ID: Q4. Источник: запуск [2026-12-28_git-integration-and-scanner](../runs/2026-12-28_git-integration-and-scanner.md), план [2026-12-28_git-integration-and-scanner](../plans/2026-12-28_git-integration-and-scanner.md) (шаги 5–6), мастер-план [пункт 13](../plans/2026-12-19.master.owo-backlog-implementation.md). Worker работает под root в контейнере; в этом плане uploads-конфиг считается доверенной конфигурацией владельца, git-команды выполняются с отключёнными hooks/fsmonitor и ограничением протоколов, `.git` обязан быть реальным каталогом внутри репозитория, но `.git/config`, `.gitattributes` и filter-драйверы существующего клона всё ещё могут влиять на поведение git. Это блокирует безопасную работу с недоверенным SFTP-контентом и требует решения владельца: доверяем ли uploads целиком или нужен отдельный sandbox/запрет пользовательских git-хуков/фильтров (связано с `2026-12-24_raw-static-access-policy.md` и `2026-12-25_worker-service-boundaries.md`).
