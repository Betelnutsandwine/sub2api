package finance

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/stretchr/testify/require"
)

func TestPurchasePersonalSubscriptionDebitsCashWalletAndLots(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectExec(`INSERT INTO tokenhub_wallet_accounts`).WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "available_balance", "frozen_balance"}).AddRow(10, "50.0000000000", "0"))
	mock.ExpectQuery(`SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "available_balance", "frozen_balance"}).AddRow(20, "5.0000000000", "0"))
	mock.ExpectQuery(`INSERT INTO tokenhub_wallet_journals`).WithArgs(sqlmock.AnyArg(), int64(42), "subscription_purchase:99", "30.0000000000", int64(99), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(30))
	mock.ExpectExec(`UPDATE tokenhub_wallet_accounts SET available_balance=CASE id WHEN \$1 THEN \$2::numeric WHEN \$3 THEN \$4::numeric END`).WithArgs(int64(10), "20", int64(20), "35").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectQuery(`SELECT id,cash_remaining FROM tokenhub_wallet_fund_lots`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "cash_remaining"}).AddRow(40, "40.0000000000"))
	mock.ExpectExec(`UPDATE tokenhub_wallet_fund_lots`).WithArgs("30", int64(40)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tokenhub_wallet_entries`).WithArgs(int64(30), int64(10), "-30", "20", "0", int64(40)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tokenhub_wallet_entries`).WithArgs(int64(30), int64(20), "30", "35", "0").WillReturnResult(sqlmock.NewResult(0, 1))

	result, err := (&Service{}).purchasePersonalSubscription(context.Background(), extension.PaymentSubjectCommand{
		UserID: 42, OrderID: 99, GroupID: 7, Amount: 30, Executor: db,
	})

	require.NoError(t, err)
	require.True(t, result.Handled)
	require.InDelta(t, 20, result.Balance, 0.000001)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPurchasePersonalSubscriptionRejectsInsufficientCashBalance(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectExec(`INSERT INTO tokenhub_wallet_accounts`).WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "available_balance", "frozen_balance"}).AddRow(10, "5.0000000000", "0"))
	mock.ExpectQuery(`SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "available_balance", "frozen_balance"}).AddRow(20, "5.0000000000", "0"))

	_, err = (&Service{}).purchasePersonalSubscription(context.Background(), extension.PaymentSubjectCommand{
		UserID: 42, OrderID: 99, GroupID: 7, Amount: 30, Executor: db,
	})

	require.ErrorIs(t, err, ErrInsufficientCash)
	require.NoError(t, mock.ExpectationsWereMet())
}
