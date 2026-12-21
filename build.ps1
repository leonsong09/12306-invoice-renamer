$ErrorActionPreference = "Stop"

$DIST_DIR = "dist"
$VER = if ($env:VERSION) { $env:VERSION } else { "dev" }

if (-not (Test-Path $DIST_DIR)) {
  New-Item -ItemType Directory -Path $DIST_DIR | Out-Null
}

go build -trimpath -ldflags "-H=windowsgui -s -w -X TrainTicketsTool/internal/version.Version=$VER" -o (Join-Path $DIST_DIR "reimburse-organizer.exe") .\cmd\invoicegui
if ($LASTEXITCODE -ne 0) { throw "gui build failed" }

go build -trimpath -ldflags "-s -w -X TrainTicketsTool/internal/version.Version=$VER" -o (Join-Path $DIST_DIR "reimburse-cli.exe") .\cmd\reimburse-cli
if ($LASTEXITCODE -ne 0) { throw "cli build failed" }

Write-Host "Built:" (Join-Path $DIST_DIR "reimburse-organizer.exe")
Write-Host "Built:" (Join-Path $DIST_DIR "reimburse-cli.exe")
