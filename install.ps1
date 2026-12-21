# miro installer for Windows (PowerShell)
# Usage:
#   irm https://raw.githubusercontent.com/mojtabajafarzadeh/miro/main/install.ps1 | iex
# Environment overrides:
#   MIRO_INSTALL_DIR  install destination (default: %LOCALAPPDATA%\Programs\miro)
#   MIRO_VERSION      release tag to install (default: latest)
$ErrorActionPreference = "Stop"

$Repo = "mojtabajafarzadeh/miro"
$Dest = if ($env:MIRO_INSTALL_DIR) { $env:MIRO_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\miro" }

$Version = $env:MIRO_VERSION
if (-not $Version) {
    $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest"
    $Version = $release.tag_name
}

$Asset = "miro-windows-amd64.exe"
$Url = "https://github.com/$Repo/releases/download/$Version/$Asset"

$Tmp = Join-Path $env:TEMP "miro-install.exe"
Write-Host "Downloading miro $Version ($Asset)..."
Invoke-WebRequest -Uri $Url -OutFile $Tmp

# Verify the binary against the release's sha256sums.txt before installing it.
# Releases v0.1.0-v0.1.7 predate sha256sums.txt: a 404 for those versions is
# warned about and skipped; every other failure still aborts the install.
$SumsUrl = "https://github.com/$Repo/releases/download/$Version/sha256sums.txt"
$SkipSums = $false
try {
    $Sums = (Invoke-WebRequest -Uri $SumsUrl -UseBasicParsing).Content
} catch {
    $StatusCode = $null
    if ($_.Exception.Response) {
        $StatusCode = [int]$_.Exception.Response.StatusCode
    }
    if ($StatusCode -eq 404 -and $Version -match '^v0\.1\.[0-7]$') {
        Write-Warning "$Version has no sha256sums.txt; skipping checksum verification"
        $SkipSums = $true
    } else {
        throw
    }
}
if (-not $SkipSums) {
    $Expected = ($Sums -split "`n" |
        ForEach-Object { $_.Trim() } |
        Where-Object { $_ -match "\s\*?$([regex]::Escape($Asset))$" } |
        ForEach-Object { ($_ -split "\s+")[0] } |
        Select-Object -First 1)
    if (-not $Expected) { throw "no checksum for $Asset in sha256sums.txt" }
    $Actual = (Get-FileHash -Algorithm SHA256 -Path $Tmp).Hash
    if ($Actual -ne $Expected.ToUpper()) { throw "checksum mismatch for $Asset (expected $Expected, got $Actual)" }
}

New-Item -ItemType Directory -Force -Path $Dest | Out-Null
Move-Item -Force $Tmp (Join-Path $Dest "miro.exe")

Write-Host ""
Write-Host "Installed miro $Version -> $Dest\miro.exe"
if (($env:PATH -split ";") -notcontains $Dest) {
    Write-Host "Note: $Dest is not in your PATH. Add it with:"
    Write-Host "  [Environment]::SetEnvironmentVariable('PATH', `$env:PATH + ';$Dest', 'User')"
}
Write-Host "Run: miro"
