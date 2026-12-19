#!/bin/sh
set -eu

mkdir -p /root/.ssh
chmod 700 /root/.ssh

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

sshd_pid=
server_pid=

start_sshd() {
    echo "Starting SSH daemon..." >&2
    /usr/sbin/sshd -D &
    sshd_pid=$!
}

start_server() {
    echo "Starting application..." >&2
    /app/server &
    server_pid=$!
}

stop() {
    echo "Stopping processes..." >&2
    if [ -n "$sshd_pid" ]; then
        kill -TERM "$sshd_pid" 2>/dev/null || true
    fi
    if [ -n "$server_pid" ]; then
        kill -TERM "$server_pid" 2>/dev/null || true
    fi

    waited=0
    while [ "$waited" -lt 9 ]; do
        sshd_alive=0
        server_alive=0
        if [ -n "$sshd_pid" ] && kill -0 "$sshd_pid" 2>/dev/null; then
            sshd_alive=1
        fi
        if [ -n "$server_pid" ] && kill -0 "$server_pid" 2>/dev/null; then
            server_alive=1
        fi
        if [ "$sshd_alive" -eq 0 ] && [ "$server_alive" -eq 0 ]; then
            break
        fi
        sleep 1
        waited=$((waited + 1))
    done

    if [ -n "$sshd_pid" ]; then
        kill -KILL "$sshd_pid" 2>/dev/null || true
    fi
    if [ -n "$server_pid" ]; then
        kill -KILL "$server_pid" 2>/dev/null || true
    fi
    wait 2>/dev/null || true
    exit 0
}

trap stop TERM INT

start_sshd
start_server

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

    if [ -n "$server_pid" ] && ! kill -0 "$server_pid" 2>/dev/null; then
        echo "application exited (status $status), restarting in 1s..." >&2
        wait "$server_pid" 2>/dev/null || true
        sleep 1
        start_server
    fi
done
