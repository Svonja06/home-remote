# Home Remote

Wake, sleep, shut down, and remotely control home PCs from your phone — over your LAN or a Tailscale tailnet.

Home Remote is a **Flutter Android app** plus a small **Go agent** you run on each Windows or Linux PC. You can add as many devices as you want. A home-screen **wake widget** sends a Wake-on-LAN magic packet without opening the app.

This repository is a public, scrubbed release. A fresh install of the app starts with an **empty device list** — nothing is preloaded. You fill in your own MACs, IPs, and agent URLs.

## Features

- **Wake-on-LAN** from the app or a home-screen widget (UDP ports 9 and 7, limited and subnet broadcast)
- **Status** via the agent (`GET /status`) with a TCP fallback
- **Sleep, shutdown, reboot, hibernate** through the agent (or optional SSH)
- **RustDesk** as the default remote-desktop backend (deep-link into the official app)
- Optional **MeshCentral** backend (opens the web console)
- Secrets (agent token, RustDesk password, SSH password) stored in Android's `flutter_secure_storage`
- Optional Windows **power & health manager**: thermal guard, job leases, auto-sleep after idle, "AI mode" keep-list

## Architecture

```
[ Android phone ]
    |  WoL magic packet (LAN)
    |  HTTP to agent :9843  (LAN or Tailscale)
    |  rustdesk://  or  MeshCentral web URL
    v
[ Your PCs ]
    home-remote-agent  (Windows service or Linux systemd)
    optional: RustDesk client / MeshCentral agent

[ Optional always-on host ]
    RustDesk server (hbbs/hbbr) and/or MeshCentral (Docker)
    laptop CLI (laptop/rambo-ai) to wake a desktop and run jobs
```

| Path | What it is |
| --- | --- |
| [app/](app/) | Flutter Android app (`com.dusan.homeremote`) |
| [agent/](agent/) | Go HTTP agent: status, power actions, optional health manager |
| [server/rustdesk/](server/rustdesk/) | Docker Compose for official RustDesk OSS (`hbbs`/`hbbr`) |
| [server/meshcentral/](server/meshcentral/) | Optional MeshCentral Compose file |
| [laptop/](laptop/) | CLI and systemd units to wake a desktop and queue night jobs |
| [rambo/](rambo/) | Windows job wrapper and CPU sensor helper used by the agent |
| [deploy/](deploy/) | Example install scripts (placeholders only — edit before use) |
| [docs/](docs/) | Setup notes, power-manager docs, MeshCentral, widget fix |

## Setup

### 1. Build and install the Android app

You need the [Flutter SDK](https://docs.flutter.dev/get-started/install) and an Android SDK.

```bash
cd app
flutter pub get
flutter analyze
flutter test
flutter build apk --release --target-platform android-arm64
```

Install the APK on your phone. Open the app and **add a device**:

- Name (for example `Desktop PC` or `Laptop`)
- MAC address (`AA:BB:CC:DD:EE:FF`) for Wake-on-LAN
- IP and optional broadcast (for example `192.168.1.50` and `192.168.1.255`)
- Agent URL (for example `http://192.168.1.50:9843` or `http://host:9843` on your tailnet)
- Agent token (the same value you put in the PC's `config.json`)
- Optional RustDesk ID / MeshCentral URL

Pin a device to the home-screen **wake widget** from the device menu if you want one-tap WoL.

### 2. Run the agent on each PC

```bash
cd agent
# see agent/README.md for cross-compile commands
cp config.example.json config.json   # then edit
```

Set a **long random `token`**. Optionally set `hmacSecret` and tighten `allowCIDRs` to your LAN (`192.168.1.0/24` is only an example) and Tailscale (`100.64.0.0/10`). Use the install scripts in `agent/` to install a Windows service or a Linux systemd unit.

The real token lives only in that `config.json` (mode 600) and in the app's secure storage. Never put it in git.

### 3. Optional: self-hosted RustDesk or MeshCentral

See [README_rustdesk.md](README_rustdesk.md) and [docs/MESHCENTRAL.md](docs/MESHCENTRAL.md). Pin `id_ed25519.pub` on every RustDesk client. Do not commit the private key or a MeshCentral group install id.

### 4. Wake-on-LAN on the target PC

On Windows: disable Fast Startup, allow "Wake on Magic Packet" (and shutdown wake if you want S5), and prefer a Private firewall profile. In the BIOS/UEFI, disable ErP / "Deep Sleep" and enable Wake-on-LAN / Power On By PCI-E (wording varies by board).

### 5. Optional power manager and laptop CLI

[docs/RAMBO-POWER.md](docs/RAMBO-POWER.md) describes auto-sleep, thermal limits, and the `rambo-ai` CLI. Copy `laptop/rambo-ai` to `~/.local/bin/`, point `RAMBO_TS` / `RAMBO_MAC` / `TOKEN_FILE` at *your* desktop (the defaults in the script are placeholders), and keep the token out of the repo.

## Security notes

- The agent requires a bearer token on every remote call. Add HMAC and/or TLS if the path is not a trusted tailnet.
- Restrict `allowCIDRs` and host firewall rules to your LAN and/or Tailscale. Do not expose port 9843, RustDesk 21115–21117, or MeshCentral 8443 to the public internet unless you know you need to.
- Do not commit `config.json`, APKs (they can embed old defaults), keystores, `.env`, or `id_ed25519`.
- A public build of this app must ship with **no preloaded devices**. `DeviceStore.defaultSeedDevices()` returns an empty list on purpose.
- RustDesk permanent passwords and SSH passwords are equivalent to physical access. Store them in a password manager and in the app's secure storage only.

## License

MIT. Copyright 2026 Dusan Svonja. See [LICENSE](LICENSE).
