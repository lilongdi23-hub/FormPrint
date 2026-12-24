@echo off
setlocal
cd /d "%~dp0Source" || exit /b 1
go test . || exit /b 1
go vet . || exit /b 1
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=amd64
go build -buildvcs=false -trimpath -ldflags="-s -w" -o ..\FormPrint.exe .
