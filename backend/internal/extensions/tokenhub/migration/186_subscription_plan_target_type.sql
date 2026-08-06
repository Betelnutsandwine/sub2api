-- Separate personal subscription products from enterprise workspace products.
-- Existing plans stay personal to preserve the historical purchase behavior.
ALTER TABLE subscription_plans
    ADD COLUMN IF NOT EXISTS target_type VARCHAR(20) NOT NULL DEFAULT 'personal';

UPDATE subscription_plans
SET target_type = 'personal'
WHERE target_type IS NULL OR target_type NOT IN ('personal', 'organization');

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'subscription_plans_target_type_check'
          AND conrelid = 'subscription_plans'::regclass
    ) THEN
        ALTER TABLE subscription_plans
            ADD CONSTRAINT subscription_plans_target_type_check
            CHECK (target_type IN ('personal', 'organization'));
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS subscription_plans_target_sale_idx
    ON subscription_plans (target_type, for_sale);
