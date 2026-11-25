# Release build: produces dist\GoSwitch.exe (single file, no console window).
# Keep this file ASCII-only so it works regardless of the console code page.

$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSCommandPath
Set-Location $root

# ---------------------------------------------------------------------------
# Pick the Go toolchain.
#
# Do NOT use <store>\current\bin\go.exe here: "current" follows whatever version
# GoSwitch has switched to, so building while switched to go1.20 would silently
# produce a go1.20 binary for a module that declares "go 1.27".
#
# Instead, read the requirement from go.mod and pick the newest matching SDK
# under the store.
# ---------------------------------------------------------------------------
$store = 'D:\Develop\Work Files\Go Files\Go'

$required = $null
$modLine = Select-String -LiteralPath (Join-Path $root 'go.mod') -Pattern '^go\s+([\d.]+)' -ErrorAction SilentlyContinue
if ($modLine) { $required = $modLine.Matches[0].Groups[1].Value }

function Get-MajorMinor([string]$v) {
    $parts = $v.TrimStart('go').Split('.')
    if ($parts.Count -lt 2) { return $v }
    return "$($parts[0]).$($parts[1])"
}

$go = $null
$sdkDir = $null

if ($env:GOSWITCH_BUILD_GO) {
    $go = $env:GOSWITCH_BUILD_GO
    $sdkDir = Split-Path -Parent (Split-Path -Parent $go)
} elseif ($required -and (Test-Path -LiteralPath $store)) {
    $candidates = Get-ChildItem -LiteralPath $store -Directory |
        Where-Object { $_.Name -like "go$required*" -and -not $_.Attributes.ToString().Contains('ReparsePoint') } |
        Where-Object { Test-Path -LiteralPath (Join-Path $_.FullName 'bin\go.exe') } |
        Sort-Object Name -Descending

    if ($candidates) {
        $sdkDir = $candidates[0].FullName
        $go = Join-Path $sdkDir 'bin\go.exe'
    }
}

if (-not $go) {
    $go = 'go'
    $sdkDir = $null
    Write-Host "WARN: no SDK matching go$required found under $store, falling back to PATH" -ForegroundColor Yellow
}

# GOROOT must match the go.exe being invoked, otherwise the toolchain refuses to
# compile: compile: version "go1.20" does not match go tool version "go1.27.4".
if ($sdkDir -and (Test-Path -LiteralPath (Join-Path $sdkDir 'bin\go.exe'))) {
    $env:GOROOT = $sdkDir
} else {
    Remove-Item Env:\GOROOT -ErrorAction SilentlyContinue
}

Write-Host "go.mod requires : go $required"
Write-Host "Using go        : $go"
$verLine = & $go version
if ($LASTEXITCODE -ne 0) {
    throw "go toolchain not found. Set GOSWITCH_BUILD_GO or add go to PATH."
}
Write-Host "Version         : $verLine"
Write-Host "GOROOT          : $env:GOROOT"

# Refuse to build with an older toolchain than the module requires.
if ($required) {
    $actual = ($verLine -split '\s+')[2]
    if ((Get-MajorMinor $actual) -ne (Get-MajorMinor $required)) {
        throw "toolchain mismatch: go.mod requires go $required but $go reports $actual"
    }
}

$env:CGO_ENABLED = '0'

$dist = Join-Path $root 'dist'
New-Item -ItemType Directory -Force -Path $dist | Out-Null

$out = Join-Path $dist 'GoSwitch.exe'
& $go build -trimpath -ldflags '-s -w -H=windowsgui' -o $out .
if ($LASTEXITCODE -ne 0) {
    throw "build failed"
}

# Verify what actually got linked in, not what we intended.
$stamp = (& $go version -m $out 2>&1 | Select-Object -First 1)
Write-Host "Built with      : $stamp"

$size = [math]::Round((Get-Item -LiteralPath $out).Length / 1MB, 2)
Write-Host "OK: $out ($size MB)" -ForegroundColor Green
