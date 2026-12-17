#!/usr/bin/env bash
set -euo pipefail

if [[ "$(uname -s)" != Linux ]]; then
  echo "This coturn TURN/TLS E2E requires Docker on Linux." >&2
  exit 2
fi

for tool in docker openssl python3 node; do
  command -v "$tool" >/dev/null || {
    echo "Required command not found: $tool" >&2
    exit 2
  }
done

docker_local() {
  env -u DOCKER_HOST -u DOCKER_CONTEXT -u DOCKER_TLS \
    -u DOCKER_TLS_VERIFY -u DOCKER_CERT_PATH \
    docker --host=unix:///var/run/docker.sock "$@"
}

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
image=${AERODESK_COTURN_IMAGE:-coturn/coturn:4.19.2-r0@sha256:ccdbc51e6f072130b0fc9eebda21f8d026d0a25581746c52557e887818011a3f}
test_dir=$(mktemp -d)
container_name="aerodesk-coturn-tls-e2e-$$"
cleanup() {
  docker_local rm -f "$container_name" >/dev/null 2>&1 || true
  rm -rf "$test_dir"
}
show_sanitized_logs() {
  docker_local logs --tail 50 "$container_name" 2>&1 | python3 -c '
import re
import sys

for line in sys.stdin:
    print(re.sub(r"(?i)\b[a-f0-9]{32,}\b", "[redacted]", line.rstrip()))
'
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

chmod 755 "$test_dir"
turn_secret=$(openssl rand -hex 32)
cat > "$test_dir/start-coturn.sh" <<'CONTAINER_SCRIPT'
#!/bin/sh
set -eu
umask 077
turn_ip=127.0.0.1
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
  -keyout /tmp/privkey.pem -out /tmp/fullchain.pem \
  -subj '/CN=turn-test' \
  -addext 'subjectAltName=DNS:turn-test,IP:127.0.0.1' >/dev/null 2>&1
cat > /tmp/turnserver.conf <<EOF
listening-port=3478
listening-ip=$turn_ip
relay-ip=$turn_ip
realm=aerodesk.test
server-name=turn-test
fingerprint
use-auth-secret
static-auth-secret=$AERODESK_TURN_SECRET
tls-listening-port=443
cert=/tmp/fullchain.pem
pkey=/tmp/privkey.pem
no-udp
no-tcp
no-tcp-relay
allow-loopback-peers
no-multicast-peers
min-port=49160
max-port=49200
pidfile=/tmp/aerodesk-turn.pid
log-file=stdout
simple-log
EOF
exec turnserver -c /tmp/turnserver.conf
CONTAINER_SCRIPT
chmod 755 "$test_dir/start-coturn.sh"

# Host networking lets the test browser and Go peer use loopback. Coturn binds
# both its listener and relay addresses to 127.0.0.1, never a public interface.
docker_local run --detach --name "$container_name" --network host --user 0:0 \
  --read-only --tmpfs /tmp:size=8m,mode=1777 \
  --cap-drop ALL --cap-add NET_BIND_SERVICE \
  --security-opt no-new-privileges:true \
  --mount "type=bind,src=$test_dir/start-coturn.sh,dst=/tmp/start-coturn.sh,readonly" \
  -e "AERODESK_TURN_SECRET=$turn_secret" \
  --entrypoint /bin/sh "$image" /tmp/start-coturn.sh >/dev/null

ready=0
for _ in $(seq 1 80); do
  if [[ "$(docker_local inspect --format '{{.State.Running}}' "$container_name" 2>/dev/null || true)" != true ]]; then
    echo "coturn TURN/TLS exited before readiness." >&2
    show_sanitized_logs >&2
    exit 1
  fi
  if docker_local exec "$container_name" test -s /tmp/fullchain.pem && \
    timeout 1 bash -c '</dev/tcp/127.0.0.1/443' 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.25
done
if [[ "$ready" != 1 ]]; then
  echo "coturn TURN/TLS listener did not become ready." >&2
  show_sanitized_logs >&2
  exit 1
fi

docker_local exec "$container_name" cat /tmp/fullchain.pem > "$test_dir/fullchain.pem"
chmod 644 "$test_dir/fullchain.pem"
if ! tls_output=$(timeout 5 openssl s_client -connect 127.0.0.1:443 \
  -servername turn-test -verify_ip 127.0.0.1 \
  -CAfile "$test_dir/fullchain.pem" -verify_return_error -brief </dev/null 2>&1); then
  echo "TURN/TLS certificate verification failed." >&2
  printf '%s\n' "$tls_output" >&2
  show_sanitized_logs >&2
  exit 1
fi
if ! printf '%s\n' "$tls_output" | grep -q '^Verification: OK$'; then
  echo "TURN/TLS certificate verification did not report success." >&2
  printf '%s\n' "$tls_output" >&2
  exit 1
fi
echo "TURN/TLS TCP 443 certificate and IP SAN verification passed."

turn_tls_spki=$(openssl x509 -in "$test_dir/fullchain.pem" -pubkey -noout |
  openssl pkey -pubin -outform der |
  openssl dgst -sha256 -binary | base64 -w0)
cd "$root"
SSL_CERT_FILE="$test_dir/fullchain.pem" \
E2E_TURN=1 \
E2E_TURN_URL="turns:127.0.0.1:443?transport=tcp" \
E2E_TURN_SECRET="$turn_secret" \
E2E_BLOCK_DIRECT_UDP=1 \
E2E_TURN_TLS_SPKI="$turn_tls_spki" \
  node scripts/e2e.mjs || {
    show_sanitized_logs >&2
    exit 1
  }
