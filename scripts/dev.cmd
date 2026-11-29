@echo off
setlocal EnableExtensions
cd /d "%~dp0.."

if /I "%~1"=="-ptz" goto ptz
if /I "%~1"=="ptz" goto ptz
if /I "%~1"=="-Ptz" goto ptz
goto build

:ptz
echo ==^> mock PTZ (docker)
docker compose -f docker-compose.ptz.yml up -d
if errorlevel 1 exit /b 1
echo Mock PTZ: rtsp://admin:admin@127.0.0.1:8554/stream

:build
echo ==^> web build
pushd web
if errorlevel 1 exit /b 1
where pnpm >nul 2>&1
if %errorlevel%==0 (
  call pnpm run build
) else (
  where npm >nul 2>&1
  if errorlevel 1 (
    echo pnpm or npm required for web build
    popd
    exit /b 1
  )
  call npm run build
)
if errorlevel 1 (
  popd
  exit /b 1
)
popd

echo ==^> go build
go build -o go-streaming.exe .
if errorlevel 1 exit /b 1

if exist .env (
  for /f "usebackq eol=# tokens=1,* delims==" %%a in (".env") do (
    if not "%%a"=="" set "%%a=%%b"
  )
)

for /f "tokens=5" %%P in ('netstat -ano ^| findstr /R /C:":8085 .*LISTENING"') do (
  taskkill /F /PID %%P >nul 2>&1
)

echo ==^> run http://127.0.0.1:8085/docs/  (Ctrl+C stop)
go-streaming.exe
endlocal