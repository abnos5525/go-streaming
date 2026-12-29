$ErrorActionPreference = "Stop"
$docker = Get-Command docker -ErrorAction SilentlyContinue
if (-not $docker) {
  throw "Docker CLI is not installed or not on PATH. Start Docker Desktop to launch the local PTZ camera."
}
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
  docker compose -f docker-compose.ptz.yml up -d
  if ($LASTEXITCODE -ne 0) {
    throw "Could not start the local PTZ camera. Check that Docker Desktop is running, then retry."
  }
  Write-Host "Mock PTZ: rtsp://admin:admin@127.0.0.1:8554/stream"
  Write-Host "ONVIF PTZ: http://127.0.0.1:8080/onvif/ptz_service"
} finally {
  Pop-Location
}
