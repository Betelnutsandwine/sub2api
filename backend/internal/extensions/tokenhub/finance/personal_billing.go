package finance

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func (s *Service) ApplyBillingTx(ctx context.Context, tx *sql.Tx, command extension.BillingCommand) (extension.BillingResult, error) {
	result := extension.BillingResult{Handled: true}
	if command.SubscriptionCost > 0 && command.SubscriptionID != nil {
		res, err := tx.ExecContext(ctx, `UPDATE user_subscriptions us SET daily_usage_usd=us.daily_usage_usd+$1,weekly_usage_usd=us.weekly_usage_usd+$1,monthly_usage_usd=us.monthly_usage_usd+$1,updated_at=NOW() FROM groups g WHERE us.id=$2 AND us.deleted_at IS NULL AND us.group_id=g.id AND g.deleted_at IS NULL`, command.SubscriptionCost, *command.SubscriptionID)
		if err != nil {
			return result, err
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return result, coreservice.ErrSubscriptionNotFound
		}
	}
	switch command.Operation {
	case extension.BillingOperationBatchHold:
		return s.holdPersonalToken(ctx, tx, command, result)
	case extension.BillingOperationBatchCapture:
		return s.capturePersonalToken(ctx, tx, command, result)
	case extension.BillingOperationBatchRelease:
		return s.releasePersonalToken(ctx, tx, command, result)
	case extension.BillingOperationUsage, "":
		if command.CostUSD > 0 {
			return s.consumePersonalToken(ctx, tx, command, result)
		}
	}
	return result, nil
}

type tokenClearingState struct {
	tokenID, clearingID                                  int64
	available, frozen, clearingAvailable, clearingFrozen decimal.Decimal
}

func (s *Service) lockTokenAndUsageClearing(ctx context.Context, tx *sql.Tx, userID int64) (tokenClearingState, error) {
	var state tokenClearingState
	if err := s.ensureUserWallets(ctx, tx, userID); err != nil {
		return state, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='token' FOR UPDATE`, userID).Scan(&state.tokenID, &state.available, &state.frozen); err != nil {
		return state, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL AND account_kind='usage_clearing' FOR UPDATE`).Scan(&state.clearingID, &state.clearingAvailable, &state.clearingFrozen); err != nil {
		return state, err
	}
	return state, nil
}
func journalReference(prefix, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		value = uuid.NewString()
	}
	return truncate(prefix+value, 128)
}
func resultBalances(r extension.BillingResult, available, frozen decimal.Decimal) extension.BillingResult {
	a, f := mustFloat(available), mustFloat(frozen)
	r.NewBalance, r.FrozenBalance = &a, &f
	return r
}

func (s *Service) consumePersonalToken(ctx context.Context, tx *sql.Tx, c extension.BillingCommand, r extension.BillingResult) (extension.BillingResult, error) {
	state, err := s.lockTokenAndUsageClearing(ctx, tx, c.UserID)
	if err != nil {
		return r, err
	}
	amount := exactFloat(c.CostUSD)
	if state.available.LessThan(amount) {
		return r, ErrInsufficientToken
	}
	after, clearingAfter := state.available.Sub(amount), state.clearingAvailable.Add(amount)
	var journalID int64
	ref := journalReference("usage:", c.RequestID+":"+fmt.Sprint(c.APIKeyID))
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'api_usage',$3,jsonb_build_object('amount',$4::text,'platform',$5::text))RETURNING id`, uuid.New(), c.UserID, ref, money(amount), c.Platform).Scan(&journalID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=CASE id WHEN $1 THEN $2::numeric WHEN $3 THEN $4::numeric END,updated_at=NOW() WHERE id IN($1,$3)`, state.tokenID, after, state.clearingID, clearingAfter); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,updated_at=NOW() WHERE id=$2`, after, c.UserID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'available',$3,$4,$5),($1,$6,'available',$7,$8,$9)`, journalID, state.tokenID, amount.Neg(), after, state.frozen, state.clearingID, amount, clearingAfter, state.clearingFrozen); err != nil {
		return r, err
	}
	if err = s.debitTokenLots(ctx, tx, c.UserID, amount); err != nil {
		return r, err
	}
	return resultBalances(r, after, state.frozen), nil
}

func (s *Service) purchasePersonalSubscription(ctx context.Context, c extension.PaymentSubjectCommand) (extension.PaymentSubjectResult, error) {
	r := extension.PaymentSubjectResult{Handled: true}
	if c.Executor == nil || c.UserID <= 0 || c.OrderID <= 0 || c.Amount <= 0 {
		return r, ErrAmountInvalid
	}
	if err := s.ensureUserWallets(ctx, c.Executor, c.UserID); err != nil {
		return r, err
	}
	var cashID, clearingID int64
	var available, frozen, clearingAvailable, clearingFrozen decimal.Decimal
	if err := scanOne(ctx, c.Executor, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='cash' FOR UPDATE`, []any{c.UserID}, &cashID, &available, &frozen); err != nil {
		return r, err
	}
	if err := scanOne(ctx, c.Executor, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL AND account_kind='usage_clearing' FOR UPDATE`, nil, &clearingID, &clearingAvailable, &clearingFrozen); err != nil {
		return r, err
	}
	amount := exactFloat(c.Amount)
	if available.LessThan(amount) {
		return r, ErrInsufficientCash
	}
	after, clearingAfter := available.Sub(amount), clearingAvailable.Add(amount)
	var journalID int64
	reference := fmt.Sprintf("subscription_purchase:%d", c.OrderID)
	if err := scanOne(ctx, c.Executor, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'subscription_purchase',$3,jsonb_build_object('amount',$4::text,'order_id',$5::text,'group_id',$6::text))RETURNING id`, []any{uuid.New(), c.UserID, reference, money(amount), c.OrderID, c.GroupID}, &journalID); err != nil {
		return r, err
	}
	if _, err := c.Executor.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=CASE id WHEN $1 THEN $2::numeric WHEN $3 THEN $4::numeric END,updated_at=NOW() WHERE id IN($1,$3)`, cashID, after, clearingID, clearingAfter); err != nil {
		return r, err
	}
	if err := debitCashLotsForSubscription(ctx, c.Executor, c.UserID, journalID, cashID, amount, after, frozen); err != nil {
		return r, err
	}
	if _, err := c.Executor.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'available',$3,$4,$5)`, journalID, clearingID, amount, clearingAfter, clearingFrozen); err != nil {
		return r, err
	}
	r.Balance, _ = after.Float64()
	return r, nil
}

func debitCashLotsForSubscription(ctx context.Context, exec extension.SQLQueryExecutor, userID, journalID, cashID int64, amount, availableAfter, frozenAfter decimal.Decimal) error {
	remaining := amount
	rows, err := exec.QueryContext(ctx, `SELECT id,cash_remaining FROM tokenhub_wallet_fund_lots WHERE user_id=$1 AND cash_remaining>0 ORDER BY created_at,id FOR UPDATE`, userID)
	if err != nil {
		return err
	}
	type lot struct {
		id   int64
		take decimal.Decimal
	}
	used := []lot{}
	for rows.Next() && remaining.IsPositive() {
		var id int64
		var available decimal.Decimal
		if err = rows.Scan(&id, &available); err != nil {
			_ = rows.Close()
			return err
		}
		take := decimal.Min(available, remaining)
		used = append(used, lot{id: id, take: take})
		remaining = remaining.Sub(take)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if remaining.IsPositive() {
		return fmt.Errorf("cash fund lot invariant violated")
	}
	for _, item := range used {
		if _, err = exec.ExecContext(ctx, `UPDATE tokenhub_wallet_fund_lots SET cash_remaining=cash_remaining-$1,updated_at=NOW() WHERE id=$2`, item.take, item.id); err != nil {
			return err
		}
		if _, err = exec.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)VALUES($1,$2,'available',$3,$4,$5,$6)`, journalID, cashID, item.take.Neg(), availableAfter, frozenAfter, item.id); err != nil {
			return err
		}
	}
	return nil
}

func scanOne(ctx context.Context, exec extension.SQLQueryExecutor, query string, args []any, dest ...any) error {
	rows, err := exec.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	return rows.Scan(dest...)
}

func (s *Service) holdPersonalToken(ctx context.Context, tx *sql.Tx, c extension.BillingCommand, r extension.BillingResult) (extension.BillingResult, error) {
	amount := exactFloat(c.HoldAmount)
	if !amount.IsPositive() {
		return r, nil
	}
	state, err := s.lockTokenAndUsageClearing(ctx, tx, c.UserID)
	if err != nil {
		return r, err
	}
	if state.available.LessThan(amount) {
		return r, coreservice.ErrBatchImageInsufficientBalance
	}
	afterAvailable, afterFrozen := state.available.Sub(amount), state.frozen.Add(amount)
	var journalID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'batch_image_hold',$3,jsonb_build_object('amount',$4::text))RETURNING id`, uuid.New(), c.UserID, journalReference("batch_hold:", c.ReferenceID), money(amount)).Scan(&journalID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, state.tokenID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, c.UserID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'available',$3,$4,$5),($1,$2,'frozen',$6,$4,$5)`, journalID, state.tokenID, amount.Neg(), afterAvailable, afterFrozen, amount); err != nil {
		return r, err
	}
	return resultBalances(r, afterAvailable, afterFrozen), nil
}

func (s *Service) capturePersonalToken(ctx context.Context, tx *sql.Tx, c extension.BillingCommand, r extension.BillingResult) (extension.BillingResult, error) {
	hold, actual := exactFloat(c.HoldAmount), exactFloat(c.ActualAmount)
	if actual.GreaterThan(hold) {
		return r, coreservice.ErrBatchImageSettlementCostExceedsHold
	}
	state, err := s.lockTokenAndUsageClearing(ctx, tx, c.UserID)
	if err != nil {
		return r, err
	}
	if state.frozen.LessThan(hold) {
		return r, fmt.Errorf("token frozen balance is insufficient")
	}
	release := hold.Sub(actual)
	afterAvailable, afterFrozen, clearingAfter := state.available.Add(release), state.frozen.Sub(hold), state.clearingAvailable.Add(actual)
	var journalID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'batch_image_capture',$3,jsonb_build_object('hold',$4::text,'actual',$5::text))RETURNING id`, uuid.New(), c.UserID, journalReference("batch_capture:", c.ReferenceID), money(hold), money(actual)).Scan(&journalID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, state.tokenID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, clearingAfter, state.clearingID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, c.UserID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'frozen',$3,$4,$5),($1,$2,'available',$6,$4,$5),($1,$7,'available',$8,$9,$10)`, journalID, state.tokenID, hold.Neg(), afterAvailable, afterFrozen, release, state.clearingID, actual, clearingAfter, state.clearingFrozen); err != nil {
		return r, err
	}
	if actual.IsPositive() {
		if err = s.debitTokenLots(ctx, tx, c.UserID, actual); err != nil {
			return r, err
		}
	}
	return resultBalances(r, afterAvailable, afterFrozen), nil
}

func (s *Service) releasePersonalToken(ctx context.Context, tx *sql.Tx, c extension.BillingCommand, r extension.BillingResult) (extension.BillingResult, error) {
	amount := exactFloat(c.HoldAmount)
	if !amount.IsPositive() {
		return r, nil
	}
	state, err := s.lockTokenAndUsageClearing(ctx, tx, c.UserID)
	if err != nil {
		return r, err
	}
	if state.frozen.LessThan(amount) {
		return r, fmt.Errorf("token frozen balance is insufficient")
	}
	afterAvailable, afterFrozen := state.available.Add(amount), state.frozen.Sub(amount)
	var journalID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'batch_image_release',$3,jsonb_build_object('amount',$4::text))RETURNING id`, uuid.New(), c.UserID, journalReference("batch_release:", c.ReferenceID), money(amount)).Scan(&journalID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, state.tokenID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, c.UserID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'frozen',$3,$4,$5),($1,$2,'available',$6,$4,$5)`, journalID, state.tokenID, amount.Neg(), afterAvailable, afterFrozen, amount); err != nil {
		return r, err
	}
	return resultBalances(r, afterAvailable, afterFrozen), nil
}

func (s *Service) debitTokenLots(ctx context.Context, tx *sql.Tx, userID int64, amount decimal.Decimal) error {
	remaining := amount
	rows, err := tx.QueryContext(ctx, `
		SELECT l.id,
		       l.token_remaining-COALESCE((
		           SELECT SUM(ll.remaining_quantity)
		           FROM tokenhub_trade_listing_lots ll
		           WHERE ll.fund_lot_id=l.id
		       ),0) AS available_quantity
		FROM tokenhub_wallet_fund_lots l
		WHERE l.user_id=$1
		  AND l.token_remaining>COALESCE((
		      SELECT SUM(ll.remaining_quantity)
		      FROM tokenhub_trade_listing_lots ll
		      WHERE ll.fund_lot_id=l.id
		  ),0)
		ORDER BY l.created_at,l.id
		FOR UPDATE OF l
	`, userID)
	if err != nil {
		return err
	}
	type lot struct {
		id   int64
		take decimal.Decimal
	}
	used := []lot{}
	for rows.Next() && remaining.IsPositive() {
		var id int64
		var available decimal.Decimal
		if err = rows.Scan(&id, &available); err != nil {
			_ = rows.Close()
			return err
		}
		take := decimal.Min(available, remaining)
		used = append(used, lot{id, take})
		remaining = remaining.Sub(take)
	}
	_ = rows.Close()
	if remaining.IsPositive() {
		return fmt.Errorf("token fund lot invariant violated")
	}
	for _, item := range used {
		result, updateErr := tx.ExecContext(ctx, `
			UPDATE tokenhub_wallet_fund_lots l
			SET token_remaining=token_remaining-$1,updated_at=NOW()
			WHERE l.id=$2
			  AND l.token_remaining-COALESCE((
			      SELECT SUM(ll.remaining_quantity)
			      FROM tokenhub_trade_listing_lots ll
			      WHERE ll.fund_lot_id=l.id
			  ),0)>=$1
		`, item.take, item.id)
		if updateErr != nil {
			return updateErr
		}
		affected, updateErr := result.RowsAffected()
		if updateErr != nil {
			return updateErr
		}
		if affected != 1 {
			return fmt.Errorf("token fund lot reservation invariant violated")
		}
	}
	return nil
}
func mustFloat(value decimal.Decimal) float64 { result, _ := value.Float64(); return result }
