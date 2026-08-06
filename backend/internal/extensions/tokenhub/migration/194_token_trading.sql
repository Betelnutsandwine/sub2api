-- Personal Token marketplace. The extension owns market state while wallet
-- journals remain the source of truth for every balance movement.

-- Extension-owned payment subjects are opaque to the core payment service.
-- Keep the legacy personal/organization values while allowing future
-- lower-snake-case extension namespaces such as token_trade.
ALTER TABLE tokenhub_payment_targets
    DROP CONSTRAINT IF EXISTS tokenhub_payment_targets_namespace_check;
ALTER TABLE tokenhub_payment_targets
    ADD CONSTRAINT tokenhub_payment_targets_namespace_check
    CHECK (subject_namespace ~ '^[a-z][a-z0-9_]{0,31}$');

CREATE TABLE IF NOT EXISTS tokenhub_trade_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    seller_fee_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
    usd_to_cny_rate DECIMAL(20,8),
    updated_by BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_trade_settings_fee_chk CHECK (seller_fee_rate >= 0 AND seller_fee_rate < 100),
    CONSTRAINT tokenhub_trade_settings_rate_chk CHECK (usd_to_cny_rate IS NULL OR usd_to_cny_rate > 0)
);
INSERT INTO tokenhub_trade_settings(singleton) VALUES(TRUE) ON CONFLICT(singleton) DO NOTHING;

CREATE TABLE IF NOT EXISTS tokenhub_trade_listings (
    id BIGSERIAL PRIMARY KEY,
    listing_no UUID NOT NULL UNIQUE,
    seller_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    total_quantity DECIMAL(30,8) NOT NULL,
    available_quantity DECIMAL(30,8) NOT NULL,
    reserved_quantity DECIMAL(30,8) NOT NULL DEFAULT 0,
    sold_quantity DECIMAL(30,8) NOT NULL DEFAULT 0,
    released_quantity DECIMAL(30,8) NOT NULL DEFAULT 0,
    unit_price_usd DECIMAL(30,8) NOT NULL,
    seller_fee_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    idempotency_key VARCHAR(128) NOT NULL,
    freeze_journal_id BIGINT NOT NULL REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    release_journal_id BIGINT REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    close_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closed_at TIMESTAMPTZ,
    CONSTRAINT tokenhub_trade_listings_quantity_chk CHECK (
        total_quantity > 0 AND available_quantity >= 0 AND reserved_quantity >= 0 AND sold_quantity >= 0 AND released_quantity >= 0 AND
        available_quantity + reserved_quantity + sold_quantity + released_quantity = total_quantity
    ),
    CONSTRAINT tokenhub_trade_listings_price_chk CHECK (unit_price_usd > 0),
    CONSTRAINT tokenhub_trade_listings_fee_chk CHECK (seller_fee_rate >= 0 AND seller_fee_rate < 100),
    CONSTRAINT tokenhub_trade_listings_status_chk CHECK (status IN ('ACTIVE','CLOSING','SOLD_OUT','CANCELLED','REMOVED')),
    UNIQUE(seller_user_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS tokenhub_trade_listings_market_idx
    ON tokenhub_trade_listings(status, unit_price_usd, created_at, id) WHERE status='ACTIVE' AND available_quantity>0;
CREATE INDEX IF NOT EXISTS tokenhub_trade_listings_seller_idx
    ON tokenhub_trade_listings(seller_user_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS tokenhub_trade_listing_lots (
    listing_id BIGINT NOT NULL REFERENCES tokenhub_trade_listings(id) ON DELETE RESTRICT,
    fund_lot_id BIGINT NOT NULL REFERENCES tokenhub_wallet_fund_lots(id) ON DELETE RESTRICT,
    frozen_quantity DECIMAL(30,8) NOT NULL,
    remaining_quantity DECIMAL(30,8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(listing_id, fund_lot_id),
    CONSTRAINT tokenhub_trade_listing_lots_quantity_chk CHECK (
        frozen_quantity > 0 AND remaining_quantity >= 0 AND remaining_quantity <= frozen_quantity
    )
);

CREATE TABLE IF NOT EXISTS tokenhub_trade_orders (
    id BIGSERIAL PRIMARY KEY,
    order_no UUID NOT NULL UNIQUE,
    listing_id BIGINT NOT NULL REFERENCES tokenhub_trade_listings(id) ON DELETE RESTRICT,
    buyer_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    seller_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    quantity DECIMAL(30,8) NOT NULL,
    unit_price_usd DECIMAL(30,8) NOT NULL,
    gross_amount_usd DECIMAL(30,8) NOT NULL,
    seller_fee_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
    seller_fee_usd DECIMAL(30,8) NOT NULL DEFAULT 0,
    seller_net_usd DECIMAL(30,8) NOT NULL,
    payment_method VARCHAR(32) NOT NULL,
    payment_order_id BIGINT REFERENCES payment_orders(id) ON DELETE RESTRICT,
    provider_currency VARCHAR(8),
    exchange_rate DECIMAL(20,8),
    gateway_base_amount DECIMAL(30,8),
    status VARCHAR(24) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    reservation_expires_at TIMESTAMPTZ,
    settlement_journal_id BIGINT REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    cancel_reason TEXT NOT NULL DEFAULT '',
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_trade_orders_users_chk CHECK (buyer_user_id <> seller_user_id),
    CONSTRAINT tokenhub_trade_orders_amount_chk CHECK (
        quantity > 0 AND unit_price_usd > 0 AND gross_amount_usd >= 0.01 AND
        seller_fee_rate >= 0 AND seller_fee_rate < 100 AND seller_fee_usd >= 0 AND seller_net_usd > 0 AND
        seller_fee_usd + seller_net_usd = gross_amount_usd
    ),
    CONSTRAINT tokenhub_trade_orders_method_chk CHECK (payment_method='cash_wallet' OR payment_method LIKE 'online:%'),
    CONSTRAINT tokenhub_trade_orders_status_chk CHECK (status IN ('PENDING_PAYMENT','PROCESSING','COMPLETED','CANCELLED','EXPIRED','FAILED')),
    UNIQUE(buyer_user_id, idempotency_key),
    UNIQUE(payment_order_id)
);
CREATE INDEX IF NOT EXISTS tokenhub_trade_orders_listing_idx ON tokenhub_trade_orders(listing_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS tokenhub_trade_orders_buyer_idx ON tokenhub_trade_orders(buyer_user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS tokenhub_trade_orders_seller_idx ON tokenhub_trade_orders(seller_user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS tokenhub_trade_orders_status_idx ON tokenhub_trade_orders(status, reservation_expires_at, id);

CREATE TABLE IF NOT EXISTS tokenhub_trade_events (
    id BIGSERIAL PRIMARY KEY,
    listing_id BIGINT REFERENCES tokenhub_trade_listings(id) ON DELETE RESTRICT,
    trade_order_id BIGINT REFERENCES tokenhub_trade_orders(id) ON DELETE RESTRICT,
    event_type VARCHAR(48) NOT NULL,
    actor_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    actor_role VARCHAR(16) NOT NULL,
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_trade_events_target_chk CHECK (listing_id IS NOT NULL OR trade_order_id IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS tokenhub_trade_events_listing_idx ON tokenhub_trade_events(listing_id, created_at, id);
CREATE INDEX IF NOT EXISTS tokenhub_trade_events_order_idx ON tokenhub_trade_events(trade_order_id, created_at, id);
