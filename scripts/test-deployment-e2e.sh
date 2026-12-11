#!/usr/bin/env bash
set -euo pipefail

if [[ "$(uname -s)" != Linux ]]; then
  echo "The local deployment smoke test requires Docker on Linux." >&2
  exit 2
fi

for tool in docker openssl curl python3 node; do
  command -v "$tool" >/dev/null || {
    echo "Required command not found: $tool" >&2
    exit 2
  }
done

# Do not let the caller's deployment settings override this isolated loopback fixture.
while IFS= read -r variable; do
  case "$variable" in
    AERODESK_*) unset "$variable" ;;
  esac
done < <(compgen -e)

docker_local() {
  env -u DOCKER_HOST -u DOCKER_CONTEXT -u DOCKER_TLS \
    -u DOCKER_TLS_VERIFY -u DOCKER_CERT_PATH \
    docker --host=unix:///var/run/docker.sock "$@"
}

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
test_dir=$(mktemp -d)
project_name="aerodesk-deploy-e2e-$$"
compose() {
  docker_local compose --project-name "$project_name" \
    --env-file "$test_dir/.env" \
    -f "$root/deploy/docker-compose.yml" \
    -f "$test_dir/compose.override.yml" "$@"
}
cleanup() {
  compose down --volumes --remove-orphans --timeout 5 >/dev/null 2>&1 || true
  rm -rf "$test_dir"
}
show_logs() {
  compose logs --no-color --tail 40 2>&1 | python3 -c '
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
python3 - <<'PY'
import errno
import socket
from pathlib import Path

tcp_ports = (3000, 443, 3478)
udp_ports = (3478, *range(49160, 49201))
try:
    unprivileged_port_start = int(Path("/proc/sys/net/ipv4/ip_unprivileged_port_start").read_text())
except OSError:
    unprivileged_port_start = 1024
for protocol, ports in ((socket.SOCK_STREAM, tcp_ports), (socket.SOCK_DGRAM, udp_ports)):
    for port in ports:
        with socket.socket(socket.AF_INET, protocol) as sock:
            try:
                sock.bind(("127.0.0.1", port))
            except OSError as error:
                # Hosted runners cannot bind-check privileged ports as the job user.
                # Docker starts the host-network Caddy container with the capability
                # needed for 443, so let Compose report any actual port conflict.
                if (
                    protocol == socket.SOCK_STREAM
                    and port < unprivileged_port_start
                    and error.errno == errno.EACCES
                ):
                    print(f"Skipping unprivileged bind preflight for TCP {port}; Compose will verify it.")
                    continue
                raise SystemExit(f"Local deployment test needs 127.0.0.1:{port} free: {error}")
PY

host_key=$(openssl rand -hex 32)
turn_secret=$(openssl rand -hex 32)
cat > "$test_dir/.env" <<EOF
AERODESK_DOMAIN=localhost
AERODESK_PUBLIC_IP=127.0.0.1
AERODESK_TURN_RELAY_IP=127.0.0.1
AERODESK_TURN_LISTEN_IP=127.0.0.1
AERODESK_HOST_KEY=$host_key
AERODESK_TURN_SECRET=$turn_secret
EOF
chmod 600 "$test_dir/.env"
cat > "$test_dir/Caddyfile" <<'CADDYFILE'
{
	auto_https disable_redirects
}

https://localhost {
	bind 127.0.0.1
	tls internal
	reverse_proxy 127.0.0.1:3000
	header {
		Strict-Transport-Security "max-age=31536000"
		X-Content-Type-Options "nosniff"
		Referrer-Policy "no-referrer"
		-Server
	}
}
CADDYFILE
cat > "$test_dir/compose.override.yml" <<EOF
services:
  caddy:
    volumes:
      - type: bind
        source: $test_dir/Caddyfile
        target: /etc/caddy/Caddyfile
        read_only: true
  turn:
    environment:
      AERODESK_TURN_LISTEN_IP: 127.0.0.1
EOF

if ! compose config --quiet; then
  echo "Local deployment Compose configuration is invalid." >&2
  exit 1
fi
if ! compose up --detach --build >"$test_dir/compose-up.log" 2>&1; then
  echo "Local deployment containers failed to start." >&2
  python3 - "$test_dir/compose-up.log" <<'PY'
import re
import sys

for line in open(sys.argv[1], encoding="utf-8"):
    print(re.sub(r"(?i)\b[a-f0-9]{32,}\b", "[redacted]", line.rstrip()))
PY
  show_logs >&2
  exit 1
fi

ready=0
for _ in $(seq 1 120); do
  if curl --insecure --silent --show-error --fail --max-time 2 \
    https://localhost/healthz >"$test_dir/healthz" 2>/dev/null && \
    [[ "$(cat "$test_dir/healthz")" == ok ]]; then
    ready=1
    break
  fi
  sleep 0.25
done
if [[ "$ready" != 1 ]]; then
  echo "Local deployment HTTPS health endpoint did not become ready." >&2
  show_logs >&2
  exit 1
fi

if ! compose exec -T caddy cat /data/caddy/pki/authorities/local/root.crt >"$test_dir/caddy-root.crt"; then
  echo "Could not read Caddy's temporary local CA certificate." >&2
  show_logs >&2
  exit 1
fi
chmod 644 "$test_dir/caddy-root.crt"
if ! health=$(curl --silent --show-error --fail --max-time 5 \
  --cacert "$test_dir/caddy-root.crt" https://localhost/healthz) || [[ "$health" != ok ]]; then
  echo "HTTPS health request did not validate against Caddy's local CA." >&2
  show_logs >&2
  exit 1
fi
if ! curl --silent --show-error --fail --max-time 5 \
  --cacert "$test_dir/caddy-root.crt" https://localhost/ -o /dev/null; then
  echo "Caddy did not serve the AeroDesk viewer over verified HTTPS." >&2
  show_logs >&2
  exit 1
fi
echo "Caddy HTTPS certificate, health endpoint, and viewer passed."

if ! openssl s_client -connect 127.0.0.1:443 -servername localhost \
  -verify_hostname localhost -CAfile "$test_dir/caddy-root.crt" \
  -verify_return_error -showcerts </dev/null 2>/dev/null |
  awk '/-----BEGIN CERTIFICATE-----/ { certificate=1 } certificate { print } /-----END CERTIFICATE-----/ { exit }' \
    >"$test_dir/caddy-leaf.crt"; then
  echo "Could not retrieve the local Caddy leaf certificate." >&2
  exit 1
fi
tls_spki=$(openssl x509 -in "$test_dir/caddy-leaf.crt" -pubkey -noout |
  openssl pkey -pubin -outform der |
  openssl dgst -sha256 -binary | base64 -w0)

cd "$root"
if ! turn_credentials=$(AERODESK_HOST_KEY="$host_key" \
  AERODESK_TURN_SECRET="$turn_secret" \
  AERODESK_TEST_TLS_SPKI="$tls_spki" \
  node scripts/deployment-smoke.mjs); then
  echo "Browser WSS host registration or TURN credential issuance failed." >&2
  show_logs >&2
  exit 1
fi
IFS=$'\t' read -r turn_username turn_password <<< "$turn_credentials"
if [[ -z "$turn_username" || -z "$turn_password" ]]; then
  echo "Deployment smoke test did not return TURN credentials for the coturn check." >&2
  exit 1
fi
echo "Browser WSS host/viewer registration and TURN REST credential checks passed."

if ! allocation=$(compose exec -T turn /usr/bin/turnutils_uclient \
  -Y alloc -n 1 -u "$turn_username" -w "$turn_password" \
  -e 192.0.2.1 -r 3480 -p 3478 127.0.0.1 2>&1) || \
  ! printf '%s\n' "$allocation" | grep -q 'total_allocations=1'; then
  echo "Relay-issued TURN REST credentials were not accepted by coturn." >&2
  show_logs >&2
  exit 1
fi
echo "Coturn accepted the relay-issued TURN REST credential and created one allocation."
