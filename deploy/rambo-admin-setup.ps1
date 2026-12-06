# Desktop PC one-shot elevated setup. Run via: Start-Process powershell -Verb RunAs ...
# Logs to $Stage\admin-setup.log. Never writes the RustDesk password to the log.
$ErrorActionPreference = 'Continue'
$Stage   = 'C:\Users\youruser\home-remote-setup'
$Log     = Join-Path $Stage 'admin-setup.log'
$HbbsLan = '192.168.1.51'
$HbbsKey = 'YOUR_HBBS_PUBLIC_KEY'   # hbbs id_ed25519.pub (public)
Start-Transcript -Path $Log -Force | Out-Null
function Step($n) { Write-Output ("=== {0} ({1}) ===" -f $n, (Get-Date -Format 'HH:mm:ss')) }

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
Write-Output "IsAdmin=$isAdmin"
if (-not $isAdmin) { Stop-Transcript | Out-Null; exit 2 }

Step 'Fast Startup off'
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power' -Name HiberbootEnabled -Value 0 -Type DWord
Write-Output ("HiberbootEnabled=" + (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power').HiberbootEnabled)

Step 'Network profile -> Private'
try { Set-NetConnectionProfile -InterfaceAlias 'Ethernet' -NetworkCategory Private -ErrorAction Stop } catch { Write-Output "profile: $_" }
Get-NetConnectionProfile -InterfaceAlias 'Ethernet' | Format-Table InterfaceAlias, Name, NetworkCategory -AutoSize | Out-String | Write-Output

Step 'Firewall rules'
$remote = @('LocalSubnet', '100.64.0.0/10')
if (-not (Get-NetFirewallRule -DisplayName 'HomeRemote ICMPv4 Echo (LAN+Tailscale)' -ErrorAction SilentlyContinue)) {
  New-NetFirewallRule -DisplayName 'HomeRemote ICMPv4 Echo (LAN+Tailscale)' -Direction Inbound -Protocol ICMPv4 -IcmpType 8 -RemoteAddress $remote -Action Allow -Profile Any | Out-Null
}
if (-not (Get-NetFirewallRule -DisplayName 'HomeRemote Agent 9843 (LAN+Tailscale)' -ErrorAction SilentlyContinue)) {
  New-NetFirewallRule -DisplayName 'HomeRemote Agent 9843 (LAN+Tailscale)' -Direction Inbound -Protocol TCP -LocalPort 9843 -RemoteAddress $remote -Action Allow -Profile Any | Out-Null
}
Get-NetFirewallRule -DisplayName 'HomeRemote*' | Format-Table DisplayName, Enabled, Direction, Action -AutoSize | Out-String | Write-Output

Step 'RustDesk install'
$rdDir = "$env:ProgramFiles\RustDesk"
$rdExe = Join-Path $rdDir 'rustdesk.exe'
if (-not (Test-Path $rdExe)) {
  $sig = Get-AuthenticodeSignature (Join-Path $Stage 'rustdesk-setup.exe')
  Write-Output "installer signature: $($sig.Status)"
  if ($sig.Status -ne 'Valid') { Write-Output 'ABORT: bad signature'; Stop-Transcript | Out-Null; exit 3 }
  Start-Process -FilePath (Join-Path $Stage 'rustdesk-setup.exe') -ArgumentList '--silent-install'
  $t = 0; while (-not (Test-Path $rdExe) -and $t -lt 90) { Start-Sleep 2; $t += 2 }
  Start-Sleep 15
}
Write-Output ("rustdesk.exe present: " + (Test-Path $rdExe))
Set-Location $rdDir
if (-not (Get-Service -Name 'Rustdesk' -ErrorAction SilentlyContinue)) {
  Start-Process -FilePath $rdExe -ArgumentList '--install-service' -Wait
  Start-Sleep 10
}
$svc = Get-Service -Name 'Rustdesk' -ErrorAction SilentlyContinue
if ($svc -and $svc.Status -ne 'Running') { Start-Service Rustdesk; Start-Sleep 5 }
Get-Service Rustdesk | Format-Table Name, Status, StartType -AutoSize | Out-String | Write-Output

Step 'RustDesk server config'
$json = '{{"key":"{0}","host":"{1}","api":"","relay":""}}' -f $HbbsKey, $HbbsLan
$b64  = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($json)).TrimEnd('=').Replace('+','-').Replace('/','_')
$cfg  = -join ($b64.ToCharArray()[($b64.Length-1)..0])
& $rdExe --config $cfg | Out-Null
Start-Sleep 2
& $rdExe --option verification-method use-permanent-password | Out-Null
& $rdExe --option approve-mode password | Out-Null
Start-Sleep 2
Write-Output ("custom-rendezvous-server=" + (& $rdExe --option custom-rendezvous-server))
Write-Output ("key set=" + ((& $rdExe --option key) -eq $HbbsKey))
Write-Output ("verification-method=" + (& $rdExe --option verification-method))
Write-Output ("approve-mode=" + (& $rdExe --option approve-mode))

Step 'RustDesk permanent password (not logged)'
$chars = (48..57) + (65..90) + (97..122)
$bytes = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
$pw = -join ($bytes[0..23] | ForEach-Object { [char]$chars[$_ % $chars.Count] })
& $rdExe --password $pw | Out-Null
$pwFile = Join-Path $Stage 'rustdesk-pw.txt'
Set-Content -Path $pwFile -Value $pw -NoNewline -Encoding ascii
& icacls $pwFile /inheritance:r /grant:r "youruser:(R,D)" "SYSTEM:(F)" "Administrators:(F)" | Out-Null
Remove-Variable pw
Write-Output "password length written: $((Get-Item $pwFile).Length)"
Start-Sleep 5
$id = ((& $rdExe --get-id) | Out-String).Trim()
Set-Content -Path (Join-Path $Stage 'rustdesk-id.txt') -Value $id -Encoding ascii
Write-Output "RustDesk ID: $id"

Step 'Home Remote Agent (service, SYSTEM)'
$ad = "$env:ProgramFiles\HomeRemoteAgent"; $cd = "$env:ProgramData\HomeRemoteAgent"
New-Item -ItemType Directory -Force -Path $ad, $cd | Out-Null
Copy-Item -Force (Join-Path $Stage 'home-remote-agent-windows-amd64.exe') (Join-Path $ad 'home-remote-agent.exe')
$tok = (Get-Content (Join-Path $Stage 'agent-token.txt') -Raw).Trim()
$agentCfg = [ordered]@{ listen='0.0.0.0:9843'; token=$tok; hmacSecret=''; tlsCert=''; tlsKey='';
  allowCIDRs=@('192.168.1.0/24','100.64.0.0/10','127.0.0.1/32','::1/128') } | ConvertTo-Json
$cfgPath = Join-Path $cd 'config.json'
[IO.File]::WriteAllText($cfgPath, $agentCfg, (New-Object Text.UTF8Encoding($false)))
& icacls $cfgPath /inheritance:r /grant:r "SYSTEM:(F)" "Administrators:(F)" | Out-Null
Remove-Variable tok
Remove-Item (Join-Path $Stage 'agent-token.txt') -Force
if (-not (Get-Service HomeRemoteAgent -ErrorAction SilentlyContinue)) {
  & (Join-Path $ad 'home-remote-agent.exe') --config $cfgPath --service install
}
& sc.exe config HomeRemoteAgent obj= LocalSystem start= auto | Out-Null
& sc.exe failure HomeRemoteAgent reset= 86400 actions= restart/5000/restart/5000/restart/5000 | Out-Null
Start-Service HomeRemoteAgent -ErrorAction SilentlyContinue
Start-Sleep 3
Get-Service HomeRemoteAgent | Format-Table Name, Status, StartType -AutoSize | Out-String | Write-Output

Step 'NIC: EEE / Green Ethernet / power saving / pattern wake off'
foreach ($kv in @(@('*EEE','0'), @('EnableGreenEthernet','0'), @('PowerSavingMode','0'), @('*WakeOnPattern','0'))) {
  try { Set-NetAdapterAdvancedProperty -Name 'Ethernet' -RegistryKeyword $kv[0] -RegistryValue $kv[1] -NoRestart -ErrorAction Stop; Write-Output "set $($kv[0])=$($kv[1])" } catch { Write-Output "skip $($kv[0]): $_" }
}
Get-NetAdapterAdvancedProperty -Name 'Ethernet' | Where-Object DisplayName -match 'Wake|Magic|Shutdown|Energy|Green|Power' | Format-Table DisplayName, DisplayValue -AutoSize | Out-String | Write-Output
Write-Output 'NOTE: NIC changes use -NoRestart (avoids dropping the link now); they apply at next link reset/reboot.'

Step 'DONE'
Stop-Transcript | Out-Null
