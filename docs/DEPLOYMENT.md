# Deployment guide

A generic order of operations for running Home Remote on your own LAN. Adjust names, addresses, and paths before you run anything.

## 1. Prepare the PC you want to wake

- BIOS/UEFI: disable ErP / deep sleep; enable Wake-on-LAN or Power On By PCI-E
- Windows: disable Fast Startup; enable "Wake on Magic Packet" (and shutdown wake for S5); set the Ethernet profile to Private or add firewall rules
- Install Tailscale (or another overlay) if you want off-LAN access without port forwarding
- Optional: a DHCP reservation for a stable LAN IP

## 2. Optional servers on an always-on host

- Docker Compose for RustDesk OSS: [server/rustdesk/docker-compose.yml](../server/rustdesk/docker-compose.yml)
- Open only the ports you need (typically 21115/tcp, 21116/tcp+udp, 21117/tcp). Do not publish 21118/21119 without a reverse proxy.
- Pin `id_ed25519.pub` on every client. Never commit `id_ed25519` (the private key) or paste a real public key into git.
- Optional MeshCentral: [docs/MESHCENTRAL.md](MESHCENTRAL.md)

A one-time firewall helper for a Linux host lives at [deploy/laptop-root-setup.sh](../deploy/laptop-root-setup.sh). Read it and edit ports before running with sudo.

## 3. Install the agent

See [agent/README.md](../agent/README.md). Put a long random token in `config.json` (mode 600) and keep that file out of git.

Example check (replace the IP and token):

```bash
curl -sS -H "Authorization: Bearer $TOKEN" http://192.168.1.50:9843/status
# no token → 401, wrong token → 401, correct token → 200 with hostname/os
```

Windows install scripts under [deploy/](../deploy/) are examples. They use placeholders such as `C:\Users\youruser\`, `YOUR_HBBS_PUBLIC_KEY`, `YOUR_RUSTDESK_ID`, and `192.168.1.51`. Edit them before use.

## 4. Phone

- Official RustDesk app from the Play Store, pointed at your self-hosted server if you have one
- Build and install the Home Remote APK ([app/README.md](../app/README.md))
- Add devices yourself (MAC, IP, agent URL, token, optional RustDesk ID). A fresh install has no preloaded devices.

## 5. End-to-end Wake-on-LAN test

1. `POST /sleep` (or shut down) via the agent
2. Wait until the machine no longer answers `/status`
3. Send a magic packet from the app, the widget, or a helper such as `wake-desktop`
4. `GET /status` should succeed once the PC is up

Sleep (S3) wake is usually enough for day-to-day use. Full-shutdown (S5) wake needs the BIOS settings above and a dedicated test.

## Security reminders

- Prefer Tailscale (or similar) over opening RustDesk or agent ports on the router
- Do not leave MeshCentral or RustDesk registered on the public internet with default settings
- Tokens, permanent passwords, and private keys stay in local config and a password manager, never in this repo
