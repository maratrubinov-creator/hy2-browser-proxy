<#
.SYNOPSIS
  Per-user installer for Hy2 Browser Proxy (Windows, Firefox family). No admin rights needed.

.DESCRIPTION
  1. Copies hy2host.exe (and the unsigned .xpi, uninstall scripts) to %LOCALAPPDATA%\Hy2BrowserProxy.
  2. Gets sing-box.exe: from -SingBoxZip, or downloads a release from GitHub (SagerNet/sing-box).
  3. Writes the native-messaging manifest and registers it in
     HKCU\Software\Mozilla\NativeMessagingHosts\hy2host.

.PARAMETER SingBoxZip
  Path to a local sing-box Windows zip (offline install).
.PARAMETER SingBoxVersion
  "latest" (default) or a version such as 1.12.0. Ignored with -SingBoxZip.
.PARAMETER SingBoxSha256
  Expected SHA-256 of the sing-box zip; the install aborts on mismatch.
.PARAMETER SkipSingBox
  Do not touch sing-box.exe (you provide it yourself, in the install dir).
#>
[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Hy2BrowserProxy'),
    [string]$ExtensionId = 'hy2-browser@example.org',
    [string]$SingBoxZip,
    [string]$SingBoxVersion = 'latest',
    [string]$SingBoxSha256,
    [switch]$SkipSingBox
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with progress on PS 5.1
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$regKey = 'HKCU:\Software\Mozilla\NativeMessagingHosts\hy2host'

function Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

function Stop-Installed($dir) {
    # Files of a running previous install are locked; stop only processes from our directory.
    Get-Process -Name 'hy2host', 'sing-box' -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -and $_.Path.StartsWith($dir, [StringComparison]::OrdinalIgnoreCase) } |
        Stop-Process -Force
    Start-Sleep -Milliseconds 300
}

function Get-SingBoxArchive {
    if ($SingBoxZip) {
        if (-not (Test-Path -LiteralPath $SingBoxZip)) { throw "File not found: $SingBoxZip" }
        return (Resolve-Path -LiteralPath $SingBoxZip).Path
    }

    [Net.ServicePointManager]::SecurityProtocol =
        [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $arch = switch ($env:PROCESSOR_ARCHITECTURE) {
        'ARM64' { 'arm64' }
        'AMD64' { 'amd64' }
        'x86'   {
            if ($env:PROCESSOR_ARCHITEW6432 -eq 'AMD64') { 'amd64' }
            elseif ($env:PROCESSOR_ARCHITEW6432 -eq 'ARM64') { 'arm64' }
            else { '386' }
        }
        default { 'amd64' }
    }

    if ($SingBoxVersion -eq 'latest') {
        $api = 'https://api.github.com/repos/SagerNet/sing-box/releases/latest'
    } else {
        $api = "https://api.github.com/repos/SagerNet/sing-box/releases/tags/v$($SingBoxVersion.TrimStart('v'))"
    }
    Step "Looking up sing-box release ($SingBoxVersion, windows-$arch)"
    $rel = Invoke-RestMethod -Uri $api -Headers @{ 'User-Agent' = 'hy2-browser-installer' }
    $asset = $rel.assets |
        Where-Object { $_.name -match "^sing-box-[0-9.]+-windows-$arch\.zip$" } |
        Select-Object -First 1
    if (-not $asset) {
        throw "No windows-$arch zip in release $($rel.tag_name). Download sing-box manually and pass -SingBoxZip <file>."
    }

    $tmp = Join-Path $env:TEMP $asset.name
    Step "Downloading $($asset.name)"
    Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $tmp -UseBasicParsing
    return $tmp
}

function Install-SingBox($core) {
    $zip = Get-SingBoxArchive
    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash
    Write-Host "    sing-box archive SHA-256: $hash"
    if ($SingBoxSha256 -and ($hash -ne $SingBoxSha256)) {
        throw "SHA-256 mismatch for $zip (expected $SingBoxSha256)"
    }

    $tmpDir = Join-Path $env:TEMP ('hy2-singbox-' + [guid]::NewGuid().ToString('N'))
    try {
        Expand-Archive -LiteralPath $zip -DestinationPath $tmpDir -Force
        $exe = Get-ChildItem -LiteralPath $tmpDir -Recurse -Filter 'sing-box.exe' | Select-Object -First 1
        if (-not $exe) { throw 'sing-box.exe not found inside the archive' }
        # exe plus any DLLs shipped beside it
        Get-ChildItem -LiteralPath $exe.Directory.FullName -File |
            Where-Object { $_.Name -match '\.(exe|dll)$' } |
            ForEach-Object { Copy-Item -LiteralPath $_.FullName -Destination $InstallDir -Force }
    } finally {
        if (Test-Path -LiteralPath $tmpDir) { Remove-Item -LiteralPath $tmpDir -Recurse -Force }
    }
}

# ---------------------------------------------------------------- install

$hostSrc = Join-Path $here 'hy2host.exe'
if (-not (Test-Path -LiteralPath $hostSrc)) {
    throw "hy2host.exe not found next to install.ps1 ($here)"
}

Step "Installing to $InstallDir"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Stop-Installed $InstallDir

Copy-Item -LiteralPath $hostSrc -Destination (Join-Path $InstallDir 'hy2host.exe') -Force
foreach ($f in 'hy2-browser.xpi', 'uninstall.ps1', 'uninstall.cmd') {
    $p = Join-Path $here $f
    if (Test-Path -LiteralPath $p) { Copy-Item -LiteralPath $p -Destination $InstallDir -Force }
}

$core = Join-Path $InstallDir 'sing-box.exe'
$explicit = $PSBoundParameters.ContainsKey('SingBoxZip') -or $PSBoundParameters.ContainsKey('SingBoxVersion')
if (-not $SkipSingBox -and ($explicit -or -not (Test-Path -LiteralPath $core))) {
    Install-SingBox $core
}
if (Test-Path -LiteralPath $core) {
    try {
        $ver = (& $core version 2>&1 | Select-Object -First 1)
        Write-Host "    $ver"
    } catch {
        Write-Warning "sing-box.exe did not start ($($_.Exception.Message)). Antivirus may have blocked it."
    }
} else {
    Write-Warning "sing-box.exe is missing in $InstallDir - put it there before connecting."
}

Step 'Registering native messaging host (Firefox)'
$manifestPath = Join-Path $InstallDir 'hy2host.json'
$manifest = [ordered]@{
    name               = 'hy2host'
    description        = 'Hy2 Browser Proxy native host'
    path               = (Join-Path $InstallDir 'hy2host.exe')
    type               = 'stdio'
    allowed_extensions = @($ExtensionId)
}
# UTF-8 without BOM
[IO.File]::WriteAllText($manifestPath, ($manifest | ConvertTo-Json), (New-Object Text.UTF8Encoding($false)))
New-Item -Path $regKey -Force | Out-Null
Set-ItemProperty -Path $regKey -Name '(default)' -Value $manifestPath

# "Apps & features" entry (per-user), so it can be uninstalled from Windows Settings.
$uninstallCmd = Join-Path $InstallDir 'uninstall.cmd'
if (Test-Path -LiteralPath $uninstallCmd) {
    Step 'Registering uninstaller (Settings -> Apps)'
    $uk = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Hy2BrowserProxy'
    New-Item -Path $uk -Force | Out-Null
    $entries = @{
        DisplayName     = 'Hy2 Browser Proxy'
        DisplayVersion  = '0.1.0'
        Publisher       = 'Hy2 Browser Proxy'
        InstallLocation = $InstallDir
        DisplayIcon     = (Join-Path $InstallDir 'hy2host.exe')
        UninstallString = ('"{0}"' -f $uninstallCmd)
    }
    foreach ($k in $entries.Keys) { Set-ItemProperty -Path $uk -Name $k -Value $entries[$k] }
    Set-ItemProperty -Path $uk -Name 'NoModify' -Value 1 -Type DWord
    Set-ItemProperty -Path $uk -Name 'NoRepair' -Value 1 -Type DWord
} else {
    Write-Warning 'uninstall.cmd was not found next to install.ps1; the uninstall entry was not created.'
}

Write-Host ''
Write-Host 'Installed.' -ForegroundColor Green
Write-Host "  Host log (look here if something fails): $(Join-Path $InstallDir 'hy2host.log')"
Write-Host ''
Write-Host 'Next: add the extension to Firefox.'
Write-Host '  Quick test (any Firefox, lasts until restart):'
Write-Host '    about:debugging#/runtime/this-firefox -> "Load Temporary Add-on" ->'
Write-Host "    $(Join-Path $InstallDir 'hy2-browser.xpi')"
Write-Host '  Permanent: Firefox Developer Edition / Nightly / ESR with xpinstall.signatures.required=false,'
Write-Host '  or sign the extension as "unlisted" on addons.mozilla.org. Release Firefox rejects unsigned add-ons.'
