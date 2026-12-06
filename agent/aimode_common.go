package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// AI-mode cleanup: when Desktop PC is woken/used for coding AI, close every
// user-level program except a keep-list (Tailscale, RustDesk, this agent,
// Ollama/OpenCode, shells, Windows session/system processes, hardware/driver
// helpers). Only processes in the interactive console session are considered;
// Windows services (session 0) are never touched.

// builtinKeep can not be removed by the keep-list file.
var builtinKeep = []string{
	// remote access + this agent
	"tailscale.exe", "tailscale-ipn.exe", "tailscaled.exe", "rustdesk.exe", "home-remote-agent.exe", "rambo-sensors.exe",
	// AI stack
	"ollama.exe", "ollama app.exe", "ollama_llama_server.exe", "llama-server.exe", "opencode.exe",
	// shells / the task's own console (add your own remote-control apps in the keep-list file)
	"powershell.exe", "pwsh.exe", "cmd.exe", "conhost.exe", "openconsole.exe", "windowsterminal.exe", "wt.exe",
	// Windows session & security processes (most also live under C:\Windows)
	"csrss.exe", "winlogon.exe", "lsass.exe", "services.exe", "svchost.exe", "dwm.exe", "explorer.exe", "fontdrvhost.exe",
	"sihost.exe", "ctfmon.exe", "taskhostw.exe", "runtimebroker.exe", "logonui.exe", "smss.exe", "wininit.exe",
	"securityhealthsystray.exe", "securityhealthservice.exe", "msmpeng.exe", "nissrv.exe", "defendersessionhelper.exe", "mpdefendercoreservice.exe",
	"textinputhost.exe", "shellexperiencehost.exe", "startmenuexperiencehost.exe", "searchhost.exe", "lockapp.exe", "dllhost.exe", "audiodg.exe",
}

// builtinTrees: descendants of these keep running too (e.g. OpenCode/node
// started from a terminal, the shell that runs the task, Ollama runners).
var builtinTrees = []string{"powershell.exe", "pwsh.exe", "cmd.exe", "windowsterminal.exe", "openconsole.exe", "ollama.exe", "ollama app.exe", "opencode.exe", "home-remote-agent.exe"}

// builtinKeepPrefixes are path prefixes (lower-case) that are always kept.
var builtinKeepPrefixes = []string{
	`c:\windows\`,
	`c:\program files\windowsapps\microsoftwindows.`,
	`c:\program files\windows defender\`,
	`c:\programdata\microsoft\windows defender\`,
	`c:\program files\tailscale\`,
	`c:\program files\rustdesk\`,
	`c:\program files\homeremoteagent\`,
}

// DefaultKeepFile is written next to config.json if missing; users extend it.
const defaultKeepFileText = `# Desktop PC AI-mode keep-list (one entry per line, case-insensitive)
#   name.exe            keep this process name
#   tree:name.exe       keep this process AND everything it starts
#   path:C:\some\dir\   keep everything whose exe path starts with this
# Built-in (cannot be removed): Tailscale, RustDesk, home-remote-agent, Ollama,
# OpenCode, PowerShell/cmd/Terminal (+children),
# Windows system/session processes, Defender, anything under C:\Windows\.
# Services (session 0) are never touched by AI mode.

# Hardware / drivers / fan + RGB control (closing these could change fan or
# GPU behaviour, so they stay):
NVDisplay.Container.exe
nvcontainer.exe
nvsphelper64.exe
atieclxx.exe
atiesrxx.exe
RadeonSoftware.exe
MSIAfterburner.exe
ArmouryCrate.UserSessionHelper.exe
ArmourySocketServer.exe
ArmourySwAgent.exe
asus_framework.exe
Aac3572MbHal_x86.exe
AcPowerNotification.exe
ADU.exe
NoiseCancelingEngine.exe
RtkAudUService64.exe
RAVBg64.exe
# Corsair headset / Logitech mouse drivers
iCUE.exe
lghub_agent.exe
lghub_system_tray.exe
`

type keepList struct {
	names    map[string]bool
	trees    map[string]bool
	prefixes []string
}

func loadKeepList(path string) keepList {
	k := keepList{names: map[string]bool{}, trees: map[string]bool{}}
	for _, n := range builtinKeep {
		k.names[n] = true
	}
	for _, n := range builtinTrees {
		k.trees[n] = true
	}
	k.prefixes = append(k.prefixes, builtinKeepPrefixes...)
	if path == "" {
		return k
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			_ = os.WriteFile(path, []byte(defaultKeepFileText), 0o644)
			f, err = os.Open(path)
		}
		if err != nil {
			return k
		}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		low := strings.ToLower(line)
		switch {
		case strings.HasPrefix(low, "tree:"):
			n := strings.TrimSpace(low[5:])
			k.trees[n], k.names[n] = true, true
		case strings.HasPrefix(low, "path:"):
			k.prefixes = append(k.prefixes, strings.TrimSpace(low[5:]))
		default:
			k.names[low] = true
		}
	}
	return k
}

type procInfo struct {
	PID    uint32 `json:"pid"`
	PPID   uint32 `json:"-"`
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// classify returns the processes to close and the ones kept (with reason).
// procs must all be in the console session. selfPID is never closed.
func classify(procs []procInfo, k keepList, selfPID uint32) (closeList, kept []procInfo) {
	byPID := map[uint32]procInfo{}
	for _, p := range procs {
		byPID[p.PID] = p
	}
	keptTree := func(p procInfo) string {
		seen := map[uint32]bool{}
		cur := p
		for i := 0; i < 32; i++ {
			par, ok := byPID[cur.PPID]
			if !ok || seen[par.PID] || par.PID == cur.PID {
				return ""
			}
			seen[par.PID] = true
			if k.trees[strings.ToLower(par.Name)] {
				return "child of " + par.Name
			}
			cur = par
		}
		return ""
	}
	for _, p := range procs {
		ln := strings.ToLower(p.Name)
		lp := strings.ToLower(p.Path)
		reason := ""
		switch {
		case p.PID == selfPID || p.PID <= 4:
			reason = "self/system"
		case k.names[ln]:
			reason = "keep-list"
		case lp == "":
			reason = "protected/unknown path"
		default:
			for _, pre := range k.prefixes {
				if strings.HasPrefix(lp, pre) {
					reason = "system path"
					break
				}
			}
			if reason == "" {
				reason = keptTree(p)
			}
		}
		if reason != "" {
			p.Reason = reason
			kept = append(kept, p)
		} else {
			closeList = append(closeList, p)
		}
	}
	return
}

func keepFilePath(configDir string) string {
	return filepath.Join(configDir, "ai-mode-keep.txt")
}

type aiModeResult struct {
	OK                 bool       `json:"ok"`
	DryRun             bool       `json:"dryRun"`
	Skipped            string     `json:"skipped,omitempty"`
	Presence           Presence   `json:"presence"`
	WouldClose         []procInfo `json:"wouldClose,omitempty"`
	Closed             []procInfo `json:"closedGracefully,omitempty"`
	Killed             []procInfo `json:"forceKilled,omitempty"`
	Failed             []procInfo `json:"failed,omitempty"`
	Kept               []procInfo `json:"kept,omitempty"`
	KeepFile           string     `json:"keepFile"`
	ServicesNotTouched []string   `json:"thirdPartyServicesNotTouched,omitempty"`
}
