package main

import "testing"

func TestClassify(t *testing.T) {
	k := loadKeepList("")
	k.names["nvcontainer.exe"] = true
	procs := []procInfo{
		{PID: 10, PPID: 1, Name: "explorer.exe", Path: `C:\WINDOWS\Explorer.EXE`},
		{PID: 11, PPID: 10, Name: "brave.exe", Path: `C:\Users\youruser\AppData\Local\BraveSoftware\brave.exe`},
		{PID: 12, PPID: 10, Name: "Discord.exe", Path: `C:\Users\youruser\AppData\Local\Discord\Discord.exe`},
		{PID: 13, PPID: 10, Name: "powershell.exe", Path: `C:\WINDOWS\System32\WindowsPowerShell\v1.0\powershell.exe`},
		{PID: 14, PPID: 13, Name: "node.exe", Path: `C:\Program Files\nodejs\node.exe`},
		{PID: 15, PPID: 10, Name: "ollama app.exe", Path: `C:\Users\youruser\AppData\Local\Programs\Ollama\ollama app.exe`},
		{PID: 16, PPID: 15, Name: "ollama.exe", Path: `C:\Users\youruser\AppData\Local\Programs\Ollama\ollama.exe`},
		{PID: 17, PPID: 5, Name: "nvcontainer.exe", Path: `C:\Program Files\NVIDIA Corporation\NvContainer\nvcontainer.exe`},
		{PID: 18, PPID: 5, Name: "vgtray.exe", Path: `C:\Program Files\Riot Vanguard\vgtray.exe`},
		{PID: 19, PPID: 5, Name: "ArmourySocketServer.exe", Path: ``},
		{PID: 20, PPID: 10, Name: "RemoteHelper.exe", Path: `C:\Program Files\RemoteHelper\RemoteHelper.exe`},
		{PID: 21, PPID: 20, Name: "helper.exe", Path: `C:\Program Files\RemoteHelper\helper.exe`},
	}
	cl, _ := classify(procs, k, 99)
	got := map[string]bool{}
	for _, p := range cl {
		got[p.Name] = true
	}
	for _, want := range []string{"brave.exe", "Discord.exe", "vgtray.exe"} {
		if !got[want] {
			t.Errorf("%s should be closed", want)
		}
	}
	for _, keep := range []string{"explorer.exe", "powershell.exe", "node.exe", "ollama.exe", "ollama app.exe", "nvcontainer.exe", "ArmourySocketServer.exe"} {
		if got[keep] {
			t.Errorf("%s must be kept", keep)
		}
	}
}

func TestPowerRequestBlockers(t *testing.T) {
	out := "DISPLAY:\r\n[PROCESS] \\Device\\HarddiskVolume3\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe\r\nVideo Wake Lock\r\n\r\nSYSTEM:\r\n[DRIVER] Legacy Kernel Caller\r\n\r\n[DRIVER] Realtek High Definition Audio\r\nAn audio stream is currently in use.\r\n\r\nAWAYMODE:\r\nNone.\r\n\r\nEXECUTION:\r\nNone.\r\n\r\nPERFBOOST:\r\nNone.\r\n"
	bl := powerRequestBlockers(out, true, true)
	if len(bl) != 1 {
		t.Fatalf("got %v", bl)
	}
}
