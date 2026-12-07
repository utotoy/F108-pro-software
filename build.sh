#!/bin/sh
# F108 Studio, by czy. Vibe coded with Claude (AI).
# Builds both versions from Linux or macOS. Needs Go 1.24 or newer.
#   dist/F108Studio.exe        portable: just run it
#   dist/F108Studio-Setup.exe  installer: Start menu, desktop shortcut, uninstall in Settings
set -e
cd "$(dirname "$0")"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go vet . ./aula ./winutil
mkdir -p dist installer/payload
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/F108Studio.exe .
cp dist/F108Studio.exe installer/payload/F108Studio.exe
go vet ./installer
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/F108Studio-Setup.exe ./installer
echo "Built dist/F108Studio.exe and dist/F108Studio-Setup.exe"
