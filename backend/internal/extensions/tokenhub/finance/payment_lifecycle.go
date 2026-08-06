package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func exactFloat(value float64) decimal.Decimal { return decimal.NewFromFloat(value).Round(10) }

func (s *Service) StorePaymentFundingSnapshot(ctx context.Context, exec extension.SQLExecutor, snapshot extension.PaymentFundingSnapshot) error {
	if exec == nil || snapshot.OrderID <= 0 || snapshot.UserID <= 0 || snapshot.Subject.Namespace != "personal" {
		return nil
	}
	principal, bonus := exactFloat(snapshot.PrincipalAmount), exactFloat(snapshot.BonusAmount)
	if principal.IsNegative() || bonus.IsNegative() {
		return ErrAmountInvalid
	}
	multiplier := exactFloat(snapshot.Multiplier)
	if !multiplier.IsPositive() {
		multiplier = decimal.NewFromInt(1)
	}
	currency := strings.ToUpper(strings.TrimSpace(snapshot.Currency))
	if currency == "" {
		currency = "CNY"
	}
	_, err := exec.ExecContext(ctx, `
		INSERT INTO tokenhub_payment_funding_snapshots
			(payment_order_id,user_id,principal_amount,bonus_amount,multiplier,currency)
		VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(payment_order_id) DO NOTHING
	`, snapshot.OrderID, snapshot.UserID, principal, bonus, multiplier, currency)
	return err
}

func (s *Service) HandlePaymentSubject(ctx context.Context, command extension.PaymentSubjectCommand) (extension.PaymentSubjectResult, error) {
	if command.Subject.Namespace != "personal" || command.Subject.ID <= 0 {
		return extension.PaymentSubjectResult{}, nil
	}
	result := extension.PaymentSubjectResult{Handled: true}
	switch command.Operation {
	case extension.PaymentSubjectBalance:
		var balance decimal.Decimal
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(available_balance),0) FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind IN('cash','token')`, command.Subject.ID).Scan(&balance)
		if err != nil {
			return result, err
		}
		result.Balance, _ = balance.Float64()
		return result, nil
	case extension.PaymentSubjectCashBalance:
		if err := s.ensureUserWallets(ctx, s.db, command.Subject.ID); err != nil {
			return result, err
		}
		var balance decimal.Decimal
		err := s.db.QueryRowContext(ctx, `SELECT available_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='cash'`, command.Subject.ID).Scan(&balance)
		if err != nil {
			return result, err
		}
		result.Balance, _ = balance.Float64()
		return result, nil
	case extension.PaymentSubjectFulfillBalance:
		return result, s.fulfillPersonalRecharge(ctx, command)
	case extension.PaymentSubjectPurchaseSubscription:
		return s.purchasePersonalSubscription(ctx, command)
	case extension.PaymentSubjectAdjustBalance:
		var err error
		result.Balance, err = s.adjustPersonalRefund(ctx, command)
		return result, err
	default:
		return extension.PaymentSubjectResult{}, nil
	}
}

type lockedWallets struct {
	cashID, tokenID                                        int64
	cashAvailable, cashFrozen, tokenAvailable, tokenFrozen decimal.Decimal
}

func (s *Service) lockUserWallets(ctx context.Context, tx *sql.Tx, userID int64) (lockedWallets, error) {
	var result lockedWallets
	if err := s.ensureUserWallets(ctx, tx, userID); err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,account_kind,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind IN('cash','token') ORDER BY account_kind FOR UPDATE`, userID)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind string
		var available, frozen decimal.Decimal
		if err = rows.Scan(&id, &kind, &available, &frozen); err != nil {
			return result, err
		}
		if kind == walletCash {
			result.cashID, result.cashAvailable, result.cashFrozen = id, available, frozen
		} else {
			result.tokenID, result.tokenAvailable, result.tokenFrozen = id, available, frozen
		}
	}
	return result, rows.Err()
}

func lockSystemAccount(ctx context.Context, tx *sql.Tx, kind string) (int64, decimal.Decimal, decimal.Decimal, error) {
	var id int64
	var available, frozen decimal.Decimal
	err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL AND account_kind=$1 FOR UPDATE`, kind).Scan(&id, &available, &frozen)
	return id, available, frozen, err
}

func (s *Service) fulfillPersonalRecharge(ctx context.Context, command extension.PaymentSubjectCommand) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	reference := fmt.Sprintf("payment_order:%d", command.OrderID)
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tokenhub_wallet_journals WHERE business_type='payment_recharge' AND business_reference=$1)`, reference).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return tx.Commit()
	}
	principal, bonus := decimal.Zero, exactFloat(command.Amount)
	currency := "CNY"
	err = tx.QueryRowContext(ctx, `SELECT principal_amount,bonus_amount,currency FROM tokenhub_payment_funding_snapshots WHERE payment_order_id=$1`, command.OrderID).Scan(&principal, &bonus, &currency)
	if errors.Is(err, sql.ErrNoRows) {
		principal, bonus = decimal.Zero, exactFloat(command.Amount)
	} else if err != nil {
		return err
	}
	wallets, err := s.lockUserWallets(ctx, tx, command.UserID)
	if err != nil {
		return err
	}
	clearingID, clearingAvailable, clearingFrozen, err := lockSystemAccount(ctx, tx, "payment_clearing")
	if err != nil {
		return err
	}
	total := principal.Add(bonus)
	cashAfter := wallets.cashAvailable.Add(principal)
	tokenAfter := wallets.tokenAvailable.Add(bonus)
	clearingAfter := clearingAvailable.Sub(total)
	var journalID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'payment_recharge',$3,jsonb_build_object('principal',$4::text,'bonus',$5::text,'currency',$6::text))RETURNING id`, uuid.New(), command.UserID, reference, money(principal), money(bonus), currency).Scan(&journalID); err != nil {
		return err
	}
	if principal.IsPositive() {
		var lotID int64
		if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_fund_lots(user_id,source_type,source_reference,original_amount,cash_remaining,withdrawable)VALUES($1,'payment_principal',$2,$3,$3,TRUE)RETURNING id`, command.UserID, reference, principal).Scan(&lotID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)VALUES($1,$2,'available',$3,$4,$5,$6)`, journalID, wallets.cashID, principal, cashAfter, wallets.cashFrozen, lotID); err != nil {
			return err
		}
	}
	if bonus.IsPositive() {
		var lotID int64
		if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_fund_lots(user_id,source_type,source_reference,original_amount,token_remaining,withdrawable)VALUES($1,'payment_bonus',$2,$3,$3,FALSE)RETURNING id`, command.UserID, reference, bonus).Scan(&lotID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)VALUES($1,$2,'available',$3,$4,$5,$6)`, journalID, wallets.tokenID, bonus, tokenAfter, wallets.tokenFrozen, lotID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'available',$3,$4,$5)`, journalID, clearingID, total.Neg(), clearingAfter, clearingFrozen); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=CASE id WHEN $1 THEN $2::numeric WHEN $3 THEN $4::numeric WHEN $5 THEN $6::numeric END,updated_at=NOW() WHERE id IN($1,$3,$5)`, wallets.cashID, cashAfter, wallets.tokenID, tokenAfter, clearingID, clearingAfter); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,updated_at=NOW() WHERE id=$2`, tokenAfter, command.UserID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.invalidateBalanceCache(ctx, command.UserID)
	return nil
}

func (s *Service) adjustPersonalRefund(ctx context.Context, command extension.PaymentSubjectCommand) (float64, error) {
	delta := exactFloat(command.Amount)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	w, err := s.lockUserWallets(ctx, tx, command.Subject.ID)
	if err != nil {
		return 0, err
	}
	if delta.IsZero() {
		value, _ := w.cashAvailable.Add(w.tokenAvailable).Float64()
		return value, tx.Commit()
	}
	clearingID, clearingAvailable, clearingFrozen, err := lockSystemAccount(ctx, tx, "payment_clearing")
	if err != nil {
		return 0, err
	}
	type lotChange struct {
		id     int64
		kind   string
		amount decimal.Decimal
	}
	changes := make([]lotChange, 0)
	cashChange, tokenChange := decimal.Zero, decimal.Zero
	var reversalOf sql.NullInt64
	if delta.IsNegative() {
		needed := delta.Abs()
		tokenTarget := decimal.Min(w.tokenAvailable, needed)
		if tokenTarget.IsPositive() {
			rows, queryErr := tx.QueryContext(ctx, `
				SELECT id,token_remaining FROM tokenhub_wallet_fund_lots
				WHERE user_id=$1 AND token_remaining>0 ORDER BY created_at,id FOR UPDATE
			`, command.Subject.ID)
			if queryErr != nil {
				return 0, queryErr
			}
			left := tokenTarget
			for rows.Next() && left.IsPositive() {
				var id int64
				var available decimal.Decimal
				if queryErr = rows.Scan(&id, &available); queryErr != nil {
					_ = rows.Close()
					return 0, queryErr
				}
				take := decimal.Min(available, left)
				changes = append(changes, lotChange{id: id, kind: walletToken, amount: take})
				left = left.Sub(take)
			}
			_ = rows.Close()
			if left.IsPositive() {
				return 0, fmt.Errorf("token fund lot invariant violated")
			}
			tokenChange = tokenTarget.Neg()
			needed = needed.Sub(tokenTarget)
		}
		cashTarget := decimal.Min(w.cashAvailable, needed)
		if cashTarget.IsPositive() {
			rows, queryErr := tx.QueryContext(ctx, `
				SELECT l.id,l.cash_remaining-COALESCE((
					SELECT SUM(wfl.amount) FROM tokenhub_withdrawal_fund_lots wfl
					JOIN tokenhub_withdrawal_orders wo ON wo.id=wfl.withdrawal_id
					WHERE wfl.fund_lot_id=l.id AND wo.status IN ('PENDING_REVIEW','APPROVED','PROCESSING','PAYMENT_UNCERTAIN')
				),0) AS unreserved
				FROM tokenhub_wallet_fund_lots l
				WHERE l.user_id=$1 AND l.cash_remaining>0 ORDER BY l.created_at,l.id FOR UPDATE OF l
			`, command.Subject.ID)
			if queryErr != nil {
				return 0, queryErr
			}
			left := cashTarget
			for rows.Next() && left.IsPositive() {
				var id int64
				var available decimal.Decimal
				if queryErr = rows.Scan(&id, &available); queryErr != nil {
					_ = rows.Close()
					return 0, queryErr
				}
				if !available.IsPositive() {
					continue
				}
				take := decimal.Min(available, left)
				changes = append(changes, lotChange{id: id, kind: walletCash, amount: take})
				left = left.Sub(take)
			}
			_ = rows.Close()
			if left.IsPositive() {
				return 0, ErrInsufficientWithdrawable
			}
			cashChange = cashTarget.Neg()
			needed = needed.Sub(cashTarget)
		}
		if needed.IsPositive() {
			return 0, ErrInsufficientToken
		}
	} else {
		var originalID int64
		err = tx.QueryRowContext(ctx, `
			SELECT id FROM tokenhub_wallet_journals
			WHERE user_id=$1 AND business_type='payment_refund_adjustment' AND status='posted'
			  AND metadata->>'direction'='deduct' AND metadata->>'order_id'=$2
			ORDER BY id DESC LIMIT 1 FOR UPDATE
		`, command.Subject.ID, fmt.Sprint(command.OrderID)).Scan(&originalID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("refund rollback journal not found")
		}
		if err != nil {
			return 0, err
		}
		rows, queryErr := tx.QueryContext(ctx, `
			SELECT e.fund_lot_id,a.account_kind,-e.amount
			FROM tokenhub_wallet_entries e
			JOIN tokenhub_wallet_accounts a ON a.id=e.wallet_account_id
			WHERE e.journal_id=$1 AND a.owner_user_id=$2 AND e.amount<0
			  AND a.account_kind IN ('cash','token') AND e.fund_lot_id IS NOT NULL
			ORDER BY e.id FOR UPDATE OF e
		`, originalID, command.Subject.ID)
		if queryErr != nil {
			return 0, queryErr
		}
		restored := decimal.Zero
		for rows.Next() {
			var item lotChange
			if queryErr = rows.Scan(&item.id, &item.kind, &item.amount); queryErr != nil {
				_ = rows.Close()
				return 0, queryErr
			}
			changes = append(changes, item)
			restored = restored.Add(item.amount)
			if item.kind == walletCash {
				cashChange = cashChange.Add(item.amount)
			} else {
				tokenChange = tokenChange.Add(item.amount)
			}
		}
		_ = rows.Close()
		if !restored.Equal(delta) {
			return 0, fmt.Errorf("refund rollback amount does not match original deduction")
		}
		reversalOf = sql.NullInt64{Int64: originalID, Valid: true}
	}
	cashAfter, tokenAfter := w.cashAvailable.Add(cashChange), w.tokenAvailable.Add(tokenChange)
	clearingChange := cashChange.Add(tokenChange).Neg()
	clearingAfter := clearingAvailable.Add(clearingChange)
	reference := strings.TrimSpace(command.Reference)
	if reference == "" {
		reference = fmt.Sprintf("payment_refund:%d:%s", command.OrderID, uuid.NewString())
	}
	var journalID int64
	direction := "deduct"
	if delta.IsPositive() {
		direction = "rollback"
	}
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,reversal_of,metadata)VALUES($1,$2,'payment_refund_adjustment',$3,$4,jsonb_build_object('amount',$5::text,'reason',$6::text,'order_id',$7::text,'direction',$8::text))RETURNING id`, uuid.New(), command.Subject.ID, reference, reversalOf, money(delta), truncate(command.Reason, 500), command.OrderID, direction).Scan(&journalID); err != nil {
		return 0, err
	}
	for _, item := range changes {
		entryAmount := item.amount.Neg()
		availableAfter, frozenAfter, accountID := tokenAfter, w.tokenFrozen, w.tokenID
		lotColumn := "token_remaining"
		if item.kind == walletCash {
			availableAfter, frozenAfter, accountID = cashAfter, w.cashFrozen, w.cashID
			lotColumn = "cash_remaining"
		}
		if delta.IsPositive() {
			entryAmount = item.amount
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id)VALUES($1,$2,'available',$3,$4,$5,$6)`, journalID, accountID, entryAmount, availableAfter, frozenAfter, item.id); err != nil {
			return 0, err
		}
		operator := "-"
		if delta.IsPositive() {
			operator = "+"
		}
		if _, err = tx.ExecContext(ctx, fmt.Sprintf(`UPDATE tokenhub_wallet_fund_lots SET %s=%s%s$1,updated_at=NOW() WHERE id=$2`, lotColumn, lotColumn, operator), item.amount, item.id); err != nil {
			return 0, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'available',$3,$4,$5)`, journalID, clearingID, clearingChange, clearingAfter, clearingFrozen); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=CASE id WHEN $1 THEN $2::numeric WHEN $3 THEN $4::numeric WHEN $5 THEN $6::numeric END,updated_at=NOW() WHERE id IN($1,$3,$5)`, w.cashID, cashAfter, w.tokenID, tokenAfter, clearingID, clearingAfter); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,updated_at=NOW() WHERE id=$2`, tokenAfter, command.Subject.ID); err != nil {
		return 0, err
	}
	if reversalOf.Valid {
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_journals SET status='reversed' WHERE id=$1 AND status='posted'`, reversalOf.Int64); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	s.invalidateBalanceCache(ctx, command.Subject.ID)
	value, _ := cashAfter.Add(tokenAfter).Float64()
	return value, nil
}
