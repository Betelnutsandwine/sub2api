-- TokenHub personal finance domain: double-entry wallets, payment PINs and
-- manually settled Alipay withdrawals. All money columns are exact decimals.

CREATE TABLE IF NOT EXISTS tokenhub_wallet_accounts (
    id BIGSERIAL PRIMARY KEY,
    owner_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    account_kind VARCHAR(24) NOT NULL,
    currency VARCHAR(8) NOT NULL DEFAULT 'CNY',
    available_balance DECIMAL(30,10) NOT NULL DEFAULT 0,
    frozen_balance DECIMAL(30,10) NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_wallet_accounts_kind_chk CHECK (account_kind IN ('cash','token','withdrawal_clearing','fee','legacy_equity','payment_clearing','usage_clearing','adjustment_clearing')),
    CONSTRAINT tokenhub_wallet_accounts_status_chk CHECK (status IN ('active','frozen','closed')),
    CONSTRAINT tokenhub_wallet_accounts_balances_chk CHECK (
        owner_user_id IS NULL OR (available_balance >= 0 AND frozen_balance >= 0)
    ),
    CONSTRAINT tokenhub_wallet_accounts_owner_chk CHECK (
        (account_kind IN ('cash','token') AND owner_user_id IS NOT NULL) OR
        (account_kind IN ('withdrawal_clearing','fee','legacy_equity','payment_clearing','usage_clearing','adjustment_clearing') AND owner_user_id IS NULL)
    )
);
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_wallet_accounts_user_kind_uq
    ON tokenhub_wallet_accounts(owner_user_id, account_kind, currency)
    WHERE owner_user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_wallet_accounts_system_kind_uq
    ON tokenhub_wallet_accounts(account_kind, currency)
    WHERE owner_user_id IS NULL;

CREATE TABLE IF NOT EXISTS tokenhub_wallet_journals (
    id BIGSERIAL PRIMARY KEY,
    journal_no UUID NOT NULL UNIQUE,
    user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    business_type VARCHAR(48) NOT NULL,
    business_reference VARCHAR(128) NOT NULL,
    idempotency_key VARCHAR(128),
    status VARCHAR(16) NOT NULL DEFAULT 'posted',
    reversal_of BIGINT REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    posted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_wallet_journals_status_chk CHECK (status IN ('posted','reversed'))
);
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_wallet_journals_idempotency_uq
    ON tokenhub_wallet_journals(user_id, business_type, idempotency_key)
    WHERE user_id IS NOT NULL AND idempotency_key IS NOT NULL AND idempotency_key <> '';
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_wallet_journals_business_ref_uq
    ON tokenhub_wallet_journals(business_type, business_reference)
    WHERE business_reference <> '';
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_wallet_journals_reversal_uq
    ON tokenhub_wallet_journals(reversal_of) WHERE reversal_of IS NOT NULL;

CREATE TABLE IF NOT EXISTS tokenhub_wallet_entries (
    id BIGSERIAL PRIMARY KEY,
    journal_id BIGINT NOT NULL REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    wallet_account_id BIGINT NOT NULL REFERENCES tokenhub_wallet_accounts(id) ON DELETE RESTRICT,
    balance_bucket VARCHAR(16) NOT NULL,
    amount DECIMAL(30,10) NOT NULL,
    available_after DECIMAL(30,10) NOT NULL,
    frozen_after DECIMAL(30,10) NOT NULL,
    fund_lot_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_wallet_entries_bucket_chk CHECK (balance_bucket IN ('available','frozen')),
    CONSTRAINT tokenhub_wallet_entries_amount_chk CHECK (amount <> 0)
);
CREATE INDEX IF NOT EXISTS tokenhub_wallet_entries_account_created_idx
    ON tokenhub_wallet_entries(wallet_account_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS tokenhub_wallet_entries_journal_idx ON tokenhub_wallet_entries(journal_id);

CREATE TABLE IF NOT EXISTS tokenhub_wallet_fund_lots (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    source_type VARCHAR(32) NOT NULL,
    source_reference VARCHAR(128) NOT NULL,
    original_amount DECIMAL(30,10) NOT NULL,
    cash_remaining DECIMAL(30,10) NOT NULL DEFAULT 0,
    token_remaining DECIMAL(30,10) NOT NULL DEFAULT 0,
    withdrawable BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_wallet_fund_lots_amount_chk CHECK (
        original_amount >= 0 AND cash_remaining >= 0 AND token_remaining >= 0 AND
        cash_remaining + token_remaining <= original_amount
    ),
    UNIQUE (source_type, source_reference)
);
ALTER TABLE tokenhub_wallet_entries
    DROP CONSTRAINT IF EXISTS tokenhub_wallet_entries_fund_lot_fk;
ALTER TABLE tokenhub_wallet_entries
    ADD CONSTRAINT tokenhub_wallet_entries_fund_lot_fk
    FOREIGN KEY (fund_lot_id) REFERENCES tokenhub_wallet_fund_lots(id) ON DELETE RESTRICT;

CREATE TABLE IF NOT EXISTS tokenhub_payment_funding_snapshots (
    payment_order_id BIGINT PRIMARY KEY REFERENCES payment_orders(id) ON DELETE RESTRICT,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    principal_amount DECIMAL(30,10) NOT NULL,
    bonus_amount DECIMAL(30,10) NOT NULL DEFAULT 0,
    multiplier DECIMAL(20,10) NOT NULL DEFAULT 1,
    currency VARCHAR(8) NOT NULL DEFAULT 'CNY',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_payment_funding_snapshot_amount_chk CHECK (principal_amount >= 0 AND bonus_amount >= 0 AND multiplier > 0)
);

CREATE TABLE IF NOT EXISTS tokenhub_finance_outbox (
    id BIGSERIAL PRIMARY KEY,
    aggregate_type VARCHAR(32) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_finance_outbox_status_chk CHECK (status IN ('pending','processing','processed','failed')),
    UNIQUE (aggregate_type, aggregate_id, event_type)
);
CREATE INDEX IF NOT EXISTS tokenhub_finance_outbox_pending_idx
    ON tokenhub_finance_outbox(status, available_at, id) WHERE status IN ('pending','failed');

CREATE TABLE IF NOT EXISTS tokenhub_payment_credentials (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE RESTRICT,
    password_hash TEXT NOT NULL,
    credential_version INTEGER NOT NULL DEFAULT 1,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    failed_attempts INTEGER NOT NULL DEFAULT 0,
    locked_until TIMESTAMPTZ,
    last_failed_at TIMESTAMPTZ,
    set_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    changed_at TIMESTAMPTZ,
    reset_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_payment_credentials_status_chk CHECK (status IN ('active','locked','disabled')),
    CONSTRAINT tokenhub_payment_credentials_attempts_chk CHECK (failed_attempts >= 0),
    CONSTRAINT tokenhub_payment_credentials_version_chk CHECK (credential_version > 0)
);

CREATE TABLE IF NOT EXISTS tokenhub_payment_password_history (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    password_hash TEXT NOT NULL,
    credential_version INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, credential_version)
);
CREATE INDEX IF NOT EXISTS tokenhub_payment_password_history_recent_idx
    ON tokenhub_payment_password_history(user_id, credential_version DESC);

CREATE TABLE IF NOT EXISTS tokenhub_payment_security_events (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    event_type VARCHAR(48) NOT NULL,
    result VARCHAR(16) NOT NULL,
    ip_address VARCHAR(64) NOT NULL DEFAULT '',
    user_agent VARCHAR(512) NOT NULL DEFAULT '',
    credential_version INTEGER,
    operation_reference VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_payment_security_events_type_chk CHECK (event_type IN (
        'password_set','password_change','password_reset','password_verify_failed',
        'password_locked','password_unlocked','fund_operation_authorized'
    )),
    CONSTRAINT tokenhub_payment_security_events_result_chk CHECK (result IN ('success','failure','blocked'))
);
CREATE INDEX IF NOT EXISTS tokenhub_payment_security_events_user_created_idx
    ON tokenhub_payment_security_events(user_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS tokenhub_withdrawal_orders (
    id BIGSERIAL PRIMARY KEY,
    withdrawal_no UUID NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    amount DECIMAL(30,10) NOT NULL,
    fee_amount DECIMAL(30,10) NOT NULL DEFAULT 0,
    status VARCHAR(24) NOT NULL DEFAULT 'PENDING_REVIEW',
    account_kind VARCHAR(24) NOT NULL,
    account_value_encrypted TEXT NOT NULL,
    recipient_name_encrypted TEXT NOT NULL,
    account_value_masked VARCHAR(128) NOT NULL,
    recipient_name_masked VARCHAR(64) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    request_fingerprint CHAR(64) NOT NULL,
    credential_version INTEGER NOT NULL,
    applied_journal_id BIGINT NOT NULL REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    settlement_journal_id BIGINT REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    release_journal_id BIGINT REFERENCES tokenhub_wallet_journals(id) ON DELETE RESTRICT,
    reviewed_by BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    review_note TEXT NOT NULL DEFAULT '',
    paid_by BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    paid_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_withdrawal_orders_amount_chk CHECK (amount > 0 AND fee_amount >= 0 AND fee_amount <= amount),
    CONSTRAINT tokenhub_withdrawal_orders_account_kind_chk CHECK (account_kind IN ('alipay_id','mobile')),
    CONSTRAINT tokenhub_withdrawal_orders_status_chk CHECK (status IN (
        'PENDING_REVIEW','CANCELLED','REJECTED','APPROVED','PROCESSING',
        'FAILED','PAYMENT_UNCERTAIN','SUCCEEDED'
    )),
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS tokenhub_withdrawal_orders_user_created_idx
    ON tokenhub_withdrawal_orders(user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS tokenhub_withdrawal_orders_status_created_idx
    ON tokenhub_withdrawal_orders(status, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS tokenhub_withdrawal_fund_lots (
    withdrawal_id BIGINT NOT NULL REFERENCES tokenhub_withdrawal_orders(id) ON DELETE RESTRICT,
    fund_lot_id BIGINT NOT NULL REFERENCES tokenhub_wallet_fund_lots(id) ON DELETE RESTRICT,
    amount DECIMAL(30,10) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (withdrawal_id, fund_lot_id),
    CONSTRAINT tokenhub_withdrawal_fund_lots_amount_chk CHECK (amount > 0)
);

CREATE TABLE IF NOT EXISTS tokenhub_withdrawal_events (
    id BIGSERIAL PRIMARY KEY,
    withdrawal_id BIGINT NOT NULL REFERENCES tokenhub_withdrawal_orders(id) ON DELETE RESTRICT,
    from_status VARCHAR(24),
    to_status VARCHAR(24) NOT NULL,
    actor_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    actor_role VARCHAR(16) NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS tokenhub_withdrawal_events_order_idx
    ON tokenhub_withdrawal_events(withdrawal_id, created_at, id);

CREATE TABLE IF NOT EXISTS tokenhub_payout_attempts (
    id BIGSERIAL PRIMARY KEY,
    attempt_no UUID NOT NULL UNIQUE,
    withdrawal_id BIGINT NOT NULL REFERENCES tokenhub_withdrawal_orders(id) ON DELETE RESTRICT,
    status VARCHAR(24) NOT NULL DEFAULT 'PROCESSING',
    alipay_order_no VARCHAR(128),
    transferred_at TIMESTAMPTZ,
    note TEXT NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_payout_attempts_status_chk CHECK (status IN ('PROCESSING','FAILED','PAYMENT_UNCERTAIN','SUCCEEDED'))
);
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_payout_attempts_active_uq
    ON tokenhub_payout_attempts(withdrawal_id) WHERE status IN ('PROCESSING','PAYMENT_UNCERTAIN','SUCCEEDED');
CREATE UNIQUE INDEX IF NOT EXISTS tokenhub_payout_attempts_alipay_order_uq
    ON tokenhub_payout_attempts(alipay_order_no) WHERE alipay_order_no IS NOT NULL AND alipay_order_no <> '';

CREATE TABLE IF NOT EXISTS tokenhub_withdrawal_evidence (
    id BIGSERIAL PRIMARY KEY,
    withdrawal_id BIGINT NOT NULL REFERENCES tokenhub_withdrawal_orders(id) ON DELETE RESTRICT,
    payout_attempt_id BIGINT NOT NULL REFERENCES tokenhub_payout_attempts(id) ON DELETE RESTRICT,
    storage_name UUID NOT NULL UNIQUE,
    original_name VARCHAR(255) NOT NULL,
    media_type VARCHAR(64) NOT NULL,
    byte_size BIGINT NOT NULL,
    sha256 CHAR(64) NOT NULL,
    uploaded_by BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tokenhub_withdrawal_evidence_size_chk CHECK (byte_size > 0 AND byte_size <= 10485760),
    CONSTRAINT tokenhub_withdrawal_evidence_type_chk CHECK (media_type IN ('image/jpeg','image/png','application/pdf'))
);
CREATE INDEX IF NOT EXISTS tokenhub_withdrawal_evidence_order_idx
    ON tokenhub_withdrawal_evidence(withdrawal_id, id);

-- System clearing accounts are the balancing side of external withdrawals.
INSERT INTO tokenhub_wallet_accounts (owner_user_id, account_kind, currency)
VALUES (NULL, 'withdrawal_clearing', 'CNY'), (NULL, 'fee', 'CNY'), (NULL, 'legacy_equity', 'CNY'),
       (NULL, 'payment_clearing', 'CNY'), (NULL, 'usage_clearing', 'CNY'), (NULL, 'adjustment_clearing', 'CNY')
ON CONFLICT DO NOTHING;

-- Existing balances predate the split-wallet cutover and are deliberately
-- migrated into non-withdrawable Token lots. The journal makes the opening
-- position auditable and the users.balance column remains the compatibility mirror.
INSERT INTO tokenhub_wallet_accounts (owner_user_id, account_kind, currency, available_balance, frozen_balance)
SELECT id, 'token', 'CNY', GREATEST(COALESCE(balance, 0), 0)::DECIMAL(30,10),
       GREATEST(COALESCE(frozen_balance, 0), 0)::DECIMAL(30,10)
FROM users
ON CONFLICT (owner_user_id, account_kind, currency) WHERE owner_user_id IS NOT NULL DO NOTHING;

INSERT INTO tokenhub_wallet_accounts (owner_user_id, account_kind, currency)
SELECT id, 'cash', 'CNY' FROM users
ON CONFLICT (owner_user_id, account_kind, currency) WHERE owner_user_id IS NOT NULL DO NOTHING;

INSERT INTO tokenhub_wallet_fund_lots
    (user_id, source_type, source_reference, original_amount, cash_remaining, token_remaining, withdrawable)
SELECT id, 'legacy_balance', 'user:' || id::text,
       (GREATEST(COALESCE(balance, 0), 0) + GREATEST(COALESCE(frozen_balance, 0), 0))::DECIMAL(30,10), 0,
       (GREATEST(COALESCE(balance, 0), 0) + GREATEST(COALESCE(frozen_balance, 0), 0))::DECIMAL(30,10), FALSE
FROM users WHERE COALESCE(balance, 0) > 0 OR COALESCE(frozen_balance, 0) > 0
ON CONFLICT (source_type, source_reference) DO NOTHING;

INSERT INTO tokenhub_wallet_journals
    (journal_no, user_id, business_type, business_reference, status, metadata)
SELECT md5('tokenhub-legacy-opening:' || u.id::text)::uuid, u.id,
       'legacy_opening', 'user:' || u.id::text, 'posted', '{"withdrawable":false}'::jsonb
FROM users u WHERE COALESCE(u.balance, 0) > 0 OR COALESCE(u.frozen_balance, 0) > 0
ON CONFLICT (business_type, business_reference) WHERE business_reference <> '' DO NOTHING;

INSERT INTO tokenhub_wallet_entries
    (journal_id, wallet_account_id, balance_bucket, amount, available_after, frozen_after, fund_lot_id)
SELECT j.id, a.id, 'available', u.balance::DECIMAL(30,10), a.available_balance, a.frozen_balance, l.id
FROM tokenhub_wallet_journals j
JOIN users u ON u.id = j.user_id
JOIN tokenhub_wallet_accounts a ON a.owner_user_id = j.user_id AND a.account_kind = 'token' AND a.currency = 'CNY'
JOIN tokenhub_wallet_fund_lots l ON l.user_id = j.user_id AND l.source_type = 'legacy_balance'
WHERE j.business_type = 'legacy_opening' AND COALESCE(u.balance, 0) > 0
  AND NOT EXISTS (SELECT 1 FROM tokenhub_wallet_entries e WHERE e.journal_id = j.id AND e.balance_bucket='available');

INSERT INTO tokenhub_wallet_entries
    (journal_id, wallet_account_id, balance_bucket, amount, available_after, frozen_after, fund_lot_id)
SELECT j.id, a.id, 'frozen', u.frozen_balance::DECIMAL(30,10), a.available_balance, a.frozen_balance, l.id
FROM tokenhub_wallet_journals j
JOIN users u ON u.id = j.user_id
JOIN tokenhub_wallet_accounts a ON a.owner_user_id = j.user_id AND a.account_kind = 'token' AND a.currency = 'CNY'
JOIN tokenhub_wallet_fund_lots l ON l.user_id = j.user_id AND l.source_type = 'legacy_balance'
WHERE j.business_type = 'legacy_opening' AND COALESCE(u.frozen_balance, 0) > 0
  AND NOT EXISTS (SELECT 1 FROM tokenhub_wallet_entries e WHERE e.journal_id = j.id AND e.balance_bucket='frozen');

WITH legacy_totals AS (
    SELECT COALESCE(SUM(amount), 0)::DECIMAL(30,10) AS amount
    FROM tokenhub_wallet_entries e
    JOIN tokenhub_wallet_journals j ON j.id = e.journal_id
    WHERE j.business_type = 'legacy_opening'
), updated_equity AS (
    UPDATE tokenhub_wallet_accounts a
    SET available_balance = -legacy_totals.amount, updated_at = NOW()
    FROM legacy_totals
    WHERE a.owner_user_id IS NULL AND a.account_kind = 'legacy_equity' AND a.currency = 'CNY'
    RETURNING a.id, a.available_balance, a.frozen_balance
)
INSERT INTO tokenhub_wallet_entries
    (journal_id, wallet_account_id, balance_bucket, amount, available_after, frozen_after)
SELECT j.id, a.id, 'available', -(COALESCE(u.balance,0)+COALESCE(u.frozen_balance,0))::DECIMAL(30,10),
       -running.total, a.frozen_balance
FROM tokenhub_wallet_journals j
JOIN users u ON u.id = j.user_id
JOIN tokenhub_wallet_accounts a ON a.owner_user_id IS NULL AND a.account_kind = 'legacy_equity' AND a.currency = 'CNY'
JOIN LATERAL (
    SELECT SUM(COALESCE(u2.balance,0)+COALESCE(u2.frozen_balance,0))::DECIMAL(30,10) AS total
    FROM users u2 WHERE u2.id <= u.id AND (COALESCE(u2.balance, 0) > 0 OR COALESCE(u2.frozen_balance, 0) > 0)
) running ON TRUE
WHERE j.business_type = 'legacy_opening'
  AND NOT EXISTS (
      SELECT 1 FROM tokenhub_wallet_entries e
      WHERE e.journal_id = j.id AND e.wallet_account_id = a.id
  );

-- Compatibility guard for legacy code paths that still write users.balance.
-- Finance-native paths update the Token wallet first and therefore produce a
-- zero delta here. Legacy credits/debits are converted into balanced journals
-- and non-withdrawable Token lots atomically in the same database transaction.
CREATE OR REPLACE FUNCTION tokenhub_sync_personal_token_balance()
RETURNS TRIGGER AS $$
DECLARE
    token_id BIGINT;
    token_available DECIMAL(30,10);
    token_frozen DECIMAL(30,10);
    clearing_id BIGINT;
    clearing_available DECIMAL(30,10);
    clearing_frozen DECIMAL(30,10);
    delta DECIMAL(30,10);
    remaining DECIMAL(30,10);
    take_amount DECIMAL(30,10);
    journal_id BIGINT;
    lot_id BIGINT;
    reference TEXT;
    lot_row RECORD;
BEGIN
    INSERT INTO tokenhub_wallet_accounts (owner_user_id, account_kind, currency)
    VALUES (NEW.id,'cash','CNY'),(NEW.id,'token','CNY')
    ON CONFLICT (owner_user_id, account_kind, currency) WHERE owner_user_id IS NOT NULL DO NOTHING;

    INSERT INTO tokenhub_wallet_accounts (owner_user_id, account_kind, currency)
    VALUES (NULL,'adjustment_clearing','CNY')
    ON CONFLICT (account_kind, currency) WHERE owner_user_id IS NULL DO NOTHING;

    SELECT id, available_balance, frozen_balance
      INTO token_id, token_available, token_frozen
      FROM tokenhub_wallet_accounts
     WHERE owner_user_id=NEW.id AND account_kind='token' AND currency='CNY'
     FOR UPDATE;

    delta := ROUND(COALESCE(NEW.balance,0)::numeric, 10) - token_available;
    IF delta = 0 THEN
        RETURN NEW;
    END IF;
    IF token_available + delta < 0 THEN
        RAISE EXCEPTION 'token wallet balance cannot become negative';
    END IF;

    SELECT id, available_balance, frozen_balance
      INTO clearing_id, clearing_available, clearing_frozen
      FROM tokenhub_wallet_accounts
     WHERE owner_user_id IS NULL AND account_kind='adjustment_clearing' AND currency='CNY'
     FOR UPDATE;

    reference := 'legacy_user_balance:' || NEW.id::text || ':' || txid_current()::text || ':' || md5(random()::text || clock_timestamp()::text);
    INSERT INTO tokenhub_wallet_journals
        (journal_no,user_id,business_type,business_reference,metadata)
    VALUES
        (md5(reference)::uuid,NEW.id,'legacy_balance_adjustment',reference,
         jsonb_build_object('amount',delta::text,'source','users.balance compatibility trigger'))
    RETURNING id INTO journal_id;

    UPDATE tokenhub_wallet_accounts
       SET available_balance=token_available+delta, updated_at=NOW()
     WHERE id=token_id;
    UPDATE tokenhub_wallet_accounts
       SET available_balance=clearing_available-delta, updated_at=NOW()
     WHERE id=clearing_id;

    IF delta > 0 THEN
        INSERT INTO tokenhub_wallet_fund_lots
            (user_id,source_type,source_reference,original_amount,token_remaining,withdrawable)
        VALUES (NEW.id,'legacy_adjustment',reference,delta,delta,FALSE)
        RETURNING id INTO lot_id;
        INSERT INTO tokenhub_wallet_entries
            (journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)
        VALUES (journal_id,token_id,'available',delta,token_available+delta,token_frozen,lot_id);
    ELSE
        remaining := -delta;
        FOR lot_row IN
            SELECT id, token_remaining FROM tokenhub_wallet_fund_lots
             WHERE user_id=NEW.id AND token_remaining>0
             ORDER BY created_at,id FOR UPDATE
        LOOP
            EXIT WHEN remaining <= 0;
            take_amount := LEAST(lot_row.token_remaining, remaining);
            UPDATE tokenhub_wallet_fund_lots
               SET token_remaining=token_remaining-take_amount, updated_at=NOW()
             WHERE id=lot_row.id;
            INSERT INTO tokenhub_wallet_entries
                (journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)
            VALUES (journal_id,token_id,'available',-take_amount,token_available+delta,token_frozen,lot_row.id);
            remaining := remaining-take_amount;
        END LOOP;
        IF remaining > 0 THEN
            RAISE EXCEPTION 'token fund lot invariant violated';
        END IF;
    END IF;

    INSERT INTO tokenhub_wallet_entries
        (journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)
    VALUES (journal_id,clearing_id,'available',-delta,clearing_available-delta,clearing_frozen);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS tokenhub_personal_token_balance_sync ON users;
CREATE TRIGGER tokenhub_personal_token_balance_sync
AFTER INSERT OR UPDATE OF balance ON users
FOR EACH ROW EXECUTE FUNCTION tokenhub_sync_personal_token_balance();

-- A journal is accepted only when all of its entries exist and sum to zero at
-- transaction commit. Entries are append-only; corrections must use a new
-- reversing journal rather than editing historical money movements.
CREATE OR REPLACE FUNCTION tokenhub_assert_wallet_journal_balanced()
RETURNS TRIGGER AS $$
DECLARE
    entry_count BIGINT;
    entry_total DECIMAL(30,10);
BEGIN
    SELECT COUNT(*), COALESCE(SUM(amount),0)
      INTO entry_count, entry_total
      FROM tokenhub_wallet_entries WHERE journal_id=NEW.id;
    IF entry_count = 0 OR entry_total <> 0 THEN
        RAISE EXCEPTION 'wallet journal % is not balanced', NEW.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS tokenhub_wallet_journal_balance_check ON tokenhub_wallet_journals;
CREATE CONSTRAINT TRIGGER tokenhub_wallet_journal_balance_check
AFTER INSERT ON tokenhub_wallet_journals
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION tokenhub_assert_wallet_journal_balanced();

CREATE OR REPLACE FUNCTION tokenhub_reject_wallet_entry_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'wallet entries are immutable; create a reversal journal';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS tokenhub_wallet_entries_immutable ON tokenhub_wallet_entries;
CREATE TRIGGER tokenhub_wallet_entries_immutable
BEFORE UPDATE OR DELETE ON tokenhub_wallet_entries
FOR EACH ROW EXECUTE FUNCTION tokenhub_reject_wallet_entry_mutation();

CREATE OR REPLACE FUNCTION tokenhub_restrict_wallet_journal_mutation()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.status='posted' AND NEW.status='reversed'
       AND NEW.journal_no=OLD.journal_no
       AND NEW.user_id IS NOT DISTINCT FROM OLD.user_id
       AND NEW.business_type=OLD.business_type
       AND NEW.business_reference=OLD.business_reference
       AND NEW.idempotency_key IS NOT DISTINCT FROM OLD.idempotency_key
       AND NEW.reversal_of IS NOT DISTINCT FROM OLD.reversal_of
       AND NEW.metadata=OLD.metadata
       AND NEW.posted_at=OLD.posted_at
       AND NEW.created_at=OLD.created_at THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'posted wallet journals are immutable; create a reversal journal';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS tokenhub_wallet_journals_immutable ON tokenhub_wallet_journals;
CREATE TRIGGER tokenhub_wallet_journals_immutable
BEFORE UPDATE OR DELETE ON tokenhub_wallet_journals
FOR EACH ROW EXECUTE FUNCTION tokenhub_restrict_wallet_journal_mutation();
