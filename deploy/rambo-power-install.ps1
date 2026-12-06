# Desktop PC power & health install (2026-12-05). Run ELEVATED from C:\Users\youruser\home-remote-setup\rambo-power
# Log: C:\Users\youruser\home-remote-setup\rambo-power-install.log (no secrets are printed)
$ErrorActionPreference = 'Continue'
$Here = Split-Path -Parent $MyInvocation.MyCommand.Path
$Log  = 'C:\Users\youruser\home-remote-setup\rambo-power-install.log'
Start-Transcript -Path $Log -Force | Out-Null
function Step($n) { Write-Output ("=== {0} ({1}) ===" -f $n, (Get-Date -Format 'HH:mm:ss')) }
$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
Write-Output "IsAdmin=$isAdmin"
if (-not $isAdmin) { Stop-Transcript | Out-Null; exit 2 }

$Dest = Join-Path $env:ProgramFiles 'HomeRemoteAgent'
$Cfg  = 'C:\ProgramData\HomeRemoteAgent\config.json'

Step 'PawnIO driver (CPU temperature access for LibreHardwareMonitorLib)'
$pawn = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\PawnIO' -ErrorAction SilentlyContinue
if ($pawn) { Write-Output "PawnIO already installed: $($pawn.DisplayVersion)" } else {
  $sig = Get-AuthenticodeSignature (Join-Path $Here 'PawnIO_setup.exe')
  Write-Output "PawnIO_setup signature: $($sig.Status) $($sig.SignerCertificate.Subject)"
  if ($sig.Status -eq 'Valid') {
    $p = Start-Process -FilePath (Join-Path $Here 'PawnIO_setup.exe') -ArgumentList '-install','-silent' -Wait -PassThru
    Write-Output "PawnIO install exit=$($p.ExitCode) (3010 = reboot required)"
  } else { Write-Output 'SKIP PawnIO: signature not valid' }
}

Step 'NIC wake settings'
$nic = Get-NetAdapter -Physical | Where-Object { $_.MacAddress -eq 'AA-BB-CC-DD-EE-FF' }
if ($nic) {
  Get-NetAdapterPowerManagement -Name $nic.Name | Format-List WakeOnMagicPacket,WakeOnPattern,DeviceSleepOnDisconnect,AllowComputerToTurnOffDevice | Out-String | Write-Output
  Set-NetAdapterPowerManagement -Name $nic.Name -WakeOnMagicPacket Enabled -WakeOnPattern Disabled -ErrorAction SilentlyContinue
  foreach ($kv in @(@('Wake on Magic Packet','Enabled'),@('Shutdown Wake-On-Lan','Enabled'),@('Wake on pattern match','Disabled'),@('Energy-Efficient Ethernet','Disabled'),@('Green Ethernet','Disabled'))) {
    try { Set-NetAdapterAdvancedProperty -Name $nic.Name -DisplayName $kv[0] -DisplayValue $kv[1] -NoRestart -ErrorAction Stop } catch { Write-Output "adv $($kv[0]): $_" }
  }
  powercfg /deviceenablewake "$($nic.InterfaceDescription)" 2>&1 | Write-Output
  # "Only allow a magic packet to wake the computer"
  $key = Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}' -ErrorAction SilentlyContinue | Where-Object { (Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue).NetCfgInstanceId -eq $nic.InterfaceGuid }
  if ($key) { $pnp = (Get-ItemProperty $key.PSPath).PnPCapabilities; Write-Output "PnPCapabilities=$pnp (24/0x18 would block wake)" }
  Get-NetAdapterPowerManagement -Name $nic.Name | Format-List WakeOnMagicPacket,WakeOnPattern | Out-String | Write-Output
} else { Write-Output 'Ethernet NIC with MAC AA-BB-CC-DD-EE-FF not found' }
Write-Output ("HiberbootEnabled (Fast Startup) = " + (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power').HiberbootEnabled)
powercfg /devicequery wake_armed | Write-Output

Step 'Compile rambo-sensors.exe'
$csc = 'C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$sd  = Join-Path $Here 'sensors'
Push-Location $sd
$fx = 'C:\Windows\Microsoft.NET\Framework64\v4.0.30319'
& $csc /nologo /optimize+ /platform:x64 /target:exe /out:rambo-sensors.exe /reference:LibreHardwareMonitorLib.dll "/reference:$fx\netstandard.dll" rambo-sensors.cs 2>&1 | Write-Output
if (-not (Test-Path rambo-sensors.exe)) {
  & $csc /nologo /optimize+ /platform:x64 /target:exe /out:rambo-sensors.exe /reference:LibreHardwareMonitorLib.dll "/reference:$fx\WPF\netstandard.dll" rambo-sensors.cs 2>&1 | Write-Output
}
Pop-Location

Step 'Agent upgrade'
$old = Join-Path $Dest 'home-remote-agent.exe'
$bak = Join-Path $Dest 'home-remote-agent.prev.exe'
Copy-Item -Force $old $bak
Stop-Service HomeRemoteAgent -Force
Start-Sleep 2
Copy-Item -Force (Join-Path $Here 'home-remote-agent.exe') $old
New-Item -ItemType Directory -Force (Join-Path $Dest 'sensors') | Out-Null
Copy-Item -Force (Join-Path $sd '*') (Join-Path $Dest 'sensors')
Remove-Item -Force (Join-Path $Dest 'sensors\rambo-sensors.cs') -ErrorAction SilentlyContinue
Copy-Item -Force (Join-Path $Here 'rambo-job.ps1') $Dest
Start-Service HomeRemoteAgent
Start-Sleep 4
$tok = (Get-Content $Cfg -Raw | ConvertFrom-Json).token
$ok = $false
for ($i=0; $i -lt 10 -and -not $ok; $i++) {
  try { $r = Invoke-RestMethod -Uri 'http://127.0.0.1:9843/status' -Headers @{Authorization = "Bearer $tok"} -TimeoutSec 5; $ok = $r.ok } catch { Start-Sleep 2 }
}
Write-Output "agent /status ok=$ok"
if (-not $ok) {
  Write-Output 'ROLLBACK to previous agent'
  Stop-Service HomeRemoteAgent -Force; Copy-Item -Force $bak $old; Start-Service HomeRemoteAgent
} else {
  Start-Sleep 25
  try { $h = Invoke-RestMethod -Uri 'http://127.0.0.1:9843/health' -Headers @{Authorization = "Bearer $tok"} -TimeoutSec 10
        Write-Output ("health: gpu {0}C {1}% cpu ok={2} {3}C err={4} presence idle={5}s fs={6} ollama up={7} decision={8}" -f $h.sample.gpu.tempC,$h.sample.gpu.utilPct,$h.sample.cpu.ok,$h.sample.cpu.tempC,$h.sample.cpu.err,$h.sample.presence.idleSec,$h.sample.presence.fullscreen,$h.sample.ollama.up,$h.decision) } catch { Write-Output "health failed: $_" }
}
Remove-Variable tok
sc.exe failure HomeRemoteAgent reset= 86400 actions= restart/5000/restart/5000/restart/30000 | Write-Output
Stop-Transcript | Out-Null
