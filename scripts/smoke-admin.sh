#!/usr/bin/env bash
set -euo pipefail

IMAGE="${1:-owo:latest}"
ADMIN_IMAGE="${2:-owo-admin:latest}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

for cmd in docker curl ssh sftp ssh-keygen python3; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "missing required command: $cmd" >&2
        exit 1
    fi
done

for img in "$IMAGE" "$ADMIN_IMAGE"; do
    if ! docker image inspect "$img" >/dev/null 2>&1; then
        echo "image not found: $img" >&2
        exit 1
    fi
done

WORK="$(mktemp -d)"
SUFFIX="$$-$RANDOM"
NET="owo-admin-smoke-$SUFFIX"
CORE_NAME="owo-core-$SUFFIX"
ADMIN_NAME="owo-admin-$SUFFIX"
ADMIN_NOCORE="owo-admin-nocore-$SUFFIX"
ADMIN_NOTOKEN="owo-admin-notoken-$SUFFIX"
ADMIN_BADGW="owo-admin-badgw-$SUFFIX"
CORE_ONLY="owo-core-only-$SUFFIX"
ADMIN_NOGW="owo-admin-nogw-$SUFFIX"
CONTAINERS=("$CORE_NAME" "$ADMIN_NAME" "$ADMIN_NOCORE" "$ADMIN_NOTOKEN" "$ADMIN_BADGW" "$CORE_ONLY" "$ADMIN_NOGW")
TOKEN="owo-smoke-token-$SUFFIX"

cleanup() {
    status=$?
    set +e
    for c in "${CONTAINERS[@]}"; do
        docker rm -f "$c" >/dev/null 2>&1
    done
    docker network rm "$NET" >/dev/null 2>&1
    rm -rf "$WORK"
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

free_port() {
    python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

wait_http() {
    local url="$1" i
    for i in {1..80}; do
        if curl -fsS "$url" -o /dev/null 2>/dev/null; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

wait_ssh() {
    local port="$1" i
    for i in {1..80}; do
        if ssh-keyscan -T 2 -p "$port" -t rsa 127.0.0.1 2>/dev/null | grep -q 'ssh-rsa'; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

wait_admin_health() {
    local url="$1" i body
    for i in {1..80}; do
        body="$(curl -fsS "$url/api/health" 2>/dev/null || true)"
        if [ -n "$body" ] && HEALTH_BODY="$body" python3 -c '
import json, os, sys
data = json.loads(os.environ["HEALTH_BODY"])
panel = data.get("features", {}).get("admin.panel", {})
if panel.get("active") is True:
    sys.exit(0)
sys.exit(1)
'; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

expect_status() {
    local expected="$1"
    shift
    local code
    code="$(curl -sS -o /dev/null -w '%{http_code}' "$@")"
    if [ "$code" != "$expected" ]; then
        fail "expected HTTP $expected, got $code for: $*"
    fi
}


make_known_hosts() {
    local host="$1" port="$2" out="$3" pub="$4"
    printf '[%s]:%s %s\n' "$host" "$port" "$(awk '{print $1 " " $2}' "$pub")" > "$out"
}

run_host_sftp() {
    local port="$1" known_hosts="$2" batch="$3"
    sftp -q -F /dev/null -b "$batch" \
        -i "$WORK/admin_key" \
        -P "$port" \
        -o IdentitiesOnly=yes \
        -o BatchMode=yes \
        -o StrictHostKeyChecking=yes \
        -o UserKnownHostsFile="$known_hosts" \
        -o LogLevel=ERROR \
        root@127.0.0.1
}

mkdir -p "$WORK/uploads/preview-page/.meta" "$WORK/uploads/dir" \
    "$WORK/owo-state/ssh_keys" "$WORK/owo-state/cache" \
    "$WORK/coreonly/uploads" "$WORK/coreonly/data" "$WORK/coreonly/keys" \
    "$WORK/coreonly/extensions" "$WORK/coreonly/logs" "$WORK/coreonly/cache" "$WORK/coreonly/private"
printf 'hello smoke\n' > "$WORK/uploads/hello.txt"
printf 'child\n' > "$WORK/uploads/dir/file.txt"
printf '# Smoke preview\n\nPreview content is rendered by owo.\n' > "$WORK/uploads/preview-page/.meta/index.md"

ssh-keygen -q -t rsa -b 4096 -N "" -f "$WORK/owo-state/ssh_keys/ssh_host_rsa_key"
chmod 600 "$WORK/owo-state/ssh_keys/ssh_host_rsa_key"
chmod 644 "$WORK/owo-state/ssh_keys/ssh_host_rsa_key.pub"
ssh-keygen -q -t ed25519 -N "" -f "$WORK/admin_key"
cp "$WORK/admin_key.pub" "$WORK/authorized_keys"
chmod 600 "$WORK/authorized_keys"
cp "$WORK/admin_key" "$WORK/admin_key_container"
chmod 0444 "$WORK/admin_key_container" "$WORK/admin_key.pub"
chmod 600 "$WORK/admin_key"
make_known_hosts "$CORE_NAME" 2222 "$WORK/known_hosts" "$WORK/owo-state/ssh_keys/ssh_host_rsa_key.pub"
chmod 0444 "$WORK/known_hosts"

docker network create "$NET" >/dev/null

# Core + SFTP + gateway container.
docker run -d --name "$CORE_NAME" --network "$NET" \
    -e ADMIN_TOKEN="$TOKEN" \
    -e SSH_PORT=2222 \
    -e CORE_LISTEN_ADDR=0.0.0.0:9001 \
    -e CACHE_CLEANUP_INTERVAL=1h \
    -v "$WORK/uploads:/var/www/owo/uploads" \
    -v "$WORK/owo-state/cache:/var/www/owo/cache" \
    -v "$WORK/authorized_keys:/root/.ssh/authorized_keys" \
    -v "$WORK/owo-state/ssh_keys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key" \
    -v "$WORK/owo-state/ssh_keys/ssh_host_rsa_key.pub:/etc/ssh/ssh_host_rsa_key.pub" \
    -p 127.0.0.1::8080 -p 127.0.0.1::2222 \
    "$IMAGE" >/dev/null

CORE_HTTP="$(docker port "$CORE_NAME" 8080/tcp | head -n 1 | sed 's/.*://')"
CORE_SSH="$(docker port "$CORE_NAME" 2222/tcp | head -n 1 | sed 's/.*://')"
wait_http "http://127.0.0.1:$CORE_HTTP/" || fail "core HTTP did not start"
wait_ssh "$CORE_SSH" || fail "core SSH did not start"
PREVIEW="http://127.0.0.1:$CORE_HTTP"
make_known_hosts "127.0.0.1" "$CORE_SSH" "$WORK/known_hosts_host" "$WORK/owo-state/ssh_keys/ssh_host_rsa_key.pub"
ok "core container ready (http=$CORE_HTTP ssh=$CORE_SSH)"

ADMIN_PORT="$(free_port)"
ADMIN_PUBLIC="http://127.0.0.1:$ADMIN_PORT"
docker run -d --name "$ADMIN_NAME" --network "$NET" \
    -e ADMIN_PORT=3001 \
    -e ADMIN_PUBLIC_URL="$ADMIN_PUBLIC" \
    -e PREVIEW_BASE_URL="$PREVIEW" \
    -e CORE_ADDR="$CORE_NAME:9001" \
    -e GATEWAY_URL="http://$CORE_NAME:8080" \
    -e ADMIN_TOKEN="$TOKEN" \
    -e SFTP_ADDR="$CORE_NAME:2222" \
    -e SFTP_KEY_PATH=/run/secrets/admin_key \
    -e SFTP_KNOWN_HOSTS=/run/secrets/known_hosts \
    -e SFTP_ROOT=/var/www/owo/uploads \
    -v "$WORK/admin_key_container:/run/secrets/admin_key:ro" \
    -v "$WORK/known_hosts:/run/secrets/known_hosts:ro" \
    -p "127.0.0.1:$ADMIN_PORT:3001" \
    "$ADMIN_IMAGE" >/dev/null

wait_admin_health "$ADMIN_PUBLIC" || {
    docker logs "$ADMIN_NAME" >&2 || true
    fail "admin health did not become ready"
}
HEALTH="$(curl -fsS "$ADMIN_PUBLIC/api/health")"
HEALTH_BODY="$HEALTH" python3 -c '
import json, os
d = json.loads(os.environ["HEALTH_BODY"])
assert d["status"] == "ok", d
assert d["features"]["admin.panel"]["active"] is True, d
assert d["features"]["admin.extensions"]["active"] is True, d
' || fail "admin health/features unexpected: $HEALTH"
ok "admin registration visible in ListFeatures (admin.panel + admin.extensions active)"

HDRS="$(curl -sS -D - -o /dev/null "$ADMIN_PUBLIC/")"
printf '%s' "$HDRS" | grep -qi '^content-security-policy:.*frame-src '"$PREVIEW" || fail "CSP frame-src missing preview origin"
printf '%s' "$HDRS" | grep -qi "frame-ancestors 'none'" || fail "CSP frame-ancestors missing"
printf '%s' "$HDRS" | grep -qi '^x-content-type-options: nosniff' || fail "nosniff missing"
printf '%s' "$HDRS" | grep -qi '^referrer-policy: same-origin' || fail "Referrer-Policy missing"
curl -sS -D - -o /dev/null "$ADMIN_PUBLIC/api/health" | grep -qi '^cache-control: no-store' || fail "API Cache-Control no-store missing"
curl -fsS "$ADMIN_PUBLIC/" | grep -q 'id="root"' || fail "admin static index missing"
curl -fsS "$ADMIN_PUBLIC/" | grep -q 'type="module"' || fail "admin static script missing"
ok "admin static UI and security headers"

LIST="$(curl -fsS "$ADMIN_PUBLIC/api/files?path=")"
JSON="$LIST" python3 -c '
import json, os
d = json.loads(os.environ["JSON"])
assert any(e["name"] == "hello.txt" and e["type"] == "file" for e in d["entries"]), d
' || fail "file listing missing hello.txt"
READ="$(curl -fsS "$ADMIN_PUBLIC/api/file?path=hello.txt")"
JSON="$READ" python3 -c '
import json, os
d = json.loads(os.environ["JSON"])
assert d["content"] == "hello smoke\n", d
' || fail "read hello.txt unexpected"
MTIME="$(JSON="$READ" python3 -c 'import json,os; print(json.loads(os.environ["JSON"])["mtime"])')"
SIZE="$(JSON="$READ" python3 -c 'import json,os; print(json.loads(os.environ["JSON"])["size"])')"
BODY="$(python3 -c 'import json,sys; print(json.dumps({"content":"hello updated\n","expectedMtime":sys.argv[1],"expectedSize":int(sys.argv[2])}))' "$MTIME" "$SIZE")"
curl -fsS -X PUT -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' --data "$BODY" "$ADMIN_PUBLIC/api/file?path=hello.txt" >/dev/null
grep -q 'hello updated' "$WORK/uploads/hello.txt" || fail "atomic write did not update hello.txt"
if compgen -G "$WORK/uploads/.owo-admin-tmp-*" >/dev/null; then fail "admin temp left after atomic write"; fi
expect_status 409 -X PUT -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"content":"stale","expectedSize":1}' "$ADMIN_PUBLIC/api/file?path=hello.txt"
ok "file list/read/atomic write and optimistic conflict"

expect_status 201 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"created.txt","content":"created\n"}' "$ADMIN_PUBLIC/api/files/create"
grep -q 'created' "$WORK/uploads/created.txt" || fail "create file missing"
expect_status 201 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"newdir"}' "$ADMIN_PUBLIC/api/files/mkdir"
expect_status 200 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"from":"dir/file.txt","to":"dir/moved.txt"}' "$ADMIN_PUBLIC/api/files/rename"
[ -f "$WORK/uploads/dir/moved.txt" ] || fail "rename did not move file"
expect_status 204 -X DELETE -H "Origin: $ADMIN_PUBLIC" "$ADMIN_PUBLIC/api/files?path=dir/moved.txt"
expect_status 204 -X DELETE -H "Origin: $ADMIN_PUBLIC" "$ADMIN_PUBLIC/api/files?path=newdir"
ok "create/mkdir/rename/delete via admin API"

python3 -c 'import sys; open(sys.argv[1], "wb").write(b"x" * (300 * 1024))' "$WORK/upload.bin"
curl -fsS -X POST -H "Origin: $ADMIN_PUBLIC" --limit-rate 100k --data-binary @"$WORK/upload.bin" \
    "$ADMIN_PUBLIC/api/files/upload?path=upload.bin" >/dev/null
cmp -s "$WORK/upload.bin" "$WORK/uploads/upload.bin" || fail "long upload content mismatch"
curl -fsS -D "$WORK/download.headers" -o "$WORK/download.bin" "$ADMIN_PUBLIC/api/files/download?path=upload.bin"
cmp -s "$WORK/upload.bin" "$WORK/download.bin" || fail "download content mismatch"
grep -qi '^content-disposition: attachment' "$WORK/download.headers" || fail "download Content-Disposition missing"
ok "long upload and streaming download"

expect_status 201 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"alias.txt","target":"hello.txt"}' "$ADMIN_PUBLIC/api/files/symlink"
[ -L "$WORK/uploads/alias.txt" ] || fail "symlink alias not created"
[ "$(readlink "$WORK/uploads/alias.txt")" = "hello.txt" ] || fail "symlink target unexpected"
curl -fsS "$PREVIEW/alias.txt?static" | grep -q 'hello updated' || fail "alias not served by gateway"
curl -fsS "$PREVIEW/?api" | grep -q '"path":"alias.txt"' || fail "alias missing in gateway API"
expect_status 204 -X DELETE -H "Origin: $ADMIN_PUBLIC" "$ADMIN_PUBLIC/api/files/symlink?path=alias.txt"
[ ! -e "$WORK/uploads/alias.txt" ] || fail "alias still exists after removal"
[ -f "$WORK/uploads/hello.txt" ] || fail "removing alias affected target"
expect_status 201 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"dir/alias-nested","target":"hello.txt"}' "$ADMIN_PUBLIC/api/files/symlink"
[ "$(readlink "$WORK/uploads/dir/alias-nested")" = "../hello.txt" ] || fail "nested alias relative target unexpected"
expect_status 204 -X DELETE -H "Origin: $ADMIN_PUBLIC" "$ADMIN_PUBLIC/api/files/symlink?path=dir/alias-nested"
ok "symlink alias create/serve/remove without touching target"

expect_status 400 "$ADMIN_PUBLIC/api/file?path=../etc/passwd"
expect_status 400 "$ADMIN_PUBLIC/api/file?path=%2Fetc%2Fpasswd"
expect_status 400 "$ADMIN_PUBLIC/api/file?path=.git/config"
expect_status 400 "$ADMIN_PUBLIC/api/file?path=.owo.tmp%2Fstaged"
expect_status 400 "$ADMIN_PUBLIC/api/file?path=.owo-admin-tmp-x"
expect_status 400 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":".git/hooks/x"}' "$ADMIN_PUBLIC/api/files/mkdir"
expect_status 404 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"missing-alias","target":"missing-target"}' "$ADMIN_PUBLIC/api/files/symlink"
expect_status 400 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"dir/alias-parent","target":"dir"}' "$ADMIN_PUBLIC/api/files/symlink"
expect_status 409 -X POST -H "Origin: $ADMIN_PUBLIC" -H 'Content-Type: application/json' \
    --data '{"path":"hello.txt","target":"created.txt"}' "$ADMIN_PUBLIC/api/files/symlink"
ln -s /etc/hostname "$WORK/uploads/external-link"
expect_status 400 "$ADMIN_PUBLIC/api/file?path=external-link"
STAT="$(curl -fsS "$ADMIN_PUBLIC/api/files/stat?path=external-link")"
JSON="$STAT" python3 -c '
import json, os
d = json.loads(os.environ["JSON"])
assert d["type"] == "symlink" and d["external"] is True, d
' || fail "external symlink stat unexpected"
ln -s cycle-b "$WORK/uploads/cycle-a"
ln -s cycle-a "$WORK/uploads/cycle-b"
expect_status 400 "$ADMIN_PUBLIC/api/file?path=cycle-a"
expect_status 204 -X DELETE -H "Origin: $ADMIN_PUBLIC" "$ADMIN_PUBLIC/api/files/symlink?path=external-link"
[ -e /etc/hostname ] || fail "external symlink removal affected external target"
rm -f "$WORK/uploads/cycle-a" "$WORK/uploads/cycle-b"
ok "path traversal, reserved paths and symlink validations"

printf 'from sftp\n' > "$WORK/sftp-put.txt"
printf 'get upload.bin %s\n' "$WORK/sftp-download.bin" > "$WORK/sftp_get_batch"
printf 'put %s sftp-put.txt\n' "$WORK/sftp-put.txt" > "$WORK/sftp_put_batch"
run_host_sftp "$CORE_SSH" "$WORK/known_hosts_host" "$WORK/sftp_get_batch" >/dev/null 2>&1 || fail "host sftp get failed"
cmp -s "$WORK/upload.bin" "$WORK/sftp-download.bin" || fail "sftp download differs from admin upload"
run_host_sftp "$CORE_SSH" "$WORK/known_hosts_host" "$WORK/sftp_put_batch" >/dev/null 2>&1 || fail "host sftp put failed"
SFTP_READ="$(curl -fsS "$ADMIN_PUBLIC/api/file?path=sftp-put.txt")"
JSON="$SFTP_READ" python3 -c '
import json, os
d = json.loads(os.environ["JSON"])
assert d["content"] == "from sftp\n", d
' || fail "SFTP-uploaded file not readable via admin"
curl -fsS "$PREVIEW/sftp-put.txt?static" | grep -q 'from sftp' || fail "SFTP-uploaded file not served by gateway"
ok "SFTP and HTTP visibility across admin/core"

PREV="$(curl -fsS "$ADMIN_PUBLIC/api/preview?path=preview-page")"
PREVIEW_URL="$(JSON="$PREV" python3 -c 'import json,os; print(json.loads(os.environ["JSON"])["url"])')"
[ "$PREVIEW_URL" = "$PREVIEW/preview-page" ] || fail "preview URL unexpected: $PREVIEW_URL"
curl -fsS "$PREVIEW_URL" | grep -q 'Smoke preview' || fail "preview page content missing"
ok "preview URL and page"

curl -fsS "$ADMIN_PUBLIC/api/extensions" | python3 -c 'import json,sys; assert isinstance(json.load(sys.stdin), list)' \
    || fail "extensions proxy list failed"
for suffix in 'a%2fb' '%2e%2e' 'a%00b' 'a%5Cb'; do
    GW_STATUS="$(curl -sS -o "$WORK/gw.body" -w '%{http_code}' -H "Authorization: Bearer $TOKEN" "$PREVIEW/admin/extensions/item/$suffix")"
    AD_STATUS="$(curl -sS -o "$WORK/ad.body" -w '%{http_code}' "$ADMIN_PUBLIC/api/extensions/item/$suffix")"
    [ "$GW_STATUS" = "$AD_STATUS" ] || fail "escaped extension path $suffix status gateway=$GW_STATUS admin=$AD_STATUS"
    cmp -s "$WORK/gw.body" "$WORK/ad.body" || fail "escaped extension path $suffix body differs through proxy"
done
ok "extensions proxy and escaped paths"

docker stop -t 10 "$ADMIN_NAME" >/dev/null || fail "docker stop admin failed"
curl -fsS "http://127.0.0.1:$CORE_HTTP/" -o /dev/null || fail "core HTTP broken after admin stop"
curl -fsS "$PREVIEW/openapi.json" -o /dev/null || fail "gateway OpenAPI broken after admin stop"
printf 'ls\n' > "$WORK/sftp_ls_batch"
run_host_sftp "$CORE_SSH" "$WORK/known_hosts_host" "$WORK/sftp_ls_batch" >/dev/null || fail "SFTP broken after admin stop"
docker rm "$ADMIN_NAME" >/dev/null
ok "stopping admin does not break core/gateway/SFTP"

# Admin without core/gateway: process stays up, dependent API fails closed, static remains.
NOCORE_PORT="$(free_port)"
NOCORE_URL="http://127.0.0.1:$NOCORE_PORT"
docker run -d --name "$ADMIN_NOCORE" --network "$NET" \
    -e ADMIN_PORT=3001 -e ADMIN_PUBLIC_URL="$NOCORE_URL" -e PREVIEW_BASE_URL="$PREVIEW" \
    -e CORE_ADDR=127.0.0.1:1 -e GATEWAY_URL=http://127.0.0.1:1 -e ADMIN_TOKEN="$TOKEN" \
    -e SFTP_ADDR=127.0.0.1:1 -e SFTP_KEY_PATH=/run/secrets/admin_key \
    -e SFTP_KNOWN_HOSTS=/run/secrets/known_hosts -e SFTP_ROOT=/var/www/owo/uploads \
    -v "$WORK/admin_key_container:/run/secrets/admin_key:ro" -v "$WORK/known_hosts:/run/secrets/known_hosts:ro" \
    -p "127.0.0.1:$NOCORE_PORT:3001" "$ADMIN_IMAGE" >/dev/null
wait_http "$NOCORE_URL/api/health" || fail "admin without core did not serve health"
[ "$(docker inspect -f '{{.State.Running}}' "$ADMIN_NOCORE")" = "true" ] || fail "admin without core exited"
NOCORE_HEALTH="$(curl -fsS "$NOCORE_URL/api/health")"
HEALTH_BODY="$NOCORE_HEALTH" python3 -c '
import json, os
d = json.loads(os.environ["HEALTH_BODY"])
assert d["features"]["admin.panel"]["active"] is False, d
assert d["features"]["admin.extensions"]["active"] is False, d
' || fail "admin without core reported active features"
expect_status 503 "$NOCORE_URL/api/files"
expect_status 503 "$NOCORE_URL/api/extensions"
curl -fsS "$NOCORE_URL/" | grep -q 'id="root"' || fail "static UI unavailable without core"
docker stop -t 10 "$ADMIN_NOCORE" >/dev/null
docker rm "$ADMIN_NOCORE" >/dev/null
ok "admin without core fails closed but stays healthy"

# Admin without ADMIN_TOKEN: proxy routes fail closed.
NOTOKEN_PORT="$(free_port)"
NOTOKEN_URL="http://127.0.0.1:$NOTOKEN_PORT"
docker run -d --name "$ADMIN_NOTOKEN" --network "$NET" \
    -e ADMIN_PORT=3001 -e ADMIN_PUBLIC_URL="$NOTOKEN_URL" -e PREVIEW_BASE_URL="$PREVIEW" \
    -e CORE_ADDR="$CORE_NAME:9001" -e GATEWAY_URL="http://$CORE_NAME:8080" \
    -e SFTP_ADDR="$CORE_NAME:2222" -e SFTP_KEY_PATH=/run/secrets/admin_key \
    -e SFTP_KNOWN_HOSTS=/run/secrets/known_hosts -e SFTP_ROOT=/var/www/owo/uploads \
    -v "$WORK/admin_key_container:/run/secrets/admin_key:ro" -v "$WORK/known_hosts:/run/secrets/known_hosts:ro" \
    -p "127.0.0.1:$NOTOKEN_PORT:3001" "$ADMIN_IMAGE" >/dev/null
wait_admin_health "$NOTOKEN_URL" || fail "admin without token did not become ready"
expect_status 503 "$NOTOKEN_URL/api/extensions"
expect_status 503 "$NOTOKEN_URL/api/backup"
expect_status 503 -X POST -H "Origin: $NOTOKEN_URL" "$NOTOKEN_URL/api/cache/clear"
expect_status 200 "$NOTOKEN_URL/api/files?path="
docker stop -t 10 "$ADMIN_NOTOKEN" >/dev/null
docker rm "$ADMIN_NOTOKEN" >/dev/null
ok "proxy routes fail closed without ADMIN_TOKEN"

# Admin with unreachable gateway URL: health/static stay up, extensions proxy returns 502.
BADGW_PORT="$(free_port)"
BADGW_URL="http://127.0.0.1:$BADGW_PORT"
docker run -d --name "$ADMIN_BADGW" --network "$NET" \
    -e ADMIN_PORT=3001 -e ADMIN_PUBLIC_URL="$BADGW_URL" -e PREVIEW_BASE_URL="$PREVIEW" \
    -e CORE_ADDR="$CORE_NAME:9001" -e GATEWAY_URL=http://127.0.0.1:1 -e ADMIN_TOKEN="$TOKEN" \
    -e SFTP_ADDR="$CORE_NAME:2222" -e SFTP_KEY_PATH=/run/secrets/admin_key \
    -e SFTP_KNOWN_HOSTS=/run/secrets/known_hosts -e SFTP_ROOT=/var/www/owo/uploads \
    -v "$WORK/admin_key_container:/run/secrets/admin_key:ro" -v "$WORK/known_hosts:/run/secrets/known_hosts:ro" \
    -p "127.0.0.1:$BADGW_PORT:3001" "$ADMIN_IMAGE" >/dev/null
wait_admin_health "$BADGW_URL" || fail "admin with bad gateway did not become ready"
expect_status 502 "$BADGW_URL/api/extensions"
expect_status 200 "$BADGW_URL/api/health"
curl -fsS "$BADGW_URL/" | grep -q 'id="root"' || fail "static UI unavailable with bad gateway"
curl -fsS "$BADGW_URL/api/preview?path=preview-page" | grep -q '"url"' || fail "preview URL unavailable with bad gateway"
docker stop -t 10 "$ADMIN_BADGW" >/dev/null
docker rm "$ADMIN_BADGW" >/dev/null
ok "unreachable gateway keeps admin healthy and fails proxy closed"

# Core without gateway: admin.panel active, admin.extensions inactive.
docker run -d --name "$CORE_ONLY" --network "$NET" --entrypoint /app/core \
    -e OWO_ROOT=/var/www/owo -e PUBLIC_DIR=/var/www/owo/uploads \
    -e CORE_LISTEN_ADDR=0.0.0.0:9001 -e CACHE_CLEANUP_INTERVAL=1h -e ADMIN_TOKEN="$TOKEN" \
    -v "$WORK/coreonly/uploads:/var/www/owo/uploads" \
    -v "$WORK/coreonly/data:/var/www/owo/data" \
    -v "$WORK/coreonly/keys:/var/www/owo/keys" \
    -v "$WORK/coreonly/extensions:/var/www/owo/extensions" \
    -v "$WORK/coreonly/logs:/var/www/owo/logs" \
    -v "$WORK/coreonly/cache:/var/www/owo/cache" \
    -v "$WORK/coreonly/private:/var/www/owo/private" \
    "$IMAGE" >/dev/null
NOGW_PORT="$(free_port)"
NOGW_URL="http://127.0.0.1:$NOGW_PORT"
docker run -d --name "$ADMIN_NOGW" --network "$NET" \
    -e ADMIN_PORT=3001 -e ADMIN_PUBLIC_URL="$NOGW_URL" -e PREVIEW_BASE_URL="$PREVIEW" \
    -e CORE_ADDR="$CORE_ONLY:9001" -e GATEWAY_URL=http://127.0.0.1:1 -e ADMIN_TOKEN="$TOKEN" \
    -e SFTP_ADDR="$CORE_NAME:2222" -e SFTP_KEY_PATH=/run/secrets/admin_key \
    -e SFTP_KNOWN_HOSTS=/run/secrets/known_hosts -e SFTP_ROOT=/var/www/owo/uploads \
    -v "$WORK/admin_key_container:/run/secrets/admin_key:ro" -v "$WORK/known_hosts:/run/secrets/known_hosts:ro" \
    -p "127.0.0.1:$NOGW_PORT:3001" "$ADMIN_IMAGE" >/dev/null
wait_admin_health "$NOGW_URL" || {
    docker logs "$ADMIN_NOGW" >&2 || true
    docker logs "$CORE_ONLY" >&2 || true
    fail "admin with core-only did not report admin.panel active"
}
NOGW_HEALTH="$(curl -fsS "$NOGW_URL/api/health")"
HEALTH_BODY="$NOGW_HEALTH" python3 -c '
import json, os
d = json.loads(os.environ["HEALTH_BODY"])
assert d["features"]["admin.panel"]["active"] is True, d
ext = d["features"]["admin.extensions"]
assert ext["active"] is False, d
assert "gateway.extensions" in ext.get("reason", ""), d
' || fail "core-only feature states unexpected: $NOGW_HEALTH"
expect_status 503 "$NOGW_URL/api/extensions"
curl -fsS "$NOGW_URL/" | grep -q 'id="root"' || fail "static UI unavailable with core-only"
docker stop -t 10 "$ADMIN_NOGW" >/dev/null
docker rm "$ADMIN_NOGW" >/dev/null
docker stop -t 10 "$CORE_ONLY" >/dev/null
docker rm "$CORE_ONLY" >/dev/null
ok "core without gateway activates only admin.panel"

# Image hygiene checks.
if docker run --rm --entrypoint sh "$ADMIN_IMAGE" -c 'command -v node' >/dev/null 2>&1; then
    fail "admin image contains node runtime"
fi
UID_OUT="$(docker run --rm --entrypoint id "$ADMIN_IMAGE" -u 2>&1 || true)"
[ "$UID_OUT" = "10001" ] || fail "admin image uid = $UID_OUT, want 10001"
if docker run --rm "$ADMIN_IMAGE" >/dev/null 2>&1; then
    fail "admin image without required config unexpectedly exited zero"
fi
ok "admin image non-root UID, no node runtime, fail-fast config"

echo "admin smoke passed"
