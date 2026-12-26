---
status: open
topics: [platform, k3s, kubernetes, operator, owo-domain, owo-master, terraform, dns]
---
# 2026-12-26 — платформа: k3s из Go, namespace на инстанс и DNS

Тип: мысль (владелец, 2026-12-26); обсудить ближе к реализации.

## k3s из Go и control plane

Управлять k3s из Go и отдавать это через HTTP-сервер с интерфейсом — согласовано. k3s — обычный Kubernetes API, работают `client-go` и `controller-runtime`: namespaces, Deployment, Service, Ingress, PVC, ResourceQuota. Прямые императивные вызовы k8s из HTTP-хендлера — нежелательны; правильнее control plane по паттерну оператора: HTTP/CLI/UI только создают и меняют сущность `Instance` (CRD или своя БД), а один reconcile-цикл приводит кластер к желаемому состоянию — создаёт namespace, деплой, ingress, квоты, сетевую политику. Это идемпотентно, самовосстанавливается и переживает падение/перезапуск. HTTP/CLI — контракт, UI — надстройка; админка остаётся опциональной и не держит права k8s.

## Режим owo master

- При разворачивании в режиме `owo master` разворачивается именно k3s.
- Возможно, `owo-master`, `owo-master-api` и `owo-master-admin` — отдельные сервисы; не решено, обсудить ближе к реализации.

## Namespace = instance

Namespace на инстанс — разумно как внутренняя деталь. Сам по себе namespace не граница изоляции: к нему нужны ResourceQuota + LimitRange (жёсткий лимит памяти — требование контракта расширений), NetworkPolicy между инстансами, отсутствие своего ServiceAccount с правами. Имя namespace — DNS-label (строчные латинские, `-`, до 63 символов), поэтому id инстанса валидируется. Слово `namespace` не тащить в публичный домен: пользователю — `iwwwanow.owo.domain`, namespace внутри — `inst-iwwwanow`. Модель `Instance` в платформе не привязывать к k8s: k3s — новый кандидат к вариантам A/D на Docker/Podman из `journal/backlog/2026-12-25_deployment-models-services-and-containers.md`.

## DNS и Terraform

Управлять Terraform из Go технически можно (`terraform-exec`, API Terraform Cloud, OpenTofu), но для субдоменов в runtime-пути это не лучший инструмент: state-файл и блокировки, конкурирующие `apply` при создании/удалении инстансов из UI, медленно, и появляется drift между кластером и state. Лучше:

- wildcard `*.owo.domain` и wildcard-сертификат — создание инстанса вообще не трогает DNS;
- `external-dns` в k3s — заводит и удаляет DNS-записи по Ingress, либо вызов API провайдера (например `cloudflare-go`) из reconciler с finalizer на удаление при удалении инстанса;
- Terraform оставить для одноразовой инфраструктуры (зона, кластер, сертификаты) в CI, вне runtime-пути.

Нюанс с суб-субдоменами: wildcard `*.owo.domain` покрывает только один уровень (`a.owo.domain`), но не `a.b.owo.domain` — для последнего нужны отдельные записи (external-dns) или делегированный wildcard; открытый вопрос.

Связано: `journal/backlog/2026-12-24_owo-domain-variants.md`, `journal/backlog/2026-12-25_deployment-models-services-and-containers.md`, `docs/architecture/services.md`, `docs/architecture/extensions.md`.
