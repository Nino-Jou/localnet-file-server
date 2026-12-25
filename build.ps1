# Build file_server.exe into dist/ and prepare a runnable package.
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

$Dist = Join-Path $Root "dist"
New-Item -ItemType Directory -Force -Path $Dist | Out-Null

$Exe = Join-Path $Dist "file_server.exe"
& go build -trimpath -ldflags "-s -w" -o $Exe ./cmd/file-server
if ($LASTEXITCODE -ne 0) {
    throw "go build failed"
}

$Config = Join-Path $Dist "config.json"
if (-not (Test-Path $Config)) {
    Copy-Item (Join-Path $Root "configs\config.example.json") $Config
}

Write-Host "Build succeeded:"
Write-Host "  Executable: $Exe"
Write-Host "  Config:     $Config"
