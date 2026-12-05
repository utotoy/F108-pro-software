#!/bin/sh
# F108 Studio, by czy. Vibe coded with Claude (AI).
# Cross-compiles F108Studio.exe from Linux or macOS. Needs Go 1.24 or newer.
set -e
cd "$(dirname "$0")"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o F108Studio.exe .
echo "Built F108Studio.exe"
