package billing

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/extension"
	tokenhubauth "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/auth"
	"github.com/stretchr/testify/require"
)

func TestHookAppliesOrganizationUsageInCallerTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT organization_id\s+FROM tokenhub_api_key_owners`).WithArgs(int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(int64(42)))
	mock.ExpectQuery(`UPDATE organizations SET balance`).WithArgs(2.5, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(17.5))
	mock.ExpectExec(`INSERT INTO organization_balance_transactions`).
		WithArgs(int64(42), int64(3), "req-1", int64(9), -2.5, 17.5).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO organization_member_monthly_usage`).
		WithArgs(int64(42), int64(3), 2.5).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE organization_platform_quotas`).
		WithArgs(int64(42), "openai", 2.5, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	result, err := NewHook(tokenhubauth.NewOwnershipResolver(db), nil).ApplyBilling(context.Background(), tx, extension.BillingCommand{
		Operation: extension.BillingOperationUsage, RequestID: "req-1", APIKeyID: 9, UserID: 3,
		Platform: "openai", CostUSD: 2.5, MemberCost: 2.5,
	})
	require.NoError(t, err)
	require.True(t, result.Handled)
	require.Equal(t, 17.5, *result.NewBalance)
	require.False(t, result.BalanceOverdrafted)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestHookUpdatesOrganizationSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT organization_id\s+FROM tokenhub_api_key_owners`).WithArgs(int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(int64(42)))
	mock.ExpectExec(`UPDATE organization_subscriptions`).WithArgs(1.25, int64(15), int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	subscriptionID := int64(15)
	result, err := NewHook(tokenhubauth.NewOwnershipResolver(db), nil).ApplyBilling(context.Background(), tx, extension.BillingCommand{
		APIKeyID: 9, SubscriptionID: &subscriptionID, SubscriptionCost: 1.25,
	})
	require.NoError(t, err)
	require.True(t, result.Handled)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestHookBatchImageLifecycle(t *testing.T) {
	tests := []struct {
		name      string
		operation string
		command   extension.BillingCommand
		expect    func(sqlmock.Sqlmock)
	}{
		{
			name: "hold", operation: extension.BillingOperationBatchHold,
			command: extension.BillingCommand{HoldAmount: 5, ReferenceID: "batch-1"},
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`UPDATE organizations\s+SET balance = balance -`).WithArgs(5.0, int64(42)).
					WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(15.0, 5.0))
				mock.ExpectExec(`INSERT INTO organization_balance_transactions`).
					WithArgs(int64(42), int64(3), "batch-1", -5.0, 15.0).
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name: "capture", operation: extension.BillingOperationBatchCapture,
			command: extension.BillingCommand{HoldAmount: 5, ActualAmount: 3, ReferenceID: "batch-1"},
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`UPDATE organizations\s+SET balance = balance \+`).WithArgs(5.0, 3.0, int64(42)).
					WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(17.0, 0.0))
				mock.ExpectExec(`INSERT INTO organization_balance_transactions`).
					WithArgs(int64(42), int64(3), "batch-1", 2.0, 17.0).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectExec(`INSERT INTO organization_member_monthly_usage`).WithArgs(int64(42), int64(3), 3.0).
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name: "release", operation: extension.BillingOperationBatchRelease,
			command: extension.BillingCommand{HoldAmount: 5, ReferenceID: "batch-1"},
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`UPDATE organizations\s+SET balance = balance \+`).WithArgs(5.0, int64(42)).
					WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(20.0, 0.0))
				mock.ExpectExec(`INSERT INTO organization_balance_transactions`).
					WithArgs(int64(42), int64(3), "batch-1", 5.0, 20.0).
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			mock.ExpectBegin()
			tx, err := db.BeginTx(context.Background(), nil)
			require.NoError(t, err)
			mock.ExpectQuery(`SELECT organization_id\s+FROM tokenhub_api_key_owners`).WithArgs(int64(9)).
				WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(int64(42)))
			tt.expect(mock)
			mock.ExpectCommit()
			command := tt.command
			command.Operation, command.APIKeyID, command.UserID = tt.operation, 9, 3
			result, err := NewHook(tokenhubauth.NewOwnershipResolver(db), nil).ApplyBilling(context.Background(), tx, command)
			require.NoError(t, err)
			require.True(t, result.Handled)
			require.NotNil(t, result.NewBalance)
			require.NotNil(t, result.FrozenBalance)
			require.NoError(t, tx.Commit())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
