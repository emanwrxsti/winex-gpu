@echo off
setlocal
cd /d "%~dp0"
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags="-s -w -buildid=" -o F4Pool-WNX-Miner.exe .
if errorlevel 1 exit /b 1
echo Build complete.
