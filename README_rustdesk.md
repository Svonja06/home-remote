# Self-hosted RustDesk (optional)

Self-hosted RustDesk OSS is the default remote-desktop path in the Home Remote app. MeshCentral is documented as an alternative in [docs/MESHCENTRAL.md](docs/MESHCENTRAL.md).

Do not run the install commands below until you have read them and filled in **your** addresses and keys.

## Architecture

```mermaid
flowchart LR
  phone["Phone: Home Remote + official RustDesk"]
  desktop["Desktop PC: RustDesk service + home-remote-agent"]
  laptop["Always-on host: hbbs/hbbr + optional agent"]
  phone -->|WoL magic packet| desktop
  phone -->|agent HTTP :9843| desktop
  phone -->|RustDesk ID / relay| laptop
  desktop -->|rendezvous 21116 / relay 21117| laptop
```

On the LAN, ID and relay can be the always-on host's LAN IP (example: `192.168.1.51`). Off-LAN, point the same settings at that host's Tailscale address or MagicDNS name (example: `100.64.0.3` or `host`) so one client config works in both places. Prefer a tailnet over opening 21115–21117 on your router.

## Ports

| Port | Role |
| --- | --- |
| 21115/tcp | hbbs NAT test |
| 21116/tcp+udp | hbbs ID / hole punching |
| 21117/tcp | hbbr relay |
| 21118/tcp, 21119/tcp | client listen — do not publish these without a reverse proxy |

## Server

Example Compose file: [server/rustdesk/docker-compose.yml](server/rustdesk/docker-compose.yml).

```bash
mkdir -p ~/rustdesk-server/data
# copy the compose file, then:
cd ~/rustdesk-server
docker compose up -d
sudo cat ~/rustdesk-server/data/id_ed25519.pub
# do not copy or commit id_ed25519 (private)
```

Every client must be configured with that **public** key. Use a strong, unique permanent password (password manager). It is equivalent to full control of the PC, including the login screen.

## Windows client (the PC you want to control)

Install the official signed RustDesk build, run it as a service, set a permanent password, and pin:

- ID / rendezvous server: your host's LAN IP or Tailscale address
- Relay server: the same (or leave empty)
- Key: contents of `id_ed25519.pub` (never a key from this repository — the examples use `YOUR_HBBS_PUBLIC_KEY`)

The Home Remote app can store the RustDesk ID and open `rustdesk://<id>`. It does not replace these network settings in the official RustDesk app.

Example deploy scripts under [deploy/](deploy/) expect you to replace `YOUR_HBBS_PUBLIC_KEY`, `YOUR_RUSTDESK_ID`, and any example IPs before running them.

## Linux client (optional)

Install the official client and, if you want unattended access, the `rustdesk.service`. Wayland login-screen capture is still messy:

- Official docs prefer X11 for the login greeter
- RustDesk 1.5.3+ can opt in to DRM/KMS capture (`allow-drm-capture` or `RUSTDESK_DRM_CAPTURE=Y`); a closed lid with the panel off can still yield a black session

## Wake-on-LAN

The phone (on the same LAN, or via a helper on an already-awake host) sends a magic packet to `255.255.255.255` and your subnet broadcast (example `192.168.1.255`), ports 9 and 7, using the target MAC (example `AA:BB:CC:DD:EE:FF`). Confirm wakeup with the custom agent `GET /status`.

See [docs/SURVEY.md](docs/SURVEY.md) for a WoL checklist and [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) for an end-to-end test.

## Security

- Pin `id_ed25519.pub` on every client; do not fall back to the public RustDesk rendezvous servers for machines you care about
- Never commit the private key, a real public key, or a permanent password
- Do not port-forward 21118/21119. Prefer Tailscale over opening 21115–21117 on the router
- Optional DHCP reservations keep the LAN fallback address stable
