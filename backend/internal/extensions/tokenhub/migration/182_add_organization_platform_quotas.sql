CREATE TABLE IF NOT EXISTS organization_platform_quotas (
    id BIGSERIAL PRIMARY KEY,
    organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    platform VARCHAR(32) NOT NULL,
    daily_limit_usd DECIMAL(20,10),
    weekly_limit_usd DECIMAL(20,10),
    monthly_limit_usd DECIMAL(20,10),
    daily_usage_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    weekly_usage_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    monthly_usage_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    daily_window_start TIMESTAMPTZ,
    weekly_window_start TIMESTAMPTZ,
    monthly_window_start TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT organization_platform_quotas_platform_check
        CHECK (platform IN ('anthropic', 'openai', 'gemini', 'antigravity', 'grok')),
    CONSTRAINT organization_platform_quotas_limits_check CHECK (
        (daily_limit_usd IS NULL OR daily_limit_usd >= 0) AND
        (weekly_limit_usd IS NULL OR weekly_limit_usd >= 0) AND
        (monthly_limit_usd IS NULL OR monthly_limit_usd >= 0)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS organization_platform_quotas_active_unique
    ON organization_platform_quotas (organization_id, platform)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS organization_platform_quotas_organization_idx
    ON organization_platform_quotas (organization_id);
