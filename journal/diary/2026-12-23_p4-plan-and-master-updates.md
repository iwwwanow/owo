---
status: done
topics: [planning, p4, ci-cd, infrastructure, session]
---
# 2026-12-23 — уточнение мастер-плана и дочерний план P4

## Что сделано

- В мастер-план `journal/plans/2026-12-19.master.owo-backlog-implementation.md` добавлены пункты: 22 — отдельная задача вне мастер-плана static-to-assets (переименование `/static/{path}` → `/assets/{path}`, готовый план `journal/plans/2026-12-21_static-to-assets-route.md`); 23 — недетализированная фича `owo.domain` (сайт-платформа для создания собственных инстансов owo с жёстким лимитом памяти, заметка `journal/backlog/2026-12-22_owo-domain.md`); 24 — устаревшие пункты P4 на повторный пересмотр (`journal/backlog/2026-12-22_p4-obsolete-items.md`). Пункт 12 (P4) сужен владельцем до четырёх актуальных задач: доработка SSH, сохранение host keys, uploads backup / bind-mounts, CLI-установщик `curl | sh`; добавлена ссылка на дочерний план `journal/plans/2026-12-22_p4-ci-cd-infrastructure.md`.
- Созданы backlog-заметки: `journal/backlog/2026-12-22_owo-domain.md`, `journal/backlog/2026-12-22_p4-obsolete-items.md` (Telegram-уведомления, stage, auto-updater doco-cd, smoke в CI, `scripts.sh`/список образов, flux/k3s/microk8s, «by owwo»), `journal/backlog/2026-12-23_yc-style-auth-and-admin-token.md` (авторизация в стиле YC и управление `ADMIN_TOKEN` отложены к админке/`owo.domain`).
- Создан дочерний план `journal/plans/2026-12-22_p4-ci-cd-infrastructure.md` (мастер-план, пункт 12); прошёл 2 раунда ревью `plan-reviewer`, вердикт «готов, блокеров нет»; правки ревью влиты, в конце блок `## Ревью 2026-12-22`.
- Все открытые решения по плану закрыты владельцем 2026-12-23, план готов к реализации. Пункты 1–8, 10, 11 мастер-плана фактически закрыты ранее; следующий активный пункт — 12 (P4), начинать с фазы 2 (SSH в образе).
- Коммиты в `master`, запушены в `origin/master`: `a3abe605 docs(journal): add static-to-assets, owo.domain and obsolete P4 items to master plan`; `a4e6de0e docs(journal): add P4 child plan and auth backlog note`; `2f86e290 docs(journal): clarify SSH port mapping in P4 plan`.

## Решения и причины

- P4 scope (решение владельца 2026-12-22): остались только доработка SSH, host keys, uploads backup / bind-mounts, CLI-установщик `curl | sh`; остальные старые пункты P4 признаны устаревшими и вынесены в `journal/backlog/2026-12-22_p4-obsolete-items.md` (пункт 24 мастер-плана, до пересмотра не выполнять). `username.owo.ru` переосмыслен как отдельная фича `owo.domain`.
- SSH: `SSH_PORT` (дефолт 22) и рендер `ForceCommand internal-sftp -d "$PUBLIC_DIR"` в временном конфиге `/tmp` (копия `/etc/ssh/sshd_config`), исходный `/etc/ssh/sshd_config` не трогать; `-o` для `Port`/`HostKey` аддитивен и не заменяет, поэтому temp-конфиг; прод с `:ro`-конфигом остаётся как задано оператором (`iwwwanow` Port 2222, `evix` Port 2223 — два инстанса в `network_mode: host`); стандартный проброс на хосте — `2222:22` (`SSH_HOST_PORT=2222`); добавить smoke-сценарий с read-only `sshd_config` на Port 2222.
- Host keys: каталог на хосте `./owo/ssh_keys` (существующая схема), установщик создаёт/монтирует отдельные файлы ключей в `/etc/ssh/...`, не baked-in и не монтировать каталог на `/etc/ssh` (перекроет `sshd_config`).
- SSH-ключ: отдельный персональный не обязателен; переиспользовать существующий публичный ключ — по умолчанию `/root/.ssh/authorized_keys` хоста (на сервере там ключ, которым заходят), иначе `~/.ssh/*.pub`; также env/файл/`/dev/tty`/позиционный аргумент для совместимости; несколько ключей допустимы; `authorized_keys` дописывать с дедупликацией, не перезаписывать.
- Uploads: в локальном установщике/compose оставить bind-mounts `./owo/uploads` и `./owo/cache`, named volumes не использовать; `iwwwanow_infrastructure` в текущем P4 не трогать (прод-стек `ru-timeweb` и restic остаются как есть, отдельная задача потом).
- CLI-установщик: заменить `scripts/owo-init.sh` на `scripts/install.sh`, POSIX `sh` (`#!/bin/sh`, без bashisms); URL `raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh`; тег образа `:latest` по умолчанию + пин `OWO_VERSION`/`--version`; обновление — идемпотентный повторный запуск (pull + пересоздание контейнера с сохранением данных), опционально `update`-алиас; ручной `docker compose pull && docker compose up -d` остаётся; логина/passkey/QR в CLI нет. В `curl | sh` stdin занят скриптом — ключ через stdin не передавать.
- Авторизация в стиле YC (веб-вход) и управление `ADMIN_TOKEN` — отложены вместе с админкой/`owo.domain`, заметка `journal/backlog/2026-12-23_yc-style-auth-and-admin-token.md`; решение не сейчас.

## Проверки

- Код, шаблоны, Dockerfile, entrypoint и конфиги не менялись; Go-тесты, `go vet`/`go build`, сборка образа и `scripts/smoke-container.sh` не запускались.
- План проверен `plan-reviewer` в 2 раунда (раунд 1 — блокеры: противоречие открытых решений и приёмки, SSH-env vs прод `:ro`, дельта host keys, неполный список документации, инфраструктурные зависимости volumes, грязное дерево; раунд 2 — точечные правки: stdin vs `curl | sh`, факт про README, temp-конфиг и путь HostKey, маппинг порта, `authorized_keys`, стенд установщика, путь `_data`, миграция `./owo`; вердикт «готов»).
- Факты сверены чтением файлов и `grep`; исправлен неверный факт плана про последний тег: фактический последний тег `v2.10.0` (не `v2.0.0`).
- `git status` чистый, `master` синхронизирован с `origin/master`; push выполнен с `SSH_AUTH_SOCK=/run/user/1000/ssh-agent.socket`.

## Подводные камни

- `-o` в OpenSSH для `Port`/`HostKey` дополняет конфиг, а не заменяет (многозначные директивы); нужен временный конфиг и проверка `sshd -T -f /tmp/...` в образе.
- В проде `/etc/ssh/sshd_config` смонтирован `:ro` (`stacks/ru-timeweb/owo/compose.yml`), поэтому entrypoint не должен пытаться писать в `/etc/ssh/sshd_config`; прод-порты 2222/2223 нельзя перебивать.
- Монтирование каталога/volume на `/etc/ssh` перекроет `sshd_config` из образа; монтировать отдельные файлы ключей.
- `scripts/smoke-container.sh` жёстко завязан на `22/tcp` и `/etc/ssh/ssh_host_rsa_key`, `ssh-keyscan -t rsa`; при изменении SSH-порта/пути ключей обновлять smoke синхронно.
- В `curl | sh` stdin занят потоком скрипта; ключ читать из файла/env/`/dev/tty`/authorized_keys хоста.
- В `docs/guide/getting-started.md` уже есть битый пример `docker run -p 3000:3000` при `PORT=8080` и ссылка на старый `scripts/owo-init.sh`; обновить в фазе 6. `README.md` не расширять без явной просьбы владельца.
- Производная инфраструктура зависит от `/srv/owo`: `doco_cd_required_paths`, `backup_source_paths` и tar `-C /` в `backup-export.j2`, restore-дока; `ADMIN_TOKEN` в прод-compose не задан, `/backup` отдаёт 404. Поэтому в текущем P4 прод не трогаем.
- На desktop-hyper рабочий сокет push — `/run/user/1000/ssh-agent.socket`; путь `/run/user/1000/openssh_agent` из общих правил в этой среде отсутствовал.

## Остаток

- P4 ещё не реализован: впереди фазы 2–6 плана `journal/plans/2026-12-22_p4-ci-cd-infrastructure.md` (SSH, host keys, bind-mounts, установщик, проверки/документация). Начинать с фазы 2 в ветке от свежего `master` (`git fetch origin`, `git switch -c feat/p4-ssh-config origin/master`).
- Отдельная готовая задача static-to-assets (`journal/plans/2026-12-21_static-to-assets-route.md`, мастер-план пункт 22) не начата.
- Пункты 23 (`owo.domain`) и 24 (устаревшие пункты P4) ждут решений/пересмотра владельца; авторизация YC/`ADMIN_TOKEN` отложена к админке/`owo.domain`.
