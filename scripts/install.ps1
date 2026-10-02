# install.ps1 - Install the Stratum supervisor as a Windows service.
#
# Run from an elevated PowerShell prompt in the folder this script was
# extracted to (supervisor.exe must be beside it):
#
#   .\install.ps1
#   .\install.ps1 -Addr ":9000"          # different port
#
# Safe to re-run to upgrade: the service is stopped, the binary replaced, and
# the service re-registered. Data and configuration live outside the install
# directory and are never touched.

param(
    [string]$InstallDir = (Join-Path $env:ProgramFiles "ecoLogik\Stratum"),
    [string]$DataDir    = (Join-Path $env:ProgramData "ecoLogik\Stratum\data"),
    [string]$ConfigDir  = (Join-Path $env:ProgramData "ecoLogik\Stratum\config"),
    [string]$Addr       = ":8080"
)

$ErrorActionPreference = "Stop"
$ServiceName = "BASSupervisor"

function Assert-Admin {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($id)
    if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw "This script must be run from an elevated (Administrator) PowerShell prompt."
    }
}

Assert-Admin

$source = Join-Path $PSScriptRoot "supervisor.exe"
if (-not (Test-Path $source)) {
    throw "supervisor.exe not found next to this script ($PSScriptRoot)."
}

Write-Host "Installing Stratum supervisor"
Write-Host "  Program  : $InstallDir"
Write-Host "  Data     : $DataDir"
Write-Host "  Config   : $ConfigDir"
Write-Host "  Listen   : $Addr (HTTPS)"
Write-Host ""

$existing = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
if ($existing) {
    Write-Host "Existing service found - stopping for upgrade..."
    if ($existing.Status -ne "Stopped") {
        Stop-Service -Name $ServiceName -Force
        $existing.WaitForStatus("Stopped", "00:00:30")
    }
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
New-Item -ItemType Directory -Force -Path $DataDir    | Out-Null
New-Item -ItemType Directory -Force -Path $ConfigDir  | Out-Null

$target = Join-Path $InstallDir "supervisor.exe"
Copy-Item $source $target -Force
Write-Host "Copied supervisor.exe"

# The SCM launches the service with exactly the arguments recorded at install
# time, so an upgrade that changes them has to re-register rather than just
# swap the binary. Data and config are outside the install dir, so this is
# non-destructive.
#
# -data is passed explicitly and deliberately. Left to its default the runtime
# uses %APPDATA%, which under the LocalSystem service account resolves inside
# C:\Windows\System32\config\systemprofile - a place nobody thinks to look for
# their databases and nobody thinks to back up.
if ($existing) {
    & $target -service uninstall | Out-Null
    Start-Sleep -Seconds 1
}

& $target -service install -data $DataDir -config $ConfigDir -addr $Addr
if ($LASTEXITCODE -ne 0) { throw "service install failed with exit code $LASTEXITCODE" }

Start-Service -Name $ServiceName
(Get-Service -Name $ServiceName).WaitForStatus("Running", "00:00:30")
Write-Host "Service started"

# Confirm it is actually serving, not just running. The certificate is
# self-signed on first boot, so validation is bypassed for this one local check.
$port = $Addr.Split(":")[-1]
if (-not $port) { $port = "8080" }
$url = "https://localhost:$port/api/v1/health"

$originalCallback = [Net.ServicePointManager]::ServerCertificateValidationCallback
try {
    [Net.ServicePointManager]::ServerCertificateValidationCallback = { $true }
    $health = $null
    foreach ($attempt in 1..10) {
        try {
            $health = Invoke-RestMethod -Uri $url -TimeoutSec 5
            break
        } catch {
            Start-Sleep -Seconds 2
        }
    }
} finally {
    [Net.ServicePointManager]::ServerCertificateValidationCallback = $originalCallback
}

Write-Host ""
if ($health) {
    Write-Host "Stratum is running." -ForegroundColor Green
    Write-Host "  Version : $($health.version)"
    Write-Host "  Mode    : $($health.mode)"
    Write-Host ""
    if ($health.mode -eq "provisioning") {
        Write-Host "This instance is not activated yet. Open the address below and complete"
        Write-Host "the activation wizard (Stratum sign-in, then the on-site account, then"
        Write-Host "your provisioning code)."
    }
} else {
    Write-Host "Service is running but did not answer on $url yet." -ForegroundColor Yellow
    Write-Host "Give it a few seconds and refresh, or see the troubleshooting section of INSTALL.md."
}

Write-Host ""
Write-Host "  Open: https://localhost:$port/"
Write-Host ""
Write-Host "Your browser will warn about the certificate on first connect. That is"
Write-Host "expected - the supervisor generates its own. See INSTALL.md."
