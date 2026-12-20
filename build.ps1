[CmdletBinding()]
param([switch]$Linux)

$ErrorActionPreference = "Stop"
$oldCGO = $env:CGO_ENABLED
$env:CGO_ENABLED = '0'
$oldOS = $env:GOOS
$oldArch = $env:GOARCH
function Invoke-BuildStep {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program failed with exit code $LASTEXITCODE" }
}
Push-Location -LiteralPath $PSScriptRoot
try {
    New-Item -ItemType Directory -Path bin -Force | Out-Null
    Set-Location -LiteralPath web
    Invoke-BuildStep pnpm.cmd @("install","--frozen-lockfile")
    Invoke-BuildStep pnpm.cmd @("test")
    Invoke-BuildStep pnpm.cmd @("build")
    Set-Location -LiteralPath ../src
    Invoke-BuildStep go @("test","-count=1","./...")
    Invoke-BuildStep go @("vet","./...")
    Invoke-BuildStep go @("build","-trimpath","-o","../bin/mcgrid.exe",".")
    if ($Linux) {
        $env:GOOS = "linux"
        $env:GOARCH = "amd64"
        Invoke-BuildStep go @("build","-trimpath","-o","../bin/mcgrid-linux-amd64",".")
    }
} finally {
    $env:CGO_ENABLED = $oldCGO
    $env:GOOS = $oldOS
    $env:GOARCH = $oldArch
    Pop-Location
}
