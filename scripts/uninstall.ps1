# uninstall.ps1 - Remove the Stratum supervisor service.
#
# Run from an elevated PowerShell prompt:
#
#   .\uninstall.ps1            # remove the service and program files, KEEP data
#   .\uninstall.ps1 -Purge     # also delete the license, databases and accounts
#
# Data is kept by default. The config directory holds license.jwt, which is
# tied to this instance ID and is not re-issued on demand — deleting it means
# re-provisioning with a fresh code.

param(
    [string]$InstallDir = (Join-Path $env:ProgramFiles "ecoLogik\Stratum"),
    [string]$DataDir    = (Join-Path $env:ProgramData "ecoLogik\Stratum\data"),
    [string]$ConfigDir  = (Join-Path $env:ProgramData "ecoLogik\Stratum\config"),
    [switch]$Purge
)

$ErrorActionPreference = "Stop"
$ServiceName = "BASSupervisor"

$id = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = New-Object Security.Principal.WindowsPrincipal($id)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "This script must be run from an elevated (Administrator) PowerShell prompt."
}

$svc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
$exe = Join-Path $InstallDir "supervisor.exe"

if ($svc) {
    if ($svc.Status -ne "Stopped") {
        Write-Host "Stopping service..."
        Stop-Service -Name $ServiceName -Force
        $svc.WaitForStatus("Stopped", "00:00:30")
    }
    if (Test-Path $exe) {
        & $exe -service uninstall
    } else {
        # Binary already gone; fall back to the SCM directly.
        & sc.exe delete $ServiceName | Out-Null
    }
    Write-Host "Service removed"
} else {
    Write-Host "Service not installed - nothing to stop"
}

if (Test-Path $InstallDir) {
    Remove-Item -Recurse -Force $InstallDir
    Write-Host "Removed $InstallDir"
}

if ($Purge) {
    foreach ($dir in @($DataDir, $ConfigDir)) {
        if (Test-Path $dir) {
            Remove-Item -Recurse -Force $dir
            Write-Host "Purged $dir"
        }
    }
    Write-Host ""
    Write-Host "License, databases and local accounts deleted." -ForegroundColor Yellow
    Write-Host "Reinstalling will require a new provisioning code."
} else {
    Write-Host ""
    Write-Host "Kept:"
    Write-Host "  $DataDir"
    Write-Host "  $ConfigDir"
    Write-Host "Reinstalling over these picks up the existing license and project."
    Write-Host "Pass -Purge to delete them."
}
