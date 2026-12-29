#!/bin/sh
set -eu

SSHD_SOURCE_CONFIG="${SSHD_SOURCE_CONFIG:-/etc/ssh/sshd_config}"
SSHD_RUNTIME_CONFIG="${SSHD_RUNTIME_CONFIG:-/tmp/owo_sshd_config}"
PUBLIC_DIR="${PUBLIC_DIR:-/var/www/owo/uploads}"
OWO_ROOT="${OWO_ROOT:-/var/www/owo}"

mkdir -p /root/.ssh
chmod 700 /root/.ssh
mkdir -p "$OWO_ROOT/uploads" "$OWO_ROOT/data" "$OWO_ROOT/keys" "$OWO_ROOT/extensions" "$OWO_ROOT/logs" "$OWO_ROOT/cache" "$OWO_ROOT/private"
chmod 700 "$OWO_ROOT/keys" "$OWO_ROOT/private"

# TODO: erro if not exist
if [ -f /root/.ssh/authorized_keys ]; then
    chown root:root /root/.ssh/authorized_keys
    chmod 600 /root/.ssh/authorized_keys
fi

if ! ls /etc/ssh/ssh_host_*_key 2>/dev/null | grep -q .; then
    ssh-keygen -A
fi
chmod 600 /etc/ssh/ssh_host_*_key 2>/dev/null || true
chmod 644 /etc/ssh/ssh_host_*_key.pub 2>/dev/null || true

render_sshd_config() {
    awk -v public_dir="$PUBLIC_DIR" -v ssh_port="${SSH_PORT:-}" '
        BEGIN { force_seen = 0; port_seen = 0 }
        $1 == "Port" {
            if (ssh_port != "") {
                if (!port_seen) {
                    print "Port " ssh_port
                    port_seen = 1
                }
                next
            }
            print
            next
        }
        $1 == "ForceCommand" {
            if (!force_seen) {
                print "ForceCommand internal-sftp -d " public_dir
                force_seen = 1
            }
            next
        }
        { print }
        END {
            if (!force_seen) {
                print "ForceCommand internal-sftp -d " public_dir
            }
            if (ssh_port != "" && !port_seen) {
                print "Port " ssh_port
            }
        }
    ' "$SSHD_SOURCE_CONFIG" > "$SSHD_RUNTIME_CONFIG"
    chmod 600 "$SSHD_RUNTIME_CONFIG"
    /usr/sbin/sshd -t -f "$SSHD_RUNTIME_CONFIG"
}

sshd_pid=
core_pid=
renderer_pid=
gateway_pid=
worker_pid=

start_sshd() {
    render_sshd_config
    echo "Starting SSH daemon..." >&2
    /usr/sbin/sshd -D -f "$SSHD_RUNTIME_CONFIG" &
    sshd_pid=$!
}

start_core() {
    echo "Starting core..." >&2
    /app/core &
    core_pid=$!
}

start_renderer() {
    echo "Starting renderer..." >&2
    /app/renderer &
    renderer_pid=$!
}

start_gateway() {
    echo "Starting gateway..." >&2
    /app/gateway &
    gateway_pid=$!
}

start_worker() {
    echo "Starting worker..." >&2
    /app/worker &
    worker_pid=$!
}

stop() {
    echo "Stopping processes..." >&2
    for pid in "$sshd_pid" "$core_pid" "$renderer_pid" "$gateway_pid" "$worker_pid"; do
        if [ -n "$pid" ]; then
            kill -TERM "$pid" 2>/dev/null || true
        fi
    done

    waited=0
    while [ "$waited" -lt 9 ]; do
        any_alive=0
        for pid in "$sshd_pid" "$core_pid" "$renderer_pid" "$gateway_pid" "$worker_pid"; do
            if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
                any_alive=1
            fi
        done
        if [ "$any_alive" -eq 0 ]; then
            break
        fi
        sleep 1
        waited=$((waited + 1))
    done

    for pid in "$sshd_pid" "$core_pid" "$renderer_pid" "$gateway_pid" "$worker_pid"; do
        if [ -n "$pid" ]; then
            kill -KILL "$pid" 2>/dev/null || true
        fi
    done
    wait 2>/dev/null || true
    exit 0
}

trap stop TERM INT

start_sshd
start_core
start_renderer
start_gateway
start_worker

while :; do
    if wait -n; then
        status=0
    else
        status=$?
    fi

    if [ -n "$sshd_pid" ] && ! kill -0 "$sshd_pid" 2>/dev/null; then
        echo "sshd exited (status $status), restarting in 1s..." >&2
        wait "$sshd_pid" 2>/dev/null || true
        sleep 1
        start_sshd
    fi

    if [ -n "$core_pid" ] && ! kill -0 "$core_pid" 2>/dev/null; then
        echo "core exited (status $status), restarting in 1s..." >&2
        wait "$core_pid" 2>/dev/null || true
        sleep 1
        start_core
    fi

    if [ -n "$renderer_pid" ] && ! kill -0 "$renderer_pid" 2>/dev/null; then
        echo "renderer exited (status $status), restarting in 1s..." >&2
        wait "$renderer_pid" 2>/dev/null || true
        sleep 1
        start_renderer
    fi

    if [ -n "$gateway_pid" ] && ! kill -0 "$gateway_pid" 2>/dev/null; then
        echo "gateway exited (status $status), restarting in 1s..." >&2
        wait "$gateway_pid" 2>/dev/null || true
        sleep 1
        start_gateway
    fi

    if [ -n "$worker_pid" ] && ! kill -0 "$worker_pid" 2>/dev/null; then
        echo "worker exited (status $status), restarting in 1s..." >&2
        wait "$worker_pid" 2>/dev/null || true
        sleep 1
        start_worker
    fi
done
