$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
  docker compose -f docker-compose.ptz.yml up -d
  Write-Host "Mock PTZ: rtsp://admin:admin@127.0.0.1:8554/stream"
  Write-Host "ONVIF PTZ: http://127.0.0.1:8080/onvif/ptz_service"
} finally {
  Pop-Location
}