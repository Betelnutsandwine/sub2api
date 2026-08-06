package finance

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestWithdrawalWalletAmountConvertsCNYToUSD(t *testing.T) {
	amount, err := withdrawalWalletAmount(decimal.RequireFromString("100.00"), decimal.RequireFromString("7.15"))
	require.NoError(t, err)
	require.Equal(t, "13.9860139860", money(amount))

	_, err = withdrawalWalletAmount(decimal.RequireFromString("100.00"), decimal.Zero)
	require.ErrorIs(t, err, ErrAmountInvalid)
}

func TestApplyWithdrawalRejectsWhenFeatureIsDisabled(t *testing.T) {
	_, err := (&Service{}).ApplyWithdrawal(context.Background(), 42, WithdrawalInput{}, RequestMeta{})
	require.ErrorIs(t, err, ErrWithdrawalDisabled)
}

func TestWithdrawalStateMachine(t *testing.T) {
	allowed := [][2]string{
		{withdrawalPendingReview, withdrawalCancelled}, {withdrawalPendingReview, withdrawalRejected},
		{withdrawalPendingReview, withdrawalApproved}, {withdrawalApproved, withdrawalProcessing},
		{withdrawalProcessing, withdrawalFailed}, {withdrawalProcessing, withdrawalUncertain},
		{withdrawalProcessing, withdrawalSucceeded}, {withdrawalUncertain, withdrawalFailed},
		{withdrawalUncertain, withdrawalSucceeded},
	}
	for _, transition := range allowed {
		require.True(t, withdrawalTransitionAllowed(transition[0], transition[1]), "%s -> %s", transition[0], transition[1])
	}
	for _, transition := range [][2]string{
		{withdrawalPendingReview, withdrawalSucceeded}, {withdrawalApproved, withdrawalSucceeded},
		{withdrawalUncertain, withdrawalUncertain}, {withdrawalFailed, withdrawalProcessing},
		{withdrawalSucceeded, withdrawalFailed},
	} {
		require.False(t, withdrawalTransitionAllowed(transition[0], transition[1]), "%s -> %s", transition[0], transition[1])
	}
}

func TestRejectWithdrawalUsesSeparateCancellationFlag(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT o.status,o.user_id,COALESCE`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"status", "user_id", "amount"}).
			AddRow(withdrawalPendingReview, int64(42), "1.4000000000"))
	mock.ExpectQuery(`SELECT id,available_balance,frozen_balance`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "available_balance", "frozen_balance"}).
			AddRow(int64(10), "5.0000000000", "1.4000000000"))
	mock.ExpectQuery(`INSERT INTO tokenhub_wallet_journals`).WithArgs(
		sqlmock.AnyArg(), int64(42), "withdrawal:7:REJECTED", "1.4000000000",
	).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(20)))
	mock.ExpectExec(`UPDATE tokenhub_wallet_accounts`).WithArgs("6.4", "0", int64(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tokenhub_wallet_entries`).WithArgs(
		int64(20), int64(10), "-1.4", "6.4", "0", "1.4",
	).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`UPDATE tokenhub_withdrawal_orders SET status=\$1,release_journal_id=\$2,cancelled_at=CASE WHEN \$4`).
		WithArgs(withdrawalRejected, int64(20), int64(7), false).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE tokenhub_withdrawal_orders SET reviewed_by`).WithArgs(int64(99), "资料不符", int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tokenhub_withdrawal_events`).WithArgs(
		int64(7), withdrawalPendingReview, withdrawalRejected, int64(99), "admin", "资料不符",
	).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = (&Service{db: db}).releaseWithdrawalReviewed(context.Background(), 7, 99, withdrawalRejected, "资料不符")
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCompletePayoutUsesConsistentStatusParameterType(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	appliedAt := time.Now().Add(-time.Hour)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT o.status,o.user_id,COALESCE`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"status", "user_id", "amount", "fee_amount", "created_at"}).
			AddRow(withdrawalProcessing, int64(42), "1.4000000000", "0", appliedAt))
	mock.ExpectQuery(`SELECT status FROM tokenhub_payout_attempts`).WithArgs(int64(8), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(withdrawalProcessing))
	mock.ExpectExec(`UPDATE tokenhub_payout_attempts SET status=\$1::varchar`).
		WithArgs(withdrawalUncertain, nil, nil, "待核实", int64(8)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE tokenhub_withdrawal_orders SET status=\$1::varchar`).
		WithArgs(withdrawalUncertain, int64(99), nil, int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tokenhub_withdrawal_events`).WithArgs(
		int64(7), withdrawalProcessing, withdrawalUncertain, int64(99), "admin", "待核实",
	).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT o.id,o.withdrawal_no::text`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "withdrawal_no", "user_id", "amount", "fee_amount", "wallet_amount", "currency", "exchange_rate",
			"status", "account_kind", "account_value_masked", "recipient_name_masked", "reviewed_by", "paid_by",
			"reviewed_at", "paid_at", "completed_at", "created_at", "updated_at",
		}).AddRow(
			int64(7), "00000000-0000-0000-0000-000000000007", int64(42), "10", "0", "1.4", "CNY", "7.1428571429",
			withdrawalUncertain, "alipay_id", "ab***yz", "张*", int64(99), int64(99),
			appliedAt, nil, nil, appliedAt, appliedAt,
		))
	mock.ExpectQuery(`SELECT id,from_status,to_status`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "from_status", "to_status", "actor_user_id", "actor_role", "note", "created_at"}))
	mock.ExpectQuery(`SELECT p.id,p.attempt_no::text`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "attempt_no", "status", "alipay_order_no", "transferred_at", "note", "created_by", "evidence_count", "created_at", "updated_at"}))

	detail, err := (&Service{db: db}).CompletePayout(context.Background(), 99, 7, 8, withdrawalUncertain, "", nil, "待核实")
	require.NoError(t, err)
	require.Equal(t, withdrawalUncertain, detail.Status)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestWithdrawalRecipientAndPayoutIdentifiers(t *testing.T) {
	for _, name := range []string{"张三", "欧阳·娜娜", "Alice Smith", "O'Connor"} {
		require.True(t, recipientNamePattern.MatchString(name), name)
	}
	for _, name := range []string{"张", "张三123", "张三\n伪造", "😀😀"} {
		require.False(t, recipientNamePattern.MatchString(name), name)
	}
	require.True(t, payoutOrderPattern.MatchString("202607301234567890"))
	require.False(t, payoutOrderPattern.MatchString("bad order number"))
}

func TestWithdrawalRecipientErrorsAreFieldSpecific(t *testing.T) {
	tests := []struct {
		kind    string
		account string
		name    string
		want    error
	}{
		{kind: "mobile", account: "12345", name: "张三", want: ErrWithdrawalMobileInvalid},
		{kind: "alipay_id", account: "支付宝账号", name: "张三", want: ErrWithdrawalAlipayInvalid},
		{kind: "bank_card", account: "user@example.com", name: "张三", want: ErrWithdrawalAccountKindInvalid},
		{kind: "alipay_id", account: "user@example.com", name: "rdkj@qq.com", want: ErrWithdrawalRecipientInvalid},
	}

	for _, test := range tests {
		require.ErrorIs(t, validateWithdrawalRecipient(test.kind, test.account, test.name), test.want)
	}
}
