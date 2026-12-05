# F108 Studio, by czy. Vibe coded with Claude (AI).
# Builds F108Studio.exe on Windows. Needs Go 1.24 or newer: https://go.dev/dl/
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go vet ./...
go build -trimpath -ldflags "-H windowsgui -s -w" -o F108Studio.exe .
Write-Host "Built F108Studio.exe"
