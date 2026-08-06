param(
  [switch]$NoCache,
  [string]$RegistryMirror = $env:TOKENHUB_DOCKER_MIRROR
)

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
  $env:DOCKER_BUILDKIT = "1"

  $buildArgs = @("build", "-t", "tokenhub/tokenhub:local")
  if ($NoCache) {
    $buildArgs += "--no-cache"
  }
  if ($RegistryMirror) {
    $mirror = $RegistryMirror.TrimEnd("/")
    $buildArgs += @(
      "--build-arg", "NODE_IMAGE=$mirror/node:24-alpine",
      "--build-arg", "GOLANG_IMAGE=$mirror/golang:1.26.5-alpine",
      "--build-arg", "ALPINE_IMAGE=$mirror/alpine:3.21",
      "--build-arg", "POSTGRES_IMAGE=$mirror/postgres:18-alpine"
    )
  }
  $buildArgs += "."

  Invoke-Checked "docker" $buildArgs

  Invoke-Checked "docker" @(
    "compose",
    "--env-file", "deploy/.env",
    "-f", "deploy/docker-compose.local.yml",
    "-f", "deploy/docker-compose.override.yml",
    "up", "-d", "tokenhub"
  )

  Invoke-Checked "docker" @(
    "compose",
    "--env-file", "deploy/.env",
    "-f", "deploy/docker-compose.local.yml",
    "-f", "deploy/docker-compose.override.yml",
    "ps", "tokenhub"
  )
}
finally {
  Pop-Location
}
