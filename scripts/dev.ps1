# Build web + Go, then run API/docs on :8085. CMD (no execution policy):  scripts\dev.cmd [-ptz]
# PowerShell:  .\scripts\dev.ps1 -Ptz
param([switch]$Ptz)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if ($Ptz) {
  & "$PSScriptRoot\ptz-up.ps1"
}

Write-Host "==> web build"
Push-Location "$root\web"
try {
  if (Get-Command pnpm -ErrorAction SilentlyContinue) {
    pnpm run build
  } elseif (Get-Command npm -ErrorAction SilentlyContinue) {
    npm run build
  } else {
    throw "pnpm or npm required for web build"
  }
} finally {
  Pop-Location
}

Write-Host "==> go build"
$bin = Join-Path $root "go-streaming.exe"
go build -o $bin .

$envFile = Join-Path $root ".env"
if (Test-Path $envFile) {
  Get-Content $envFile | ForEach-Object {
    if ($_ -match '^\s*([^#=]+)=(.*)$') {
      Set-Item -Path "env:$($matches[1].Trim())" -Value $matches[2].Trim().Trim('"')
    }
  }
}

Get-NetTCPConnection -LocalPort 8085 -ErrorAction SilentlyContinue |
  Select-Object -ExpandProperty OwningProcess -Unique |
  ForEach-Object { Stop-Process -Id $_ -Force -ErrorAction SilentlyContinue }

Write-Host "==> run http://127.0.0.1:8085/docs/  (Ctrl+C stop)"
& $bin