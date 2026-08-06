package finance

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	mobilePattern        = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	alipayPattern        = regexp.MustCompile(`^[A-Za-z0-9@._+\-]{5,128}$`)
	recipientNamePattern = regexp.MustCompile(`^[\p{Han}\p{L}·•.'’\- ]{2,64}$`)
	payoutOrderPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{6,128}$`)
)

func withdrawalWalletAmount(payoutAmount, exchangeRate decimal.Decimal) (decimal.Decimal, error) {
	if !payoutAmount.IsPositive() || !exchangeRate.IsPositive() {
		return decimal.Zero, ErrAmountInvalid
	}
	amount := payoutAmount.Div(exchangeRate).Round(10)
	if !amount.IsPositive() {
		return decimal.Zero, ErrAmountInvalid
	}
	return amount, nil
}

func validateWithdrawalRecipient(kind, account, name string) error {
	switch kind {
	case "mobile":
		if !mobilePattern.MatchString(account) {
			return ErrWithdrawalMobileInvalid
		}
	case "alipay_id":
		if !alipayPattern.MatchString(account) {
			return ErrWithdrawalAlipayInvalid
		}
	default:
		return ErrWithdrawalAccountKindInvalid
	}
	if count := utf8.RuneCountInString(name); count < 2 || count > 64 || !recipientNamePattern.MatchString(name) {
		return ErrWithdrawalRecipientInvalid
	}
	return nil
}

func (s *Service) ApplyWithdrawal(ctx context.Context, userID int64, input WithdrawalInput, meta RequestMeta) (Withdrawal, error) {
	if err := s.requireWithdrawalEnabled(ctx); err != nil {
		return Withdrawal{}, err
	}
	if err := s.requireWithdrawalsReady(); err != nil {
		return Withdrawal{}, err
	}
	payoutAmount, err := parsePositiveAmount(input.Amount)
	if err != nil {
		return Withdrawal{}, err
	}
	if payoutAmount.LessThan(s.withdrawalMin) || payoutAmount.GreaterThan(s.withdrawalMax) {
		return Withdrawal{}, ErrWithdrawalLimit.WithMetadata(map[string]string{
			"min_amount": money(s.withdrawalMin), "max_amount": money(s.withdrawalMax),
		})
	}
	exchangeRate, err := s.withdrawalExchangeRate(ctx)
	if err != nil {
		return Withdrawal{}, err
	}
	walletAmount, err := withdrawalWalletAmount(payoutAmount, exchangeRate)
	if err != nil {
		return Withdrawal{}, err
	}
	idempotency := strings.TrimSpace(input.IdempotencyKey)
	if _, err = uuid.Parse(idempotency); err != nil {
		return Withdrawal{}, ErrIdempotencyRequired
	}
	kind := strings.ToLower(strings.TrimSpace(input.AccountKind))
	account := strings.TrimSpace(input.AccountValue)
	name := strings.TrimSpace(input.RecipientName)
	if err = validateWithdrawalRecipient(kind, account, name); err != nil {
		return Withdrawal{}, err
	}
	if err = s.checkCredentialCooldown(ctx, userID, 24*time.Hour, ErrWithdrawalCooldown); err != nil {
		return Withdrawal{}, err
	}
	version, err := s.authorizePaymentPassword(ctx, userID, input.PaymentPassword, meta, "withdrawal_apply")
	if err != nil {
		return Withdrawal{}, err
	}
	fingerprint := s.withdrawalFingerprint(payoutAmount, walletAmount, exchangeRate, kind, account, name)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Withdrawal{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockIdempotency(ctx, tx, "withdrawal", userID, idempotency); err != nil {
		return Withdrawal{}, err
	}
	var existingID int64
	var existingFingerprint string
	err = tx.QueryRowContext(ctx, `SELECT id,request_fingerprint FROM tokenhub_withdrawal_orders WHERE user_id=$1 AND idempotency_key=$2`, userID, idempotency).Scan(&existingID, &existingFingerprint)
	if err == nil {
		if existingFingerprint != fingerprint {
			return Withdrawal{}, ErrIdempotencyConflict
		}
		if err = tx.Commit(); err != nil {
			return Withdrawal{}, err
		}
		return s.GetWithdrawal(ctx, userID, existingID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Withdrawal{}, err
	}
	credential, err := loadCredentialForUpdate(ctx, tx, userID)
	if err != nil {
		return Withdrawal{}, err
	}
	if credential.version != version {
		return Withdrawal{}, ErrCredentialChanged
	}
	if err = cooldownError(credential.resetAt, 24*time.Hour, ErrWithdrawalCooldown); err != nil {
		return Withdrawal{}, err
	}
	if err = s.ensureUserWallets(ctx, tx, userID); err != nil {
		return Withdrawal{}, err
	}
	var cashID int64
	var available, frozen decimal.Decimal
	if err = tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='cash' FOR UPDATE`, userID).Scan(&cashID, &available, &frozen); err != nil {
		return Withdrawal{}, err
	}
	if available.LessThan(walletAmount) {
		return Withdrawal{}, ErrInsufficientCash
	}
	remaining := walletAmount
	lotRows, err := tx.QueryContext(ctx, `
		SELECT l.id,l.cash_remaining-COALESCE((
			SELECT SUM(wfl.amount) FROM tokenhub_withdrawal_fund_lots wfl
			JOIN tokenhub_withdrawal_orders wo ON wo.id=wfl.withdrawal_id
			WHERE wfl.fund_lot_id=l.id AND wo.status IN ('PENDING_REVIEW','APPROVED','PROCESSING','PAYMENT_UNCERTAIN')
		),0) AS unreserved
		FROM tokenhub_wallet_fund_lots l WHERE l.user_id=$1 AND l.withdrawable=TRUE AND l.cash_remaining>0
		ORDER BY l.created_at,l.id FOR UPDATE
	`, userID)
	if err != nil {
		return Withdrawal{}, err
	}
	type reservedLot struct {
		id     int64
		amount decimal.Decimal
	}
	lots := []reservedLot{}
	for lotRows.Next() && remaining.IsPositive() {
		var id int64
		var value decimal.Decimal
		if err = lotRows.Scan(&id, &value); err != nil {
			_ = lotRows.Close()
			return Withdrawal{}, err
		}
		if !value.IsPositive() {
			continue
		}
		take := decimal.Min(value, remaining)
		lots = append(lots, reservedLot{id, take})
		remaining = remaining.Sub(take)
	}
	_ = lotRows.Close()
	if remaining.IsPositive() {
		return Withdrawal{}, ErrInsufficientWithdrawable
	}
	accountEncrypted, err := s.encryptor.Encrypt(account)
	if err != nil {
		return Withdrawal{}, err
	}
	nameEncrypted, err := s.encryptor.Encrypt(name)
	if err != nil {
		return Withdrawal{}, err
	}
	journalNo := uuid.New()
	var journalID int64
	if err = tx.QueryRowContext(ctx, `
		INSERT INTO tokenhub_wallet_journals (journal_no,user_id,business_type,business_reference,idempotency_key,metadata)
		VALUES ($1,$2,'withdrawal_freeze',$3,$4,jsonb_build_object('amount',$5::text,'payout_amount',$6::text,'payout_currency','CNY','wallet_currency','USD','exchange_rate',$7::text,'credential_version',$8::integer)) RETURNING id
	`, journalNo, userID, "withdrawal:"+idempotency, idempotency, money(walletAmount), money(payoutAmount), money(exchangeRate), version).Scan(&journalID); err != nil {
		return Withdrawal{}, err
	}
	availableAfter, frozenAfter := available.Sub(walletAmount), frozen.Add(walletAmount)
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, availableAfter, frozenAfter, cashID); err != nil {
		return Withdrawal{}, err
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO tokenhub_wallet_entries (journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)
		VALUES ($1,$2,'available',$3,$4,$5),($1,$2,'frozen',$6,$4,$5)
	`, journalID, cashID, walletAmount.Neg(), availableAfter, frozenAfter, walletAmount); err != nil {
		return Withdrawal{}, err
	}
	withdrawalNo := uuid.New()
	var id int64
	if err = tx.QueryRowContext(ctx, `
		INSERT INTO tokenhub_withdrawal_orders
			(withdrawal_no,user_id,amount,account_kind,account_value_encrypted,recipient_name_encrypted,
			 account_value_masked,recipient_name_masked,idempotency_key,request_fingerprint,credential_version,applied_journal_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id
	`, withdrawalNo, userID, payoutAmount, kind, accountEncrypted, nameEncrypted, maskAccount(account), maskName(name), idempotency, fingerprint, version, journalID).Scan(&id); err != nil {
		return Withdrawal{}, err
	}
	for _, lot := range lots {
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_withdrawal_fund_lots(withdrawal_id,fund_lot_id,amount) VALUES($1,$2,$3)`, id, lot.id, lot.amount); err != nil {
			return Withdrawal{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_withdrawal_events(withdrawal_id,to_status,actor_user_id,actor_role) VALUES($1,'PENDING_REVIEW',$2,'user')`, id, userID); err != nil {
		return Withdrawal{}, err
	}
	if err = insertSecurityEvent(ctx, tx, userID, "fund_operation_authorized", "success", meta, version, withdrawalNo.String()); err != nil {
		return Withdrawal{}, err
	}
	if err = tx.Commit(); err != nil {
		return Withdrawal{}, err
	}
	return s.GetWithdrawal(ctx, userID, id)
}

func (s *Service) withdrawalFingerprint(payoutAmount, walletAmount, exchangeRate decimal.Decimal, kind, account, name string) string {
	mac := hmac.New(sha256.New, s.pepper)
	_, _ = mac.Write([]byte(money(payoutAmount) + "\x00" + money(walletAmount) + "\x00" + money(exchangeRate) + "\x00" + kind + "\x00" + account + "\x00" + name))
	return hex.EncodeToString(mac.Sum(nil))
}
func maskAccount(value string) string {
	r := []rune(value)
	if len(r) <= 4 {
		return strings.Repeat("*", len(r))
	}
	return string(r[:2]) + strings.Repeat("*", len(r)-4) + string(r[len(r)-2:])
}
func maskName(value string) string {
	r := []rune(value)
	if len(r) <= 1 {
		return "*"
	}
	return string(r[0]) + strings.Repeat("*", len(r)-1)
}

const withdrawalSelect = `SELECT o.id,o.withdrawal_no::text,o.user_id,o.amount,o.fee_amount,
	COALESCE((SELECT SUM(wfl.amount) FROM tokenhub_withdrawal_fund_lots wfl WHERE wfl.withdrawal_id=o.id),o.amount),
	COALESCE(j.metadata->>'payout_currency','USD'),COALESCE(j.metadata->>'exchange_rate','1'),
	o.status,o.account_kind,o.account_value_masked,o.recipient_name_masked,o.reviewed_by,o.paid_by,
	o.reviewed_at,o.paid_at,o.completed_at,o.created_at,o.updated_at
	FROM tokenhub_withdrawal_orders o LEFT JOIN tokenhub_wallet_journals j ON j.id=o.applied_journal_id`

func scanWithdrawal(scanner interface{ Scan(...any) error }) (Withdrawal, error) {
	var w Withdrawal
	var amount, fee, walletAmount, exchangeRate decimal.Decimal
	err := scanner.Scan(&w.ID, &w.WithdrawalNo, &w.UserID, &amount, &fee, &walletAmount, &w.Currency, &exchangeRate, &w.Status, &w.AccountKind, &w.AccountValueMasked, &w.RecipientNameMasked, &w.ReviewedBy, &w.PaidBy, &w.ReviewedAt, &w.PaidAt, &w.CompletedAt, &w.CreatedAt, &w.UpdatedAt)
	w.Amount, w.FeeAmount, w.WalletAmount = money(amount), money(fee), money(walletAmount)
	w.WalletCurrency, w.ExchangeRate = "USD", money(exchangeRate)
	return w, err
}
func (s *Service) GetWithdrawal(ctx context.Context, userID, id int64) (Withdrawal, error) {
	w, err := scanWithdrawal(s.db.QueryRowContext(ctx, withdrawalSelect+` WHERE o.id=$1 AND o.user_id=$2`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Withdrawal{}, ErrWithdrawalNotFound
	}
	return w, err
}
func (s *Service) GetWithdrawalAdmin(ctx context.Context, id int64) (WithdrawalDetail, error) {
	w, err := scanWithdrawal(s.db.QueryRowContext(ctx, withdrawalSelect+` WHERE o.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return WithdrawalDetail{}, ErrWithdrawalNotFound
	}
	if err != nil {
		return WithdrawalDetail{}, err
	}
	detail := WithdrawalDetail{Withdrawal: w, Events: []WithdrawalEvent{}, Attempts: []PayoutAttempt{}}
	rows, err := s.db.QueryContext(ctx, `SELECT id,from_status,to_status,actor_user_id,actor_role,note,created_at FROM tokenhub_withdrawal_events WHERE withdrawal_id=$1 ORDER BY id`, id)
	if err != nil {
		return detail, err
	}
	for rows.Next() {
		var e WithdrawalEvent
		if err = rows.Scan(&e.ID, &e.FromStatus, &e.ToStatus, &e.ActorUserID, &e.ActorRole, &e.Note, &e.CreatedAt); err != nil {
			_ = rows.Close()
			return detail, err
		}
		detail.Events = append(detail.Events, e)
	}
	_ = rows.Close()
	attempts, err := s.listAttempts(ctx, id)
	detail.Attempts = attempts
	return detail, err
}

func (s *Service) ListWithdrawals(ctx context.Context, userID int64, status string, page, pageSize int, admin bool) (Page[Withdrawal], error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	where := " WHERE 1=1"
	args := []any{}
	if !admin {
		args = append(args, userID)
		where += fmt.Sprintf(" AND o.user_id=$%d", len(args))
	}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.ToUpper(strings.TrimSpace(status)))
		where += fmt.Sprintf(" AND o.status=$%d", len(args))
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM tokenhub_withdrawal_orders o"+where, args...).Scan(&total); err != nil {
		return Page[Withdrawal]{}, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, withdrawalSelect+where+fmt.Sprintf(" ORDER BY o.created_at DESC,o.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return Page[Withdrawal]{}, err
	}
	defer rows.Close()
	items := make([]Withdrawal, 0, pageSize)
	for rows.Next() {
		item, scanErr := scanWithdrawal(rows)
		if scanErr != nil {
			return Page[Withdrawal]{}, scanErr
		}
		items = append(items, item)
	}
	return Page[Withdrawal]{Items: items, Total: total, Page: page, PageSize: pageSize, Pages: max(1, int(math.Ceil(float64(total)/float64(pageSize))))}, rows.Err()
}

func (s *Service) CancelWithdrawal(ctx context.Context, userID, id int64) (Withdrawal, error) {
	if err := s.releaseWithdrawal(ctx, id, userID, "user", withdrawalCancelled, "用户取消提现"); err != nil {
		return Withdrawal{}, err
	}
	return s.GetWithdrawal(ctx, userID, id)
}

func (s *Service) ReviewWithdrawal(ctx context.Context, adminID, id int64, approve bool, note string) (WithdrawalDetail, error) {
	if approve {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return WithdrawalDetail{}, err
		}
		defer func() { _ = tx.Rollback() }()
		var status string
		if err = tx.QueryRowContext(ctx, `SELECT status FROM tokenhub_withdrawal_orders WHERE id=$1 FOR UPDATE`, id).Scan(&status); errors.Is(err, sql.ErrNoRows) {
			return WithdrawalDetail{}, ErrWithdrawalNotFound
		} else if err != nil {
			return WithdrawalDetail{}, err
		}
		if status != withdrawalPendingReview {
			return WithdrawalDetail{}, ErrWithdrawalState
		}
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET status='APPROVED',reviewed_by=$1,reviewed_at=NOW(),review_note=$2,updated_at=NOW() WHERE id=$3`, adminID, truncate(note, 2000), id); err != nil {
			return WithdrawalDetail{}, err
		}
		if err = insertWithdrawalEvent(ctx, tx, id, status, withdrawalApproved, adminID, "admin", note); err != nil {
			return WithdrawalDetail{}, err
		}
		if err = tx.Commit(); err != nil {
			return WithdrawalDetail{}, err
		}
	} else {
		if err := s.releaseWithdrawalReviewed(ctx, id, adminID, withdrawalRejected, note); err != nil {
			return WithdrawalDetail{}, err
		}
	}
	return s.GetWithdrawalAdmin(ctx, id)
}

func (s *Service) releaseWithdrawalReviewed(ctx context.Context, id, adminID int64, target, note string) error {
	return s.releaseWithdrawalWithReview(ctx, id, adminID, "admin", target, note, true)
}

func (s *Service) releaseWithdrawal(ctx context.Context, id, actorID int64, role, target, note string) error {
	return s.releaseWithdrawalWithReview(ctx, id, actorID, role, target, note, false)
}

func (s *Service) releaseWithdrawalWithReview(ctx context.Context, id, actorID int64, role, target, note string, recordReview bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	var userID int64
	var amount decimal.Decimal
	if err = tx.QueryRowContext(ctx, `SELECT o.status,o.user_id,COALESCE((SELECT SUM(wfl.amount) FROM tokenhub_withdrawal_fund_lots wfl WHERE wfl.withdrawal_id=o.id),o.amount) FROM tokenhub_withdrawal_orders o WHERE o.id=$1 FOR UPDATE`, id).Scan(&status, &userID, &amount); errors.Is(err, sql.ErrNoRows) {
		return ErrWithdrawalNotFound
	} else if err != nil {
		return err
	}
	if status != withdrawalPendingReview {
		return ErrWithdrawalState
	}
	var accountID int64
	var available, frozen decimal.Decimal
	if err = tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='cash' FOR UPDATE`, userID).Scan(&accountID, &available, &frozen); err != nil {
		return err
	}
	if frozen.LessThan(amount) {
		return fmt.Errorf("withdrawal frozen balance invariant violated")
	}
	afterAvailable, afterFrozen := available.Add(amount), frozen.Sub(amount)
	var journalID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata) VALUES($1,$2,'withdrawal_release',$3,jsonb_build_object('amount',$4::text)) RETURNING id`, uuid.New(), userID, fmt.Sprintf("withdrawal:%d:%s", id, target), money(amount)).Scan(&journalID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, accountID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after) VALUES($1,$2,'frozen',$3,$4,$5),($1,$2,'available',$6,$4,$5)`, journalID, accountID, amount.Neg(), afterAvailable, afterFrozen, amount); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET status=$1,release_journal_id=$2,cancelled_at=CASE WHEN $4 THEN NOW() ELSE cancelled_at END,updated_at=NOW() WHERE id=$3`, target, journalID, id, target == withdrawalCancelled); err != nil {
		return err
	}
	if recordReview {
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET reviewed_by=$1,reviewed_at=NOW(),review_note=$2 WHERE id=$3`, actorID, truncate(note, 2000), id); err != nil {
			return err
		}
	}
	if err = insertWithdrawalEvent(ctx, tx, id, status, target, actorID, role, note); err != nil {
		return err
	}
	return tx.Commit()
}

func insertWithdrawalEvent(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, id int64, from, to string, actorID int64, role, note string) error {
	_, err := exec.ExecContext(ctx, `INSERT INTO tokenhub_withdrawal_events(withdrawal_id,from_status,to_status,actor_user_id,actor_role,note)VALUES($1,$2,$3,$4,$5,$6)`, id, from, to, actorID, role, truncate(note, 2000))
	return err
}

func (s *Service) RevealRecipient(ctx context.Context, id int64) (RevealedRecipient, error) {
	if err := s.requireKey(); err != nil {
		return RevealedRecipient{}, err
	}
	var kind, accountCipher, nameCipher string
	err := s.db.QueryRowContext(ctx, `SELECT account_kind,account_value_encrypted,recipient_name_encrypted FROM tokenhub_withdrawal_orders WHERE id=$1`, id).Scan(&kind, &accountCipher, &nameCipher)
	if errors.Is(err, sql.ErrNoRows) {
		return RevealedRecipient{}, ErrWithdrawalNotFound
	}
	if err != nil {
		return RevealedRecipient{}, err
	}
	account, err := s.encryptor.Decrypt(accountCipher)
	if err != nil {
		return RevealedRecipient{}, err
	}
	name, err := s.encryptor.Decrypt(nameCipher)
	if err != nil {
		return RevealedRecipient{}, err
	}
	return RevealedRecipient{AccountKind: kind, AccountValue: account, RecipientName: name}, nil
}

func (s *Service) StartPayout(ctx context.Context, adminID, id int64) (PayoutAttempt, error) {
	if err := s.requireWithdrawalsReady(); err != nil {
		return PayoutAttempt{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PayoutAttempt{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM tokenhub_withdrawal_orders WHERE id=$1 FOR UPDATE`, id).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return PayoutAttempt{}, ErrWithdrawalNotFound
	} else if err != nil {
		return PayoutAttempt{}, err
	}
	if status != withdrawalApproved {
		return PayoutAttempt{}, ErrWithdrawalState
	}
	attemptNo := uuid.New()
	var attempt PayoutAttempt
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_payout_attempts(attempt_no,withdrawal_id,created_by)VALUES($1,$2,$3)RETURNING id,attempt_no::text,status,created_by,created_at,updated_at`, attemptNo, id, adminID).Scan(&attempt.ID, &attempt.AttemptNo, &attempt.Status, &attempt.CreatedBy, &attempt.CreatedAt, &attempt.UpdatedAt); err != nil {
		return PayoutAttempt{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET status='PROCESSING',paid_by=$1,updated_at=NOW() WHERE id=$2`, adminID, id); err != nil {
		return PayoutAttempt{}, err
	}
	if err = insertWithdrawalEvent(ctx, tx, id, status, withdrawalProcessing, adminID, "admin", ""); err != nil {
		return PayoutAttempt{}, err
	}
	if err = tx.Commit(); err != nil {
		return PayoutAttempt{}, err
	}
	return attempt, nil
}

func (s *Service) listAttempts(ctx context.Context, id int64) ([]PayoutAttempt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id,p.attempt_no::text,p.status,COALESCE(p.alipay_order_no,''),p.transferred_at,p.note,p.created_by,(SELECT COUNT(*) FROM tokenhub_withdrawal_evidence e WHERE e.payout_attempt_id=p.id),p.created_at,p.updated_at FROM tokenhub_payout_attempts p WHERE withdrawal_id=$1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PayoutAttempt{}
	for rows.Next() {
		var p PayoutAttempt
		if err = rows.Scan(&p.ID, &p.AttemptNo, &p.Status, &p.AlipayOrderNo, &p.TransferredAt, &p.Note, &p.CreatedBy, &p.EvidenceCount, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Service) CompletePayout(ctx context.Context, adminID, withdrawalID, attemptID int64, target, orderNo string, transferredAt *time.Time, note string) (WithdrawalDetail, error) {
	target = strings.ToUpper(strings.TrimSpace(target))
	if target != withdrawalSucceeded && target != withdrawalFailed && target != withdrawalUncertain {
		return WithdrawalDetail{}, ErrWithdrawalState
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return WithdrawalDetail{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	var userID int64
	var amount, fee decimal.Decimal
	var appliedAt time.Time
	if err = tx.QueryRowContext(ctx, `SELECT o.status,o.user_id,COALESCE((SELECT SUM(wfl.amount) FROM tokenhub_withdrawal_fund_lots wfl WHERE wfl.withdrawal_id=o.id),o.amount),o.fee_amount,o.created_at FROM tokenhub_withdrawal_orders o WHERE o.id=$1 FOR UPDATE`, withdrawalID).Scan(&status, &userID, &amount, &fee, &appliedAt); errors.Is(err, sql.ErrNoRows) {
		return WithdrawalDetail{}, ErrWithdrawalNotFound
	} else if err != nil {
		return WithdrawalDetail{}, err
	}
	if status != withdrawalProcessing && status != withdrawalUncertain {
		return WithdrawalDetail{}, ErrWithdrawalState
	}
	if !withdrawalTransitionAllowed(status, target) {
		return WithdrawalDetail{}, ErrWithdrawalState
	}
	var attemptStatus string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM tokenhub_payout_attempts WHERE id=$1 AND withdrawal_id=$2 FOR UPDATE`, attemptID, withdrawalID).Scan(&attemptStatus); errors.Is(err, sql.ErrNoRows) {
		return WithdrawalDetail{}, ErrWithdrawalNotFound
	} else if err != nil {
		return WithdrawalDetail{}, err
	}
	if attemptStatus != status {
		return WithdrawalDetail{}, ErrWithdrawalState
	}
	if target == withdrawalSucceeded {
		orderNo = strings.TrimSpace(orderNo)
		if orderNo == "" {
			return WithdrawalDetail{}, ErrPayoutOrderRequired
		}
		if !payoutOrderPattern.MatchString(orderNo) {
			return WithdrawalDetail{}, ErrPayoutOrderInvalid
		}
		if transferredAt == nil || transferredAt.Before(appliedAt.Add(-5*time.Minute)) || transferredAt.After(time.Now().Add(5*time.Minute)) {
			return WithdrawalDetail{}, ErrPayoutTimeInvalid
		}
		if err = lockIdempotency(ctx, tx, "alipay_order", 0, orderNo); err != nil {
			return WithdrawalDetail{}, err
		}
		var orderUsed bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tokenhub_payout_attempts WHERE alipay_order_no=$1 AND id<>$2)`, orderNo, attemptID).Scan(&orderUsed); err != nil {
			return WithdrawalDetail{}, err
		}
		if orderUsed {
			return WithdrawalDetail{}, ErrPayoutOrderDuplicate
		}
		var evidenceCount int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokenhub_withdrawal_evidence WHERE payout_attempt_id=$1`, attemptID).Scan(&evidenceCount); err != nil {
			return WithdrawalDetail{}, err
		}
		if evidenceCount < 1 {
			return WithdrawalDetail{}, ErrEvidenceRequired
		}
		if err = s.settleWithdrawal(ctx, tx, withdrawalID, userID, amount, fee); err != nil {
			return WithdrawalDetail{}, err
		}
	} else if target == withdrawalFailed {
		if err = s.releaseFailedWithdrawal(ctx, tx, withdrawalID, userID, amount); err != nil {
			return WithdrawalDetail{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_payout_attempts SET status=$1::varchar,alipay_order_no=CASE WHEN $1::varchar='SUCCEEDED' THEN $2 ELSE alipay_order_no END,transferred_at=CASE WHEN $1::varchar='SUCCEEDED' THEN $3 ELSE transferred_at END,note=$4,updated_at=NOW() WHERE id=$5`, target, nullableString(orderNo), transferredAt, truncate(note, 2000), attemptID); err != nil {
		return WithdrawalDetail{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET status=$1::varchar,paid_by=$2,paid_at=CASE WHEN $1::varchar='SUCCEEDED' THEN $3 ELSE paid_at END,completed_at=CASE WHEN $1::varchar IN ('SUCCEEDED','FAILED') THEN NOW() ELSE completed_at END,updated_at=NOW() WHERE id=$4`, target, adminID, transferredAt, withdrawalID); err != nil {
		return WithdrawalDetail{}, err
	}
	if err = insertWithdrawalEvent(ctx, tx, withdrawalID, status, target, adminID, "admin", note); err != nil {
		return WithdrawalDetail{}, err
	}
	if err = tx.Commit(); err != nil {
		return WithdrawalDetail{}, err
	}
	return s.GetWithdrawalAdmin(ctx, withdrawalID)
}

func withdrawalTransitionAllowed(from, to string) bool {
	switch from {
	case withdrawalPendingReview:
		return to == withdrawalCancelled || to == withdrawalRejected || to == withdrawalApproved
	case withdrawalApproved:
		return to == withdrawalProcessing
	case withdrawalProcessing:
		return to == withdrawalFailed || to == withdrawalUncertain || to == withdrawalSucceeded
	case withdrawalUncertain:
		return to == withdrawalFailed || to == withdrawalSucceeded
	default:
		return false
	}
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.TrimSpace(value)
}
func (s *Service) releaseFailedWithdrawal(ctx context.Context, tx *sql.Tx, id, userID int64, amount decimal.Decimal) error {
	var accountID int64
	var available, frozen decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='cash' FOR UPDATE`, userID).Scan(&accountID, &available, &frozen); err != nil {
		return err
	}
	if frozen.LessThan(amount) {
		return fmt.Errorf("withdrawal frozen balance invariant violated")
	}
	afterAvailable, afterFrozen := available.Add(amount), frozen.Sub(amount)
	var journalID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'withdrawal_failed_release',$3,jsonb_build_object('amount',$4::text))RETURNING id`, uuid.New(), userID, fmt.Sprintf("withdrawal:%d:failed", id), money(amount)).Scan(&journalID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW()WHERE id=$3`, afterAvailable, afterFrozen, accountID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'frozen',$3,$4,$5),($1,$2,'available',$6,$4,$5)`, journalID, accountID, amount.Neg(), afterAvailable, afterFrozen, amount); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET release_journal_id=$1 WHERE id=$2`, journalID, id)
	return err
}
func (s *Service) settleWithdrawal(ctx context.Context, tx *sql.Tx, id, userID int64, amount, fee decimal.Decimal) error {
	var cashID int64
	var cashAvailable, cashFrozen decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='cash' FOR UPDATE`, userID).Scan(&cashID, &cashAvailable, &cashFrozen); err != nil {
		return err
	}
	if cashFrozen.LessThan(amount) {
		return fmt.Errorf("withdrawal frozen balance invariant violated")
	}
	var clearingID, feeID int64
	var clearingAvailable, feeAvailable decimal.Decimal
	rows, err := tx.QueryContext(ctx, `SELECT id,account_kind,available_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL AND account_kind IN('withdrawal_clearing','fee') ORDER BY account_kind FOR UPDATE`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var accountID int64
		var kind string
		var available decimal.Decimal
		if err = rows.Scan(&accountID, &kind, &available); err != nil {
			_ = rows.Close()
			return err
		}
		if kind == "fee" {
			feeID, feeAvailable = accountID, available
		} else {
			clearingID, clearingAvailable = accountID, available
		}
	}
	_ = rows.Close()
	net := amount.Sub(fee)
	cashFrozenAfter := cashFrozen.Sub(amount)
	clearingAfter := clearingAvailable.Add(net)
	feeAfter := feeAvailable.Add(fee)
	var journalID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata)VALUES($1,$2,'withdrawal_settlement',$3,jsonb_build_object('amount',$4::text,'fee',$5::text))RETURNING id`, uuid.New(), userID, fmt.Sprintf("withdrawal:%d:success", id), money(amount), money(fee)).Scan(&journalID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET frozen_balance=$1,updated_at=NOW()WHERE id=$2`, cashFrozenAfter, cashID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW()WHERE id=$2`, clearingAfter, clearingID); err != nil {
		return err
	}
	if fee.IsPositive() {
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW()WHERE id=$2`, feeAfter, feeID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'frozen',$3,$4,$5),($1,$6,'available',$7,$8,0)`, journalID, cashID, amount.Neg(), cashAvailable, cashFrozenAfter, clearingID, net, clearingAfter); err != nil {
		return err
	}
	if fee.IsPositive() {
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after)VALUES($1,$2,'available',$3,$4,0)`, journalID, feeID, fee, feeAfter); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_fund_lots l SET cash_remaining=l.cash_remaining-w.amount,updated_at=NOW() FROM tokenhub_withdrawal_fund_lots w WHERE w.withdrawal_id=$1 AND w.fund_lot_id=l.id`, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE tokenhub_withdrawal_orders SET settlement_journal_id=$1 WHERE id=$2`, journalID, id)
	return err
}
