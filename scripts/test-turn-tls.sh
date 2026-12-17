#!/usr/bin/env bash
set -euo pipefail

if [[ "$(uname -s)" != Linux ]]; then
  echo "This local coturn test requires Docker on Linux." >&2
  exit 2
fi

for tool in docker openssl timeout grep python3; do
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

image=${AERODESK_COTURN_IMAGE:-coturn/coturn:4.19.2-r0@sha256:ccdbc51e6f072130b0fc9eebda21f8d026d0a25581746c52557e887818011a3f}
tls_port=${AERODESK_TEST_TURN_TLS_PORT:-5349}

test_dir=$(mktemp -d)
container_name="aerodesk-turn-tls-test-$$"
network_name="aerodesk-turn-tls-test-$$"
cleanup() {
  docker_local stop "$container_name" >/dev/null 2>&1 || true
  docker_local rm "$container_name" >/dev/null 2>&1 || true
  docker_local network rm "$network_name" >/dev/null 2>&1 || true
  python3 -c 'import shutil,sys; shutil.rmtree(sys.argv[1], ignore_errors=True)' "$test_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

chmod 755 "$test_dir"
turn_secret=$(openssl rand -hex 32)
install -m 755 deploy/turn-entrypoint.sh "$test_dir/turn-entrypoint.sh"
cat > "$test_dir/start-coturn.sh" <<'CONTAINER_SCRIPT'
#!/bin/sh
set -eu
umask 077
mkdir -p /tmp/aerodesk-turn-tls-test
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
  -keyout /tmp/aerodesk-turn-tls-test/privkey.pem \
  -out /tmp/aerodesk-turn-tls-test/fullchain.pem \
  -subj '/CN=localhost' \
  -addext 'subjectAltName=DNS:localhost,DNS:turn-test,IP:127.0.0.1' >/dev/null 2>&1
exec /etc/coturn/turn-entrypoint.sh
CONTAINER_SCRIPT
chmod 755 "$test_dir/start-coturn.sh"

# Keep the separate test client off the public network while allowing it to reach coturn.
docker_local network create --internal "$network_name" >/dev/null
if [[ "$(docker_local network inspect --format '{{.Internal}}' "$network_name")" != true ]]; then
  echo "TURN test network is not isolated from external routing." >&2
  exit 1
fi
docker_local run --detach --name "$container_name" --network "$network_name" \
  --network-alias turn-test \
  --read-only --tmpfs /tmp:size=8m,mode=1777 \
  --cap-drop ALL --cap-add NET_BIND_SERVICE \
  --security-opt no-new-privileges:true \
  --mount "type=bind,src=$test_dir/turn-entrypoint.sh,dst=/etc/coturn/turn-entrypoint.sh,readonly" \
  --mount "type=bind,src=$test_dir/start-coturn.sh,dst=/etc/coturn/start-coturn.sh,readonly" \
  -e AERODESK_DOMAIN=turn-test \
  -e AERODESK_PUBLIC_IP=127.0.0.1 \
  -e AERODESK_TURN_RELAY_IP=127.0.0.1 \
  -e "AERODESK_TURN_SECRET=$turn_secret" \
  -e "AERODESK_TURN_TLS_PORT=$tls_port" \
  -e AERODESK_TURN_TLS_CERT=/tmp/aerodesk-turn-tls-test/fullchain.pem \
  -e AERODESK_TURN_TLS_KEY=/tmp/aerodesk-turn-tls-test/privkey.pem \
  --entrypoint /bin/sh "$image" /etc/coturn/start-coturn.sh >/dev/null

cert_ready=0
for attempt in {1..30}; do
  running=$(docker_local inspect --format '{{.State.Running}}' "$container_name" 2>/dev/null || true)
  if [[ "$running" != true ]]; then
    echo "coturn stopped before its TLS listener became ready." >&2
    exit 1
  fi
  if docker_local exec "$container_name" test -s /tmp/aerodesk-turn-tls-test/fullchain.pem; then
    cert_ready=1
    break
  fi
  sleep 0.25
done
if [[ "$cert_ready" != 1 ]]; then
  echo "coturn did not create its temporary TLS certificate." >&2
  docker_local logs "$container_name" >&2
  exit 1
fi

docker_local exec "$container_name" cat /tmp/aerodesk-turn-tls-test/fullchain.pem \
  > "$test_dir/fullchain.pem"
chmod 644 "$test_dir/fullchain.pem"
turn_client() {
  docker_local run --rm --network "$network_name" --read-only \
    --tmpfs /tmp:size=8m,mode=1777 \
    --mount "type=bind,src=$test_dir/fullchain.pem,dst=/tmp/fullchain.pem,readonly" \
    --entrypoint /usr/bin/timeout "$image" 15s /usr/bin/turnutils_uclient "$@"
}

verified=0
for attempt in {1..30}; do
  if tls_output=$(docker_local exec "$container_name" timeout 3s openssl s_client \
    -connect "127.0.0.1:$tls_port" \
    -servername localhost -verify_hostname localhost \
    -CAfile /tmp/aerodesk-turn-tls-test/fullchain.pem \
    -verify_return_error -brief </dev/null 2>&1); then
    if printf '%s\n' "$tls_output" | grep -q '^Verification: OK$'; then
      verified=1
      break
    fi
  fi
  sleep 0.25
done
if [[ "$verified" != 1 ]]; then
  echo "coturn TLS certificate verification failed." >&2
  printf '%s\n' "${tls_output:-no TLS response}" >&2
  exit 1
fi
echo "TLS listener and certificate verification passed."

if client_tls_output=$(docker_local run --rm --network "$network_name" --read-only \
  --tmpfs /tmp:size=8m,mode=1777 \
  --mount "type=bind,src=$test_dir/fullchain.pem,dst=/tmp/fullchain.pem,readonly" \
  --entrypoint /usr/bin/timeout "$image" 5s /usr/bin/openssl s_client \
  -connect "turn-test:$tls_port" -servername turn-test -verify_hostname turn-test \
  -CAfile /tmp/fullchain.pem -verify_return_error -brief </dev/null 2>&1) && \
  printf '%s\n' "$client_tls_output" | grep -q '^Verification: OK$'; then
  echo "Isolated client TLS and hostname verification passed."
else
  echo "Isolated client TLS certificate verification failed." >&2
  printf '%s\n' "${client_tls_output:-no TLS response}" >&2
  exit 1
fi

if allocation_output=$(turn_client -S -t -p "$tls_port" -Y alloc -n 1 \
  -W "$turn_secret" -E /tmp/fullchain.pem turn-test 2>&1); then
  allocation_status=0
else
  allocation_status=$?
fi
if [[ "$allocation_status" -ne 0 ]] || \
  ! printf '%s\n' "$allocation_output" | grep -q 'total_allocations=1'; then
  echo "TURN/TLS authenticated allocation failed (client exit $allocation_status)." >&2
  printf '%s\n' "$allocation_output" >&2
  exit 1
fi
echo "TURN/TLS REST authenticated allocation passed."

expired_credentials=$(python3 - "$turn_secret" <<'PY'
import base64
import hashlib
import hmac
import secrets
import sys
import time

secret = sys.argv[1].encode()
username = f"{int(time.time()) - 3600}:{secrets.token_hex(16)}"
password = base64.b64encode(hmac.new(secret, username.encode(), hashlib.sha1).digest()).decode()
print(username, password)
PY
)
read -r expired_username expired_password <<< "$expired_credentials"
if expired_output=$(docker_local run --rm --network "$network_name" --read-only \
  --tmpfs /tmp:size=8m,mode=1777 \
  --mount "type=bind,src=$test_dir/fullchain.pem,dst=/tmp/fullchain.pem,readonly" \
  --entrypoint /usr/bin/timeout "$image" 5s /usr/bin/turnutils_uclient \
  -S -t -p "$tls_port" -Y alloc -n 1 -u "$expired_username" -w "$expired_password" \
  -E /tmp/fullchain.pem turn-test 2>&1); then
  expired_status=0
else
  expired_status=$?
fi
expired_log=$(docker_local logs "$container_name" 2>&1)
if [[ "$expired_status" -eq 124 ]] || \
  ! printf '%s\n' "$expired_output" | grep -q 'client session connected' || \
  printf '%s\n' "$expired_output" | grep -q 'total_allocations=1' || \
  ! printf '%s\n' "$expired_log" | grep -Fq \
    "credentials of user <$expired_username> have expired (the time-limited username timestamp is in the past)"; then
  echo "coturn did not confirm rejection of the expired TURN REST credential." >&2
  printf '%s\n' "$expired_output" >&2
  printf '%s\n' "$expired_log" | grep -F "$expired_username" >&2 || true
  exit 1
fi
echo "TURN/TLS expired REST credential rejection passed."

peer_output=$(turn_client -S -t -p "$tls_port" -n 1 \
  -W "$turn_secret" -E /tmp/fullchain.pem \
  -e 192.0.2.1 -r 3480 turn-test 2>&1) || {
  echo "TURN/TLS permission setup for an IPv4 peer failed." >&2
  printf '%s\n' "$peer_output" >&2
  exit 1
}
if printf '%s\n' "$peer_output" | grep -q 'error 403'; then
  echo "coturn denied the IPv4 test peer." >&2
  printf '%s\n' "$peer_output" >&2
  exit 1
fi
echo "TURN/TLS IPv4 peer permission passed (RFC 5737 TEST-NET-1 address; no peer response expected)."
