package finance

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestPaymentPasswordLocksAfterFiveFailures(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mini := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mini.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	pepper := []byte("01234567890123456789012345678901")
	hash, err := hashPIN("284739", pepper)
	require.NoError(t, err)
	service := &Service{db: db, redis: rdb, pepper: pepper, keyReady: true, encryptor: testEncryptor{}}
	meta := RequestMeta{IP: "127.0.0.1", UserAgent: "finance-test"}

	for attempt := 1; attempt <= 5; attempt++ {
		status := "active"
		if attempt == 5 {
			status = "locked"
		}
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT password_hash, credential_version, status, failed_attempts`).WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"password_hash", "credential_version", "status", "failed_attempts", "locked_until", "reset_at"}).
				AddRow(hash, 1, "active", attempt-1, nil, nil))
		mock.ExpectExec(`UPDATE tokenhub_payment_credentials`).
			WithArgs(attempt, status, sqlmock.AnyArg(), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO tokenhub_payment_security_events`).
			WithArgs(int64(42), "password_verify_failed", "failure", meta.IP, meta.UserAgent, 1, "withdrawal_apply").
			WillReturnResult(sqlmock.NewResult(1, 1))
		if attempt == 5 {
			mock.ExpectExec(`INSERT INTO tokenhub_payment_security_events`).
				WithArgs(int64(42), "password_locked", "blocked", meta.IP, meta.UserAgent, 1, "withdrawal_apply").
				WillReturnResult(sqlmock.NewResult(1, 1))
		}
		mock.ExpectCommit()
		_, err = service.authorizePaymentPassword(context.Background(), 42, "927461", meta, "withdrawal_apply")
		require.ErrorIs(t, err, ErrPaymentPasswordInvalid)
	}

	lockedUntil := time.Now().Add(30 * time.Minute)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT password_hash, credential_version, status, failed_attempts`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"password_hash", "credential_version", "status", "failed_attempts", "locked_until", "reset_at"}).
			AddRow(hash, 1, "locked", 5, lockedUntil, nil))
	mock.ExpectRollback()
	_, err = service.authorizePaymentPassword(context.Background(), 42, "284739", meta, "withdrawal_apply")
	require.ErrorIs(t, err, ErrPaymentPasswordLocked)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPaymentEmailCodeIsPurposeBoundAndConsumed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mini := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mini.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	service := &Service{db: db, redis: rdb, pepper: []byte("01234567890123456789012345678901")}
	userID, email, version, code := int64(9), "user@example.com", 3, "481527"
	key := "tokenhub:finance:otp:9:" + service.emailDigest(email) + ":payment_password:reset:3"
	require.NoError(t, rdb.HSet(context.Background(), key, "hash", service.codeHMAC(key, code), "attempts", 0).Err())
	require.NoError(t, rdb.Expire(context.Background(), key, paymentCodeTTL).Err())

	expectIdentity := func() {
		mock.ExpectQuery(`SELECT email FROM users`).WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow(email))
		mock.ExpectQuery(`SELECT credential_version FROM tokenhub_payment_credentials`).WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"credential_version"}).AddRow(version))
	}
	expectIdentity()
	require.ErrorIs(t, service.consumePaymentCode(context.Background(), userID, "change", code, version), ErrPaymentCodeInvalid)
	expectIdentity()
	require.NoError(t, service.consumePaymentCode(context.Background(), userID, "reset", code, version))
	expectIdentity()
	require.ErrorIs(t, service.consumePaymentCode(context.Background(), userID, "reset", code, version), ErrPaymentCodeInvalid)
	require.NoError(t, mock.ExpectationsWereMet())
}

type testEncryptor struct{}

func (testEncryptor) Encrypt(value string) (string, error) { return value, nil }
func (testEncryptor) Decrypt(value string) (string, error) { return value, nil }
