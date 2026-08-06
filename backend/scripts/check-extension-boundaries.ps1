param(
    [switch]$StrictCoreEnt
)

$ErrorActionPreference = 'Stop'
$backendRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$failures = [System.Collections.Generic.List[string]]::new()

function Add-Failure([string]$Message) {
    $failures.Add($Message)
}

$goFiles = Get-ChildItem -LiteralPath $backendRoot -Recurse -File -Filter '*.go' |
    Where-Object { $_.FullName -notmatch '[\\/]vendor[\\/]' }

foreach ($file in $goFiles) {
    if (Select-String -LiteralPath $file.FullName -SimpleMatch 'github.com/Wei-Shaw/token-hub' -Quiet) {
        Add-Failure "legacy Go module import: $($file.FullName.Substring($backendRoot.Length + 1))"
    }
}

$concreteImport = 'github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub'
foreach ($file in $goFiles) {
    if (-not (Select-String -LiteralPath $file.FullName -SimpleMatch $concreteImport -Quiet)) {
        continue
    }
    $relative = $file.FullName.Substring($backendRoot.Length + 1).Replace('\', '/')
    if ($relative.StartsWith('internal/extensions/tokenhub/')) {
        continue
    }
    if ($relative -eq 'internal/extensions/all/providers.go') {
        continue
    }
    if ($relative -eq 'cmd/server/wire_gen.go') {
        continue
    }
    Add-Failure "concrete TokenHub import outside composition entry: $relative"
}

$coreMountWhitelist = @(
    'internal/handler/setting_handler.go',
    'internal/handler/wire.go',
    'internal/repository/ent.go',
    'internal/repository/usage_billing_repo.go',
    'internal/repository/wire.go',
    'internal/server/http.go',
    'internal/server/middleware/api_key_auth.go',
    'internal/server/middleware/api_key_auth_google.go',
    'internal/server/middleware/middleware.go',
    'internal/server/middleware/wire.go',
    'internal/server/router.go',
    'internal/server/routes/gateway.go',
    'internal/service/auth_oauth_email_flow.go',
    'internal/service/auth_service.go',
    'internal/service/api_key_service.go',
    'internal/service/balance_notify_service.go',
    'internal/service/payment_config_plans.go',
    'internal/service/payment_config_service.go',
    'internal/service/payment_fulfillment.go',
    'internal/service/payment_order.go',
    'internal/service/payment_refund.go',
    'internal/service/payment_service.go',
    'internal/service/wire.go'
)
$genericImport = 'github.com/Wei-Shaw/sub2api/internal/extension'
foreach ($file in $goFiles) {
    if (-not (Select-String -LiteralPath $file.FullName -SimpleMatch ('"' + $genericImport + '"') -Quiet)) {
        continue
    }
    $relative = $file.FullName.Substring($backendRoot.Length + 1).Replace('\', '/')
    if ($relative.EndsWith('_test.go')) {
        continue
    }
    if ($relative.StartsWith('internal/extension/') -or $relative.StartsWith('internal/extensions/')) {
        continue
    }
    if ($coreMountWhitelist -notcontains $relative) {
        Add-Failure "unapproved core extension mount: $relative"
    }
}

$forbiddenMigrationNames = 'organization|user_profile_settings|branding_defaults'
Get-ChildItem -LiteralPath (Join-Path $backendRoot 'migrations') -File | ForEach-Object {
    if ($_.Name -match $forbiddenMigrationNames) {
        Add-Failure "TokenHub migration remains in core migrations: $($_.Name)"
    }
}

$coreEntViolations = [System.Collections.Generic.List[string]]::new()
$forbiddenCoreSchemas = @(
    'organization.go', 'organization_allowed_group.go', 'organization_audit_log.go',
    'organization_balance_transaction.go', 'organization_invitation.go',
    'organization_member.go', 'organization_member_monthly_usage.go',
    'organization_platform_quota.go', 'organization_subscription.go',
    'user_login_record.go'
)
foreach ($name in $forbiddenCoreSchemas) {
    $path = Join-Path $backendRoot "ent/schema/$name"
    if (Test-Path -LiteralPath $path) {
        $coreEntViolations.Add("core Ent schema remains: ent/schema/$name")
    }
}

$forbiddenFieldChecks = @{
    'ent/schema/api_key.go'          = 'organization_id'
    'ent/schema/usage_log.go'        = 'organization_id'
    'ent/schema/payment_order.go'    = 'organization_id'
    'ent/schema/redeem_code.go'      = 'organization_id'
    'ent/schema/batch_image_job.go'  = 'organization_id'
    'ent/schema/subscription_plan.go'= 'target_type'
    'ent/schema/user.go'             = 'preferred_language|terms_confirmed_at|api_security_notify_enabled'
}
foreach ($entry in $forbiddenFieldChecks.GetEnumerator()) {
    $path = Join-Path $backendRoot $entry.Key
    if ((Test-Path -LiteralPath $path) -and (Select-String -LiteralPath $path -Pattern $entry.Value -Quiet)) {
        $coreEntViolations.Add("TokenHub field remains in core $($entry.Key): $($entry.Value)")
    }
}

if ($StrictCoreEnt) {
    foreach ($violation in $coreEntViolations) {
        Add-Failure $violation
    }
} elseif ($coreEntViolations.Count -gt 0) {
    Write-Warning "Transitional core Ent compatibility remains ($($coreEntViolations.Count) findings). Run with -StrictCoreEnt for final upstream-clean enforcement."
}

if ($failures.Count -gt 0) {
    $failures | ForEach-Object { Write-Error $_ -ErrorAction Continue }
    exit 1
}

Write-Host 'Extension boundary checks passed.'
