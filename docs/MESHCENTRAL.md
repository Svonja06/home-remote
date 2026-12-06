# MeshCentral (optional backend)

RustDesk remains the **default** remote-control backend. MeshCentral is implemented in the Android app as a selectable per-device option (`backend: meshcentral`) for a browser-based desktop, file, or extra device-management UI. Nothing in this document is pre-installed.

## Comparison

| | RustDesk OSS (default) | MeshCentral |
| --- | --- | --- |
| Desktop / login-screen control on Windows | Client as a Windows service + permanent password | Mesh Agent as a Windows service; remote desktop from the web UI |
| Linux Wayland / login greeter | Official docs still prefer X11; 1.5.3+ opt-in DRM capture may work | Linux agent also struggles with Wayland greeters; X11 is the usual advice |
| Mobile | Native RustDesk Android app; Home Remote deep-links into it | No first-class native viewer; the app opens the MeshCentral **web** client (`/?gotonode=…`) |
| Server | Two small Rust binaries (`hbbs`/`hbbr`), very light | Single Node.js server, heavier, built-in web console, users, device groups, files, scripting |
| LAN + Tailscale | Point ID/relay at your host's LAN or Tailscale address | Point the server hostname at that same address / MagicDNS; agents must use that name |
| Best fit | Fast phone → desktop control | Optional management UI, or a second path if RustDesk misbehaves |

Recommendation: bring RustDesk up first. Add MeshCentral only if you want the web console or a second backend. Do not run both servers exposed on the public internet; put MeshCentral on Tailscale (or bind it to the tailnet/LAN addresses only).

## Server install (Docker, on an always-on host)

Official image: `ghcr.io/ylianst/meshcentral` ([container docs](https://docs.meshcentral.com/install/container/)). Example compose: [server/meshcentral/docker-compose.yml](../server/meshcentral/docker-compose.yml). This example listens on ports **8080** (HTTP redirect) and **8443** (HTTPS) so it does not fight a reverse proxy or the host's other uses of 80/443.

```bash
mkdir -p ~/meshcentral/{data,files,web,backups}
cd ~/meshcentral
# place docker-compose.yml here, then:
docker compose pull
docker compose up -d
docker compose logs -f meshcentral
```

On first start, create the **first account immediately** — it becomes the administrator. Then turn off public new-account registration in `meshcentral-data/config.json` (`settings.newAccounts: false` or the image's `ALLOW_NEW_ACCOUNTS=false`). For a homelab, the built-in NeDB database is enough.

Open firewalld only if you really need LAN access without Tailscale (Tailscale can reach the host's 8443 without extra public ports):

```bash
# optional
sudo firewall-cmd --permanent --add-port=8443/tcp
sudo firewall-cmd --reload
```

Browse to `https://host:8443` (self-signed cert on first run). Create a device group of type **Manage using a software agent**.

## Agent — Windows

In the MeshCentral UI: the group → **Add Agent** → Windows 64-bit → download `meshagent64.exe`. On the target PC, as Administrator:

```powershell
.\meshagent64.exe -fullinstall
Get-Service "Mesh Agent"
# if the desktop tab is black but Web-RDP works:
# net stop "Mesh Agent"; net start "Mesh Agent"
```

Add a Windows Firewall rule if the Ethernet profile is Public, or set the profile to Private.

## Agent — Linux

In the same group → **Add Agent** → Linux / BSD. The UI gives a ready-made script that already embeds the server URL, certificate hash, and group id. Run **the command the UI shows** (the group id is a secret). The shape is:

```bash
(wget "https://host:8443/meshagents?script=1" -O ./meshinstall.sh || \
 wget "https://host:8443/meshagents?script=1" --no-proxy -O ./meshinstall.sh) && \
chmod 755 ./meshinstall.sh && \
sudo -E ./meshinstall.sh "https://host:8443" "PASTE_GROUP_INSTALL_ID_FROM_UI"
sudo systemctl status meshagent
```

Do not commit the group install id.

## How the Android app opens a device

MeshCentral's documented deep-link is a web URL, not a custom native scheme:

- Preferred: `https://<mesh-server>/?gotonode=<nodeid>`
- Remote desktop view: `https://<mesh-server>/?node=<nodeid>&viewmode=11`
- Optional chrome hiding: add `&hide=15`
- Name-based (not unique): `?viewmode=10&gotodevicename=Desktop PC`

`NodeID` is a long base64-encoded SHA-384 identifier shown on the device page. Store it as `meshNodeId` and the base server URL as `meshServerUrl` on the device (for example `https://host:8443`).

The Home Remote app:

1. Builds `https://<meshServerUrl>/?gotonode=<meshNodeId>&viewmode=11`.
2. Opens it with the system browser / in-app handler (`url_launcher`).
3. If a future official `meshcentral://` handler is installed, that can be added as a fallback; none is relied on today.

RustDesk stays the default `backend` on new devices. Switching a device to MeshCentral is a dropdown in the add/edit dialog.
