#!/bin/sh
set -eu

: "${AERODESK_TURN_SECRET:?Missing TURN secret}"
: "${AERODESK_DOMAIN:?Missing domain}"
: "${AERODESK_PUBLIC_IP:?Missing public IPv4}"
: "${AERODESK_TURN_RELAY_IP:?Missing interface IPv4}"
: "${AERODESK_TURN_LISTEN_IP:=0.0.0.0}"
: "${AERODESK_TURN_TLS_PORT:=5349}"
case "$AERODESK_TURN_SECRET" in *[!a-fA-F0-9]*) echo 'TURN secret must be hex' >&2; exit 1;; esac
[ "${#AERODESK_TURN_SECRET}" -eq 64 ] || { echo 'TURN secret must contain 64 hex characters' >&2; exit 1; }
case "$AERODESK_DOMAIN" in *[!a-zA-Z0-9.-]*|'') echo 'Invalid domain' >&2; exit 1;; esac
case "$AERODESK_PUBLIC_IP" in *[!0-9.]*|'') echo 'Invalid public IPv4' >&2; exit 1;; esac
case "$AERODESK_TURN_RELAY_IP" in *[!0-9.]*|'') echo 'Invalid interface IPv4' >&2; exit 1;; esac
case "$AERODESK_TURN_LISTEN_IP" in *[!0-9.]*|'') echo 'Invalid TURN listener IPv4' >&2; exit 1;; esac
case "$AERODESK_TURN_TLS_PORT" in *[!0-9]*|'') echo 'Invalid TURN TLS port' >&2; exit 1;; esac
[ "$AERODESK_TURN_TLS_PORT" -ge 1 ] && [ "$AERODESK_TURN_TLS_PORT" -le 65535 ] || { echo 'TURN TLS port out of range' >&2; exit 1; }
if [ "${AERODESK_TURN_TLS_CERT-}" != "" ] || [ "${AERODESK_TURN_TLS_KEY-}" != "" ]; then
  : "${AERODESK_TURN_TLS_CERT:?TURN TLS certificate is required when TLS is enabled}"
  : "${AERODESK_TURN_TLS_KEY:?TURN TLS private key is required when TLS is enabled}"
  [ -r "$AERODESK_TURN_TLS_CERT" ] || { echo 'TURN TLS certificate is not readable' >&2; exit 1; }
  [ -r "$AERODESK_TURN_TLS_KEY" ] || { echo 'TURN TLS private key is not readable' >&2; exit 1; }
fi

umask 077
cat > /tmp/aerodesk-turn.conf <<EOF
listening-port=3478
listening-ip=$AERODESK_TURN_LISTEN_IP
relay-ip=$AERODESK_TURN_RELAY_IP
external-ip=$AERODESK_PUBLIC_IP/$AERODESK_TURN_RELAY_IP
realm=$AERODESK_DOMAIN
server-name=$AERODESK_DOMAIN
fingerprint
use-auth-secret
static-auth-secret=$AERODESK_TURN_SECRET
min-port=49160
max-port=49200
# coturn 4.19 defaults: DTLS, CLI, RFC5780, legacy STUN mapping are OFF.
no-multicast-peers
no-tcp-relay
user-quota=12
total-quota=64
max-bps=3000000
bps-capacity=24000000
denied-peer-ip=0.0.0.0-0.255.255.255
denied-peer-ip=10.0.0.0-10.255.255.255
denied-peer-ip=100.64.0.0-100.127.255.255
denied-peer-ip=127.0.0.0-127.255.255.255
denied-peer-ip=169.254.0.0-169.254.255.255
denied-peer-ip=172.16.0.0-172.31.255.255
denied-peer-ip=192.168.0.0-192.168.255.255
denied-peer-ip=224.0.0.0-255.255.255.255
# In coturn 4.19.2, denied-peer-ip=:: also matches IPv4 peers. Keep the explicit
# IPv6 loopback, unique-local and link-local ranges below instead.
denied-peer-ip=::1
denied-peer-ip=fc00::-fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff
denied-peer-ip=fe80::-febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff
pidfile=/tmp/aerodesk-turn.pid
log-file=stdout
simple-log
EOF
if [ "${AERODESK_TURN_TLS_CERT-}" != "" ]; then
  {
    printf 'tls-listening-port=%s\n' "$AERODESK_TURN_TLS_PORT"
    printf 'cert=%s\n' "$AERODESK_TURN_TLS_CERT"
    printf 'pkey=%s\n' "$AERODESK_TURN_TLS_KEY"
  } >> /tmp/aerodesk-turn.conf
else
  printf 'no-tls\n' >> /tmp/aerodesk-turn.conf
fi
exec turnserver -c /tmp/aerodesk-turn.conf
