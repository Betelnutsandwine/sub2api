package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func parsePositiveAmount(raw string) (decimal.Decimal, error) {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || !value.IsPositive() || value.Exponent() < -10 || value.GreaterThan(decimal.New(1, 18)) {
		return decimal.Zero, ErrAmountInvalid
	}
	return value, nil
}

func money(value decimal.Decimal) string { return value.StringFixed(10) }

func lockIdempotency(ctx context.Context, tx *sql.Tx, scope string, userID int64, key string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("%s:%d:%s", scope, userID, key))
	return err
}

func (s *Service) ensureUserWallets(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, userID int64) error {
	_, err := exec.ExecContext(ctx, `
		INSERT INTO tokenhub_wallet_accounts (owner_user_id, account_kind, currency)
		VALUES ($1,'cash','CNY'),($1,'token','CNY')
		ON CONFLICT (owner_user_id, account_kind, currency) WHERE owner_user_id IS NOT NULL DO NOTHING
	`, userID)
	return err
}

func (s *Service) WalletSummary(ctx context.Context, userID int64) (WalletSummary, error) {
	if err := s.ensureUserWallets(ctx, s.db, userID); err != nil {
		return WalletSummary{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT account_kind, available_balance, frozen_balance, currency
		FROM tokenhub_wallet_accounts
		WHERE owner_user_id=$1 AND account_kind IN ('cash','token')
	`, userID)
	if err != nil {
		return WalletSummary{}, err
	}
	defer rows.Close()
	result := WalletSummary{
		Cash:                   WalletBalance{Available: money(decimal.Zero), Frozen: money(decimal.Zero), Currency: "USD"},
		Token:                  WalletBalance{Available: money(decimal.Zero), Frozen: money(decimal.Zero), Currency: "USD"},
		Withdrawable:           money(decimal.Zero),
		WithdrawalCurrency:     "CNY",
		WithdrawalExchangeRate: money(decimal.Zero),
		WithdrawalMinAmount:    money(s.withdrawalMin),
		WithdrawalMaxAmount:    money(s.withdrawalMax),
	}
	for rows.Next() {
		var kind, currency string
		var available, frozen decimal.Decimal
		if err = rows.Scan(&kind, &available, &frozen, &currency); err != nil {
			return WalletSummary{}, err
		}
		_ = currency // The legacy storage label is CNY; wallet accounting is exposed in USD.
		balance := WalletBalance{Available: money(available), Frozen: money(frozen), Currency: "USD"}
		if kind == walletCash {
			result.Cash = balance
		} else {
			result.Token = balance
		}
	}
	var withdrawable decimal.Decimal
	if err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(GREATEST(l.cash_remaining-COALESCE((
			SELECT SUM(wfl.amount) FROM tokenhub_withdrawal_fund_lots wfl
			JOIN tokenhub_withdrawal_orders wo ON wo.id=wfl.withdrawal_id
			WHERE wfl.fund_lot_id=l.id AND wo.status IN ('PENDING_REVIEW','APPROVED','PROCESSING','PAYMENT_UNCERTAIN')
		),0),0)),0)
		FROM tokenhub_wallet_fund_lots l
		WHERE l.user_id=$1 AND l.withdrawable=TRUE
		  AND l.cash_remaining > 0
	`, userID).Scan(&withdrawable); err != nil {
		return WalletSummary{}, err
	}
	if cash, parseErr := decimal.NewFromString(result.Cash.Available); parseErr == nil && withdrawable.GreaterThan(cash) {
		withdrawable = cash
	}
	result.Withdrawable = money(withdrawable)
	if s.settings != nil && s.settings.IsWithdrawalEnabled(ctx) {
		result.WithdrawalEnabled = true
		if rate, rateErr := s.withdrawalExchangeRate(ctx); rateErr == nil {
			result.WithdrawalExchangeRate = money(rate)
		}
	}
	return result, rows.Err()
}

func (s *Service) WalletTransactions(ctx context.Context, userID int64, page, pageSize int) (Page[WalletTransaction], error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM tokenhub_wallet_entries e
		JOIN tokenhub_wallet_accounts a ON a.id=e.wallet_account_id
		WHERE a.owner_user_id=$1
	`, userID).Scan(&total); err != nil {
		return Page[WalletTransaction]{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT j.journal_no::text,j.business_type,j.business_reference,a.account_kind,
		       e.balance_bucket,e.amount,e.available_after,e.frozen_after,j.posted_at
		FROM tokenhub_wallet_entries e
		JOIN tokenhub_wallet_journals j ON j.id=e.journal_id
		JOIN tokenhub_wallet_accounts a ON a.id=e.wallet_account_id
		WHERE a.owner_user_id=$1
		ORDER BY j.posted_at DESC,e.id DESC LIMIT $2 OFFSET $3
	`, userID, pageSize, (page-1)*pageSize)
	if err != nil {
		return Page[WalletTransaction]{}, err
	}
	defer rows.Close()
	items := make([]WalletTransaction, 0, pageSize)
	for rows.Next() {
		var item WalletTransaction
		var amount, available, frozen decimal.Decimal
		if err = rows.Scan(&item.JournalNo, &item.BusinessType, &item.BusinessReference, &item.WalletKind,
			&item.BalanceBucket, &amount, &available, &frozen, &item.PostedAt); err != nil {
			return Page[WalletTransaction]{}, err
		}
		item.Amount, item.AvailableAfter, item.FrozenAfter = money(amount), money(available), money(frozen)
		items = append(items, item)
	}
	return Page[WalletTransaction]{Items: items, Total: total, Page: page, PageSize: pageSize, Pages: max(1, int(math.Ceil(float64(total)/float64(pageSize))))}, rows.Err()
}

func (s *Service) Allocate(ctx context.Context, userID int64, input AllocationInput, meta RequestMeta) (AllocationResult, error) {
	amount, err := parsePositiveAmount(input.Amount)
	if err != nil {
		return AllocationResult{}, err
	}
	idempotency := strings.TrimSpace(input.IdempotencyKey)
	if _, err = uuid.Parse(idempotency); err != nil {
		return AllocationResult{}, ErrIdempotencyRequired
	}
	if err = s.checkCredentialCooldown(ctx, userID, time.Hour, ErrAllocationCooldown); err != nil {
		return AllocationResult{}, err
	}
	version, err := s.authorizePaymentPassword(ctx, userID, input.PaymentPassword, meta, "wallet_allocation")
	if err != nil {
		return AllocationResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AllocationResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockIdempotency(ctx, tx, "wallet_allocation", userID, idempotency); err != nil {
		return AllocationResult{}, err
	}
	var existingNo, existingAmount string
	err = tx.QueryRowContext(ctx, `
		SELECT journal_no::text, metadata->>'amount' FROM tokenhub_wallet_journals
		WHERE user_id=$1 AND business_type='wallet_allocation' AND idempotency_key=$2
	`, userID, idempotency).Scan(&existingNo, &existingAmount)
	if err == nil {
		if existingAmount != money(amount) {
			return AllocationResult{}, ErrIdempotencyConflict
		}
		if err = tx.Commit(); err != nil {
			return AllocationResult{}, err
		}
		summary, summaryErr := s.WalletSummary(ctx, userID)
		return AllocationResult{JournalNo: existingNo, Amount: money(amount), Summary: summary}, summaryErr
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return AllocationResult{}, err
	}
	credential, err := loadCredentialForUpdate(ctx, tx, userID)
	if err != nil {
		return AllocationResult{}, err
	}
	if credential.version != version {
		return AllocationResult{}, ErrCredentialChanged
	}
	if err = cooldownError(credential.resetAt, time.Hour, ErrAllocationCooldown); err != nil {
		return AllocationResult{}, err
	}
	if err = s.ensureUserWallets(ctx, tx, userID); err != nil {
		return AllocationResult{}, err
	}
	var cashID, tokenID int64
	var cashAvailable, cashFrozen, tokenAvailable, tokenFrozen decimal.Decimal
	rows, err := tx.QueryContext(ctx, `
		SELECT id,account_kind,available_balance,frozen_balance FROM tokenhub_wallet_accounts
		WHERE owner_user_id=$1 AND account_kind IN ('cash','token') ORDER BY account_kind FOR UPDATE
	`, userID)
	if err != nil {
		return AllocationResult{}, err
	}
	for rows.Next() {
		var id int64
		var kind string
		var available, frozen decimal.Decimal
		if err = rows.Scan(&id, &kind, &available, &frozen); err != nil {
			_ = rows.Close()
			return AllocationResult{}, err
		}
		if kind == walletCash {
			cashID, cashAvailable, cashFrozen = id, available, frozen
		} else {
			tokenID, tokenAvailable, tokenFrozen = id, available, frozen
		}
	}
	_ = rows.Close()
	if cashID == 0 || tokenID == 0 {
		return AllocationResult{}, fmt.Errorf("wallet accounts missing")
	}
	if cashAvailable.LessThan(amount) {
		return AllocationResult{}, ErrInsufficientCash
	}
	journalNo := uuid.New()
	var journalID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO tokenhub_wallet_journals
			(journal_no,user_id,business_type,business_reference,idempotency_key,metadata)
		VALUES ($1,$2,'wallet_allocation',$3,$4,jsonb_build_object('amount',$5::text,'credential_version',$6::integer))
		RETURNING id
	`, journalNo, userID, "allocation:"+idempotency, idempotency, money(amount), version).Scan(&journalID)
	if err != nil {
		return AllocationResult{}, err
	}
	cashAfter, tokenAfter := cashAvailable.Sub(amount), tokenAvailable.Add(amount)
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, cashAfter, cashID); err != nil {
		return AllocationResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, tokenAfter, tokenID); err != nil {
		return AllocationResult{}, err
	}
	remaining := amount
	lotRows, err := tx.QueryContext(ctx, `
		SELECT id,cash_remaining FROM tokenhub_wallet_fund_lots
		WHERE user_id=$1 AND cash_remaining>0 ORDER BY created_at,id FOR UPDATE
	`, userID)
	if err != nil {
		return AllocationResult{}, err
	}
	type usedLot struct {
		id     int64
		amount decimal.Decimal
	}
	used := []usedLot{}
	for lotRows.Next() && remaining.IsPositive() {
		var id int64
		var available decimal.Decimal
		if err = lotRows.Scan(&id, &available); err != nil {
			_ = lotRows.Close()
			return AllocationResult{}, err
		}
		take := decimal.Min(available, remaining)
		used = append(used, usedLot{id, take})
		remaining = remaining.Sub(take)
	}
	_ = lotRows.Close()
	if remaining.IsPositive() {
		return AllocationResult{}, ErrInsufficientCash
	}
	for _, lot := range used {
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_fund_lots SET cash_remaining=cash_remaining-$1,token_remaining=token_remaining+$1,updated_at=NOW() WHERE id=$2`, lot.amount, lot.id); err != nil {
			return AllocationResult{}, err
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO tokenhub_wallet_entries (journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)
			VALUES ($1,$2,'available',$3,$4,$5,$6),($1,$7,'available',$8,$9,$10,$6)
		`, journalID, cashID, lot.amount.Neg(), cashAfter, cashFrozen, lot.id, tokenID, lot.amount, tokenAfter, tokenFrozen); err != nil {
			return AllocationResult{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,updated_at=NOW() WHERE id=$2`, tokenAfter, userID); err != nil {
		return AllocationResult{}, err
	}
	if err = insertSecurityEvent(ctx, tx, userID, "fund_operation_authorized", "success", meta, version, journalNo.String()); err != nil {
		return AllocationResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return AllocationResult{}, err
	}
	s.invalidateBalanceCache(ctx, userID)
	summary, err := s.WalletSummary(ctx, userID)
	return AllocationResult{JournalNo: journalNo.String(), Amount: money(amount), Summary: summary}, err
}

func (s *Service) checkCredentialCooldown(ctx context.Context, userID int64, duration time.Duration, template *infraerrors.ApplicationError) error {
	var reset sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT reset_at FROM tokenhub_payment_credentials WHERE user_id=$1`, userID).Scan(&reset)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPaymentPasswordNotSet
	}
	if err != nil {
		return err
	}
	if reset.Valid && reset.Time.Add(duration).After(time.Now()) {
		until := reset.Time.Add(duration)
		return template.WithMetadata(map[string]string{"available_at": until.UTC().Format(time.RFC3339)})
	}
	return nil
}
