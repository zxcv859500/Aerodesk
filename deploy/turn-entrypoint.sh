#!/bin/sh
set -eu

: "${AERODESK_TURN_SECRET:?Missing TURN secret}"
: "${AERODESK_DOMAIN:?Missing domain}"
: "${AERODESK_PUBLIC_IP:?Missing public IPv4}"
: "${AERODESK_TURN_RELAY_IP:?Missing interface IPv4}"
case "$AERODESK_TURN_SECRET" in *[!a-fA-F0-9]*) echo 'TURN secret must be hex' >&2; exit 1;; esac
[ "${#AERODESK_TURN_SECRET}" -eq 64 ] || { echo 'TURN secret must contain 64 hex characters' >&2; exit 1; }
case "$AERODESK_DOMAIN" in *[!a-zA-Z0-9.-]*|'') echo 'Invalid domain' >&2; exit 1;; esac
case "$AERODESK_PUBLIC_IP" in *[!0-9.]*|'') echo 'Invalid public IPv4' >&2; exit 1;; esac
case "$AERODESK_TURN_RELAY_IP" in *[!0-9.]*|'') echo 'Invalid interface IPv4' >&2; exit 1;; esac

umask 077
cat > /tmp/aerodesk-turn.conf <<EOF
listening-port=3478
listening-ip=0.0.0.0
relay-ip=$AERODESK_TURN_RELAY_IP
external-ip=$AERODESK_PUBLIC_IP/$AERODESK_TURN_RELAY_IP
realm=$AERODESK_DOMAIN
server-name=$AERODESK_DOMAIN
fingerprint
use-auth-secret
static-auth-secret=$AERODESK_TURN_SECRET
min-port=49160
max-port=49200
no-tls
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
denied-peer-ip=::
denied-peer-ip=::1
denied-peer-ip=fc00::-fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff
denied-peer-ip=fe80::-febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff
pidfile=/tmp/aerodesk-turn.pid
log-file=stdout
simple-log
EOF
exec turnserver -c /tmp/aerodesk-turn.conf
