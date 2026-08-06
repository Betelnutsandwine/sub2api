-- Enterprise workspaces are additive: existing personal users, keys and billing remain unchanged.
CREATE TABLE IF NOT EXISTS organizations (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    balance DECIMAL(20,8) NOT NULL DEFAULT 0,
    frozen_balance DECIMAL(20,8) NOT NULL DEFAULT 0,
    default_monthly_budget_usd DECIMAL(20,8) NOT NULL DEFAULT 0,
    default_rpm_limit INTEGER NOT NULL DEFAULT 0,
    max_members INTEGER NOT NULL DEFAULT 20 CHECK (max_members > 0),
    created_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT organizations_status_check CHECK (status IN ('active', 'suspended', 'closed'))
);

CREATE TABLE IF NOT EXISTS organization_members (
    id BIGSERIAL PRIMARY KEY,
    organization_id BIGINT NOT NULL REFERENCES organizations(id),
    user_id BIGINT NOT NULL REFERENCES users(id),
    role VARCHAR(20) NOT NULL DEFAULT 'member',
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    monthly_budget_usd DECIMAL(20,8),
    rpm_limit INTEGER,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    removed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT organization_members_unique UNIQUE (organization_id, user_id),
    CONSTRAINT organization_members_role_check CHECK (role IN ('owner', 'admin', 'member')),
    CONSTRAINT organization_members_status_check CHECK (status IN ('active', 'removed')),
    CONSTRAINT organization_members_budget_check CHECK (monthly_budget_usd IS NULL OR monthly_budget_usd >= 0),
    CONSTRAINT organization_members_rpm_check CHECK (rpm_limit IS NULL OR rpm_limit >= 0)
);

-- A user may own only one active organization. Ownership transfer updates both rows atomically.
CREATE UNIQUE INDEX IF NOT EXISTS organization_members_one_active_owner_per_org
    ON organization_members (organization_id) WHERE role = 'owner' AND status = 'active';
CREATE UNIQUE INDEX IF NOT EXISTS organization_members_one_owned_org_per_user
    ON organization_members (user_id) WHERE role = 'owner' AND status = 'active';
CREATE INDEX IF NOT EXISTS organization_members_org_status_idx ON organization_members (organization_id, status);
CREATE INDEX IF NOT EXISTS organization_members_user_status_idx ON organization_members (user_id, status);

CREATE TABLE IF NOT EXISTS organization_invitations (
    id BIGSERIAL PRIMARY KEY,
    organization_id BIGINT NOT NULL REFERENCES organizations(id),
    email VARCHAR(255) NOT NULL,
    role VARCHAR(20) NOT NULL DEFAULT 'member',
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    invited_by BIGINT NOT NULL REFERENCES users(id),
    accepted_by BIGINT REFERENCES users(id),
    expires_at TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT organization_invitations_role_check CHECK (role IN ('admin', 'member')),
    CONSTRAINT organization_invitations_status_check CHECK (status IN ('pending', 'accepted', 'revoked', 'expired'))
);
CREATE UNIQUE INDEX IF NOT EXISTS organization_invitations_one_pending_email
    ON organization_invitations (organization_id, lower(email)) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS organization_invitations_expiry_idx ON organization_invitations (expires_at) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS organization_allowed_groups (
    organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, group_id)
);
CREATE INDEX IF NOT EXISTS organization_allowed_groups_group_idx ON organization_allowed_groups (group_id);

CREATE TABLE IF NOT EXISTS organization_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    organization_id BIGINT NOT NULL REFERENCES organizations(id),
    group_id BIGINT NOT NULL REFERENCES groups(id),
    starts_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    daily_window_start TIMESTAMPTZ,
    weekly_window_start TIMESTAMPTZ,
    monthly_window_start TIMESTAMPTZ,
    daily_usage_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    weekly_usage_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    monthly_usage_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    assigned_by BIGINT REFERENCES users(id),
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS organization_subscriptions_active_unique
    ON organization_subscriptions (organization_id, group_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS organization_subscriptions_lookup_idx
    ON organization_subscriptions (organization_id, status, expires_at) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS organization_member_monthly_usage (
    id BIGSERIAL PRIMARY KEY,
    organization_id BIGINT NOT NULL REFERENCES organizations(id),
    user_id BIGINT NOT NULL REFERENCES users(id),
    month_start DATE NOT NULL,
    used_usd DECIMAL(20,10) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, user_id, month_start)
);
CREATE INDEX IF NOT EXISTS organization_member_monthly_usage_org_month_idx
    ON organization_member_monthly_usage (organization_id, month_start);

CREATE TABLE IF NOT EXISTS organization_balance_transactions (
    id BIGSERIAL PRIMARY KEY,
    organization_id BIGINT NOT NULL REFERENCES organizations(id),
    actor_user_id BIGINT REFERENCES users(id),
    type VARCHAR(30) NOT NULL,
    reference_type VARCHAR(30) NOT NULL DEFAULT '',
    reference_id VARCHAR(100) NOT NULL DEFAULT '',
    amount DECIMAL(20,10) NOT NULL,
    balance_after DECIMAL(20,10) NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS organization_balance_transactions_org_time_idx
    ON organization_balance_transactions (organization_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS organization_balance_transactions_reference_unique
    ON organization_balance_transactions (reference_type, reference_id)
    WHERE reference_type <> '' AND reference_id <> '';

ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS organization_id BIGINT REFERENCES organizations(id);
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS organization_id BIGINT REFERENCES organizations(id);
ALTER TABLE payment_orders ADD COLUMN IF NOT EXISTS organization_id BIGINT REFERENCES organizations(id);
ALTER TABLE redeem_codes ADD COLUMN IF NOT EXISTS organization_id BIGINT REFERENCES organizations(id);
ALTER TABLE batch_image_jobs ADD COLUMN IF NOT EXISTS organization_id BIGINT REFERENCES organizations(id);

CREATE INDEX IF NOT EXISTS api_keys_organization_idx ON api_keys (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS api_keys_organization_user_idx ON api_keys (organization_id, user_id) WHERE organization_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS usage_logs_organization_created_idx ON usage_logs (organization_id, created_at DESC) WHERE organization_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS payment_orders_organization_idx ON payment_orders (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS redeem_codes_organization_idx ON redeem_codes (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS batch_image_jobs_organization_idx ON batch_image_jobs (organization_id) WHERE organization_id IS NOT NULL;

-- Existing high-throughput usage writers do not need a new argument; derive the immutable
-- organization attribution from the API key in the database.
CREATE OR REPLACE FUNCTION set_usage_log_organization_id() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NULL THEN
        SELECT organization_id INTO NEW.organization_id FROM api_keys WHERE id = NEW.api_key_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS usage_logs_set_organization_id ON usage_logs;
CREATE TRIGGER usage_logs_set_organization_id
    BEFORE INSERT ON usage_logs
    FOR EACH ROW EXECUTE FUNCTION set_usage_log_organization_id();

INSERT INTO settings (key, value, updated_at)
VALUES
    ('organization_enabled', 'false', NOW()),
    ('organization_default_max_members', '20', NOW()),
    ('organization_invite_expiry_days', '7', NOW())
ON CONFLICT (key) DO NOTHING;
