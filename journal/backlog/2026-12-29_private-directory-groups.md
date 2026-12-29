---
status: open
topics: [layout, private, logs, keys, static]
---
# 2026-12-29 — группы каталогов owo.private и <instance>.private

Идея владельца ввести дополнительный тип каталогов `owo.private` и `<instance>.private`: туда попадают системные логи, возможно ключи (`.../private/keys`), `.env.encrypted`; эти файлы не должны возвращаться через `?static`.

Открыто: точный состав и отношение к `owo.logs`/`owo.keys` (заменяют или дополняют), где группы находятся относительно uploads (вне uploads `?static` уже не достаёт), права/SFTP/бэкап/шифрование `.env.encrypted` и хранить ли секреты в нём зашифрованными.

Ссылки: `docs/architecture/extensions.md#instance-layout`, `journal/backlog/2026-12-24_private-files-and-hiding.md`, `journal/backlog/2026-12-24_raw-static-access-policy.md`, `journal/backlog/2026-12-29_keys-and-secret-levels.md`.

## Обновление 2026-12-29

- `.env` не должен создаваться в uploads. Предложение: worker следит за изменениями в uploads и создаёт приватное зеркало/копию в `<instance>.private/some-path/`; чтобы у модуля были env-переменные, он создаёт `.env` в `private/some-path/.env`, а worker в private шифрует его в `.env.encrypted`.
- Обсуждается структура private: `private/uploads + private/keys + private/data + private/cache` (владелец просит поправить, если это смешивает ответственность) либо разделение на две оси private/public; также предложены `private/tmp` и `public/tmp` с соответствующими SDK для клиента и сервера.
- Открыто: что именно копирует/зеркалит worker (структуру путей или содержимое файлов), как не дублировать uploads/data/keys/cache, где хранить `.env.encrypted` и ключи, кто читает env в модуле, права/SFTP/бэкап/лимиты.

## Обновление 2026-12-29 (2)

- Согласовано направление: `private` — оверлей относительных путей uploads: `owo.private/<relative-path>/...` (в master/дочерних группах `<instance>.private`), вне uploads, недоступен через `?static`/SFTP-root; туда попадают `.env.encrypted`, приватные вложения модулей и подобные файлы. `keys`/`data`/`cache` остаются отдельными группами и не дублируются под private.
- Открыто: что именно worker зеркалирует/копирует из uploads (структуру путей или файлы), права/бэкап/лимиты private, `private/tmp`/`public/tmp` и SDK для клиента/сервера, шифрование `.env` → `.env.encrypted`.

## Обновление 2026-12-29 (3)

- Подтверждено: worker зеркалирует только структуру каталогов (не копирует содержимое файлов uploads); `.env` создаётся в private-пути, worker шифрует его в `.env.encrypted`.
- `private/tmp` и `public/tmp` с SDK для клиента/сервера вынесены в отдельную заметку `journal/backlog/2026-12-29_private-public-tmp-and-sdk.md`, не в этой итерации.
