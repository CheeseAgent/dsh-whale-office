# Dot-source this file to use the offline Go toolchain shipped on this machine.
#   . .\tools\go-env.ps1
# The toolchain is the official portable Windows zip from the Aliyun mirror:
#   D:\software\go-toolchain\go1.27.5.windows-amd64.zip
# extracted to D:\software\go-toolchain\go (no installer, no admin rights).
# The pet only uses the Go standard library, so GOPROXY=off is enough to build
# offline: image/png, syscall, syscall/js-free Win32 calls via NewLazyDLL.

$ErrorActionPreference = 'Stop'
$goRoot = if ($env:WHALE_GO_ROOT) { $env:WHALE_GO_ROOT } else { 'D:\software\go-toolchain\go' }
if (-not (Test-Path -LiteralPath (Join-Path $goRoot 'bin\go.exe'))) {
  throw "Go toolchain not found at $goRoot. Extract go1.27.5.windows-amd64.zip there or set WHALE_GO_ROOT."
}
$goBase = Split-Path -Parent $goRoot
$env:GOROOT = $goRoot
$env:GOPATH = if ($env:WHALE_GOPATH) { $env:WHALE_GOPATH } else { Join-Path $goBase 'gopath' }
$env:GOCACHE = if ($env:WHALE_GOCACHE) { $env:WHALE_GOCACHE } else { Join-Path $goBase 'gocache' }
$env:GOMODCACHE = Join-Path $env:GOPATH 'pkg\mod'
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:CGO_ENABLED = '0'
$env:GOFLAGS = '-mod=mod'
$env:PATH = (Join-Path $goRoot 'bin') + [IO.Path]::PathSeparator + $env:PATH
