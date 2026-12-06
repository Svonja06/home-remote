//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procEnumWindows              = moduser32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = moduser32.NewProc("GetWindowThreadProcessId")
	procPostMessageW             = moduser32.NewProc("PostMessageW")
)

const wmClose = 0x0010

// runCloseWindowsMode is `home-remote-agent.exe --close-windows 1,2,3`, run in
// the user's session: posts WM_CLOSE to every top-level window of those PIDs
// (what `taskkill` without /f does), i.e. a normal "please exit".
func runCloseWindowsMode(list string) int {
	want := map[uint32]bool{}
	for _, s := range strings.Split(list, ",") {
		if v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 32); err == nil {
			want[uint32(v)] = true
		}
	}
	n := 0
	cb := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if want[pid] {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
			n++
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	fmt.Printf(`{"ok":true,"posted":%d}`+"\n", n)
	return 0
}

func consoleProcs() ([]procInfo, uint32, error) {
	sess := windows.WTSGetActiveConsoleSessionId()
	if sess == 0xFFFFFFFF {
		return nil, sess, fmt.Errorf("no console session")
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, sess, err
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var out []procInfo
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		var s uint32
		if windows.ProcessIdToSessionId(pe.ProcessID, &s) != nil || s != sess {
			continue
		}
		p := procInfo{PID: pe.ProcessID, PPID: pe.ParentProcessID, Name: windows.UTF16ToString(pe.ExeFile[:])}
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID); err == nil {
			buf := make([]uint16, 1024)
			n := uint32(len(buf))
			if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
				p.Path = windows.UTF16ToString(buf[:n])
			}
			windows.CloseHandle(h)
		}
		out = append(out, p)
	}
	return out, sess, nil
}

func aliveSame(p procInfo) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, p.PID)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	if ev, _ := windows.WaitForSingleObject(h, 0); ev == windows.WAIT_OBJECT_0 {
		return false
	}
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
		return strings.EqualFold(filepath.Base(windows.UTF16ToString(buf[:n])), p.Name)
	}
	return true
}

func killPID(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

func thirdPartyServices(ctx context.Context) []string {
	out, err := hiddenCmd(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`Get-CimInstance Win32_Service -Filter "State='Running'" | Where-Object { $_.PathName -and $_.PathName -notmatch '(?i)\\windows\\' } | ForEach-Object { $_.Name }`).Output()
	if err != nil {
		return nil
	}
	var r []string
	for _, l := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			r = append(r, l)
		}
	}
	return r
}

// AIMode closes non-essential user programs. minIdle: skip if the user gave
// input more recently than this (or a fullscreen app is up) unless force.
func (p *winPlatform) AIMode(ctx context.Context, dryRun, force bool, minIdle time.Duration, logf func(string, ...any)) aiModeResult {
	cfgDir := filepath.Dir(configPathUsed)
	res := aiModeResult{DryRun: dryRun, KeepFile: keepFilePath(cfgDir)}
	res.Presence = p.presence()
	if !force {
		switch {
		case !res.Presence.OK:
			res.Skipped = "cannot read user presence"
		case res.Presence.UserLoggedIn && res.Presence.IdleSec < int64(minIdle.Seconds()):
			res.Skipped = fmt.Sprintf("user active (input %ds ago)", res.Presence.IdleSec)
		case res.Presence.Fullscreen:
			res.Skipped = "fullscreen app/game running"
		}
	}
	if !res.Presence.UserLoggedIn {
		res.Skipped = "no user logged in, nothing to close"
	}
	procs, _, err := consoleProcs()
	if err != nil && res.Skipped == "" {
		res.Skipped = err.Error()
	}
	k := loadKeepList(res.KeepFile)
	cl, kept := classify(procs, k, uint32(os.Getpid()))
	res.Kept = kept
	res.WouldClose = cl
	if dryRun {
		res.ServicesNotTouched = thirdPartyServices(ctx)
		res.OK = true
		return res
	}
	if res.Skipped != "" {
		logf("ai-mode cleanup skipped: %s", res.Skipped)
		res.OK = true
		return res
	}
	res.WouldClose = nil
	// 1) graceful: WM_CLOSE from inside the user session
	var ids []string
	for _, c := range cl {
		ids = append(ids, strconv.FormatUint(uint64(c.PID), 10))
	}
	if len(ids) > 0 {
		sess := windows.WTSGetActiveConsoleSessionId()
		var tok windows.Token
		if windows.WTSQueryUserToken(sess, &tok) == nil {
			_, _ = runAsUser(tok, p.exe, "--close-windows "+strings.Join(ids, ","), 10*time.Second)
			tok.Close()
		}
	}
	// 2) wait up to 15 s
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		alive := 0
		for _, c := range cl {
			if aliveSame(c) {
				alive++
			}
		}
		if alive == 0 {
			break
		}
		time.Sleep(time.Second)
	}
	// 3) force-kill what is left (re-checked against the keep-list by name)
	for _, c := range cl {
		if !aliveSame(c) {
			res.Closed = append(res.Closed, c)
			continue
		}
		if k.names[strings.ToLower(c.Name)] {
			continue
		}
		if err := killPID(c.PID); err != nil {
			c.Reason = err.Error()
			res.Failed = append(res.Failed, c)
		} else {
			res.Killed = append(res.Killed, c)
		}
	}
	names := func(l []procInfo) string {
		m := map[string]int{}
		var order []string
		for _, x := range l {
			if m[x.Name] == 0 {
				order = append(order, x.Name)
			}
			m[x.Name]++
		}
		var s []string
		for _, n := range order {
			s = append(s, fmt.Sprintf("%s×%d", n, m[n]))
		}
		return strings.Join(s, ", ")
	}
	logf("ai-mode cleanup: closed [%s] force-killed [%s] failed [%s]", names(res.Closed), names(res.Killed), names(res.Failed))
	appendCappedLog(filepath.Join(cfgDir, "ai-mode.log"), fmt.Sprintf("%s closed=[%s] killed=[%s] failed=[%s]", time.Now().Format(time.RFC3339), names(res.Closed), names(res.Killed), names(res.Failed)))
	res.OK = true
	return res
}

// appendCappedLog keeps the file under ~64 KB (one line per cleanup run).
func appendCappedLog(path, line string) {
	if st, err := os.Stat(path); err == nil && st.Size() > 64<<10 {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\r\n")
}
