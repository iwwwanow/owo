---
status: done
topics: [modern-web-guidance, frontend, tooling, session]
---
# 2026-12-22 — ресерч modern-web-guidance и debug-сетап в планах

## Что сделано

- Ресерч установленного скилла `modern-web-guidance` и его применимости к owo зафиксирован в `journal/backlog/2026-12-22_modern-web-guidance.md` (написана субагентом `docs-writer`, проверена и поправлена родителем).
- Скилл от `GoogleChrome/modern-web-guidance`, commit `f86bda736bdb4cf7391e097b74adb0c2c8b700d0`, установлен 2026-12-22 в `private/.agents/skills/modern-web-guidance` (через `~/.agents/skills`), 2.6 МБ, `SKILL.md` 8956 байт + 217 `.md`-гайдов в 17 категориях; `.skill-lock.json` записан; opencode видит скилл.
- Версия CLI `npx -y modern-web-guidance@latest` — 1.0.5 (`skill-version` `2026_12_03-43a3eefc`); `GoogleChrome/modern-web-guidance-src` main — `473cb7037e079edfb101076a6e30c33c9d4050cd` (2026-12-18), нового релиза/тега нет. Локальные `guides/` и `SKILL.md` побайтно совпадают с npm-пакетом 1.0.5 (`diff -rq` пуст).
- По решению владельца в самый конец мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md` добавлен раздел `## Анализ ресерча modern-web-guidance и актуализация по изначальному скиллу GoogleChrome (2026-12-22)` со ссылкой на backlog-заметку; порядок мастер-плана не менялся.
- Добавлена задача «debug-сетап для профилирования всех функций текущего owo»: создана backlog-заметка `journal/backlog/2026-12-22_debug-profiling-stand.md`; в мастер-плане добавлен пункт 21 в `## Порядок работ`, обновлён пункт финальной ручной проверки («Подготовить debug-сетап...»), в раздел анализа ресерча добавлена строка о практическом применении. Сетап обходит все функции owo (страницы/директории/карточки/секции, `.meta` HTML/CSS/JS/MD и header/footer, обложки/видео, ресайз, алиасы и скрытые/поднятые/опущенные ресурсы, `?api`, `robots.txt`/`sitemap.xml`, error-страницы и т.п.), на выходе готовые HTML/CSS/JS сохраняются на диск и отправляются на ревью через modern-web-guidance (`search`/`retrieve`, `legacy-scan` по сохранённым `.html/.css/.js`, при необходимости `.mwgrc` по решению владельца); автоматически ядро не менять.
- Коммиты в `master` (локально, не запушены): `5ef2c2ae docs(journal): record modern-web-guidance research and plan analysis`, `1a82117a docs(journal): add debug profiling stand item to plans`.

## Решения и причины

- Скилл не читает локальные `guides/`: воркфлоу — `npx -y modern-web-guidance@latest search "<2–5 английских слов>"`, затем `retrieve "<id>"`; CLI `@latest` может разойтись с установленным `SKILL.md`.
- Baseline-политика: в owo нет `AGENTS.md`/`.mwgrc`, Baseline в `CLAUDE.md` не объявлен — действует Widely available. CLI читает `baseline` (и `telemetry`, `allowOriginTrials`, `allowVolatileFeatures`) только из `.mwgrc` в корне проекта или `~/.mwgrc`; есть недокументированный в help/README `set-baseline` (widely/newly/limited/год), `retrieve` добавляет баннер про Baseline-таргет.
- Телеметрия по умолчанию включена (поисковый запрос, результаты, id гайда, имя агента, OS, версия, `skill_version`; сырые промпты не собираются); отключается `DISABLE_TELEMETRY=1`, `--telemetry=false` или `"telemetry": false` в `.mwgrc`.
- Применимость к owo: ядро — Go-шаблоны `web/templates/**/*.tmpl` + `web/static/css/index.css` (импорт `/static/uiu/owo.css` из сабмодуля `web/static/uiu`, отдельный репо `iwwwanow_uiu`) + пользовательские `.meta/*.js|css`; отдельного фронтенд-бандла нет. Полезные гайды для будущих UI-работ: `card`, `lazy-load-video-and-audio`, `optimize-image-priority`, `accessibility`, `dialog`, `css-layout`.

## Проверки

- Код/конфиги не менялись, Go-тесты/сборка/докер не запускались.
- Проверены чтением/диффом файлы, `git status`/`git log` (`origin/master` на `6df463b1`, `git status` чистый, ветка `master`), `diff -rq guides`, `sha256sum` (`SKILL.md` `a7d4ef83cd43097ba2f79da609c1c608602802b1a9d53ac49d7f656e09d42b91`), `gh api` для коммитов/релизов, npm view, запуски CLI `modern-web-guidance` с `DISABLE_TELEMETRY=1` (`search`/`retrieve`/`legacy-scan`/offline/`--version`/`list`).
- CLI офлайн работает после прогрева npx-кэша (`npx --offline -y ...`), пакет ~9 МБ tarball / ~17 МБ распакованный; прогретые вызовы ~1.6–2.9 с; `search` вернул 10 id (~1.5 КБ), `retrieve "card"` ~8.5 КБ, `retrieve "lazy-load-video-and-audio"` 9.8 КБ с сохранением в `/tmp/mwg-guide-*.md` (нужно читать файл целиком); в сумме на UI-задачу — десятки КБ контекста. В `list --categories` 17 категорий и 216 позиций.

## Подводные камни

- `legacy-scan` (52 правила, 38 гайдов, ~20% каталога) не видит `.tmpl`: `legacy-scan web/templates` — `scannedFileCount: 0`; `web/templates web/static/css` — `scannedFileCount: 1`, 0 находок; `.meta test/uploads docs/.vitepress/theme` — `scannedFileCount: 7`, 0 находок; `web/static/uiu` — `scannedFileCount: 44`, 3 находки в `owo.css` строки 170/181/186 (`::-webkit-scrollbar*`, правило `customize-scrollbar-color-and-thickness`; стандартные `scrollbar-width`/`scrollbar-color` не заданы; зона `uiu`, не ядро owo).
- Локальный `prompt-api.md` есть, но `retrieve "prompt-api"` возвращает `No guide found for use case: prompt-api`. Volatile/Origin Trial гайды (например `language-model`) закрыты opt-in гейтами `set-allow-volatile-features` / `set-allow-origin-trials` (запись в `.mwgrc`).
- SKILL.md советует незакреплённый `npx -y modern-web-guidance@latest` и wildcard-allowlist `npx -y modern-web-guidance@latest *`, из-за чего Snyk (E004 prompt injection) даёт CRITICAL при установке (Gen Agent Trust Hub и Socket — Pass; upstream issue #3850); вредоносного кода нет, риск — supply-chain/широкие права/сетевая зависимость.

## Остаток

- Не согласованы: Baseline-таргет для owo, `.mwgrc` (`"baseline"`, `"telemetry": false`), пиннинг/allowlist (не выдавать wildcard `npx -y modern-web-guidance@latest *` без решения), правило в `CLAUDE.md`/будущем `AGENTS.md` (срабатывание по одному описанию не гарантировано; для UI-задач указывать `@modern-web-guidance` или явное правило), добавление `chrome-extensions` скилла, каталог для артефактов debug-сетапа.
- Debug-сетап ещё не строился, дочерний план к нему не создавался. Локальные docs-коммиты `5ef2c2ae` и `1a82117a` не запушены.
- Следующий активный пункт мастер-плана вне этого ресерча — пункт 12 (P4 CI/CD и инфраструктура); пункт 9 (homepage/Code/About/компоненты) остаётся владельцу.
