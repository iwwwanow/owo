---
status: open
topics: [security, keys, critical, risk]
---
# 2026-12-29 — критический риск: мастер-ключ шифрования лежит на диске без защиты паролем

Владелец 2026-12-29 выбрал временно самый простой вариант: мастер-ключ авто-генерируется и хранится на диске в `owo.keys/` с правами 0600, без passphrase/внешнего секрета. Следствие: кража диска/полного бэкапа вместе с `owo.keys/` раскрывает мастер-ключ и все зашифрованные данные; шифрование at-rest не защищает от такой кражи. Риск зафиксирован как критический на будущие итерации: нужны passphrase/внешний секрет/OS keyring или иная защита корневого ключа, а также защита архива бэкапа ключей.

Ссылки: `journal/backlog/2026-12-29_keys-and-secret-levels.md`, `journal/backlog/2026-12-24_extension-security-and-limits.md`, `journal/backlog/2026-12-29_backup-endpoints-interfaces.md`, `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`.
