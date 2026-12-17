#!/usr/bin/env bash
set -euo pipefail

if [[ "$(uname -s)" != Linux ]]; then
  echo "This coturn TURN E2E requires Docker on Linux." >&2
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
container_prefix="aerodesk-coturn-e2e-$$"
container_names=()
cleanup() {
  for container_name in "${container_names[@]}"; do
    docker_local rm -f "$container_name" >/dev/null 2>&1 || true
  done
  rm -rf "$test_dir"
}
show_sanitized_logs() {
  docker_local logs --tail 40 "$1" 2>&1 | python3 -c '
import re
import sys

for line in sys.stdin:
    print(re.sub(r"(?i)\b[a-f0-9]{32,}\b", "[redacted]", line.rstrip()))
'
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

unused_port() {
  python3 - <<'PY'
import socket

for _ in range(100):
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as tcp, \
         socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
        tcp.bind(("127.0.0.1", 0))
        port = tcp.getsockname()[1]
        try:
            udp.bind(("127.0.0.1", port))
        except OSError:
            continue
        print(port)
        break
else:
    raise SystemExit("could not reserve a loopback TURN port")
PY
}

run_coturn_e2e() {
  local transport="$1"
  local turn_secret turn_port container_name config udp_listener block_direct_udp
  turn_secret=$(openssl rand -hex 32)
  turn_port=$(unused_port)
  container_name="$container_prefix-$transport"
  container_names+=("$container_name")
  config="$test_dir/turnserver-$transport.conf"
  udp_listener=
  block_direct_udp=0
  if [[ "$transport" == tcp ]]; then
    udp_listener=no-udp
    block_direct_udp=1
  fi
  cat > "$config" <<EOF
listening-port=$turn_port
listening-ip=127.0.0.1
relay-ip=127.0.0.1
realm=aerodesk.test
server-name=localhost
fingerprint
use-auth-secret
static-auth-secret=$turn_secret
$udp_listener
no-tls
no-dtls
no-tcp-relay
allow-loopback-peers
no-multicast-peers
min-port=49160
max-port=49200
pidfile=/tmp/aerodesk-turn.pid
log-file=stdout
simple-log
EOF
  # Rootless Docker maps container IDs independently of the host UID; the temp
  # directory remains private, while the mounted config is readable to coturn.
  chmod 644 "$config"

  # Host networking keeps both peers on loopback. UDP mode enables coturn's
  # UDP listener; TCP mode explicitly disables it. Neither listener is public.
  docker_local run --detach --name "$container_name" --network host \
    --user 0:0 \
    --read-only --tmpfs /tmp:size=8m,mode=1777 \
    --cap-drop ALL --cap-add NET_BIND_SERVICE --security-opt no-new-privileges:true \
    --mount "type=bind,src=$config,dst=/etc/coturn/aerodesk-test.conf,readonly" \
    --entrypoint /bin/sh "$image" -c \
    'exec turnserver -c /etc/coturn/aerodesk-test.conf' >/dev/null

  local ready=0
  for _ in $(seq 1 80); do
    if [[ "$(docker_local inspect --format '{{.State.Running}}' "$container_name" 2>/dev/null || true)" != true ]]; then
      echo "coturn $transport listener exited before readiness." >&2
      show_sanitized_logs "$container_name" >&2
      return 1
    fi
    if python3 - "$turn_port" <<'PY'
import socket
import sys

try:
    with socket.create_connection(("127.0.0.1", int(sys.argv[1])), timeout=0.25):
        pass
except OSError:
    raise SystemExit(1)
PY
    then
      ready=1
      break
    fi
    sleep 0.25
  done
  if [[ "$ready" != 1 ]]; then
    echo "coturn $transport listener did not become ready." >&2
    show_sanitized_logs "$container_name" >&2
    return 1
  fi

  cd "$root"
  E2E_TURN=1 \
  E2E_TURN_URL="turn:127.0.0.1:$turn_port?transport=$transport" \
  E2E_TURN_SECRET="$turn_secret" \
  E2E_BLOCK_DIRECT_UDP="$block_direct_udp" \
    node scripts/e2e.mjs
  docker_local rm -f "$container_name" >/dev/null
  container_names=()
}

run_coturn_e2e udp
run_coturn_e2e tcp
