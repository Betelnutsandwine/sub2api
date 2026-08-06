package finance

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestAllocationIdempotentReplayReturnsExistingJournalWithoutMovingFunds(t *testing.T) {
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
	userID := int64(42)
	idempotency := "550e8400-e29b-41d4-a716-446655440000"
	journalNo := "8a5b77a1-c30e-4a88-8f16-6bf2e12f75ab"

	mock.ExpectQuery(`SELECT reset_at FROM tokenhub_payment_credentials`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"reset_at"}).AddRow(nil))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT password_hash, credential_version, status, failed_attempts`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"password_hash", "credential_version", "status", "failed_attempts", "locked_until", "reset_at"}).
			AddRow(hash, 1, "active", 0, nil, nil))
	mock.ExpectExec(`UPDATE tokenhub_payment_credentials`).WithArgs(userID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("wallet_allocation:42:" + idempotency).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT journal_no::text, metadata->>'amount'`).WithArgs(userID, idempotency).
		WillReturnRows(sqlmock.NewRows([]string{"journal_no", "amount"}).AddRow(journalNo, "100.0000000000"))
	mock.ExpectCommit()
	mock.ExpectExec(`INSERT INTO tokenhub_wallet_accounts`).WithArgs(userID).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT account_kind, available_balance, frozen_balance, currency`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"account_kind", "available_balance", "frozen_balance", "currency"}).
			AddRow(walletCash, "500.0000000000", "0", "CNY").AddRow(walletToken, "20.0000000000", "0", "CNY"))
	mock.ExpectQuery(`SELECT COALESCE\(SUM\(GREATEST`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"withdrawable"}).AddRow("500.0000000000"))

	result, err := service.Allocate(context.Background(), userID, AllocationInput{
		Amount: "100", PaymentPassword: "284739", IdempotencyKey: idempotency,
	}, RequestMeta{IP: "127.0.0.1"})
	require.NoError(t, err)
	require.Equal(t, journalNo, result.JournalNo)
	require.Equal(t, "100.0000000000", result.Amount)
	require.Equal(t, "500.0000000000", result.Summary.Cash.Available)
	require.NoError(t, mock.ExpectationsWereMet())
}
