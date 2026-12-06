#!/usr/bin/env bash
# One-time root step for Laptop: open firewalld for the RustDesk server + Home Remote agent.
# Run: sudo bash ~/home-remote/laptop-root-setup.sh     (a copy lives at ~/home-remote/ on the laptop)
set -euo pipefail
[ "$(id -u)" -eq 0 ] || { echo "run with sudo"; exit 1; }
for p in 21115/tcp 21116/tcp 21116/udp 21117/tcp 9843/tcp; do
  firewall-cmd --permanent --zone=public --add-port=$p
done
firewall-cmd --permanent --zone=trusted --add-interface=tailscale0 || true
firewall-cmd --reload
firewall-cmd --zone=public --list-ports
firewall-cmd --zone=trusted --list-interfaces
