# Continuation of the 2026-12-02 elevated fix.
# rustdesk.exe --install-service registered the service but did not return, leaving the first script blocked.
# This script unblocks it if possible; if it does not resume, finishes the remaining work itself.
$ErrorActionPreference = 'Continue'
$Stage   = 'C:\Users\youruser\home-remote-setup'
$Log     = Join-Path $Stage 'admin-fix-2026-12-02.log'
$HbbsLan = '192.168.1.51'
$HbbsKey = 'YOUR_HBBS_PUBLIC_KEY'
$PwFile  = 'C:\Users\youruser\AppData\Local\Temp\rd-new-pw.txt'
$OldPw   = Join-Path $Stage 'rustdesk-pw.txt'
$rdDir   = Join-Path $env:ProgramFiles 'RustDesk'
$rdExe   = Join-Path $rdDir 'rustdesk.exe'

function Step($n) { Write-Output ("=== {0} ({1}) ===" -f $n, (Get-Date -Format 'HH:mm:ss')) }
function SecureDelete([string]$path) {
  if (-not (Test-Path -LiteralPath $path)) { Write-Output "already gone: $path"; return }
  try {
    $item = Get-Item -LiteralPath $path -Force
    $len = [Math]::Max([int64]$item.Length, 64)
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    $bytes = New-Object byte[] $len
    1..3 | ForEach-Object { $rng.GetBytes($bytes); [IO.File]::WriteAllBytes($item.FullName, $bytes) }
    Remove-Item -LiteralPath $item.FullName -Force
    Write-Output "securely deleted: $path"
  } catch {
    Write-Output "secure delete failed for $path : $_"
    Remove-Item -LiteralPath $path -Force -ErrorAction SilentlyContinue
  }
}
function Get-RdService { Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '(?i)^rustdesk' -or $_.DisplayName -match '(?i)rustdesk' } }
function RunRd([string[]]$a) { (& $rdExe @a 2>&1 | Out-String).Trim() }

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
Start-Transcript -Path $Log -Append -Force | Out-Null
Write-Output ""
Step 'Finish script started (2nd elevation; first script hung on --install-service)'
Write-Output "IsAdmin=$isAdmin"
if (-not $isAdmin) { Stop-Transcript | Out-Null; exit 2 }

# Kill rustdesk processes that are not the Windows service or its children, to unblock the waiter.
$svcProc = Get-CimInstance Win32_Process -Filter "Name='rustdesk.exe'" | Where-Object { $_.ParentProcessId -eq 1564 }
$keep = New-Object 'System.Collections.Generic.HashSet[int]'
foreach ($s in @($svcProc)) { [void]$keep.Add([int]$s.ProcessId) }
Get-CimInstance Win32_Process -Filter "Name='rustdesk.exe'" | ForEach-Object {
  if ($keep.Contains([int]$_.ParentProcessId)) { [void]$keep.Add([int]$_.ProcessId) }
}
Get-CimInstance Win32_Process -Filter "Name='rustdesk.exe'" | ForEach-Object {
  if ($keep.Contains([int]$_.ProcessId)) {
    Write-Output ("keep rustdesk pid={0} parent={1}" -f $_.ProcessId, $_.ParentProcessId)
  } else {
    Write-Output ("stopping hung rustdesk pid={0} parent={1}" -f $_.ProcessId, $_.ParentProcessId)
    try { Stop-Process -Id $_.ProcessId -Force -ErrorAction Stop; Write-Output "stopped $($_.ProcessId)" } catch { Write-Output "stop $($_.ProcessId): $_" }
  }
}

$logBefore = Get-Content $Log -ErrorAction SilentlyContinue
$resumed = $false
for ($i = 0; $i -lt 8; $i++) {
  Start-Sleep 5
  $txt = Get-Content $Log -Raw -ErrorAction SilentlyContinue
  if ($txt -match 'service name=' -or $txt -match 'RustDesk server config \+ password' -or $txt -match 'Restrict HomeRemoteAgent') {
    Write-Output "first script resumed; this finish script will wait for it, then fill any gaps"
    $resumed = $true
    break
  }
}
if ($resumed) {
  # Wait up to 3 minutes for first script to finish
  for ($i = 0; $i -lt 36; $i++) {
    Start-Sleep 5
    $txt = Get-Content $Log -Raw -ErrorAction SilentlyContinue
    if ($txt -match '=== DONE') { Write-Output "first script reached DONE"; Stop-Transcript | Out-Null; exit 0 }
  }
  Write-Output "first script resumed but did not finish; taking over remaining steps"
}

# Take over: stop the hung first powershell if still on install-service
$first = Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -match 'rambo-admin-fix\.ps1' }
foreach ($p in $first) {
  Write-Output "stopping hung first script pid=$($p.ProcessId)"
  Stop-Process -Id $p.ProcessId -Force -ErrorAction SilentlyContinue
}
Start-Sleep 2

Step 'RustDesk service config (service already installed)'
if (-not (Test-Path $rdExe)) { Write-Output "ABORT: rustdesk.exe missing"; Stop-Transcript | Out-Null; exit 3 }
$svc = Get-RdService
if (-not $svc) {
  Write-Output "service missing; installing via Start-Process (no wait on GUI)"
  $p = Start-Process -FilePath $rdExe -ArgumentList '--install-service' -PassThru
  $ok = $p.WaitForExit(20000)
  if (-not $ok) {
    Write-Output "install-service still running after 20s; leaving it, checking service"
  }
  Start-Sleep 5
  $svc = Get-RdService
}
if (-not $svc) { Write-Output "ABORT: no RustDesk service"; Stop-Transcript | Out-Null; exit 4 }
$svcName = $svc.Name
Write-Output "service name=$svcName status=$($svc.Status)"
& sc.exe config $svcName start= delayed-auto | Out-String | ForEach-Object { Write-Output $_.Trim() }
& sc.exe failure $svcName reset= 86400 actions= restart/5000/restart/10000/restart/30000 | Out-String | ForEach-Object { Write-Output $_.Trim() }
& sc.exe qc $svcName | Out-String | ForEach-Object { Write-Output $_.Trim() }

for ($i = 1; $i -le 5; $i++) {
  $s = Get-Service -Name $svcName
  Write-Output ("start attempt {0}: status={1}" -f $i, $s.Status)
  if ($s.Status -eq 'Running') { break }
  try { Start-Service -Name $svcName -ErrorAction Stop } catch { Write-Output "start error: $_" }
  Start-Sleep 10
}

Set-Location $rdDir
Step 'RustDesk server config + password'
$json = '{{"key":"{0}","host":"{1}","api":"","relay":""}}' -f $HbbsKey, $HbbsLan
$b64  = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($json)).TrimEnd('=').Replace('+','-').Replace('/','_')
$cfg  = -join ($b64.ToCharArray()[($b64.Length-1)..0])
Write-Output ("config import output: " + (RunRd @('--config', $cfg)))
Start-Sleep 2
foreach ($pair in @(
  @('custom-rendezvous-server', $HbbsLan),
  @('key', $HbbsKey),
  @('verification-method', 'use-permanent-password'),
  @('approve-mode', 'password')
)) {
  $r = RunRd @('--option', $pair[0], $pair[1])
  Start-Sleep 1
  $v = RunRd @('--option', $pair[0])
  Write-Output ("{0} set-out=[{1}] readback=[{2}] match={3}" -f $pair[0], $r, $v, ($v -eq $pair[1]))
}

if (-not (Test-Path -LiteralPath $PwFile)) {
  Write-Output "WARN: password temp file missing; password not changed in this step"
} else {
  $pw = (Get-Content -LiteralPath $PwFile -Raw).Trim()
  $pwOut = RunRd @('--password', $pw)
  if ($pw -and $pwOut -and $pwOut.Contains($pw)) { Write-Output "password set: output redacted" } else { Write-Output "password set output: [$pwOut]" }
  $pw = $null
  Remove-Variable pw -ErrorAction SilentlyContinue
  SecureDelete $PwFile
}
Start-Sleep 3
Write-Output "restarting service to apply config"
try { Restart-Service -Name $svcName -ErrorAction Stop } catch { Write-Output "restart: $_" }
Start-Sleep 10
for ($i = 1; $i -le 5; $i++) {
  $s = Get-Service -Name $svcName
  Write-Output ("post-restart attempt {0}: status={1}" -f $i, $s.Status)
  if ($s.Status -eq 'Running') { break }
  try { Start-Service -Name $svcName -ErrorAction Stop } catch { Write-Output "start error: $_" }
  Start-Sleep 10
}

$id = RunRd @('--get-id')
Write-Output "RustDesk ID: $id"
Write-Output "ID matches YOUR_RUSTDESK_ID: $($id -eq 'YOUR_RUSTDESK_ID')"
Write-Output ("final custom-rendezvous-server=" + (RunRd @('--option','custom-rendezvous-server')))
Write-Output ("final key match=" + ((RunRd @('--option','key')) -eq $HbbsKey))
Write-Output ("final verification-method=" + (RunRd @('--option','verification-method')))
Write-Output ("final approve-mode=" + (RunRd @('--option','approve-mode')))
Get-Service -Name $svcName | Format-Table Name, Status, StartType -AutoSize | Out-String | Write-Output
Get-CimInstance Win32_Service -Filter "Name='$svcName'" | Select-Object Name, State, StartMode, PathName, StartName | Format-List | Out-String | Write-Output
& sc.exe qc $svcName | Out-String | ForEach-Object { Write-Output $_.Trim() }

$conns = Get-NetTCPConnection -RemoteAddress $HbbsLan -ErrorAction SilentlyContinue | Where-Object { $_.RemotePort -in 21115,21116,21117,21118,21119 }
if ($conns) {
  $conns | ForEach-Object { Write-Output ("hbbs conn: {0}:{1} -> {2}:{3} state={4}" -f $_.LocalAddress,$_.LocalPort,$_.RemoteAddress,$_.RemotePort,$_.State) }
} else {
  Write-Output "no current TCP connections to ${HbbsLan}:21115-21119 (may still use UDP / not yet registered)"
}

Step 'Restrict HomeRemoteAgent firewall (9843) to LAN+Tailscale CGNAT'
$ruleName = 'HomeRemote Agent 9843 (LAN+Tailscale)'
$wantRemote = @('192.168.1.0/24','100.64.0.0/10')
$rule = Get-NetFirewallRule -DisplayName $ruleName -ErrorAction SilentlyContinue
if ($rule) {
  Set-NetFirewallRule -DisplayName $ruleName -RemoteAddress $wantRemote
  Write-Output "updated existing rule $ruleName"
} else {
  New-NetFirewallRule -DisplayName $ruleName -Direction Inbound -Protocol TCP -LocalPort 9843 -RemoteAddress $wantRemote -Action Allow -Profile Any | Out-Null
  Write-Output "created rule $ruleName"
}
Get-NetFirewallPortFilter | Where-Object { $_.LocalPort -eq 9843 -or $_.LocalPort -eq '9843' } | ForEach-Object {
  $r = Get-NetFirewallRule -AssociatedNetFirewallPortFilter $_
  $addr = ($_ | Get-NetFirewallAddressFilter).RemoteAddress -join ','
  Write-Output ("9843 rule: {0} enabled={1} action={2} remote={3}" -f $r.DisplayName, $r.Enabled, $r.Action, $addr)
}
$af = (Get-NetFirewallRule -DisplayName $ruleName | Get-NetFirewallAddressFilter)
Write-Output ("rule remote addresses: " + ($af.RemoteAddress -join ','))

Step 'PUA protection block mode'
try {
  Set-MpPreference -PUAProtection Enabled
  $pua = (Get-MpPreference).PUAProtection
  Write-Output "PUAProtection now=$pua (1=Enabled/block)"
} catch { Write-Output "Set-MpPreference PUA: $_" }

Step 'Defender exclusions'
$pref = Get-MpPreference
Write-Output ("ExclusionPath: " + ($(if ($pref.ExclusionPath) { $pref.ExclusionPath -join ' | ' } else { '(none)' })))
Write-Output ("ExclusionProcess: " + ($(if ($pref.ExclusionProcess) { $pref.ExclusionProcess -join ' | ' } else { '(none)' })))
Write-Output ("ExclusionExtension: " + ($(if ($pref.ExclusionExtension) { $pref.ExclusionExtension -join ' | ' } else { '(none)' })))
Write-Output ("ExclusionIpAddress: " + ($(if ($pref.ExclusionIpAddress) { $pref.ExclusionIpAddress -join ' | ' } else { '(none)' })))

Step 'Security log 4624 (types 3/10, non-local) and 4625 last 7 days'
$since = (Get-Date).AddDays(-7)
$localIps = @('-','::','::1','127.0.0.1','localhost','0.0.0.0')
try { $localIps += @((Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue).IPAddress) } catch {}
$c4624_3 = 0; $c4624_10 = 0; $c4625 = 0
$ext4624 = New-Object System.Collections.Generic.List[string]
$ext4625 = New-Object System.Collections.Generic.List[string]
try {
  $evts = Get-WinEvent -FilterHashtable @{ LogName = 'Security'; Id = 4624,4625; StartTime = $since } -ErrorAction Stop
  Write-Output "raw matching 4624/4625 events: $($evts.Count)"
  foreach ($e in $evts) {
    $x = [xml]$e.ToXml()
    $d = @{}
    foreach ($n in $x.Event.EventData.Data) { $d[$n.Name] = $n.'#text' }
    $ip = $d.IpAddress
    $user = "{0}\{1}" -f $d.TargetDomainName, $d.TargetUserName
    if ($e.Id -eq 4624) {
      if ($d.LogonType -eq '3' -or $d.LogonType -eq '10') {
        if ($d.LogonType -eq '3') { $c4624_3++ } else { $c4624_10++ }
        $isLocal = (-not $ip) -or ($localIps -contains $ip)
        if (-not $isLocal) { $ext4624.Add(("{0} type={1} {2} ip={3}" -f $e.TimeCreated, $d.LogonType, $user, $ip)) }
      }
    } else {
      $c4625++
      $isLocal = (-not $ip) -or ($localIps -contains $ip)
      if (-not $isLocal) { $ext4625.Add(("{0} type={1} {2} ip={3} status={4}" -f $e.TimeCreated, $d.LogonType, $user, $ip, $d.Status)) }
    }
  }
  Write-Output "4624 type3 count=$c4624_3 type10 count=$c4624_10"
  Write-Output "4625 count=$c4625"
  Write-Output "4624 non-local (type 3/10): $($ext4624.Count)"
  $ext4624 | Select-Object -First 40 | ForEach-Object { Write-Output $_ }
  if ($ext4624.Count -gt 40) { Write-Output ("... {0} more" -f ($ext4624.Count - 40)) }
  Write-Output "4625 non-local: $($ext4625.Count)"
  $ext4625 | Select-Object -First 40 | ForEach-Object { Write-Output $_ }
  if ($ext4625.Count -gt 40) { Write-Output ("... {0} more" -f ($ext4625.Count - 40)) }
} catch {
  Write-Output "security log query failed: $_"
}

Step 'Cleanup temp scripts and sec-audit'
SecureDelete $OldPw
SecureDelete $PwFile
if (Test-Path 'C:\Users\youruser\sec-audit') {
  try { Remove-Item 'C:\Users\youruser\sec-audit' -Recurse -Force; Write-Output 'removed sec-audit' } catch { Write-Output "sec-audit remove: $_" }
} else { Write-Output 'sec-audit already gone' }
Get-ChildItem $env:TEMP -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(rd-new-pw|a[1-6]\.ps1|o[1-6]\.txt)' } | ForEach-Object { SecureDelete $_.FullName }
Remove-Item -LiteralPath (Join-Path $Stage 'rambo-admin-fix.ps1') -Force -ErrorAction SilentlyContinue
Write-Output ("old pw present=" + (Test-Path $OldPw) + " new pw temp present=" + (Test-Path $PwFile))

Step 'DONE (finish script)'
& icacls $Log /grant:r "youruser:(R)" | Out-Null
Stop-Transcript | Out-Null
Start-Sleep 1
Remove-Item -LiteralPath $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue
