# Desktop PC one-shot elevated fix (2026-12-02).
# Run via: Start-Process powershell -Verb RunAs ...
# Logs to C:\Users\youruser\home-remote-setup\admin-fix-2026-12-02.log
# Never writes the RustDesk password to the log or leaves it on disk.
$ErrorActionPreference = 'Continue'
$Stage   = 'C:\Users\youruser\home-remote-setup'
$Log     = Join-Path $Stage 'admin-fix-2026-12-02.log'
$HbbsLan = '192.168.1.51'
$HbbsKey = 'YOUR_HBBS_PUBLIC_KEY'
$PwFile  = 'C:\Users\youruser\AppData\Local\Temp\rd-new-pw.txt'
$OldPw   = Join-Path $Stage 'rustdesk-pw.txt'
$rdDir   = Join-Path $env:ProgramFiles 'RustDesk'
$rdExe   = Join-Path $rdDir 'rustdesk.exe'

New-Item -ItemType Directory -Force -Path $Stage | Out-Null
Start-Transcript -Path $Log -Force | Out-Null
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

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
Write-Output "IsAdmin=$isAdmin"
if (-not $isAdmin) { Stop-Transcript | Out-Null; exit 2 }

# ----- 3/5 later; first hygiene + RustDesk -----
Step 'Securely delete old rustdesk-pw.txt'
SecureDelete $OldPw

Step 'RustDesk service reinstall'
if (-not (Test-Path $rdExe)) { Write-Output "ABORT: rustdesk.exe missing at $rdExe"; Stop-Transcript | Out-Null; exit 3 }
$sig = Get-AuthenticodeSignature $rdExe
Write-Output "rustdesk.exe signature: $($sig.Status) $($sig.SignerCertificate.Subject)"
Set-Location $rdDir

# Lengthen SCM start timeout (takes effect after next reboot). Delayed-auto helps this boot.
$ctrl = 'HKLM:\SYSTEM\CurrentControlSet\Control'
$cur = (Get-ItemProperty $ctrl -Name ServicesPipeTimeout -ErrorAction SilentlyContinue).ServicesPipeTimeout
Write-Output "ServicesPipeTimeout current=$cur"
if (-not $cur -or $cur -lt 60000) {
  New-ItemProperty -Path $ctrl -Name ServicesPipeTimeout -PropertyType DWord -Value 60000 -Force | Out-Null
  Write-Output "ServicesPipeTimeout set to 60000 (effective after reboot)"
}

function Get-RdService { Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '(?i)^rustdesk' -or $_.DisplayName -match '(?i)rustdesk' } }

$existing = Get-RdService
if ($existing) {
  Write-Output ("existing service: {0} status={1} start={2}" -f $existing.Name, $existing.Status, $existing.StartType)
  try { Stop-Service -Name $existing.Name -Force -ErrorAction Stop; Start-Sleep 3 } catch { Write-Output "stop: $_" }
} else {
  Write-Output "no existing RustDesk service"
}

Write-Output "running --install-service"
$inst = & $rdExe --install-service 2>&1 | Out-String
Write-Output ("install-service output: " + $inst.Trim())
Start-Sleep 8

$svc = Get-RdService
if (-not $svc) {
  Write-Output "service still missing; trying uninstall+install"
  & $rdExe --uninstall-service 2>&1 | Out-String | ForEach-Object { Write-Output $_.Trim() }
  Start-Sleep 3
  & $rdExe --install-service 2>&1 | Out-String | ForEach-Object { Write-Output $_.Trim() }
  Start-Sleep 10
  $svc = Get-RdService
}
if (-not $svc) {
  Write-Output "ABORT: RustDesk service did not register"
  Stop-Transcript | Out-Null
  exit 4
}
$svcName = $svc.Name
Write-Output "service name=$svcName display=$($svc.DisplayName)"
& sc.exe config $svcName start= delayed-auto | Out-String | ForEach-Object { Write-Output $_.Trim() }
& sc.exe failure $svcName reset= 86400 actions= restart/5000/restart/10000/restart/30000 | Out-String | ForEach-Object { Write-Output $_.Trim() }

function Start-RdService {
  for ($i = 1; $i -le 5; $i++) {
    $s = Get-Service -Name $svcName
    Write-Output ("start attempt {0}: status={1}" -f $i, $s.Status)
    if ($s.Status -eq 'Running') { return $true }
    try { Start-Service -Name $svcName -ErrorAction Stop } catch { Write-Output "start error: $_" }
    Start-Sleep 12
  }
  return ((Get-Service -Name $svcName).Status -eq 'Running')
}
$started = Start-RdService
Write-Output "service running after install=$started"

Step 'RustDesk server config + password'
function RunRd([string[]]$a) {
  $o = (& $rdExe @a 2>&1 | Out-String).Trim()
  return $o
}
# Official import string (reversed url-safe b64 of {"key","host","api","relay"})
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
  Write-Output "ABORT: password temp file missing; not leaving a password on this machine"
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
if (-not (Start-RdService)) { Write-Output "WARN: service not running after config" }

$id = RunRd @('--get-id')
Write-Output "RustDesk ID: $id"
Write-Output "ID matches YOUR_RUSTDESK_ID: $($id -eq 'YOUR_RUSTDESK_ID')"
Write-Output ("final custom-rendezvous-server=" + (RunRd @('--option','custom-rendezvous-server')))
Write-Output ("final key match=" + ((RunRd @('--option','key')) -eq $HbbsKey))
Write-Output ("final verification-method=" + (RunRd @('--option','verification-method')))
Write-Output ("final approve-mode=" + (RunRd @('--option','approve-mode')))
Get-Service -Name $svcName | Format-Table Name, Status, StartType -AutoSize | Out-String | Write-Output
Get-CimInstance Win32_Service -Filter "Name='$svcName'" | Select-Object Name, State, StartMode, PathName, StartName | Format-List | Out-String | Write-Output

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
# Show any other 9843 inbound allows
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
if (Test-Path 'C:\Users\youruser\sec-audit') {
  try { Remove-Item 'C:\Users\youruser\sec-audit' -Recurse -Force; Write-Output 'removed sec-audit' } catch { Write-Output "sec-audit remove: $_" }
} else { Write-Output 'sec-audit already gone' }
# leftover pw file if still present
SecureDelete $PwFile
Get-ChildItem $env:TEMP -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(rd-new-pw|a[1-6]\.ps1|o[1-6]\.txt)' } | ForEach-Object { SecureDelete $_.FullName }

Step 'DONE'
# Allow the non-admin account to read the log
& icacls $Log /grant:r "youruser:(R)" | Out-Null
Stop-Transcript | Out-Null
# Remove this script last (after transcript closed)
Start-Sleep 1
Remove-Item -LiteralPath $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue
