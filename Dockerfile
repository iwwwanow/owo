FROM golang:1.24.6 AS builder
WORKDIR /app
COPY . .
RUN test -s /app/web/static/uiu/owo.css
RUN go mod download
RUN CGO_ENABLED=0 go build -o /app/bin/core ./cmd/core \
	&& CGO_ENABLED=0 go build -o /app/bin/gateway ./cmd/gateway \
	&& CGO_ENABLED=0 go build -o /app/bin/renderer ./cmd/renderer \
	&& CGO_ENABLED=0 go build -o /app/bin/worker ./cmd/worker \
	&& CGO_ENABLED=0 go build -o /app/bin/owo ./cmd/cli

FROM alpine:3.22.1
WORKDIR /app

RUN apk add --no-cache \
	git \
	openssh \
	tini \
	&& mkdir -p /var/run/sshd /var/www/owo/uploads /var/www/owo/data /var/www/owo/keys /var/www/owo/extensions /var/www/owo/logs /var/www/owo/cache /var/www/owo/private \
	&& chmod 700 /var/www/owo/keys /var/www/owo/private \
	&& mkdir -p /root/.ssh \
	&& chmod 700 /root/.ssh

COPY --from=builder /app/bin/core /app/core
COPY --from=builder /app/bin/gateway /app/gateway
COPY --from=builder /app/bin/renderer /app/renderer
COPY --from=builder /app/bin/worker /app/worker
COPY --from=builder /app/bin/owo /app/owo
COPY --from=builder /app/web/static /var/www/owo/static
COPY --from=builder /app/web/templates /var/www/owo/templates

# Копируем entrypoint
COPY --from=builder /app/scripts/docker-entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

# TODO: Опционально: дефолтный authorized_keys
# COPY docker/authorized_keys.default /authorized_keys.default

COPY configs/sshd_config /etc/ssh/sshd_config
# COPY authorized_keys /root/.ssh/authorized_keys

# RUN chmod 600 /root/.ssh/authorized_keys
RUN chmod 600 /etc/ssh/sshd_config

EXPOSE 22 8080

ENV PORT=8080 \
	TZ=Europe/Moscow \
	OWO_ROOT=/var/www/owo \
	PUBLIC_DIR=/var/www/owo/uploads \
	STATIC_DIR=/var/www/owo/static \
	CACHE_DIR=/var/www/owo/cache \
	WORKER_DB_PATH=/var/www/owo/data/worker.db \
	TEMPLATES_DIR=/var/www/owo/templates \
	CORE_LISTEN_ADDR=127.0.0.1:9001 \
	RENDERER_LISTEN_ADDR=127.0.0.1:9002 \
	CORE_ADDR=127.0.0.1:9001 \
	RENDERER_ADDR=127.0.0.1:9002 \
	LANG=C.UTF-8

# TODO: for what?
# VOLUME ["/var/www/owo/shared"]

# CMD ["sh", "-c", "/usr/sbin/sshd -D & /app/gateway"]
ENTRYPOINT ["/sbin/tini", "--", "/entrypoint.sh"]
