---
status: open
topics: [deployment, containers, docker, podman, supervisor, owo-domain, services]
---
# 2026-12-25 — модели развёртывания сервисов в контейнерах

Тип: мысль (владелец, 2026-12-25); вернуться ближе к реализации платформы.

Владелец хочет, чтобы на хосте `docker ps` показывал один контейнер (`owo` для обычной установки, `owo-master` для платформы), а внутри него были видны сервисы или инстансы. Зафиксированы два варианта развёртывания для возврата к обсуждению ближе к реализации платформы; окончательный выбор не сделан: вариант A — один контейнер и процессы сервисов под супервизором, без вложенного Docker; модель D — контейнер-оркестратор с вложенным Docker/Podman (DinD/rootless), где внутренние контейнеры видны во внутреннем `docker ps`. Для обычной установки желательны отдельные образы на сервис; вопрос совместимости с вариантом A (комбинированный образ) и детали модели D остаются открытыми. `ROOT_DIR` инстанса — `~/.owo/<instance>/`, в модели A монтируется в контейнер; в модели D внешний контейнер монтирует каталоги инстансов и передаёт их внутренним контейнерам томами. Открытые вопросы: вложенный runtime (DinD/rootless Podman) и его привилегии, публикация портов через внешний gateway, доставка образов внутрь, логи, обновления и третий уровень вложенности для master.

```text
хост
└─ docker: owo (один контейнер)
   └─ PID1 supervisor
      ├─ процесс core
      ├─ процесс gateway
      ├─ процесс renderer
      └─ процесс worker
         общий rootfs, localhost/UDS, один cgroup, один ROOT_DIR
```

```text
хост (docker ps: только owo)
└─ контейнер owo (внутри — Docker/Podman daemon или оркестратор)
   ├─ контейнер core
   ├─ контейнер gateway
   ├─ контейнер renderer
   └─ контейнер worker       ← видны во внутреннем `docker ps`
```

```text
хост (docker ps: только owo-master)
└─ контейнер owo-master (вложенный Docker/Podman)
   ├─ контейнер owo_iwwwanow
   ├─ контейнер owo_another-instance
   └─ ...
```

Связано: `journal/backlog/2026-12-25_worker-service-boundaries.md`, `journal/backlog/2026-12-25_service-logs-single-container.md`, `journal/backlog/2026-12-25_service-bundle-compose-image.md`, `journal/backlog/2026-12-26_platform-k3s-control-plane.md`, `docs/architecture/services.md`.
