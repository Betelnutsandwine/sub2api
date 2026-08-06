package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type credentialRow struct {
	hash        string
	version     int
	status      string
	failed      int
	lockedUntil sql.NullTime
	resetAt     sql.NullTime
}

func (s *Service) SetPaymentPassword(ctx context.Context, userID int64, code, pin, confirm string, meta RequestMeta) error {
	if err := s.requireKey(); err != nil {
		return err
	}
	if pin != confirm {
		return ErrPaymentPasswordMismatch
	}
	if err := validatePIN(pin); err != nil {
		return err
	}
	_, version, exists, err := s.currentEmailAndVersion(ctx, userID)
	if err != nil {
		return err
	}
	if exists {
		return ErrPaymentPasswordAlreadySet
	}
	if err = s.consumePaymentCode(ctx, userID, "set", code, version); err != nil {
		return err
	}
	hashed, err := hashPIN(pin, s.pepper)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO tokenhub_payment_credentials
			(user_id, password_hash, credential_version, status, set_at, created_at, updated_at)
		VALUES ($1, $2, 1, 'active', NOW(), NOW(), NOW())
		ON CONFLICT (user_id) DO NOTHING
	`, userID, hashed)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ErrPaymentPasswordAlreadySet
	}
	if err = insertSecurityEvent(ctx, tx, userID, "password_set", "success", meta, 1, ""); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.sendSecurityNotice(ctx, userID, "支付密码设置成功", "您的 TokenHub 支付密码已设置。如非本人操作，请立即联系管理员冻结资金操作。")
	return nil
}

func (s *Service) ChangePaymentPassword(ctx context.Context, userID int64, oldPIN, code, pin, confirm string, meta RequestMeta) error {
	if err := s.requireKey(); err != nil {
		return err
	}
	if pin != confirm {
		return ErrPaymentPasswordMismatch
	}
	if err := validatePIN(pin); err != nil {
		return err
	}
	version, err := s.authorizePaymentPassword(ctx, userID, oldPIN, meta, "password_change")
	if err != nil {
		return err
	}
	if err = s.consumePaymentCode(ctx, userID, "change", code, version); err != nil {
		return err
	}
	if err = s.replacePaymentPassword(ctx, userID, version, pin, false, meta); err != nil {
		return err
	}
	s.sendSecurityNotice(ctx, userID, "支付密码修改成功", "您的 TokenHub 支付密码已修改。如非本人操作，请立即联系管理员冻结资金操作。")
	return nil
}

func (s *Service) ResetPaymentPassword(ctx context.Context, userID int64, code, pin, confirm string, meta RequestMeta) error {
	if err := s.requireKey(); err != nil {
		return err
	}
	if pin != confirm {
		return ErrPaymentPasswordMismatch
	}
	if err := validatePIN(pin); err != nil {
		return err
	}
	_, version, exists, err := s.currentEmailAndVersion(ctx, userID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrPaymentPasswordNotSet
	}
	if err = s.consumePaymentCode(ctx, userID, "reset", code, version); err != nil {
		return err
	}
	if err = s.replacePaymentPassword(ctx, userID, version, pin, true, meta); err != nil {
		return err
	}
	s.sendSecurityNotice(ctx, userID, "支付密码已重置", "您的 TokenHub 支付密码已通过邮箱重置。提现将冷却 24 小时，转入 Token 钱包将冷却 1 小时。")
	return nil
}

func (s *Service) replacePaymentPassword(ctx context.Context, userID int64, expectedVersion int, pin string, reset bool, meta RequestMeta) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := loadCredentialForUpdate(ctx, tx, userID)
	if err != nil {
		return err
	}
	if current.version != expectedVersion {
		return ErrCredentialChanged
	}
	if verifyPIN(pin, current.hash, s.pepper) {
		return ErrPaymentPasswordReused
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT password_hash FROM tokenhub_payment_password_history
		WHERE user_id = $1 ORDER BY credential_version DESC LIMIT 3
	`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var historical string
		if err = rows.Scan(&historical); err != nil {
			_ = rows.Close()
			return err
		}
		if verifyPIN(pin, historical, s.pepper) {
			_ = rows.Close()
			return ErrPaymentPasswordReused
		}
	}
	if err = rows.Close(); err != nil {
		return err
	}
	newHash, err := hashPIN(pin, s.pepper)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO tokenhub_payment_password_history (user_id, password_hash, credential_version)
		VALUES ($1, $2, $3)
	`, userID, current.hash, current.version); err != nil {
		return err
	}
	newVersion := current.version + 1
	eventType := "password_change"
	if reset {
		eventType = "password_reset"
		_, err = tx.ExecContext(ctx, `
			UPDATE tokenhub_payment_credentials
			SET password_hash=$1, credential_version=$2, status='active', failed_attempts=0,
				locked_until=NULL, reset_at=NOW(), changed_at=NOW(), updated_at=NOW()
			WHERE user_id=$3 AND credential_version=$4
		`, newHash, newVersion, userID, current.version)
	} else {
		_, err = tx.ExecContext(ctx, `
			UPDATE tokenhub_payment_credentials
			SET password_hash=$1, credential_version=$2, status='active', failed_attempts=0,
				locked_until=NULL, changed_at=NOW(), updated_at=NOW()
			WHERE user_id=$3 AND credential_version=$4
		`, newHash, newVersion, userID, current.version)
	}
	if err != nil {
		return err
	}
	if err = insertSecurityEvent(ctx, tx, userID, eventType, "success", meta, newVersion, ""); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `
		DELETE FROM tokenhub_payment_password_history
		WHERE user_id=$1 AND id NOT IN (
			SELECT id FROM tokenhub_payment_password_history WHERE user_id=$1 ORDER BY credential_version DESC LIMIT 3
		)
	`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) authorizePaymentPassword(ctx context.Context, userID int64, pin string, meta RequestMeta, operation string) (int, error) {
	if err := s.requireKey(); err != nil {
		return 0, err
	}
	if !s.allowPINAttempt(ctx, userID, meta.IP) {
		return 0, ErrPaymentPasswordRateLimited
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	credential, err := loadCredentialForUpdate(ctx, tx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPaymentPasswordNotSet
	}
	if err != nil {
		return 0, err
	}
	now := time.Now()
	if credential.status == "disabled" {
		return 0, ErrPaymentPasswordDisabled
	}
	if credential.status == "locked" && credential.lockedUntil.Valid && credential.lockedUntil.Time.After(now) {
		locked := ErrPaymentPasswordLocked.WithMetadata(map[string]string{"retry_at": credential.lockedUntil.Time.UTC().Format(time.RFC3339)})
		return 0, locked
	}
	if credential.status == "locked" {
		credential.status, credential.failed = "active", 0
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_payment_credentials SET status='active', failed_attempts=0, locked_until=NULL, updated_at=NOW() WHERE user_id=$1`, userID); err != nil {
			return 0, err
		}
		if err = insertSecurityEvent(ctx, tx, userID, "password_unlocked", "success", meta, credential.version, operation); err != nil {
			return 0, err
		}
	}
	if !verifyPIN(pin, credential.hash, s.pepper) {
		failed := credential.failed + 1
		status := "active"
		var lockedUntil any
		if failed >= 5 {
			status = "locked"
			lockedUntil = now.Add(paymentLockDuration)
		}
		if _, err = tx.ExecContext(ctx, `
			UPDATE tokenhub_payment_credentials
			SET failed_attempts=$1, status=$2, locked_until=$3, last_failed_at=NOW(), updated_at=NOW()
			WHERE user_id=$4
		`, failed, status, lockedUntil, userID); err != nil {
			return 0, err
		}
		if err = insertSecurityEvent(ctx, tx, userID, "password_verify_failed", "failure", meta, credential.version, operation); err != nil {
			return 0, err
		}
		if status == "locked" {
			if err = insertSecurityEvent(ctx, tx, userID, "password_locked", "blocked", meta, credential.version, operation); err != nil {
				return 0, err
			}
		}
		if err = tx.Commit(); err != nil {
			return 0, err
		}
		return 0, ErrPaymentPasswordInvalid
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE tokenhub_payment_credentials
		SET failed_attempts=0, last_failed_at=NULL, status='active', locked_until=NULL, updated_at=NOW()
		WHERE user_id=$1
	`, userID); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	_ = s.redis.Del(ctx, fmt.Sprintf("tokenhub:finance:pin:user:%d", userID)).Err()
	return credential.version, nil
}

// AuthorizeFundOperation verifies the payment password for an extension-owned
// wallet operation. The returned version must be rechecked in the posting
// transaction so password changes cannot race a balance mutation.
func (s *Service) AuthorizeFundOperation(ctx context.Context, userID int64, pin string, meta RequestMeta, operation string) (int, error) {
	return s.authorizePaymentPassword(ctx, userID, pin, meta, operation)
}

// VerifyCredentialVersion locks and rechecks the credential used to authorize
// a fund operation.
func (s *Service) VerifyCredentialVersion(ctx context.Context, tx *sql.Tx, userID int64, version int) error {
	credential, err := loadCredentialForUpdate(ctx, tx, userID)
	if err != nil {
		return err
	}
	if credential.version != version {
		return ErrCredentialChanged
	}
	return nil
}

func loadCredentialForUpdate(ctx context.Context, tx *sql.Tx, userID int64) (credentialRow, error) {
	var row credentialRow
	err := tx.QueryRowContext(ctx, `
		SELECT password_hash, credential_version, status, failed_attempts, locked_until, reset_at
		FROM tokenhub_payment_credentials WHERE user_id=$1 FOR UPDATE
	`, userID).Scan(&row.hash, &row.version, &row.status, &row.failed, &row.lockedUntil, &row.resetAt)
	return row, err
}

func (s *Service) allowPINAttempt(ctx context.Context, userID int64, ip string) bool {
	if s.redis == nil {
		return false
	}
	userKey := fmt.Sprintf("tokenhub:finance:pin:user:%d", userID)
	ipKey := "tokenhub:finance:pin:ip:" + s.emailDigest(strings.TrimSpace(ip))
	userCount, userErr := s.redis.Incr(ctx, userKey).Result()
	ipCount, ipErr := s.redis.Incr(ctx, ipKey).Result()
	if userErr != nil || ipErr != nil {
		return false
	}
	if userCount == 1 {
		_ = s.redis.Expire(ctx, userKey, time.Minute).Err()
	}
	if ipCount == 1 {
		_ = s.redis.Expire(ctx, ipKey, time.Minute).Err()
	}
	return userCount <= 10 && ipCount <= 60
}

func insertSecurityEvent(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, userID int64, eventType, result string, meta RequestMeta, version int, reference string) error {
	_, err := exec.ExecContext(ctx, `
		INSERT INTO tokenhub_payment_security_events
			(user_id, event_type, result, ip_address, user_agent, credential_version, operation_reference)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, userID, eventType, result, truncate(meta.IP, 64), truncate(meta.UserAgent, 512), version, truncate(reference, 128))
	return err
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func (s *Service) sendSecurityNotice(ctx context.Context, userID int64, subject, message string) {
	var email string
	if err := s.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id=$1`, userID).Scan(&email); err != nil || strings.TrimSpace(email) == "" {
		return
	}
	_ = s.email.SendEmail(context.WithoutCancel(ctx), email, subject, "<p>"+message+"</p>")
}

func cooldownError(resetAt sql.NullTime, duration time.Duration, template *infraerrors.ApplicationError) error {
	if !resetAt.Valid {
		return nil
	}
	until := resetAt.Time.Add(duration)
	if until.After(time.Now()) {
		return template.WithMetadata(map[string]string{"available_at": until.UTC().Format(time.RFC3339), "retry_after_seconds": strconv.FormatInt(int64(time.Until(until).Seconds()), 10)})
	}
	return nil
}
