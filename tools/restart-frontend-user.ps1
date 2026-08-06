param(
  [int]$Port = 5173,
  [string]$BackendUrl
)

$ErrorActionPreference = "Stop"

function Get-TokenHubBackendUrl {
  if ($BackendUrl) {
    return $BackendUrl.TrimEnd("/")
  }

  $published = & docker port tokenhub 8080/tcp
  if ($LASTEXITCODE -ne 0 -or -not $published) {
    throw "Unable to resolve the published port for the tokenhub container."
  }

  $binding = @($published)[0].Trim()
  if ($binding -notmatch ':(\d+)$') {
    throw "Unexpected tokenhub port binding: $binding"
  }

  return "http://127.0.0.1:$($Matches[1])"
}

function Get-HttpStatus {
  param(
    [ValidateSet("GET", "POST")]
    [string]$Method,
    [string]$Uri,
    [string]$Body
  )

  try {
    $request = @{
      UseBasicParsing = $true
      Method = $Method
      Uri = $Uri
      TimeoutSec = 10
    }
    if ($Method -eq "POST") {
      $request.ContentType = "application/json"
      $request.Body = $Body
    }
    return [int](Invoke-WebRequest @request).StatusCode
  }
  catch {
    if ($_.Exception.Response) {
      return [int]$_.Exception.Response.StatusCode
    }
    throw
  }
}

function Assert-BackendRoutes {
  param([string]$BaseUrl)

  $healthStatus = Get-HttpStatus -Method GET -Uri "$BaseUrl/health"
  if ($healthStatus -ne 200) {
    throw "TokenHub health check failed at $BaseUrl/health (HTTP $healthStatus)."
  }

  $settingsStatus = Get-HttpStatus -Method GET -Uri "$BaseUrl/api/v1/settings/public"
  if ($settingsStatus -ne 200) {
    throw "TokenHub public settings route is unavailable at $BaseUrl/api/v1/settings/public (HTTP $settingsStatus)."
  }

  $loginStatus = Get-HttpStatus `
    -Method POST `
    -Uri "$BaseUrl/api/v1/auth/login" `
    -Body '{}'
  if ($loginStatus -ne 400) {
    throw "TokenHub login route is unavailable at $BaseUrl/api/v1/auth/login (HTTP $loginStatus)."
  }

  Write-Output "Backend route check passed: $BaseUrl (login HTTP $loginStatus)"
}

function Wait-ForBackendRoutes {
  param([string]$BaseUrl)

  $deadline = (Get-Date).AddSeconds(45)
  $lastError = $null
  do {
    try {
      Assert-BackendRoutes -BaseUrl $BaseUrl
      return
    }
    catch {
      $lastError = $_
      Start-Sleep -Seconds 1
    }
  } while ((Get-Date) -lt $deadline)

  throw "TokenHub backend did not become ready at $BaseUrl. Last error: $($lastError.Exception.Message)"
}

function Stop-ProcessTree {
  param([int]$ProcessId)

  $children = @(Get-CimInstance Win32_Process -Filter "ParentProcessId=$ProcessId" -ErrorAction SilentlyContinue)
  foreach ($child in $children) {
    Stop-ProcessTree -ProcessId $child.ProcessId
  }
  Stop-Process -Id $ProcessId -Force -ErrorAction SilentlyContinue
}

function Wait-ForFrontend {
  param(
    [int]$ProcessId,
    [string]$BaseUrl
  )

  $deadline = (Get-Date).AddSeconds(30)
  do {
    $process = Get-Process -Id $ProcessId -ErrorAction SilentlyContinue
    if (-not $process) {
      throw "The frontend-user dev server exited before becoming ready."
    }

    try {
      $status = Get-HttpStatus -Method GET -Uri "$BaseUrl/login"
      if ($status -eq 200) {
        return
      }
    }
    catch {
      # Vite may not be listening yet.
    }
    Start-Sleep -Milliseconds 500
  } while ((Get-Date) -lt $deadline)

  throw "Timed out waiting for frontend-user at $BaseUrl/login."
}

$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$FrontendRoot = Join-Path $RepoRoot "frontend-user"
$VitePath = Join-Path $FrontendRoot "node_modules/vite/bin/vite.js"
$LogDir = Join-Path $RepoRoot ".codex-logs"
$FrontendUrl = "http://127.0.0.1:$Port"
$ResolvedBackendUrl = Get-TokenHubBackendUrl

if (-not (Test-Path -LiteralPath $VitePath)) {
  throw "frontend-user dependencies are missing. Run pnpm install in $FrontendRoot first."
}

Wait-ForBackendRoutes -BaseUrl $ResolvedBackendUrl

$escapedFrontendRoot = [regex]::Escape($FrontendRoot)
$viteProcesses = @(Get-CimInstance Win32_Process | Where-Object {
  $_.CommandLine -and
  $_.CommandLine -match $escapedFrontendRoot -and
  $_.CommandLine -match '(?i)(?:vite(?:\.js)?|vite[\\/]bin)'
})
foreach ($viteProcess in $viteProcesses) {
  Stop-ProcessTree -ProcessId $viteProcess.ProcessId
}

$portDeadline = (Get-Date).AddSeconds(10)
do {
  $listener = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue
  if (-not $listener) {
    break
  }
  Start-Sleep -Milliseconds 250
} while ((Get-Date) -lt $portDeadline)
if ($listener) {
  throw "Port $Port is still occupied by process $($listener.OwningProcess)."
}

New-Item -ItemType Directory -Force -Path $LogDir | Out-Null
$nodePath = (Get-Command node.exe -ErrorAction Stop).Source
$previousProxyTarget = $env:VITE_DEV_PROXY_TARGET
$previousDevPort = $env:VITE_DEV_PORT
try {
  $env:VITE_DEV_PROXY_TARGET = $ResolvedBackendUrl
  $env:VITE_DEV_PORT = [string]$Port
  $frontendProcess = Start-Process `
    -FilePath $nodePath `
    -ArgumentList @($VitePath, "--host", "0.0.0.0", "--port", [string]$Port, "--strictPort") `
    -WorkingDirectory $FrontendRoot `
    -WindowStyle Hidden `
    -RedirectStandardOutput (Join-Path $LogDir "frontend-user.out.log") `
    -RedirectStandardError (Join-Path $LogDir "frontend-user.err.log") `
    -PassThru
}
finally {
  if ($null -eq $previousProxyTarget) {
    Remove-Item Env:VITE_DEV_PROXY_TARGET -ErrorAction SilentlyContinue
  }
  else {
    $env:VITE_DEV_PROXY_TARGET = $previousProxyTarget
  }
  if ($null -eq $previousDevPort) {
    Remove-Item Env:VITE_DEV_PORT -ErrorAction SilentlyContinue
  }
  else {
    $env:VITE_DEV_PORT = $previousDevPort
  }
}

try {
  Wait-ForFrontend -ProcessId $frontendProcess.Id -BaseUrl $FrontendUrl

  $settingsStatus = Get-HttpStatus -Method GET -Uri "$FrontendUrl/api/v1/settings/public"
  if ($settingsStatus -ne 200) {
    throw "Frontend proxy check failed for public settings (HTTP $settingsStatus)."
  }

  $loginStatus = Get-HttpStatus `
    -Method POST `
    -Uri "$FrontendUrl/api/v1/auth/login" `
    -Body '{}'
  if ($loginStatus -ne 400) {
    throw "Frontend proxy check failed for login (HTTP $loginStatus)."
  }
}
catch {
  Stop-ProcessTree -ProcessId $frontendProcess.Id
  throw
}

Write-Output "frontend-user is ready at $FrontendUrl and proxies API requests to $ResolvedBackendUrl (login HTTP $loginStatus)."
