# Install home-remote-agent as a Windows service running as LocalSystem
# (works before login). Run elevated PowerShell.
# Usage: .\install-windows.ps1 -Binary .\home-remote-agent-windows-amd64.exe
param(
    [Parameter(Mandatory = $true)]
    [string]$Binary
)

$ErrorActionPreference = "Stop"
if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
        [Security.Principal.WindowsBuiltInRole]::Administrator)) {
    Write-Error "Run this script from an elevated PowerShell."
}

$destDir = Join-Path $env:ProgramFiles "HomeRemoteAgent"
$cfgDir = Join-Path $env:ProgramData "HomeRemoteAgent"
New-Item -ItemType Directory -Force -Path $destDir | Out-Null
New-Item -ItemType Directory -Force -Path $cfgDir | Out-Null

$destBin = Join-Path $destDir "home-remote-agent.exe"
Copy-Item -Force $Binary $destBin

$cfg = Join-Path $cfgDir "config.json"
if (-not (Test-Path $cfg)) {
    & $destBin --write-example-config $cfg
    Write-Host "Wrote $cfg — edit the token (and hmacSecret) before starting the service."
}

# Inbound TCP 9843 (needed especially while Ethernet is still a Public profile)
$ruleName = "Home Remote Agent (9843/tcp)"
if (-not (Get-NetFirewallRule -DisplayName $ruleName -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -DisplayName $ruleName -Direction Inbound -Protocol TCP -LocalPort 9843 -Action Allow -Profile Any | Out-Null
    Write-Host "Firewall: allowed inbound TCP 9843 on all profiles."
}

# kardianos/service install
& $destBin --config $cfg --service install
# Default install may not set LocalSystem explicitly; re-set to be sure:
sc.exe config HomeRemoteAgent obj= LocalSystem start= auto | Out-Null

Write-Host "Installed. After editing $cfg :"
Write-Host "  Start-Service HomeRemoteAgent"
Write-Host "  Get-Service HomeRemoteAgent"
