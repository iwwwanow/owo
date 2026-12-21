---
status: open
topics: [seo, preview, meta, ai-agents]
---
# 2026-12-21 — SEO и превью

Актуальная задача P2 (пункт 10 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md`, решение владельца 2026-12-21). Детальный план: `journal/plans/2026-12-21_seo-and-preview.md`.

Нужны корректные head-метаданные для поисковиков и превью в соцсетях/мессенджерах: title/description, canonical, Open Graph и Twitter Card теги, абсолютные URL и картинка превью из обложки. Статус `iwwwanow.ru` подтверждён — домен уже проксируется через Caddy (`iwwwanow.ru`/`www.iwwwanow.ru` → `127.0.0.1:8080`), в задачу не входит.

## Обновление 2026-12-21 — технические требования в эпоху ИИ-агентов

Проверено по первоисточникам:
- Google Search (`developers.google.com/search/docs/appearance/ai-features`): для AI Overviews/AI Mode работают те же основы SEO; страница должна быть проиндексирована и доступна с snippet; технические требования, JavaScript SEO, семантический HTML и page experience остаются актуальными. Структурированные данные — не обязательны для генеративного поиска, но полезны для rich results; JSON-LD рекомендуется. Google **не использует `llms.txt`** и аналогичные специальные файлы; AEO/GEO-хаки, «chunking» и переписывание текста под ИИ не нужны.
- Open Graph (`ogp.me`): базовые `og:title`, `og:type`, `og:image`, `og:url`; рекомендуются `og:description`, `og:site_name`, `og:locale`, `og:image:alt`; картинка абсолютным URL, практический размер превью 1200×630 (минимум 600×315). Twitter Card `summary_large_image` и `twitter:*` — для превью в X/мессенджерах.
- `llms.txt` (`llmstxt.org`, v2.1 ноябрь 2026): остаётся community-предложением, не формальным стандартом; Google его игнорирует, Chrome Lighthouse проверяет наличие как опциональный аудит. v2 добавил link relations `rel="alternate" type="text/markdown"` (Markdown-версия страницы) и `rel="describedby"` (покрывающий `llms.txt`) через `<link>` или HTTP `Link:`; v2.1 — относительные URL с `Base URL:` и подзаголовки H3+. Для статичного портфолио ценность спорная; поддержку стоит решить отдельно (см. открытые вопросы).
- Sitemap и robots (`developers.google.com/search/docs/crawling-indexing/...`): sitemap помогает обнаружению страниц/медиа, особенно для больших, новых и медиа-насыщенных сайтов, но не гарантирует индексацию; для ≤500 страниц и хорошей внутренней перелинковки не обязателен. `robots.txt` управляет обходом, а не индексацией; для исключения из индекса — `noindex`/404/пароль.
- Агентский веб (`web.dev/articles/ai-agent-site-ux`, Chrome Lighthouse agentic browsing): агенты читают HTML, accessibility tree, скриншоты; полезны семантический HTML, `<a>`/`<button>` вместо div, стабильная вёрстка без «призрачных» оверлеев, alt/подписи; WebMCP — экспериментальный стандарт, для статичного портфолио не нужен. owo уже серверно рендерит HTML и отдаёт `?api`, но стоит проверить landmarks (`<main>`), иерархию заголовков и alt обложек.

Что предлагается включить в задачу (требует подтверждения владельца): классические head-метаданные + Open Graph/Twitter, canonical, абсолютные URL; JSON-LD (`WebSite` + `Person`, `CreativeWork`/`VisualArtwork` для ресурсов, `BreadcrumbList` при необходимости); `robots.txt` и `sitemap.xml` с учётом скрытых ресурсов; семантический HTML/accessibility-мелочи; `meta robots noindex` для error-страниц. Опционально/отдельно: `llms.txt` и Markdown-версии страниц с `rel="alternate"`/`rel="describedby"`. Не делать: AEO/GEO-хаки, переписывание контента под ИИ, WebMCP, тяжёлые эксперименты без согласования.

## Уточнения владельца 2026-12-21

- `meta preview` = og/meta-теги (объединяем); `github link preview` = badge/карточка того, что ресурс — git/GitHub-репозиторий, перенесено в git-интеграцию (пункт 13 мастер-плана, `journal/backlog/2026-12-20_git-integration.md`).
- Источник title/description для директорий: имя папки + excerpt из `.meta/index.md`.
- Telegram важен: превью нужно валидировать вручную в Telegram и валидаторах; `og:image` — только картинка, для видео используется `og:video` (как у YouTube: `og:video` + постер в `og:image`), дефолтной картинки пока нет.
- Извлечение первого кадра видео как постера + кэширование результата заведено отдельной заметкой: `journal/backlog/2026-12-21_video-first-frame-poster.md`.
- Объём SEO-работ доверен агенту: базовые head-теги + canonical + OG/Twitter, JSON-LD, `robots.txt`/`sitemap.xml`, семантический HTML, `noindex` на error-страницах; `llms.txt`/Markdown-альтернативы отложены. Базовый URL: env `PUBLIC_URL` (приоритет), иначе из запроса (`Host` + `X-Forwarded-Proto`/TLS). Оставшиеся открытые вопросы — в плане `journal/plans/2026-12-21_seo-and-preview.md`.

## Обновление 2026-12-21 — реализовано

Задача закрыта в ветке `feat/seo-preview` по плану `journal/plans/2026-12-21_seo-and-preview.md` (пункт 10 мастер-плана): отдельные SEO-поля без изменения `?api`-контракта, `<title>`/description (excerpt из `.meta/index.md` для директорий), canonical, Open Graph/Twitter Card, `og:image` из растровой обложки через resize, `og:video` для видео, JSON-LD (`WebSite` + `CreativeWork`/`VisualArtwork`), `/robots.txt` и `/sitemap.xml` с транслитерированными URL и лимитом, семантические `<main>`/alt, `noindex` на error-страницах, `PUBLIC_URL`/`SITE_URL` с валидацией. `og:image:width/height` не выводятся; постер из первого кадра видео — отдельная задача `journal/backlog/2026-12-21_video-first-frame-poster.md`; `llms.txt`/Markdown-альтернативы отложены. Подробности, проверки и ограничения — в дневнике `journal/diary/2026-12-21_seo-and-preview.md`.
