# Release build: produces dist\GoSwitch.exe (single file, no console window).
# Keep this file ASCII-only so it works regardless of the console code page.

$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSCommandPath
Set-Location $root

$go = 'D:\Develop\Work Files\Go Files\Go\current\bin\go.exe'
if (-not (Test-Path -LiteralPath $go)) {
    $go = 'go'
}

Write-Host "Using go: $go"
& $go version
if ($LASTEXITCODE -ne 0) {
    throw "go toolchain not found. Set the path in this script or add go to PATH."
}

$env:CGO_ENABLED = '0'

$dist = Join-Path $root 'dist'
New-Item -ItemType Directory -Force -Path $dist | Out-Null

$out = Join-Path $dist 'GoSwitch.exe'
& $go build -trimpath -ldflags '-s -w -H=windowsgui' -o $out .
if ($LASTEXITCODE -ne 0) {
    throw "build failed"
}

$size = [math]::Round((Get-Item -LiteralPath $out).Length / 1MB, 2)
Write-Host "OK: $out ($size MB)" -ForegroundColor Green
