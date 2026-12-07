# F108 Studio, by czy. Vibe coded with Claude (AI).
# Builds both versions on Windows. Needs Go 1.24 or newer: https://go.dev/dl/
#   dist\F108Studio.exe        portable: just run it
#   dist\F108Studio-Setup.exe  installer: Start menu, desktop shortcut, uninstall in Settings
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go vet . ./aula ./winutil
New-Item -ItemType Directory -Force dist, installer\payload | Out-Null
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\F108Studio.exe .
Copy-Item dist\F108Studio.exe installer\payload\F108Studio.exe -Force
go vet .\installer
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\F108Studio-Setup.exe .\installer
Write-Host "Built dist\F108Studio.exe and dist\F108Studio-Setup.exe"
