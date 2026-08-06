$ErrorActionPreference = "Stop"

function Invoke-Checked {
  param(
    [string]$FilePath,
    [string[]]$ArgumentList
  )

  & $FilePath @ArgumentList
  if ($LASTEXITCODE -ne 0) {
    throw "$FilePath failed with exit code $LASTEXITCODE"
  }
}

$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
Push-Location $RepoRoot

try {
  Invoke-Checked "docker" @(
    "compose",
    "--env-file", "deploy/.env",
    "-f", "deploy/docker-compose.local.yml",
    "-f", "deploy/docker-compose.override.yml",
    "restart", "tokenhub"
  )

  Invoke-Checked "docker" @(
    "compose",
    "--env-file", "deploy/.env",
    "-f", "deploy/docker-compose.local.yml",
    "-f", "deploy/docker-compose.override.yml",
    "ps", "tokenhub"
  )

  & (Join-Path $PSScriptRoot "restart-frontend-user.ps1")
}
finally {
  Pop-Location
}
