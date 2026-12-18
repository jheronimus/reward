# Install reward from the latest GitHub release (Windows).
# Usage: irm https://raw.githubusercontent.com/jheronimus/reward/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'

$repo = 'jheronimus/reward'
$arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq 'Arm64') { 'arm64' } else { 'amd64' }
$name = "reward_windows_$arch"
$base = "https://github.com/$repo/releases/latest/download"

$tmp = Join-Path $env:TEMP "reward-install-$PID"
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    $zip = Join-Path $tmp "$name.zip"
    Write-Host "==> Downloading $name.zip"
    Invoke-WebRequest -Uri "$base/$name.zip" -OutFile $zip

    Expand-Archive -Path $zip -DestinationPath $tmp -Force
    $exe = Join-Path $tmp "$name\reward.exe"
    if (-not (Test-Path $exe)) { $exe = Join-Path $tmp 'reward.exe' }

    $dest = if ($env:LOCALAPPDATA) { Join-Path $env:LOCALAPPDATA 'Programs\reward' } else { $tmp }
    New-Item -ItemType Directory -Path $dest -Force | Out-Null
    Copy-Item $exe (Join-Path $dest 'reward.exe') -Force

    if ($dest -notin ($env:Path -split ';')) {
        [Environment]::SetEnvironmentVariable('Path', "$dest;$env:Path", 'User')
    }
    Write-Host "==> Installed to $dest\reward.exe (restart your terminal to use 'reward' on PATH)"
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
