---
status: done
topics: [admin, sidecar, sftp, frontend, services]
---
# 2026-12-29 — админка как опциональный sidecar

- Реализован пункт 16 мастер-плана по `journal/plans/2026-12-29_admin-panel-sidecar.md`: отдельный Go-сервис `cmd/admin`/`internal/apps/admin` с SFTP-бэкендом, HTTP API/прокси/preview и fail-closed гейтингом фич (`admin.panel` requires `core.content`, `admin.extensions` requires `gateway.extensions`); core/gateway/renderer/worker/SFTP работают без админки.
- Фронтенд `web/admin` собран на SolidJS + `@opencode/ui` 2.7.0 + Tailwind CSS/Kobalte + CodeMirror 6 (Vite), отдаётся статикой; добавлены `Dockerfile.admin` (non-root UID 10001, без Node в runtime), `docker-compose.admin.yml`, `.dockerignore`, сборка фронтенда в `release.yml`/`docs.yml` и отдельный `docker-admin` job публикации `ghcr.io/iwwwanow/owo-admin`.
- Решения владельца: Q1 — `@opencode/ui`; Q2 — без встроенного входа, доступ снаружи (reverse proxy/VPN), `ADMIN_TOKEN` только server-to-gateway, заметка `journal/backlog/2026-12-29_admin-access-and-auth-boundary.md`; Q3 — минимальный UI расширений поверх `/admin/extensions*`; Q4 — отдельный образ/опциональный compose и preview сохранённой страницы; Q5 — Docker build/smoke разрешены.
- Проверки: полный Go гейт с `go test -race` и `total: (statements) 100.0%` после фильтра `*.pb.go`; сборки `web/admin` и `pnpm docs:build`; Docker-образы core/admin; `scripts/smoke-container.sh` и `scripts/smoke-admin.sh` (включая независимость сервисов и fail-closed сценарии). `code-reviewer` нашёл blocker по формату target симлинка (исправлен: API принимает uploads-relative target, сервер сам строит relative-симлинк; добавлен nested-alias smoke) и major по продлению дедлайнов upload (исправлено: продление на каждое чтение/запись); также добавлен лимит upload и убраны мелкие замечания.
- Итог — `journal/backlog/2026-12-29_admin-panel-sidecar-result.md`, запуск — `journal/runs/2026-12-29_admin-panel-sidecar.md`.
- Результат: ветка влита `--no-ff` в `master` коммитом `0343b104`, push в `origin/master`; CI Release `52605063909` и Docs `52605063716` зелёные, тег `v2.19.0`, образ `ghcr.io/iwwwanow/owo-admin` опубликован; пункт 16 мастер-плана и план закрыты.
