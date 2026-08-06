package finance

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestDebitTokenLotsUsesOnlyQuantityOutsideTradeReservations(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectBegin()
	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	mock.ExpectQuery(`(?s)SELECT l.id,.*tokenhub_trade_listing_lots.*FOR UPDATE OF l`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "available_quantity"}).AddRow(int64(9), "2.00000000"))
	mock.ExpectExec(`(?s)UPDATE tokenhub_wallet_fund_lots l.*tokenhub_trade_listing_lots`).
		WithArgs("2", int64(9)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = (&Service{}).debitTokenLots(context.Background(), tx, 42, decimal.RequireFromString("2"))
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}
