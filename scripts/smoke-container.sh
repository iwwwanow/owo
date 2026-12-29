#!/usr/bin/env bash
set -euo pipefail

IMAGE="${1:-owo:latest}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

for cmd in docker ssh sftp ssh-keygen curl; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "missing required command: $cmd" >&2
        exit 1
    fi
done

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
    echo "image not found: $IMAGE (build it with: docker build -t owo .)" >&2
    exit 1
fi

WORK="$(mktemp -d)"
SUFFIX="$$-$RANDOM"
C_A="owo-smoke-a-$SUFFIX"
C_B="owo-smoke-b-$SUFFIX"
C_C="owo-smoke-c-$SUFFIX"
C_FAIL="owo-smoke-fail-$SUFFIX"
COMPOSE_PROJECT="owo-smoke-$SUFFIX"
COMPOSE_DIR="$WORK/compose"
COMPOSE_FILE="$COMPOSE_DIR/compose.yml"

cleanup() {
    status=$?
    set +e
    if [ -f "$COMPOSE_FILE" ]; then
        docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" down -v --remove-orphans >/dev/null 2>&1
    fi
    docker rm -f "$C_A" >/dev/null 2>&1
    docker rm -f "$C_B" >/dev/null 2>&1
    docker rm -f "$C_C" >/dev/null 2>&1
    docker rm -f "$C_FAIL" >/dev/null 2>&1
    if [ -d "$WORK" ]; then
        docker run --rm --entrypoint sh -v "$WORK:/work" "$IMAGE" -c 'rm -rf /work/*' >/dev/null 2>&1
        rm -rf "$WORK"
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

ok() {
    echo "ok: $*"
}

host_port() {
    docker port "$1" "$2" | head -n 1 | sed 's/.*://'
}

wait_http() {
    local port="$1" i
    for i in {1..60}; do
        if curl -fsS "http://127.0.0.1:$port/" -o /dev/null 2>/dev/null; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

wait_ssh() {
    local port="$1" i
    for i in {1..60}; do
        if ssh-keyscan -T 2 -p "$port" -t rsa 127.0.0.1 2>/dev/null | grep -q 'ssh-rsa'; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

wait_http_code() {
    local port="$1" path="$2" want="$3" i code
    for i in {1..60}; do
        code="$(curl -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port$path" 2>/dev/null || true)"
        if [ "$code" = "$want" ]; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

process_pid() {
    local container="$1" comm="$2"
    docker exec "$container" sh -c 'ps -o pid,comm' | awk -v c="$comm" '$2 == c {print $1; exit}'
}

wait_pid_change() {
    local container="$1" comm="$2" old_pid="$3" i pid
    for i in {1..60}; do
        pid="$(docker exec "$container" sh -c 'ps -o pid,comm' | awk -v c="$comm" '$2 == c {print $1; exit}')"
        if [ -n "$pid" ] && [ "$pid" != "$old_pid" ]; then
            echo "$pid"
            return 0
        fi
        sleep 0.25
    done
    return 1
}

check_no_zombies() {
    local container="$1" zombies
    zombies="$(docker exec "$container" sh -c 'ps -o pid,stat,comm' | awk 'NR > 1 && $2 ~ /^Z/ {print}')"
    if [ -n "$zombies" ]; then
        echo "$zombies" >&2
        return 1
    fi
}

make_known_hosts() {
    local port="$1" out="$2" pub="${3:-$WORK/host_keys/ssh_host_rsa_key.pub}"
    printf '[127.0.0.1]:%s %s\n' "$port" "$(awk '{print $1 " " $2}' "$pub")" > "$out"
}

run_sftp() {
    local port="$1" known_hosts="$2" batch="$3"
    sftp -q -F /dev/null -b "$batch" \
        -i "$WORK/client_key" \
        -P "$port" \
        -o IdentitiesOnly=yes \
        -o BatchMode=yes \
        -o StrictHostKeyChecking=yes \
        -o UserKnownHostsFile="$known_hosts" \
        -o LogLevel=ERROR \
        root@127.0.0.1
}

mkdir -p "$WORK/uploads/with-meta-directory" "$WORK/uploads/with-header-footer/.meta" "$WORK/cache" "$WORK/host_keys"
cp "$ROOT/test/uploads/with-meta-directory/2.jpg" "$WORK/uploads/with-meta-directory/2.jpg"
printf 'smoke header **md**\n' > "$WORK/uploads/with-header-footer/.meta/header.md"
printf '<span id="smoke-header-html">smoke header html</span>\n' > "$WORK/uploads/with-header-footer/.meta/header.html"
printf 'smoke footer _md_\n' > "$WORK/uploads/with-header-footer/.meta/footer.md"
printf '<span id="smoke-footer-html">smoke footer html</span>\n' > "$WORK/uploads/with-header-footer/.meta/footer.html"
printf '{"header": {"extend-content": true}, "footer": {"extend-content": true}}\n' > "$WORK/uploads/config.json"
mkdir -p "$WORK/uploads/with-meta-directory/.meta"
printf 'with-header-footer\n' > "$WORK/uploads/with-meta-directory/.meta/index.link"
printf 'https://example.com/legacy\n' > "$WORK/uploads/legacy.link"
ssh-keygen -q -t ed25519 -N "" -f "$WORK/client_key"
cp "$WORK/client_key.pub" "$WORK/authorized_keys"
chmod 600 "$WORK/authorized_keys"
printf 'hello from owo smoke\n' > "$WORK/upload.txt"
SMOKE_ADMIN_TOKEN="owo-smoke-token-$SUFFIX"

# Container A: no mounted host keys, so the entrypoint generates them.
docker run -d --name "$C_A" \
    -e ADMIN_TOKEN="$SMOKE_ADMIN_TOKEN" \
    -e CACHE_CLEANUP_INTERVAL=1h \
    -v "$WORK/uploads:/var/www/owo/uploads" \
    -v "$WORK/cache:/var/www/owo/cache" \
    -v "$WORK/authorized_keys:/root/.ssh/authorized_keys" \
    -p 127.0.0.1::8080 \
    -p 127.0.0.1::22 \
    "$IMAGE" >/dev/null

HTTP_A="$(host_port "$C_A" 8080/tcp)"
SSH_A="$(host_port "$C_A" 22/tcp)"

wait_http "$HTTP_A" || fail "HTTP did not start in container A"
wait_ssh "$SSH_A" || fail "SSH did not start in container A"

PID1="$(docker exec "$C_A" sh -c 'cat /proc/1/comm')"
[ "$PID1" = "tini" ] || fail "PID 1 is $PID1, expected tini"
for proc in sshd core renderer gateway worker; do
    pid="$(process_pid "$C_A" "$proc")"
    [ -n "$pid" ] || fail "process $proc is not running in container A"
done
ok "container A ready (http=$HTTP_A ssh=$SSH_A), PID 1 is tini, all services running"

docker exec "$C_A" test -s /etc/ssh/ssh_host_rsa_key || fail "RSA host key was not generated"
docker exec "$C_A" test -s /etc/ssh/ssh_host_rsa_key.pub || fail "RSA host key public part was not generated"
docker cp "$C_A:/etc/ssh/ssh_host_rsa_key" "$WORK/host_keys/ssh_host_rsa_key" >/dev/null
docker cp "$C_A:/etc/ssh/ssh_host_rsa_key.pub" "$WORK/host_keys/ssh_host_rsa_key.pub" >/dev/null
chmod 600 "$WORK/host_keys/ssh_host_rsa_key"
chmod 644 "$WORK/host_keys/ssh_host_rsa_key.pub"

EXPECTED_A="$(awk '{print $2}' "$WORK/host_keys/ssh_host_rsa_key.pub")"
SERVED_A="$(ssh-keyscan -T 5 -p "$SSH_A" -t rsa 127.0.0.1 2>/dev/null | awk '$2 == "ssh-rsa" {print $3; exit}')"
[ -n "$SERVED_A" ] || fail "could not read host key from container A"
[ "$SERVED_A" = "$EXPECTED_A" ] || fail "container A served a different host key"
ok "RSA host key generated and matches served key"

curl -fsS "http://127.0.0.1:$HTTP_A/" -o /dev/null || fail "GET / failed"
curl -fsS "http://127.0.0.1:$HTTP_A/assets/css/index.css" -o "$WORK/index.css" || fail "GET /assets/css/index.css failed"
grep -q '/assets/uiu/owo.css' "$WORK/index.css" || fail "/assets/css/index.css does not import /assets/uiu/owo.css"
curl -fsS "http://127.0.0.1:$HTTP_A/assets/uiu/owo.css" -o "$WORK/owo.css" || fail "GET /assets/uiu/owo.css failed"
[ -s "$WORK/owo.css" ] || fail "uiu owo.css is empty"
grep -q -- '--WHITE' "$WORK/owo.css" || fail "uiu owo.css does not contain design tokens"
OLD_STATIC_CODE="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$HTTP_A/static/css/index.css")"
[ "$OLD_STATIC_CODE" = "404" ] || fail "GET /static/css/index.css = $OLD_STATIC_CODE, want 404"
curl -fsS "http://127.0.0.1:$HTTP_A/with-header-footer" -o "$WORK/with-header-footer.html" || fail "GET /with-header-footer failed"
grep -q 'smoke header <strong>md</strong>' "$WORK/with-header-footer.html" || fail "header markdown extension missing"
grep -q '<span id="smoke-header-html">smoke header html</span>' "$WORK/with-header-footer.html" || fail "header html extension missing"
grep -q 'smoke footer <em>md</em>' "$WORK/with-header-footer.html" || fail "footer markdown extension missing"
grep -q '<span id="smoke-footer-html">smoke footer html</span>' "$WORK/with-header-footer.html" || fail "footer html extension missing"
grep -q '<title>with-header-footer</title>' "$WORK/with-header-footer.html" || fail "SEO title missing"
grep -q 'rel="canonical" href="http://127.0.0.1:'"$HTTP_A"'/with-header-footer"' "$WORK/with-header-footer.html" || fail "canonical link missing"
grep -q 'property="og:title"' "$WORK/with-header-footer.html" || fail "og:title missing"
grep -q 'property="og:url"' "$WORK/with-header-footer.html" || fail "og:url missing"
grep -q 'name="twitter:card"' "$WORK/with-header-footer.html" || fail "twitter:card missing"
grep -q '"@context":"https://schema.org"' "$WORK/with-header-footer.html" || fail "JSON-LD missing"
curl -fsS "http://127.0.0.1:$HTTP_A/with-meta-directory" -o "$WORK/with-meta-directory.html" || fail "GET /with-meta-directory failed"
grep -q 'property="og:image"' "$WORK/with-meta-directory.html" || fail "og:image missing for directory cover"
grep -q 'width=1200' "$WORK/with-meta-directory.html" || fail "og:image resize URL missing"
curl -fsS "http://127.0.0.1:$HTTP_A/with-meta-directory/2.jpg?static&width=20&height=20" -o "$WORK/resized.jpg" || fail "image resize failed"
[ -s "$WORK/resized.jpg" ] || fail "resized image is empty"
BACKUP_NO_AUTH="$(curl -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:$HTTP_A/backup")"
[ "$BACKUP_NO_AUTH" = "401" ] || fail "GET /backup without token status = $BACKUP_NO_AUTH, want 401"
curl -fsS -H "Authorization: Bearer $SMOKE_ADMIN_TOKEN" "http://127.0.0.1:$HTTP_A/backup" -o "$WORK/backup-index.json" || fail "authorized GET /backup failed"
grep -q '"groups"' "$WORK/backup-index.json" || fail "backup index missing groups"
curl -fsS -H "Authorization: Bearer $SMOKE_ADMIN_TOKEN" "http://127.0.0.1:$HTTP_A/backup/uploads" -o "$WORK/uploads.zip" || fail "authorized GET /backup/uploads failed"
[ -s "$WORK/uploads.zip" ] || fail "uploads backup archive is empty"
curl -fsS -H "Authorization: Bearer $SMOKE_ADMIN_TOKEN" "http://127.0.0.1:$HTTP_A/backup/all" -o "$WORK/backup.zip" || fail "authorized GET /backup/all failed"
[ -s "$WORK/backup.zip" ] || fail "all backup archive is empty"
BACKUP_MISSING="$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $SMOKE_ADMIN_TOKEN" "http://127.0.0.1:$HTTP_A/backup/unknown")"
[ "$BACKUP_MISSING" = "404" ] || fail "GET /backup/unknown status = $BACKUP_MISSING, want 404"
OPENAPI_STATUS="$(curl -sS -o "$WORK/openapi.json" -w '%{http_code}' "http://127.0.0.1:$HTTP_A/openapi.json")"
[ "$OPENAPI_STATUS" = "200" ] || fail "GET /openapi.json status = $OPENAPI_STATUS, want 200"
grep -q '"openapi": *"3.1.0"' "$WORK/openapi.json" || fail "openapi.json is not OpenAPI 3.1"
CACHE_NO_AUTH="$(curl -sS -X POST -o /dev/null -w '%{http_code}' "http://127.0.0.1:$HTTP_A/cache/clear")"
[ "$CACHE_NO_AUTH" = "401" ] || fail "POST /cache/clear without token status = $CACHE_NO_AUTH, want 401"
CACHE_CLEAR_STATUS="$(curl -sS -X POST -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $SMOKE_ADMIN_TOKEN" "http://127.0.0.1:$HTTP_A/cache/clear")"
[ "$CACHE_CLEAR_STATUS" = "204" ] || fail "authorized POST /cache/clear status = $CACHE_CLEAR_STATUS, want 204"
docker exec "$C_A" sh -c 'test -d /var/www/owo/cache && [ -z "$(ls -A /var/www/owo/cache)" ]' || fail "cache dir missing or not empty after clear"
MISSING_STATUS="$(curl -sS -o "$WORK/missing.html" -w '%{http_code}' "http://127.0.0.1:$HTTP_A/does-not-exist")"
[ "$MISSING_STATUS" = "404" ] || fail "GET /does-not-exist status = $MISSING_STATUS, want 404"
grep -q '404 Not Found' "$WORK/missing.html" || fail "404 page does not contain status text"
grep -q '<header class="grid header">' "$WORK/missing.html" || fail "404 page is not in the shared layout"
grep -q 'name="robots" content="noindex"' "$WORK/missing.html" || fail "404 page missing noindex"
curl -fsS "http://127.0.0.1:$HTTP_A/robots.txt" -o "$WORK/robots.txt" || fail "GET /robots.txt failed"
grep -q '^User-agent: \*$' "$WORK/robots.txt" || fail "robots.txt missing User-agent"
grep -q "Sitemap: http://127.0.0.1:$HTTP_A/sitemap.xml" "$WORK/robots.txt" || fail "robots.txt missing Sitemap"
curl -fsS "http://127.0.0.1:$HTTP_A/sitemap.xml" -o "$WORK/sitemap.xml" || fail "GET /sitemap.xml failed"
grep -q '<urlset' "$WORK/sitemap.xml" || fail "sitemap.xml missing urlset"
grep -q "http://127.0.0.1:$HTTP_A/with-meta-directory" "$WORK/sitemap.xml" || fail "sitemap.xml missing with-meta-directory"
API_STATUS="$(curl -sS -o "$WORK/items.json" -w '%{http_code}' "http://127.0.0.1:$HTTP_A/?api")"
[ "$API_STATUS" = "200" ] || fail "GET /?api status = $API_STATUS, want 200"
grep -q '"resources"' "$WORK/items.json" || fail "API response missing resources group"
grep -q 'with-meta-directory' "$WORK/items.json" || fail "API response missing directory item"
API_MISSING_STATUS="$(curl -sS -o "$WORK/api-missing.json" -w '%{http_code}' "http://127.0.0.1:$HTTP_A/does-not-exist?api")"
[ "$API_MISSING_STATUS" = "404" ] || fail "GET /does-not-exist?api status = $API_MISSING_STATUS, want 404"
grep -q '"error":"not found"' "$WORK/api-missing.json" || fail "API 404 response missing error"
ok "HTTP smoke passed"

KNOWN_A="$WORK/known_hosts_a"
make_known_hosts "$SSH_A" "$KNOWN_A"
cat > "$WORK/sftp_put_batch" <<EOF
put $WORK/upload.txt upload-smoke.txt
get upload-smoke.txt $WORK/download.txt
EOF
run_sftp "$SSH_A" "$KNOWN_A" "$WORK/sftp_put_batch" || fail "sftp put/get failed"
cmp -s "$WORK/upload.txt" "$WORK/download.txt" || fail "downloaded file differs from uploaded file"
cmp -s "$WORK/upload.txt" "$WORK/uploads/upload-smoke.txt" || fail "uploaded file not found in uploads"
curl -fsS "http://127.0.0.1:$HTTP_A/upload-smoke.txt?static" -o "$WORK/download_http.txt" || fail "uploaded file is not served over HTTP"
cmp -s "$WORK/upload.txt" "$WORK/download_http.txt" || fail "HTTP file differs from uploaded file"
printf 'symlink with-meta-directory/2.jpg alias.jpg\n' > "$WORK/sftp_symlink_batch"
run_sftp "$SSH_A" "$KNOWN_A" "$WORK/sftp_symlink_batch" || fail "sftp symlink failed"
curl -fsS "http://127.0.0.1:$HTTP_A/alias.jpg" -o "$WORK/alias.html" || fail "GET /alias.jpg failed"
curl -fsS "http://127.0.0.1:$HTTP_A/alias.jpg?static" -o "$WORK/alias-static.jpg" || fail "GET /alias.jpg?static failed"
cmp -s "$WORK/uploads/with-meta-directory/2.jpg" "$WORK/alias-static.jpg" || fail "alias static content differs from target"
ALIAS_STATUS="$(curl -sS -o /dev/null -w '%{http_code}:%{redirect_url}' "http://127.0.0.1:$HTTP_A/alias.jpg")"
[ "$ALIAS_STATUS" = "200:" ] || fail "alias page redirect/status = $ALIAS_STATUS"
curl -fsS "http://127.0.0.1:$HTTP_A/?api" -o "$WORK/items-alias.json" || fail "GET /?api with alias failed"
grep -q '"path":"alias.jpg"' "$WORK/items-alias.json" || fail "alias missing from root API"
grep -q '"title":"alias.jpg"' "$WORK/items-alias.json" || fail "alias title missing from root API"
LEGACY_STATUS="$(curl -sS -o "$WORK/legacy.html" -w '%{http_code}:%{redirect_url}' "http://127.0.0.1:$HTTP_A/legacy.link")"
[ "$LEGACY_STATUS" = "200:" ] || fail ".link should be ordinary file, got $LEGACY_STATUS"
grep -q 'https://example.com/legacy' "$WORK/legacy.html" || fail ".link ordinary file content missing"
OLD_META_STATUS="$(curl -sS -o /dev/null -w '%{http_code}:%{redirect_url}' "http://127.0.0.1:$HTTP_A/with-meta-directory")"
[ "$OLD_META_STATUS" = "200:" ] || fail ".meta/index.link should not redirect, got $OLD_META_STATUS"
ok "SSH/SFTP key auth upload/download and symlink alias passed"

printf 'ls\n' > "$WORK/sftp_ls_batch"
for i in {1..10}; do
    run_sftp "$SSH_A" "$KNOWN_A" "$WORK/sftp_ls_batch" >/dev/null 2>&1 || fail "sftp session $i failed"
done
docker exec "$C_A" sh -c 'sleep 0.2 >/dev/null 2>&1 &' || true
sleep 1.5
check_no_zombies "$C_A" || fail "zombie processes found in container A"
ok "no zombies after repeated sftp sessions and an orphan process"

SSHD_OLD="$(process_pid "$C_A" sshd)"
[ -n "$SSHD_OLD" ] || fail "could not find sshd process"

docker exec "$C_A" sh -c "kill -TERM $SSHD_OLD"
wait_ssh "$SSH_A" || fail "sshd did not restart"
SSHD_NEW="$(wait_pid_change "$C_A" sshd "$SSHD_OLD")" || fail "sshd PID did not change after restart"
ok "sshd restarted ($SSHD_OLD -> $SSHD_NEW)"

for proc in gateway renderer core worker; do
    old_pid="$(process_pid "$C_A" "$proc")"
    [ -n "$old_pid" ] || fail "could not find $proc process"
    docker exec "$C_A" sh -c "kill -TERM $old_pid"
    new_pid="$(wait_pid_change "$C_A" "$proc" "$old_pid")" || fail "$proc PID did not change after restart"
    wait_http "$HTTP_A" || fail "HTTP did not recover after $proc restart"
    ok "$proc restarted ($old_pid -> $new_pid)"
done

run_sftp "$SSH_A" "$KNOWN_A" "$WORK/sftp_ls_batch" >/dev/null 2>&1 || fail "sftp failed after restarts"
check_no_zombies "$C_A" || fail "zombie processes found after restarts"

docker stop -t 10 "$C_A" >/dev/null || fail "docker stop failed for container A"
EXIT_A="$(docker inspect -f '{{.State.ExitCode}}' "$C_A")"
[ "$EXIT_A" = "0" ] || fail "container A exited with code $EXIT_A (not a graceful stop)"
docker rm "$C_A" >/dev/null
ok "container A stopped gracefully"

# Fail-closed gateway: unreachable core/renderer must answer 404 everywhere.
docker run -d --name "$C_FAIL" \
    --entrypoint /app/gateway \
    -e PORT=8080 \
    -e CORE_ADDR=127.0.0.1:1 \
    -e RENDERER_ADDR=127.0.0.1:2 \
    -e STATIC_DIR=/var/www/owo/static \
    -p 127.0.0.1::8080 \
    "$IMAGE" >/dev/null
FAIL_HTTP="$(host_port "$C_FAIL" 8080/tcp)"
wait_http_code "$FAIL_HTTP" "/" 404 || fail "gateway without core/renderer did not return 404 on /"
wait_http_code "$FAIL_HTTP" "/assets/css/index.css" 404 || fail "gateway without core/renderer did not return 404 on /assets"
wait_http_code "$FAIL_HTTP" "/backup" 404 || fail "gateway without core/renderer did not return 404 on /backup"
ok "gateway fail-closed with unreachable core/renderer returns 404"
docker stop -t 10 "$C_FAIL" >/dev/null || fail "docker stop failed for fail container"
docker rm "$C_FAIL" >/dev/null

# Container B: host keys mounted like in docker-compose.image.yml, SSH_PORT override.
docker run -d --name "$C_B" \
    -e SSH_PORT=2222 \
    -v "$WORK/uploads:/var/www/owo/uploads" \
    -v "$WORK/cache:/var/www/owo/cache" \
    -v "$WORK/authorized_keys:/root/.ssh/authorized_keys" \
    -v "$WORK/host_keys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key" \
    -v "$WORK/host_keys/ssh_host_rsa_key.pub:/etc/ssh/ssh_host_rsa_key.pub" \
    -p 127.0.0.1::8080 \
    -p 127.0.0.1::2222 \
    "$IMAGE" >/dev/null

HTTP_B="$(host_port "$C_B" 8080/tcp)"
SSH_B="$(host_port "$C_B" 2222/tcp)"

wait_http "$HTTP_B" || fail "HTTP did not start in container B"
wait_ssh "$SSH_B" || fail "SSH did not start in container B"

SERVED_B="$(ssh-keyscan -T 5 -p "$SSH_B" -t rsa 127.0.0.1 2>/dev/null | awk '$2 == "ssh-rsa" {print $3; exit}')"
[ -n "$SERVED_B" ] || fail "could not read host key from container B"
[ "$SERVED_B" = "$EXPECTED_A" ] || fail "container B host key differs from container A"
ok "host key persisted across container recreation"

KNOWN_B="$WORK/known_hosts_b"
make_known_hosts "$SSH_B" "$KNOWN_B"
printf 'get upload-smoke.txt %s\n' "$WORK/download_b.txt" > "$WORK/sftp_get_batch"
run_sftp "$SSH_B" "$KNOWN_B" "$WORK/sftp_get_batch" || fail "sftp get failed in container B"
cmp -s "$WORK/upload.txt" "$WORK/download_b.txt" || fail "downloaded file in B differs from uploaded file"
ok "SSH/SFTP key auth works with persisted host key"

docker stop -t 10 "$C_B" >/dev/null || fail "docker stop failed for container B"
EXIT_B="$(docker inspect -f '{{.State.ExitCode}}' "$C_B")"
[ "$EXIT_B" = "0" ] || fail "container B exited with code $EXIT_B (not a graceful stop)"
docker rm "$C_B" >/dev/null
ok "container B stopped gracefully"

# Container C: read-only sshd_config with Port 2222 (production layout),
# custom PUBLIC_DIR and host keys from an existing ./owo/ssh_keys installation.
mkdir -p "$WORK/alt_uploads" "$WORK/legacy_owo/ssh_keys"
ssh-keygen -q -t rsa -b 4096 -N "" -f "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key"
chmod 600 "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key"
chmod 644 "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key.pub"
sed -e 's/^Port 22$/Port 2222/' \
    -e 's|^ForceCommand.*|ForceCommand internal-sftp -d /stale/uploads|' \
    "$ROOT/configs/sshd_config" > "$WORK/sshd_config_ro"
chmod 444 "$WORK/sshd_config_ro"
docker run -d --name "$C_C" \
    -e PUBLIC_DIR=/srv/owo-alt \
    -v "$WORK/uploads:/var/www/owo/uploads" \
    -v "$WORK/alt_uploads:/srv/owo-alt" \
    -v "$WORK/authorized_keys:/root/.ssh/authorized_keys" \
    -v "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key" \
    -v "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key.pub:/etc/ssh/ssh_host_rsa_key.pub" \
    -v "$WORK/sshd_config_ro:/etc/ssh/sshd_config:ro" \
    -p 127.0.0.1::8080 \
    -p 127.0.0.1::2222 \
    "$IMAGE" >/dev/null

HTTP_C="$(host_port "$C_C" 8080/tcp)"
SSH_C="$(host_port "$C_C" 2222/tcp)"
wait_http "$HTTP_C" || fail "HTTP did not start in container C"
wait_ssh "$SSH_C" || fail "SSH on Port 2222 did not start with read-only sshd_config"
docker exec "$C_C" grep -q '^ForceCommand internal-sftp -d /srv/owo-alt$' /tmp/owo_sshd_config \
    || fail "rendered ForceCommand does not use PUBLIC_DIR"
docker exec "$C_C" grep -q '^ForceCommand internal-sftp -d /stale/uploads$' /etc/ssh/sshd_config \
    || fail "source sshd_config was modified"
LEGACY_FP="$(awk '{print $2}' "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key.pub")"
SERVED_C="$(ssh-keyscan -T 5 -p "$SSH_C" -t rsa 127.0.0.1 2>/dev/null | awk '$2 == "ssh-rsa" {print $3; exit}')"
[ "$SERVED_C" = "$LEGACY_FP" ] || fail "container C did not use the existing ./owo host key"
KNOWN_C="$WORK/known_hosts_c"
make_known_hosts "$SSH_C" "$KNOWN_C" "$WORK/legacy_owo/ssh_keys/ssh_host_rsa_key.pub"
printf 'put %s custom-root.txt\n' "$WORK/upload.txt" > "$WORK/sftp_c_batch"
run_sftp "$SSH_C" "$KNOWN_C" "$WORK/sftp_c_batch" || fail "sftp failed in container C"
cmp -s "$WORK/upload.txt" "$WORK/alt_uploads/custom-root.txt" \
    || fail "SFTP root did not follow PUBLIC_DIR in container C"
[ ! -e "$WORK/uploads/custom-root.txt" ] || fail "container C wrote outside PUBLIC_DIR"
ok "read-only sshd_config on Port 2222, PUBLIC_DIR SFTP root and existing ./owo host key passed"

docker stop -t 10 "$C_C" >/dev/null || fail "docker stop failed for container C"
EXIT_C="$(docker inspect -f '{{.State.ExitCode}}' "$C_C")"
[ "$EXIT_C" = "0" ] || fail "container C exited with code $EXIT_C (not a graceful stop)"
docker rm "$C_C" >/dev/null
ok "container C stopped gracefully"

# Compose bind-mount persistence: docker compose down (without -v) keeps data.
mkdir -p "$COMPOSE_DIR/owo/uploads" "$COMPOSE_DIR/owo/data" "$COMPOSE_DIR/owo/keys" "$COMPOSE_DIR/owo/extensions" "$COMPOSE_DIR/owo/logs" "$COMPOSE_DIR/owo/cache" "$COMPOSE_DIR/owo/private" "$COMPOSE_DIR/owo/ssh_keys"
chmod 700 "$COMPOSE_DIR/owo/keys" "$COMPOSE_DIR/owo/private"
cp "$WORK/client_key.pub" "$COMPOSE_DIR/owo/authorized_keys"
chmod 600 "$COMPOSE_DIR/owo/authorized_keys"
ssh-keygen -q -t rsa -b 4096 -N "" -f "$COMPOSE_DIR/owo/ssh_keys/ssh_host_rsa_key"
chmod 600 "$COMPOSE_DIR/owo/ssh_keys/ssh_host_rsa_key"
chmod 644 "$COMPOSE_DIR/owo/ssh_keys/ssh_host_rsa_key.pub"
cat > "$COMPOSE_FILE" <<EOF
services:
  owo:
    image: "$IMAGE"
    volumes:
      - ./owo/uploads:/var/www/owo/uploads
      - ./owo/data:/var/www/owo/data
      - ./owo/keys:/var/www/owo/keys
      - ./owo/extensions:/var/www/owo/extensions
      - ./owo/logs:/var/www/owo/logs
      - ./owo/cache:/var/www/owo/cache
      - ./owo/private:/var/www/owo/private
      - ./owo/authorized_keys:/root/.ssh/authorized_keys
      - ./owo/ssh_keys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key
      - ./owo/ssh_keys/ssh_host_rsa_key.pub:/etc/ssh/ssh_host_rsa_key.pub
    ports:
      - target: 8080
        host_ip: 127.0.0.1
      - target: 22
        host_ip: 127.0.0.1
EOF
docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" up -d >/dev/null
COMPOSE_HTTP="$(docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" port owo 8080 | sed 's/.*://')"
COMPOSE_SSH="$(docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" port owo 22 | sed 's/.*://')"
wait_http "$COMPOSE_HTTP" || fail "HTTP did not start in compose project"
wait_ssh "$COMPOSE_SSH" || fail "SSH did not start in compose project"
make_known_hosts "$COMPOSE_SSH" "$WORK/known_hosts_compose" "$COMPOSE_DIR/owo/ssh_keys/ssh_host_rsa_key.pub"
printf 'put %s compose-persist.txt\n' "$WORK/upload.txt" > "$WORK/sftp_compose_batch"
run_sftp "$COMPOSE_SSH" "$WORK/known_hosts_compose" "$WORK/sftp_compose_batch" || fail "sftp put failed in compose project"
cmp -s "$WORK/upload.txt" "$COMPOSE_DIR/owo/uploads/compose-persist.txt" || fail "compose upload missing on host"
docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" down >/dev/null || fail "docker compose down failed"
[ -f "$COMPOSE_DIR/owo/uploads/compose-persist.txt" ] || fail "docker compose down removed uploads bind mount data"
[ -f "$COMPOSE_DIR/owo/ssh_keys/ssh_host_rsa_key" ] || fail "docker compose down removed host key"
docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" up -d >/dev/null
COMPOSE_HTTP="$(docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" port owo 8080 | sed 's/.*://')"
COMPOSE_SSH="$(docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" port owo 22 | sed 's/.*://')"
wait_http "$COMPOSE_HTTP" || fail "HTTP did not recover after compose down/up"
wait_ssh "$COMPOSE_SSH" || fail "SSH did not recover after compose down/up"
curl -fsS "http://127.0.0.1:$COMPOSE_HTTP/compose-persist.txt?static" -o "$WORK/compose-download.txt" || fail "persisted upload not served over HTTP"
cmp -s "$WORK/upload.txt" "$WORK/compose-download.txt" || fail "persisted upload differs after compose down/up"
make_known_hosts "$COMPOSE_SSH" "$WORK/known_hosts_compose" "$COMPOSE_DIR/owo/ssh_keys/ssh_host_rsa_key.pub"
printf 'get compose-persist.txt %s\n' "$WORK/compose-download-sftp.txt" > "$WORK/sftp_compose_get_batch"
run_sftp "$COMPOSE_SSH" "$WORK/known_hosts_compose" "$WORK/sftp_compose_get_batch" || fail "sftp get failed after compose down/up"
cmp -s "$WORK/upload.txt" "$WORK/compose-download-sftp.txt" || fail "persisted upload differs over SFTP after compose down/up"
docker compose -p "$COMPOSE_PROJECT" -f "$COMPOSE_FILE" down >/dev/null || fail "final docker compose down failed"
ok "compose bind-mount persistence across down/up passed"

echo "container smoke passed"
