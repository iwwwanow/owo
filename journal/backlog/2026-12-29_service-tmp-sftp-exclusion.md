---
status: open
topics: [extensions, layout, sftp, security]
---
# 2026-12-29 — исключение `.owo.tmp` из SFTP-выдачи

В 13a `.owo.tmp` под uploads исключён из Go-потребителей: листинг/контент (`content.Store`), `?static`/`OpenUpload`, `/backup`, git-сканера, sitemap и скана менеджера; корень `.owo.tmp` удаляется после операции, пока пуст, а `Recover` не падает, если путь занят файлом/симлинком или backup не является каталогом. Однако штатный OpenSSH `ForceCommand internal-sftp -d $PUBLIC_DIR` работает от root и не умеет скрывать отдельный подкаталог внутри uploads: во время staging/backup или если SFTP-клиент создал `.owo.tmp`/tx-каталог, он виден SFTP-клиенту и может быть им изменён.

Открыто: выбрать способ исключения — смена SFTP-пользователя/прав (ломает root-логин и существующие установки), SFTP-фильтр/прокси, перенос staging за uploads с неатомарной заменой или отдельное монтирование; решение влияет на безопасность и протокол восстановления (`journal/plans/2026-12-29_extensions-prelude-contract-layer.md`, `journal/backlog/2026-12-29_extensions-prelude-result.md`). До решения не помещать в uploads секреты и считать SFTP-пользователя доверенным владельцем.
