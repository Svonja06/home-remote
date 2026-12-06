#!/usr/bin/env bash
# Install home-remote-agent as a systemd service (root, before login).
# Run as root on Laptop. Does not start until config.json has a real token.
set -euo pipefail

PREFIX="${PREFIX:-/usr/local}"
BIN_SRC="${1:-}"
if [[ -z "$BIN_SRC" ]]; then
  echo "usage: sudo $0 /path/to/home-remote-agent-linux-amd64" >&2
  exit 2
fi
if [[ "$(id -u)" -ne 0 ]]; then
  echo "run as root" >&2
  exit 1
fi

install -d -m 0755 /etc/home-remote-agent
install -m 0755 "$BIN_SRC" "$PREFIX/sbin/home-remote-agent"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
install -m 0644 "$SCRIPT_DIR/home-remote-agent.service" /etc/systemd/system/home-remote-agent.service

if [[ ! -f /etc/home-remote-agent/config.json ]]; then
  "$PREFIX/sbin/home-remote-agent" --write-example-config /etc/home-remote-agent/config.json
  chmod 600 /etc/home-remote-agent/config.json
  echo "Wrote /etc/home-remote-agent/config.json — edit the token (and hmacSecret) before starting."
fi

# firewalld (Laptop): allow the agent port on the default zone
if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
  firewall-cmd --permanent --add-port=9843/tcp
  firewall-cmd --reload
  echo "firewalld: opened 9843/tcp"
else
  echo "firewalld not active; add an nft/iptables rule for 9843/tcp if needed:"
  echo "  nft add rule inet filter input tcp dport 9843 accept"
fi

systemctl daemon-reload
systemctl enable home-remote-agent.service
echo "Enabled home-remote-agent. Start after editing the token:"
echo "  sudo systemctl start home-remote-agent && sudo systemctl status home-remote-agent"
