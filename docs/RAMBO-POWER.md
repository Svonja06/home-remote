# Desktop power & health (optional)

The Windows agent can manage a desktop that you wake for local AI or other jobs: thermal guard, job leases, auto-sleep after idle, and an optional "AI mode" that closes everything except a keep-list.

The CLI on an always-on host is `laptop/rambo-ai` (historical name). Point it at **your** desktop by setting `RAMBO_TS`, `RAMBO_MAC`, and `TOKEN_FILE` — the defaults in the script are placeholders (`100.64.0.2`, `aa:bb:cc:dd:ee:ff`, `~/.config/home-remote/agent-token.txt`).

## The rules

| Rule | Mechanism |
| --- | --- |
| Wake on demand | `rambo-ai wake` / `run` sends WoL (resent every 30 s, up to 240 s), arms an "AI session", and optionally waits until Ollama answers |
| AI mode | On an AI wake/run, the agent can close user programs **except a keep-list**. It **skips this if the console was used in the last 5 min, or a fullscreen app/game is running** |
| Heavy work at night | `rambo-ai run --heavy` runs immediately only during a night window (default 00:00–07:00 in `Europe/Rome`, configurable) or when the **away** flag is on. Otherwise it is queued for a systemd timer |
| Thermal guard | The agent checks periodically. It can lower the GPU power limit, pause Ollama, or unload models, and resume when temps drop |
| Auto-off | Once an AI session is armed, the PC goes off **only when all of these hold:** idle (default 10 min) **and** cool **and** no blockers |
| Never while you use it | Blockers: recent keyboard/mouse input, a fullscreen app, a RustDesk session, video/download power requests, active job leases, a hold file |

### Auto-off details

- **Armed by:** `rambo-ai wake` / `run` (`POST /ai/session`), any job lease, Ollama having a model loaded, AI mode, or waking from sleep.
- **Not armed:** a normal boot you started yourself stays on.
- **Busy:** a job lease, recent Ollama use, GPU above a threshold, recent console input, fullscreen app, hold, or thermal pause.
- **Off action:** `auto` means **sleep (S3)** while a user is signed in, so open apps survive. Shutdown is used only if `s5WolVerified` is true **and** nobody is signed in. Sleep uses `SetSuspendState(0,0,0)` directly (the old rundll32 trick hibernates and breaks WoL).
- **Keep-awake:** while an AI session, job or hold is active, the agent resets the Windows idle timer so "unattended wake" does not re-sleep two minutes after WoL.

### Thermal thresholds (defaults; override in `config.json`)

| Level | GPU | CPU | Action |
| --- | --- | --- | --- |
| warn | ≥ 80 °C | ≥ 85 °C | Lower GPU power limit while AI is active |
| hot (two readings) | ≥ 85 °C | ≥ 90 °C | Pause Ollama; unload models if still hot |
| critical | ≥ 88 °C | ≥ 94 °C | Unload all Ollama models immediately |
| resume | ≤ 72 °C | ≤ 78 °C | Resume processes and restore the power limit |
| cool for power-off | ≤ 55 °C | ≤ 65 °C | — |

Games are never throttled. Only Ollama processes are paused or unloaded.

Tune these for your own CPU/GPU. The defaults are conservative relative to typical NVIDIA slowdown temperatures.

## Commands (`laptop/rambo-ai`)

```
rambo-ai wake [--no-aimode] [--no-wait-ollama]
rambo-ai status | health [--deep] [--json]
rambo-ai run [--heavy] [--now] [--name N] [--ttl MIN] [--no-aimode] -- <command...>
rambo-ai queue list | run [--force] | clear
rambo-ai away on [YYYY-MM-DD] | off | status
rambo-ai hold <minutes> | off
rambo-ai aimode [--apply] [--force]   # dry run by default
rambo-ai sleep | shutdown
rambo-ai woltest sleep|shutdown [--if-idle MIN] [--force]
```

- Config / state live under `~/.config/rambo-ai/`, `~/.local/share/rambo-ai/`, and `~/.local/state/rambo-ai/`
- Example systemd units: `laptop/rambo-ai-night.timer` (night queue) and `laptop/rambo-woltest-*.timer` (optional S5 WoL test)

## On the Windows desktop

- Agent: `C:\Program Files\HomeRemoteAgent\home-remote-agent.exe` as the HomeRemoteAgent service (LocalSystem)
- Optional CPU sensors: `rambo-sensors.exe` (LibreHardwareMonitorLib + a signed driver), started by the agent
- Local job wrapper: `rambo-job.ps1` so a long job keeps the PC awake
- AI-mode keep-list: `C:\ProgramData\HomeRemoteAgent\ai-mode-keep.txt`
- Keep-on override: create `C:\Users\Public\HOME-REMOTE-KEEP-ON` (any content); delete it to release
- Config: a `power` object in `C:\ProgramData\HomeRemoteAgent\config.json` (defaults in `agent/powercfg.go`)

## Agent endpoints (port 9843, Bearer token; HMAC too if configured)

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/status` | liveness |
| GET | `/health[?deep=1]` | temps, presence, jobs, thermal state, blockers |
| POST | `/ai/session` | arm or disarm auto-off |
| POST | `/ai/mode` | close non-keep-list apps (**dry run by default**) |
| POST | `/job/start`, `/job/heartbeat`, `/job/end` | job leases |
| POST | `/hold` | keep on for N minutes |
| POST | `/sleep`, `/hibernate`, `/shutdown`, `/reboot` | power |
| POST | `/power/s5-verified` | after a proven S5 WoL, persist `power.s5WolVerified=true` |

From `127.0.0.1`, no token is needed for `/health`, `/job/*`, `/hold` and `/ai/mode`. Those calls can only keep the PC awake (or run AI mode with the "user active" check). They can never power it off.

## AI-mode keep-list (built in)

Remote access (Tailscale, RustDesk, this agent, sensors), the local AI stack (Ollama, OpenCode), shells (PowerShell, cmd, Windows Terminal), and core Windows session processes are always kept. Only processes in the signed-in console session are touched; services are never stopped.

You can add hardware/RGB/vendor helpers in `ai-mode-keep.txt`. Close order is a polite `WM_CLOSE`, then a wait, then a force-kill of whatever is left. Unsaved work in a "Save?" dialog can be lost.

## Wake-on-LAN

- Enable "Wake on Magic Packet" and, for full shutdown, "Shutdown Wake-On-Lan". Disable Green/EEE if it interferes.
- Disable Fast Startup (`HiberbootEnabled=0`).
- BIOS: ErP Ready disabled (or equivalent), Power On By PCI-E / Wake on LAN enabled.
- Prove **sleep (S3) → WoL** and, separately, **shutdown (S5) → WoL** before you rely on auto-shutdown. `rambo-ai woltest` can do that. On a successful S5 test it POSTs `/power/s5-verified`.

Until S5 is verified, `offAction: auto` should keep using sleep when a user is signed in.

## Notes

- Long non-Ollama work on the desktop (builds, tests) must be wrapped in `rambo-job.ps1`, or set a hold, or the PC may sleep after the idle timeout once a session is armed.
- If Ollama listens only on `127.0.0.1`, a laptop cannot reach it over Tailscale. Bind it to a reachable address and firewall it to the tailnet if you need that.
- A third-party GPU tool that applies its own power limit can override the thermal guard.
