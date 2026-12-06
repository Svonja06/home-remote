# Non-admin launcher: one UAC prompt, waits for the elevated fix to finish.
$Fix = 'C:\Users\youruser\home-remote-setup\rambo-admin-fix.ps1'
if (-not (Test-Path $Fix)) { Write-Output "missing $Fix"; exit 1 }
$p = Start-Process -FilePath powershell.exe -Verb RunAs -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-File',$Fix) -PassThru -Wait
Write-Output ("elevated exit=" + $p.ExitCode)
$log = 'C:\Users\youruser\home-remote-setup\admin-fix-2026-12-02.log'
if (Test-Path $log) { Write-Output "log bytes=$((Get-Item $log).Length)" } else { Write-Output "log not yet readable" }
