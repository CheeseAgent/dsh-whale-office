# Build the native Go desktop pet into pet\dsh-whale-pet.exe.
# Usage:  powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File tools\build-pet.ps1
# Fully offline: standard library only, GOPROXY=off, CGO_ENABLED=0.
param(
  [string]$OutFile = ''
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'go-env.ps1')
$pluginRoot = Split-Path -Parent $PSScriptRoot
if (-not $OutFile) { $OutFile = Join-Path $pluginRoot 'pet\dsh-whale-pet.exe' }
Push-Location (Join-Path $pluginRoot 'go')
try {
  & go build -trimpath -ldflags '-s -w -H=windowsgui' -o $OutFile .
  if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
} finally {
  Pop-Location
}
Get-Item -LiteralPath $OutFile | Select-Object FullName, Length, LastWriteTime
