# home-remote-agent

Minimal Go HTTP agent for Home Remote. A single static binary, runs as **LocalSystem** on Windows (pre-login) and as a **root** or **user** systemd unit on Linux.

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/status` | Liveness / wake confirmation (`ok`, hostname, OS, uptime) |
| `POST` | `/shutdown` | Power off |
| `POST` | `/reboot` | Reboot |
| `POST` | `/sleep` | Sleep / suspend (`SetSuspendState` on Windows, `systemctl suspend` on Linux) |
| `POST` | `/hibernate` | Hibernate |
| `GET` | `/health[?deep=1]` | Windows: temps, GPU load, presence, Ollama, jobs, thermal state, auto-off decision |
| `POST` | `/ai/session`, `/ai/mode`, `/job/start`, `/job/heartbeat`, `/job/end`, `/hold` | Optional AI power & health manager, see `../docs/RAMBO-POWER.md` |

## Auth

1. **Bearer token** (required): `Authorization: Bearer <token>` or `X-Agent-Token: <token>`.
2. **HMAC-SHA256** (required when `hmacSecret` is set):
   - `X-Timestamp`: Unix seconds (allowed skew ±60s)
   - `X-Signature`: hex(`HMAC_SHA256(secret, METHOD + "\n" + PATH + "\n" + TIMESTAMP + "\n" + BODY)`)
3. Optional **TLS** (`tlsCert` / `tlsKey`).
4. Optional **CIDR allow list** (`allowCIDRs`). The example config allows a typical home LAN `192.168.1.0/24` and the Tailscale CGNAT range `100.64.0.0/10`. An empty list allows any source IP (then the firewall must do the restriction). Loopback is always allowed when a list is set.

Default listen address: `0.0.0.0:9843`.

Copy `config.example.json` to `config.json` (or the platform path below), replace the placeholder token with a long random string, and keep the file mode 600. Never commit a real `config.json`.

Typical paths:

- Linux: `/etc/home-remote-agent/config.json` (or a user unit + your own path)
- Windows: `C:\ProgramData\HomeRemoteAgent\config.json`
- Override: `HOME_REMOTE_AGENT_CONFIG`

## Build

```bash
cd agent
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -o dist/home-remote-agent-linux-amd64 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/home-remote-agent-windows-amd64.exe .
```

## Install

Linux:

```bash
sudo ./install-linux.sh ./dist/home-remote-agent-linux-amd64
sudo $EDITOR /etc/home-remote-agent/config.json
sudo systemctl start home-remote-agent
```

Windows, elevated PowerShell:

```powershell
.\install-windows.ps1 -Binary .\home-remote-agent-windows-amd64.exe
notepad $env:ProgramData\HomeRemoteAgent\config.json
Start-Service HomeRemoteAgent
```

The install scripts also open **TCP 9843** (firewalld on Linux, a Windows Firewall rule on all profiles). Tighten the rule to your LAN and/or tailnet once you know those ranges.

## Manual check

```bash
curl -sS -H "Authorization: Bearer $TOKEN" http://192.168.1.50:9843/status
```

Replace the IP with your PC's LAN or Tailscale address.
