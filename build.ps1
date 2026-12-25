# Build LocalNet File Server into dist/<os>-<arch>/.
param(
    [string[]]$Targets = @("windows-amd64")
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

$AllTargets = @(
    "windows-amd64",
    "linux-amd64",
    "linux-arm64",
    "darwin-amd64",
    "darwin-arm64"
)

$Expanded = @()
foreach ($item in $Targets) {
    foreach ($part in ($item -split ",")) {
        $target = $part.Trim()
        if ($target -eq "all") {
            $Expanded += $AllTargets
        } elseif ($AllTargets -contains $target) {
            $Expanded += $target
        } else {
            throw "Unknown target: $target (supported: all, $($AllTargets -join ', '))"
        }
    }
}
$Expanded = $Expanded | Select-Object -Unique

foreach ($target in $Expanded) {
    $parts = $target -split "-"
    $goos = $parts[0]
    $goarch = $parts[1]

    $OutDir = Join-Path $Root "dist\$target"
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

    $ExeName = if ($goos -eq "windows") { "file_server.exe" } else { "file_server" }
    $ExePath = Join-Path $OutDir $ExeName

    $env:CGO_ENABLED = "0"
    $env:GOOS = $goos
    $env:GOARCH = $goarch
    & go build -trimpath -ldflags "-s -w" -o $ExePath ./cmd/file-server
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed for $target"
    }
    Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue

    $Config = Join-Path $OutDir "config.json"
    if (-not (Test-Path $Config)) {
        Copy-Item (Join-Path $Root "configs\config.example.json") $Config
    }

    Write-Host "Built ${target}:"
    Write-Host "  Executable: $ExePath"
    Write-Host "  Config:     $Config"
}
