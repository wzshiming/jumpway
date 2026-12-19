@echo off

mkdir release
go run github.com/tc-hib/go-winres@v0.3.3 make --in=tools/windows/winres.json --out=cmd/jumpway/main --arch=amd64,arm64 || exit /b 1
set CGO_ENABLED=0
rem -s -w strip the symbol table and the DWARF, and -trimpath the paths of this machine: the binary is
rem a quarter smaller, and a panic still prints its file:line, relative to the module.
set GOARCH=amd64
go build -trimpath -ldflags="-s -w -H=windowsgui" -o release/JumpWay_windows_amd64.exe ./cmd/jumpway || exit /b 1
set GOARCH=arm64
go build -trimpath -ldflags="-s -w -H=windowsgui" -o release/JumpWay_windows_arm64.exe ./cmd/jumpway || exit /b 1
