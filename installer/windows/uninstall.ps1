<#
.SYNOPSIS
  Removes Hy2 Browser Proxy (native host registration, files). The Firefox add-on
  itself must be removed in about:addons.
#>
[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Hy2BrowserProxy')
)

$ErrorActionPreference = 'Stop'
$regKey = 'HKCU:\Software\Mozilla\NativeMessagingHosts\hy2host'

Write-Host '==> Stopping running processes'
Get-Process -Name 'hy2host', 'sing-box' -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith($InstallDir, [StringComparison]::OrdinalIgnoreCase) } |
    Stop-Process -Force
Start-Sleep -Milliseconds 300

Write-Host '==> Removing registry entry'
if (Test-Path -Path $regKey) { Remove-Item -Path $regKey -Recurse -Force }
$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Hy2BrowserProxy'
if (Test-Path -Path $uninstallKey) { Remove-Item -Path $uninstallKey -Recurse -Force }

if (Test-Path -LiteralPath $InstallDir) {
    # Never recursively delete a directory that is not ours.
    $ours = (Test-Path -LiteralPath (Join-Path $InstallDir 'hy2host.exe')) -or
            (Test-Path -LiteralPath (Join-Path $InstallDir 'hy2host.json'))
    if (-not $ours) { throw "$InstallDir does not look like a Hy2 Browser Proxy install; not deleting it." }

    Write-Host "==> Removing $InstallDir"
    $self = $MyInvocation.MyCommand.Path
    $insideInstall = $self -and $self.StartsWith($InstallDir, [StringComparison]::OrdinalIgnoreCase)
    if ($insideInstall) {
        # We are running from the directory being removed: let a detached shell finish the job.
        $escaped = $InstallDir.Replace("'", "''")
        $template = 'for ($i = 0; $i -lt 10; $i++) { try { Remove-Item -LiteralPath ''@DIR@'' -Recurse -Force -ErrorAction Stop; break } catch { Start-Sleep -Seconds 1 } }'
        $cmd = 'Start-Sleep -Seconds 2; ' + $template.Replace('@DIR@', $escaped)
        Start-Process -FilePath 'powershell.exe' -WindowStyle Hidden `
            -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command', $cmd)
    } else {
        Remove-Item -LiteralPath $InstallDir -Recurse -Force
    }
}

Write-Host 'Done. Remove the add-on in Firefox: about:addons.' -ForegroundColor Green
