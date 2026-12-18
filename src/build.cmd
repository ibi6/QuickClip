@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>nul || (echo Please install Go 1.23 or newer. & exit /b 1)
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=
for /f %%A in ('go env GOHOSTARCH') do set GOARCH=%%A
if not "%~1"=="" set GOARCH=%~1
if /i "%GOARCH%"=="x64" set GOARCH=amd64
if /i not "%GOARCH%"=="amd64" if /i not "%GOARCH%"=="arm64" (echo Use build.cmd amd64 or build.cmd arm64. & exit /b 1)
if not exist dist\%GOARCH% mkdir dist\%GOARCH%
go vet -buildvcs=false ./... || exit /b 1
go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o dist\%GOARCH%\QuickClip.exe . || exit /b 1
pushd ocr || exit /b 1
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w" -o ..\dist\%GOARCH%\QuickClipOCR.exe . || exit /b 1
popd
echo Built dist\%GOARCH%\QuickClip.exe and QuickClipOCR.exe
