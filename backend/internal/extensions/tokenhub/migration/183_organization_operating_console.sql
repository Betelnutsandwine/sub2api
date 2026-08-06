-- Enterprise operating console: immutable organization audit history and
-- organization attribution for failed API requests.

CREATE TABLE IF NOT EXISTS organization_audit_logs (
    id BIGSERIAL PRIMARY KEY,
    -- Audit history is retained for the lifetime of the deployment.  A hard
    -- organization delete must therefore be rejected instead of cascading
    -- into the immutable log (normal organization removal is a soft close).
    organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    -- Keep the actor reference stable; deleting a user with audit history is
    -- rejected rather than mutating an immutable record behind the trigger.
    actor_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    actor_type VARCHAR(32) NOT NULL DEFAULT 'user',
    category VARCHAR(32) NOT NULL,
    action VARCHAR(64) NOT NULL,
    target_type VARCHAR(64) NOT NULL DEFAULT '',
    target_id VARCHAR(128) NOT NULL DEFAULT '',
    changes JSONB NOT NULL DEFAULT '{}'::jsonb,
    summary TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS organization_audit_logs_org_time_idx
    ON organization_audit_logs (organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS organization_audit_logs_org_category_idx
    ON organization_audit_logs (organization_id, category);
CREATE INDEX IF NOT EXISTS organization_audit_logs_org_actor_time_idx
    ON organization_audit_logs (organization_id, actor_user_id, created_at DESC);

CREATE OR REPLACE FUNCTION reject_organization_audit_log_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'organization audit logs are immutable';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS organization_audit_logs_immutable ON organization_audit_logs;
CREATE TRIGGER organization_audit_logs_immutable
    BEFORE UPDATE OR DELETE ON organization_audit_logs
    FOR EACH ROW EXECUTE FUNCTION reject_organization_audit_log_mutation();

ALTER TABLE ops_error_logs
    ADD COLUMN IF NOT EXISTS organization_id BIGINT REFERENCES organizations(id) ON DELETE SET NULL;

-- Attribute historical rows when their API key still exists. Rows without a
-- key deliberately stay unassigned and cannot appear in organization views.
UPDATE ops_error_logs AS error_log
SET organization_id = api_key.organization_id
FROM api_keys AS api_key
WHERE error_log.organization_id IS NULL
  AND error_log.api_key_id = api_key.id
  AND api_key.organization_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_ops_error_logs_organization_time
    ON ops_error_logs (organization_id, created_at DESC)
    WHERE organization_id IS NOT NULL;

CREATE OR REPLACE FUNCTION set_ops_error_log_organization_id() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NULL AND NEW.api_key_id IS NOT NULL THEN
        SELECT organization_id INTO NEW.organization_id
        FROM api_keys
        WHERE id = NEW.api_key_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS ops_error_logs_set_organization_id ON ops_error_logs;
CREATE TRIGGER ops_error_logs_set_organization_id
    BEFORE INSERT ON ops_error_logs
    FOR EACH ROW EXECUTE FUNCTION set_ops_error_log_organization_id();
