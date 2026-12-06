# rambo-job.ps1 - run a local AI/coding command on Desktop PC while telling the
# home-remote agent "job active" (so Desktop PC never auto-sleeps mid-job).
# Usage:  & 'C:\Program Files\HomeRemoteAgent\rambo-job.ps1' -Name refactor -Heavy -- opencode run "..."
#         & 'C:\Program Files\HomeRemoteAgent\rambo-job.ps1' -AiMode -Name x -- <cmd>   (also closes non-essential apps if you're away)
param(
  [string]$Name = 'local-ai-job',
  [int]$TtlMin = 60,
  [switch]$Heavy,
  [switch]$AiMode,
  [Parameter(ValueFromRemainingArguments = $true)][string[]]$Cmd
)
$base = 'http://127.0.0.1:9843'
if ($Cmd -and $Cmd[0] -eq '--') { $Cmd = $Cmd[1..($Cmd.Count-1)] }
if (-not $Cmd) { Write-Error 'no command given'; exit 2 }
function Post($path, $obj) { try { Invoke-RestMethod -Method Post -Uri "$base$path" -Body ($obj | ConvertTo-Json -Compress) -ContentType 'application/json' -TimeoutSec 60 } catch { $null } }
if ($AiMode) { $r = Post '/ai/mode' @{ dryRun = $false }; if ($r.skipped) { Write-Host "ai-mode skipped: $($r.skipped)" } }
$h = Invoke-RestMethod "$base/health" -TimeoutSec 10 -ErrorAction SilentlyContinue
if ($h -and ($h.thermal -eq 'paused' -or $h.thermal -eq 'stopped')) { Write-Host "Desktop PC is cooling down ($($h.thermal)); waiting..."; while ($true) { Start-Sleep 30; $h = Invoke-RestMethod "$base/health" -TimeoutSec 10; if ($h.thermal -eq 'normal' -or $h.thermal -eq 'warn') { break } } }
$job = Post '/job/start' @{ name = $Name; ttlMin = $TtlMin; heavy = [bool]$Heavy }
$exe = $Cmd[0]; $args2 = @(); if ($Cmd.Count -gt 1) { $args2 = $Cmd[1..($Cmd.Count-1)] }
try {
  $p = Start-Process -FilePath $exe -ArgumentList $args2 -NoNewWindow -PassThru
  while (-not $p.WaitForExit(300000)) { if ($job) { Post '/job/heartbeat' @{ id = $job.id; ttlMin = $TtlMin } | Out-Null } }
  $code = $p.ExitCode
} finally {
  if ($job) { Post '/job/end' @{ id = $job.id } | Out-Null }
}
exit $code
