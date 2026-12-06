# Re-apply RustDesk options + permanent password now that the service is up. Logs to rustdesk-retry.log (no password).
$Stage='C:\Users\youruser\home-remote-setup'; $Log="$Stage\rustdesk-retry.log"
Start-Transcript -Path $Log -Force | Out-Null
$rdExe="$env:ProgramFiles\RustDesk\rustdesk.exe"; Set-Location (Split-Path $rdExe)
$isAdmin=([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
"IsAdmin=$isAdmin"; if(-not $isAdmin){Stop-Transcript|Out-Null;exit 2}
$key='YOUR_HBBS_PUBLIC_KEY'
function RunRd([string[]]$a){ $o=(& $rdExe @a 2>&1 | Out-String).Trim(); return $o }
"service: " + (Get-Service Rustdesk).Status
"id: " + (RunRd @('--get-id'))
foreach($pair in @(@('custom-rendezvous-server','192.168.1.51'),@('key',$key),@('verification-method','use-permanent-password'),@('approve-mode','password'))){
  $r=RunRd @('--option',$pair[0],$pair[1]); Start-Sleep 1
  $v=RunRd @('--option',$pair[0]); "{0} -> set-out=[{1}] readback-matches={2}" -f $pair[0],$r,($v -eq $pair[1])
}
$pw=(Get-Content "$Stage\rustdesk-pw.txt" -Raw).Trim()
$r=RunRd @('--password',$pw); Remove-Variable pw
"password set output: [$r]"
Start-Sleep 3
"final custom-rendezvous-server=" + (RunRd @('--option','custom-rendezvous-server'))
"final verification-method=" + (RunRd @('--option','verification-method'))
"final approve-mode=" + (RunRd @('--option','approve-mode'))
Restart-Service Rustdesk -ErrorAction SilentlyContinue; Start-Sleep 8
"service after restart: " + (Get-Service Rustdesk).Status
"id: " + (RunRd @('--get-id'))
Stop-Transcript | Out-Null
