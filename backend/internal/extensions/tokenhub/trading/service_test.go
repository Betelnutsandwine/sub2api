package trading

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestParseDecimalEnforcesPositiveEightDecimalScale(t *testing.T) {
	value, err := parseDecimal("1.12345678", 8)
	require.NoError(t, err)
	require.True(t, value.Equal(decimal.RequireFromString("1.12345678")))
	for _, raw := range []string{"0", "-1", "1.123456789", "not-a-number"} {
		_, err = parseDecimal(raw, 8)
		require.ErrorIs(t, err, ErrInvalidAmount)
	}
}

func TestDecimalFloatAcceptsOrdinaryCurrencyDecimals(t *testing.T) {
	value, err := decimalFloat(decimal.RequireFromString("0.10"))
	require.NoError(t, err)
	require.InDelta(t, 0.1, value, 1e-12)
}

func TestPaymentReleaseGuardKeepsPaidFailedOrdersReserved(t *testing.T) {
	require.True(t, paymentBlocksTradeRelease(payment.OrderStatusFailed, true))
	require.True(t, paymentBlocksTradeRelease(payment.OrderStatusPaid, false))
	require.True(t, paymentBlocksTradeRelease(payment.OrderStatusRecharging, false))
	require.True(t, paymentBlocksTradeRelease(payment.OrderStatusCompleted, false))
	require.False(t, paymentBlocksTradeRelease(payment.OrderStatusFailed, false))
	require.False(t, paymentBlocksTradeRelease(payment.OrderStatusCancelled, false))
}

func TestHandlePaymentSubjectLinksExtensionOrderInsideCallerTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectExec(`(?s)UPDATE tokenhub_trade_orders.*payment_order_id IS NULL OR payment_order_id=\$1`).WithArgs(int64(77), int64(12), int64(5)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	result, err := (&Service{db: db}).HandlePaymentSubject(context.Background(), extension.PaymentSubjectCommand{
		Operation: extension.PaymentSubjectCreateOrder,
		Subject:   extension.SubjectRef{Namespace: "token_trade", ID: 12},
		UserID:    5, OrderID: 77, OrderType: payment.OrderTypeTokenTrade, Executor: db,
	})
	require.NoError(t, err)
	require.True(t, result.Handled)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestHandlePaymentSubjectRejectsPaymentOrderRebinding(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectExec(`(?s)UPDATE tokenhub_trade_orders.*payment_order_id IS NULL OR payment_order_id=\$1`).
		WithArgs(int64(88), int64(12), int64(5)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	result, err := (&Service{db: db}).HandlePaymentSubject(context.Background(), extension.PaymentSubjectCommand{
		Operation: extension.PaymentSubjectCreateOrder,
		Subject:   extension.SubjectRef{Namespace: "token_trade", ID: 12},
		UserID:    5, OrderID: 88, OrderType: payment.OrderTypeTokenTrade, Executor: db,
	})
	require.ErrorIs(t, err, ErrOrderState)
	require.True(t, result.Handled)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestHandlePaymentSubjectKeepsReservationThroughRecoveryDeadline(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	deadline := time.Now().Add(time.Hour)
	mock.ExpectExec(`UPDATE tokenhub_trade_orders`).WithArgs(sqlmock.AnyArg(), "payment_cancelled", int64(12), int64(77)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	result, err := (&Service{db: db}).HandlePaymentSubject(context.Background(), extension.PaymentSubjectCommand{
		Operation: extension.PaymentSubjectOrderTerminal,
		Subject:   extension.SubjectRef{Namespace: "token_trade", ID: 12},
		OrderID:   77, OrderType: payment.OrderTypeTokenTrade,
		TerminalStatus: payment.OrderStatusCancelled, RecoverableUntil: &deadline,
	})
	require.NoError(t, err)
	require.True(t, result.Handled)
	require.NoError(t, mock.ExpectationsWereMet())
}
