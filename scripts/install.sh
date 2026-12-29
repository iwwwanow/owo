#!/bin/sh
set -eu

OWO_DIR="./owo"
SSH_KEYS_DIR="$OWO_DIR/ssh_keys"
AUTH_KEYS="$OWO_DIR/authorized_keys"
HOST_KEY="$SSH_KEYS_DIR/ssh_host_rsa_key"
COMPOSE_FILE="./docker-compose.yml"
IMAGE_REPO="${OWO_IMAGE:-ghcr.io/iwwwanow/owo}"
VERSION="${OWO_VERSION:-latest}"
MODE="install"
EXPLICIT_KEY=0

usage() {
    cat <<'EOF'
Usage: install.sh [update] [--version TAG] [SSH_PUBLIC_KEY | KEY_FILE ...]

Installs or updates owo in the current directory using Docker Compose.
Creates ./owo/{uploads,data,keys,extensions,logs,cache,private,authorized_keys,ssh_keys}
and ./docker-compose.yml, pulls the image and starts the service. Running it again
updates the container without touching uploads, keys or host keys.

Options:
  update                  Update an existing installation (same as a rerun)
  --version TAG, -v TAG   Image tag (default: latest, or OWO_VERSION)
  -h, --help              Show this help

Environment:
  OWO_VERSION             Image tag (overridden by --version)
  OWO_IMAGE               Image repository (default: ghcr.io/iwwwanow/owo)
  OWO_SKIP_PULL=1         Skip docker compose pull (use a local image)
  HTTP_HOST_PORT          Host HTTP port (default: 8080)
  SSH_HOST_PORT           Host SSH port (default: 2222)
  SSH_PORT                Container SSH port (default: 22)

SSH public keys are taken from:
  1. positional arguments (key strings or paths to public key files)
  2. SSH_PUBLIC_KEY (key string, one or more lines) or SSH_PUBLIC_KEY_FILE
  3. an existing ./owo/authorized_keys (kept as is)
  4. /root/.ssh/authorized_keys of the host, otherwise ~/.ssh/*.pub
  5. /dev/tty prompt when available
EOF
}

die() {
    printf 'Error: %s\n' "$*" >&2
    exit 1
}

info() {
    printf '==> %s\n' "$*"
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        update)
            MODE="update"
            ;;
        --version)
            [ "$#" -ge 2 ] || die "missing value for --version"
            VERSION="$2"
            shift
            ;;
        --version=*)
            VERSION="${1#--version=}"
            ;;
        -v)
            [ "$#" -ge 2 ] || die "missing value for -v"
            VERSION="$2"
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        --)
            shift
            break
            ;;
        -*)
            die "unknown option: $1 (see --help)"
            ;;
        *)
            break
            ;;
    esac
    shift
done

[ -n "$VERSION" ] || VERSION="latest"
case "$VERSION" in
    *[!A-Za-z0-9._-]*) die "invalid image version: $VERSION" ;;
esac
case "$IMAGE_REPO" in
    ''|*[!A-Za-z0-9._/:-]*) die "invalid image repository: $IMAGE_REPO" ;;
esac

if [ "$#" -gt 0 ] || [ -n "${SSH_PUBLIC_KEY:-}" ] || [ -n "${SSH_PUBLIC_KEY_FILE:-}" ]; then
    EXPLICIT_KEY=1
fi

command -v docker >/dev/null 2>&1 || die "docker is required"
docker compose version >/dev/null 2>&1 || die "docker compose plugin is required"
command -v ssh-keygen >/dev/null 2>&1 || die "ssh-keygen is required"

# Accept host keys copied from authorized_keys with options as well.
normalize_key() {
    printf '%s\n' "$1" | tr -d '\r' | awk '
        /^[[:space:]]*$/ || /^[[:space:]]*#/ { exit 1 }
        {
            for (i = 1; i <= NF; i++) {
                if ($i ~ /^(ssh|ecdsa|sk-ssh|sk-ecdsa)-/ && i + 1 <= NF) {
                    line = $i " " $(i + 1)
                    for (j = i + 2; j <= NF; j++) {
                        line = line " " $j
                    }
                    print line
                    exit 0
                }
            }
            exit 1
        }'
}

key_exists() {
    [ -f "$AUTH_KEYS" ] || return 1
    awk -v id="$1" '
        /^[[:space:]]*$/ || /^[[:space:]]*#/ { next }
        {
            for (i = 1; i <= NF; i++) {
                if ($i ~ /^(ssh|ecdsa|sk-ssh|sk-ecdsa)-/ && i + 1 <= NF) {
                    if ($i " " $(i + 1) == id) {
                        found = 1
                        exit 0
                    }
                }
            }
        }
        END { exit(found ? 0 : 1) }
    ' "$AUTH_KEYS"
}

valid_key_count() {
    if [ ! -f "$AUTH_KEYS" ]; then
        printf '0\n'
        return 0
    fi
    awk '
        /^[[:space:]]*$/ || /^[[:space:]]*#/ { next }
        {
            for (i = 1; i <= NF; i++) {
                if ($i ~ /^(ssh|ecdsa|sk-ssh|sk-ecdsa)-/ && i + 1 <= NF) {
                    count++
                    next
                }
            }
        }
        END { print count + 0 }
    ' "$AUTH_KEYS"
}

add_key() {
    norm="$(normalize_key "$1")" || return 1
    id="$(printf '%s\n' "$norm" | awk '{ print $1 " " $2 }')"
    if key_exists "$id"; then
        return 0
    fi
    printf '%s\n' "$norm" >> "$AUTH_KEYS"
    chmod 600 "$AUTH_KEYS"
    return 0
}

add_multiline_strict() {
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in
            ''|'#'*) continue ;;
        esac
        add_key "$line" || die "invalid SSH public key: $line"
    done <<EOF_KEYS
$1
EOF_KEYS
}

add_file_strict() {
    file="$1"
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in
            ''|'#'*) continue ;;
        esac
        add_key "$line" || die "invalid SSH public key in $file: $line"
    done < "$file"
}

add_file_lenient() {
    file="$1"
    if [ ! -f "$file" ] || [ ! -r "$file" ]; then
        return 0
    fi
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in
            ''|'#'*) continue ;;
        esac
        add_key "$line" >/dev/null 2>&1 || true
    done < "$file"
}

prompt_key_tty() {
    ( : </dev/tty ) 2>/dev/null || return 0
    printf 'SSH public key to allow (leave empty to skip): ' >/dev/tty 2>/dev/null || return 0
    line=""
    IFS= read -r line < /dev/tty 2>/dev/null || true
    case "$line" in
        ''|'#'*) return 0 ;;
    esac
    add_key "$line" >/dev/null 2>&1 || printf 'Warning: invalid SSH public key ignored\n' >&2
}

if [ -f "$COMPOSE_FILE" ] && ! head -n 1 "$COMPOSE_FILE" | grep -qF '# Managed by owo installer'; then
    die "$COMPOSE_FILE exists and is not managed by owo installer; run in a clean directory"
fi

mkdir -p "$OWO_DIR/uploads" "$OWO_DIR/cache" "$OWO_DIR/data" "$OWO_DIR/keys" "$OWO_DIR/extensions" "$OWO_DIR/logs" "$OWO_DIR/private" "$SSH_KEYS_DIR"
chmod 700 "$SSH_KEYS_DIR" "$OWO_DIR/keys" "$OWO_DIR/private"

if [ -f "$AUTH_KEYS" ] && { [ ! -r "$AUTH_KEYS" ] || [ ! -w "$AUTH_KEYS" ]; }; then
    die "$AUTH_KEYS is not readable/writable by the current user; run with sudo or fix its ownership"
fi
if [ ! -f "$AUTH_KEYS" ]; then
    : > "$AUTH_KEYS"
fi
chmod 600 "$AUTH_KEYS"

if [ "$EXPLICIT_KEY" -eq 1 ]; then
    if [ -n "${SSH_PUBLIC_KEY:-}" ]; then
        add_multiline_strict "$SSH_PUBLIC_KEY"
    fi
    if [ -n "${SSH_PUBLIC_KEY_FILE:-}" ]; then
        [ -f "$SSH_PUBLIC_KEY_FILE" ] || die "SSH_PUBLIC_KEY_FILE not found: $SSH_PUBLIC_KEY_FILE"
        add_file_strict "$SSH_PUBLIC_KEY_FILE"
    fi
    for arg in "$@"; do
        if [ -f "$arg" ]; then
            add_file_strict "$arg"
        else
            add_multiline_strict "$arg"
        fi
    done
elif [ "$(valid_key_count)" -gt 0 ]; then
    info "Using existing SSH keys from $AUTH_KEYS"
else
    add_file_lenient /root/.ssh/authorized_keys
    if [ "$(valid_key_count)" -eq 0 ]; then
        for pub in "$HOME/.ssh/id_ed25519.pub" "$HOME/.ssh/id_rsa.pub" "$HOME/.ssh/id_ecdsa.pub" "$HOME/.ssh"/*.pub; do
            [ -f "$pub" ] || continue
            add_file_lenient "$pub"
        done
    fi
    if [ "$(valid_key_count)" -eq 0 ]; then
        prompt_key_tty
    fi
fi

[ "$(valid_key_count)" -gt 0 ] || die "no SSH public key found; pass a key, set SSH_PUBLIC_KEY, or add ~/.ssh/*.pub"

if [ ! -f "$HOST_KEY" ]; then
    info "Generating RSA host key in $SSH_KEYS_DIR"
    ssh-keygen -q -t rsa -b 4096 -N "" -f "$HOST_KEY"
fi
if [ ! -f "$HOST_KEY.pub" ]; then
    tmp_pub="$HOST_KEY.pub.tmp.$$"
    if ! ssh-keygen -y -f "$HOST_KEY" > "$tmp_pub"; then
        rm -f "$tmp_pub"
        die "failed to derive public key from $HOST_KEY"
    fi
    mv "$tmp_pub" "$HOST_KEY.pub"
fi
chmod 600 "$HOST_KEY"
chmod 644 "$HOST_KEY.pub"

tmp_compose="$COMPOSE_FILE.tmp.$$"
cat > "$tmp_compose" <<EOF
# Managed by owo installer
services:
  owo:
    image: $IMAGE_REPO:$VERSION
    restart: unless-stopped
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
      - "\${HTTP_HOST_PORT:-8080}:8080"
      - "\${SSH_HOST_PORT:-2222}:\${SSH_PORT:-22}"
    environment:
      - PORT=8080
      - TZ=Europe/Moscow
      - OWO_ROOT=/var/www/owo
      - WORKER_DB_PATH=/var/www/owo/data/worker.db
      - SSH_PORT=\${SSH_PORT:-22}
EOF
mv "$tmp_compose" "$COMPOSE_FILE"

if [ "$MODE" = "update" ]; then
    info "Updating owo in $(pwd)"
else
    info "Installing owo in $(pwd)"
fi
if [ "${OWO_SKIP_PULL:-0}" = "1" ]; then
    info "Skipping image pull (OWO_SKIP_PULL=1)"
else
    docker compose -f "$COMPOSE_FILE" pull || die "failed to pull $IMAGE_REPO:$VERSION"
fi
docker compose -f "$COMPOSE_FILE" up -d || die "failed to start owo"

info "owo is running (image $IMAGE_REPO:$VERSION)"
info "HTTP: http://localhost:${HTTP_HOST_PORT:-8080}/"
info "SSH/SFTP: localhost:${SSH_HOST_PORT:-2222} (user root)"
