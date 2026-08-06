-- TokenHub-owned sidecars decouple extension attribution/profile data from
-- upstream Ent schemas. Old columns stay intact for rollback compatibility.

CREATE TABLE IF NOT EXISTS tokenhub_api_key_owners (
	 id BIGSERIAL PRIMARY KEY,
    api_key_id BIGINT NOT NULL UNIQUE REFERENCES api_keys(id) ON DELETE CASCADE,
    organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS tokenhub_api_key_owners_org_idx
    ON tokenhub_api_key_owners (organization_id, api_key_id);

CREATE TABLE IF NOT EXISTS tokenhub_usage_attributions (
	 id BIGSERIAL PRIMARY KEY,
    usage_log_id BIGINT NOT NULL UNIQUE REFERENCES usage_logs(id) ON DELETE CASCADE,
    organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS tokenhub_usage_attributions_org_idx
    ON tokenhub_usage_attributions (organization_id, usage_log_id);

CREATE TABLE IF NOT EXISTS tokenhub_payment_targets (
	 id BIGSERIAL PRIMARY KEY,
    payment_order_id BIGINT NOT NULL UNIQUE REFERENCES payment_orders(id) ON DELETE CASCADE,
    subject_namespace VARCHAR(32) NOT NULL DEFAULT 'personal',
    subject_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_payment_targets_namespace_check
        CHECK (subject_namespace IN ('personal', 'organization'))
);
CREATE INDEX IF NOT EXISTS tokenhub_payment_targets_subject_idx
    ON tokenhub_payment_targets (subject_namespace, subject_id, payment_order_id);

CREATE TABLE IF NOT EXISTS tokenhub_redeem_targets (
	 id BIGSERIAL PRIMARY KEY,
    redeem_code_id BIGINT NOT NULL UNIQUE REFERENCES redeem_codes(id) ON DELETE CASCADE,
    subject_namespace VARCHAR(32) NOT NULL DEFAULT 'personal',
    subject_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_redeem_targets_namespace_check
        CHECK (subject_namespace IN ('personal', 'organization'))
);

CREATE TABLE IF NOT EXISTS tokenhub_batch_image_owners (
	 id BIGSERIAL PRIMARY KEY,
    batch_image_job_id BIGINT NOT NULL UNIQUE REFERENCES batch_image_jobs(id) ON DELETE CASCADE,
    organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS tokenhub_subscription_plan_targets (
	 id BIGSERIAL PRIMARY KEY,
    subscription_plan_id BIGINT NOT NULL UNIQUE REFERENCES subscription_plans(id) ON DELETE CASCADE,
    target_type VARCHAR(20) NOT NULL DEFAULT 'personal',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_subscription_plan_targets_type_check
        CHECK (target_type IN ('personal', 'organization'))
);

CREATE TABLE IF NOT EXISTS tokenhub_user_profiles (
	 id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    phone VARCHAR(32) NOT NULL DEFAULT '',
    company VARCHAR(120) NOT NULL DEFAULT '',
    preferred_language VARCHAR(20) NOT NULL DEFAULT 'zh-CN',
    ui_theme VARCHAR(20) NOT NULL DEFAULT 'system',
    call_anomaly_notify_enabled BOOLEAN NOT NULL DEFAULT true,
    recharge_notify_enabled BOOLEAN NOT NULL DEFAULT true,
    model_price_notify_enabled BOOLEAN NOT NULL DEFAULT true,
    system_maintenance_notify_enabled BOOLEAN NOT NULL DEFAULT true,
    api_security_notify_enabled BOOLEAN NOT NULL DEFAULT true,
    terms_confirmed_at TIMESTAMPTZ,
    privacy_confirmed_at TIMESTAMPTZ,
    platform_spec_confirmed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Idempotent legacy backfill. Sidecars become immediately usable on an
-- existing TokenHub database while the legacy columns remain rollback-safe.
INSERT INTO tokenhub_api_key_owners (api_key_id, organization_id)
SELECT id, organization_id FROM api_keys WHERE organization_id IS NOT NULL
ON CONFLICT (api_key_id) DO UPDATE
SET organization_id = EXCLUDED.organization_id, updated_at = NOW();

INSERT INTO tokenhub_usage_attributions (usage_log_id, organization_id)
SELECT id, organization_id FROM usage_logs WHERE organization_id IS NOT NULL
ON CONFLICT (usage_log_id) DO UPDATE SET organization_id = EXCLUDED.organization_id;

INSERT INTO tokenhub_payment_targets (payment_order_id, subject_namespace, subject_id)
SELECT id, 'organization', organization_id FROM payment_orders WHERE organization_id IS NOT NULL
ON CONFLICT (payment_order_id) DO UPDATE
SET subject_namespace = EXCLUDED.subject_namespace, subject_id = EXCLUDED.subject_id, updated_at = NOW();

INSERT INTO tokenhub_redeem_targets (redeem_code_id, subject_namespace, subject_id)
SELECT id, 'organization', organization_id FROM redeem_codes WHERE organization_id IS NOT NULL
ON CONFLICT (redeem_code_id) DO UPDATE
SET subject_namespace = EXCLUDED.subject_namespace, subject_id = EXCLUDED.subject_id, updated_at = NOW();

INSERT INTO tokenhub_batch_image_owners (batch_image_job_id, organization_id)
SELECT id, organization_id FROM batch_image_jobs WHERE organization_id IS NOT NULL
ON CONFLICT (batch_image_job_id) DO UPDATE
SET organization_id = EXCLUDED.organization_id, updated_at = NOW();

INSERT INTO tokenhub_subscription_plan_targets (subscription_plan_id, target_type)
SELECT id, target_type FROM subscription_plans
ON CONFLICT (subscription_plan_id) DO UPDATE
SET target_type = EXCLUDED.target_type, updated_at = NOW();

INSERT INTO tokenhub_user_profiles (
    user_id, phone, company, preferred_language, ui_theme,
    call_anomaly_notify_enabled, recharge_notify_enabled,
    model_price_notify_enabled, system_maintenance_notify_enabled,
    api_security_notify_enabled, terms_confirmed_at, privacy_confirmed_at,
    platform_spec_confirmed_at
)
SELECT id, phone, company, preferred_language, ui_theme,
       call_anomaly_notify_enabled, recharge_notify_enabled,
       model_price_notify_enabled, system_maintenance_notify_enabled,
       api_security_notify_enabled, terms_confirmed_at, privacy_confirmed_at,
       platform_spec_confirmed_at
FROM users
ON CONFLICT (user_id) DO UPDATE SET
    phone = EXCLUDED.phone,
    company = EXCLUDED.company,
    preferred_language = EXCLUDED.preferred_language,
    ui_theme = EXCLUDED.ui_theme,
    call_anomaly_notify_enabled = EXCLUDED.call_anomaly_notify_enabled,
    recharge_notify_enabled = EXCLUDED.recharge_notify_enabled,
    model_price_notify_enabled = EXCLUDED.model_price_notify_enabled,
    system_maintenance_notify_enabled = EXCLUDED.system_maintenance_notify_enabled,
    api_security_notify_enabled = EXCLUDED.api_security_notify_enabled,
    terms_confirmed_at = EXCLUDED.terms_confirmed_at,
    privacy_confirmed_at = EXCLUDED.privacy_confirmed_at,
    platform_spec_confirmed_at = EXCLUDED.platform_spec_confirmed_at,
    updated_at = NOW();

-- Transitional old-column -> sidecar synchronization. Current binaries keep
-- writing the legacy columns; these triggers make that a sidecar dual-write.
CREATE OR REPLACE FUNCTION tokenhub_sync_api_key_owner() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NULL THEN
        DELETE FROM tokenhub_api_key_owners WHERE api_key_id = NEW.id;
    ELSE
        INSERT INTO tokenhub_api_key_owners (api_key_id, organization_id)
        VALUES (NEW.id, NEW.organization_id)
        ON CONFLICT (api_key_id) DO UPDATE
        SET organization_id = EXCLUDED.organization_id, updated_at = NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_api_keys_owner_sync ON api_keys;
CREATE TRIGGER tokenhub_api_keys_owner_sync
AFTER INSERT OR UPDATE OF organization_id ON api_keys
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_api_key_owner();

CREATE OR REPLACE FUNCTION tokenhub_sync_usage_attribution() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NOT NULL THEN
        INSERT INTO tokenhub_usage_attributions (usage_log_id, organization_id)
        VALUES (NEW.id, NEW.organization_id)
        ON CONFLICT (usage_log_id) DO UPDATE SET organization_id = EXCLUDED.organization_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_usage_attribution_sync ON usage_logs;
CREATE TRIGGER tokenhub_usage_attribution_sync
AFTER INSERT OR UPDATE OF organization_id ON usage_logs
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_usage_attribution();

CREATE OR REPLACE FUNCTION tokenhub_sync_payment_target() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NULL THEN
        DELETE FROM tokenhub_payment_targets WHERE payment_order_id = NEW.id;
    ELSE
        INSERT INTO tokenhub_payment_targets (payment_order_id, subject_namespace, subject_id)
        VALUES (NEW.id, 'organization', NEW.organization_id)
        ON CONFLICT (payment_order_id) DO UPDATE
        SET subject_namespace = EXCLUDED.subject_namespace,
            subject_id = EXCLUDED.subject_id,
            updated_at = NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_payment_target_sync ON payment_orders;
CREATE TRIGGER tokenhub_payment_target_sync
AFTER INSERT OR UPDATE OF organization_id ON payment_orders
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_payment_target();

CREATE OR REPLACE FUNCTION tokenhub_sync_redeem_target() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NULL THEN
        DELETE FROM tokenhub_redeem_targets WHERE redeem_code_id = NEW.id;
    ELSE
        INSERT INTO tokenhub_redeem_targets (redeem_code_id, subject_namespace, subject_id)
        VALUES (NEW.id, 'organization', NEW.organization_id)
        ON CONFLICT (redeem_code_id) DO UPDATE
        SET subject_namespace = EXCLUDED.subject_namespace,
            subject_id = EXCLUDED.subject_id,
            updated_at = NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_redeem_target_sync ON redeem_codes;
CREATE TRIGGER tokenhub_redeem_target_sync
AFTER INSERT OR UPDATE OF organization_id ON redeem_codes
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_redeem_target();

CREATE OR REPLACE FUNCTION tokenhub_sync_batch_image_owner() RETURNS trigger AS $$
BEGIN
    IF NEW.organization_id IS NULL THEN
        DELETE FROM tokenhub_batch_image_owners WHERE batch_image_job_id = NEW.id;
    ELSE
        INSERT INTO tokenhub_batch_image_owners (batch_image_job_id, organization_id)
        VALUES (NEW.id, NEW.organization_id)
        ON CONFLICT (batch_image_job_id) DO UPDATE
        SET organization_id = EXCLUDED.organization_id, updated_at = NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_batch_image_owner_sync ON batch_image_jobs;
CREATE TRIGGER tokenhub_batch_image_owner_sync
AFTER INSERT OR UPDATE OF organization_id ON batch_image_jobs
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_batch_image_owner();

CREATE OR REPLACE FUNCTION tokenhub_sync_subscription_plan_target() RETURNS trigger AS $$
BEGIN
    INSERT INTO tokenhub_subscription_plan_targets (subscription_plan_id, target_type)
    VALUES (NEW.id, NEW.target_type)
    ON CONFLICT (subscription_plan_id) DO UPDATE
    SET target_type = EXCLUDED.target_type, updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_subscription_plan_target_sync ON subscription_plans;
CREATE TRIGGER tokenhub_subscription_plan_target_sync
AFTER INSERT OR UPDATE OF target_type ON subscription_plans
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_subscription_plan_target();

CREATE OR REPLACE FUNCTION tokenhub_sync_user_profile() RETURNS trigger AS $$
BEGIN
    INSERT INTO tokenhub_user_profiles (
        user_id, phone, company, preferred_language, ui_theme,
        call_anomaly_notify_enabled, recharge_notify_enabled,
        model_price_notify_enabled, system_maintenance_notify_enabled,
        api_security_notify_enabled, terms_confirmed_at, privacy_confirmed_at,
        platform_spec_confirmed_at
    ) VALUES (
        NEW.id, NEW.phone, NEW.company, NEW.preferred_language, NEW.ui_theme,
        NEW.call_anomaly_notify_enabled, NEW.recharge_notify_enabled,
        NEW.model_price_notify_enabled, NEW.system_maintenance_notify_enabled,
        NEW.api_security_notify_enabled, NEW.terms_confirmed_at,
        NEW.privacy_confirmed_at, NEW.platform_spec_confirmed_at
    ) ON CONFLICT (user_id) DO UPDATE SET
        phone = EXCLUDED.phone,
        company = EXCLUDED.company,
        preferred_language = EXCLUDED.preferred_language,
        ui_theme = EXCLUDED.ui_theme,
        call_anomaly_notify_enabled = EXCLUDED.call_anomaly_notify_enabled,
        recharge_notify_enabled = EXCLUDED.recharge_notify_enabled,
        model_price_notify_enabled = EXCLUDED.model_price_notify_enabled,
        system_maintenance_notify_enabled = EXCLUDED.system_maintenance_notify_enabled,
        api_security_notify_enabled = EXCLUDED.api_security_notify_enabled,
        terms_confirmed_at = EXCLUDED.terms_confirmed_at,
        privacy_confirmed_at = EXCLUDED.privacy_confirmed_at,
        platform_spec_confirmed_at = EXCLUDED.platform_spec_confirmed_at,
        updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tokenhub_user_profile_sync ON users;
CREATE TRIGGER tokenhub_user_profile_sync
AFTER INSERT OR UPDATE OF phone, company, preferred_language, ui_theme,
    call_anomaly_notify_enabled, recharge_notify_enabled,
    model_price_notify_enabled, system_maintenance_notify_enabled,
    api_security_notify_enabled, terms_confirmed_at, privacy_confirmed_at,
    platform_spec_confirmed_at ON users
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_user_profile();
