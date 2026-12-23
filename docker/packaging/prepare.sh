#!/usr/bin/env bash
# Run once as root on the Docker host. No service is started.
set -euo pipefail
cd -- "$(dirname -- "$0")"
if [[ $(id -u) != 0 ]]; then echo "Run: sudo bash prepare.sh <host IPv4> [optional DNS name]" >&2; exit 1; fi
ip=${1:-127.0.0.1}
dns=${2:-}
if [[ $# -gt 2 || ! "$ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]]; then
  echo "Specify the actual host IPv4 address, e.g. 192.0.2.10" >&2; exit 1
fi
IFS=. read -r a b c d <<< "$ip"
for octet in "$a" "$b" "$c" "$d"; do
  if (( 10#$octet > 255 )); then echo "Invalid IPv4" >&2; exit 1; fi
done
if [[ "$ip" == 0.0.0.0 ]]; then echo "Use a specific local IP, not 0.0.0.0" >&2; exit 1; fi
if [[ -n "$dns" && ! "$dns" =~ ^[A-Za-z0-9][A-Za-z0-9.-]{0,251}[A-Za-z0-9]$ ]]; then
  echo "Invalid DNS name" >&2; exit 1
fi
command -v openssl >/dev/null || { echo "Install openssl on the host first" >&2; exit 1; }
umask 077
for p in config config/tls config/ca data .env config/config.json config/tls/ncm.crt config/tls/ncm.key; do
  if [[ -L "$p" ]]; then echo "Refusing symlink: $p" >&2; exit 1; fi
done
install -d -o root -g 10001 -m 0750 config config/tls config/ca
install -d -o 10001 -g 10001 -m 0700 data
if [[ ! -e config/config.json ]]; then
  install -o root -g 10001 -m 0640 config.example.json config/config.json
fi
if [[ ! -e config/tls/ncm.crt && ! -e config/tls/ncm.key ]]; then
  san="IP:127.0.0.1,DNS:localhost"
  [[ "$ip" == 127.0.0.1 ]] || san+=",IP:$ip"
  [[ -z "$dns" ]] || san+=",DNS:$dns"
  stage=$(mktemp -d config/tls/.new-XXXXXX)
  trap 'rm -rf -- "$stage"' EXIT
  openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 365 \
    -subj "/CN=NCM" -addext "subjectAltName=$san" \
    -addext "basicConstraints=critical,CA:FALSE" \
    -addext "extendedKeyUsage=serverAuth" \
    -keyout "$stage/ncm.key" -out "$stage/ncm.crt"
  install -o root -g 10001 -m 0640 "$stage/ncm.key" config/tls/ncm.key
  install -o root -g 10001 -m 0640 "$stage/ncm.crt" config/tls/ncm.crt
elif [[ ! -f config/tls/ncm.crt || ! -f config/tls/ncm.key ]]; then
  echo "Only one TLS file exists; restore its matching pair. No files overwritten." >&2; exit 1
fi
if [[ ! -e .env ]]; then
  printf 'NCM_BIND_IP=%s\nNCM_PORT=8080\n' "$ip" > .env
  chmod 0644 .env
fi
echo "Config, profiles and TLS directories ready. Existing files retained."
openssl x509 -in config/tls/ncm.crt -noout -fingerprint -sha256 -ext subjectAltName
echo "Review .env and config/config.json; no Docker container has been started."
