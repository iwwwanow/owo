---
status: open
topics: [ci-cd, infrastructure, backlog, revision]
---
# 2026-12-22 — устаревшие пункты P4 (CI/CD и инфраструктура) на повторный пересмотр

Тип: вывод.

Решением владельца 2026-12-22 из P4 (пункт 12 мастер-плана) вынесены пункты, которые выглядят устаревшими или уже неактуальными; они собраны здесь для повторного пересмотра (мастер-план, пункт 24) и до решения не выполняются. В P4 остаются актуальными: CLI-установщик `curl | sh`, сохранение host keys, доработка SSH, uploads backup / named volumes.

Список вынесенных пунктов (факты проверены 2026-12-22):
- Telegram-уведомления при релизе (`semantic-release-telegram`).
- Stage branch + stage subdomain.
- Автообновление образов на хосте (`doco-cd`) — фактически уже работает: в `iwwwanow_infrastructure` Renovate открывает и мержит PR с новым тегом образа в `stacks/ru-timeweb/owo/compose.yml`, doco-cd выкатывает.
- Интеграционный smoke образа (HTTP + SSH/SFTP) в CI/CD.
- `scripts.sh` для infra (pull, clean, deploy) и список образов в infra config.yaml — в актуальной инфраструктуре этого нет, пункт из устаревшего roadmap-v2.
- fluxCd / k3s / microk8s — неактуально: Pi и RU переехали на Alpine + docker compose + doco-cd.
- «by owwo» — в коде/репозитории owo такая строка не найдена (старая правка текста/контента).

`username.owo.ru` не входит в этот список: переосмыслен как отдельная фича `owo.domain` — `journal/backlog/2026-12-22_owo-domain.md`.

Связанное место: мастер-план `journal/plans/2026-12-19.master.owo-backlog-implementation.md` (пункт 12, пункт 24; полная ревизия — пункт 18).
