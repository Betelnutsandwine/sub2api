package migration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFinanceMigrationDefinesAuditableWalletAndWithdrawalGuards(t *testing.T) {
	content, err := FS.ReadFile("192_finance_wallets_and_withdrawals.sql")
	require.NoError(t, err)
	sql := string(content)
	for _, table := range []string{
		"tokenhub_wallet_accounts", "tokenhub_wallet_journals", "tokenhub_wallet_entries",
		"tokenhub_wallet_fund_lots", "tokenhub_payment_credentials", "tokenhub_payment_password_history",
		"tokenhub_payment_security_events", "tokenhub_withdrawal_orders", "tokenhub_withdrawal_events",
		"tokenhub_payout_attempts", "tokenhub_withdrawal_evidence",
	} {
		require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS "+table)
	}
	require.Contains(t, sql, "CREATE TRIGGER tokenhub_personal_token_balance_sync")
	require.Contains(t, sql, "CREATE OR REPLACE FUNCTION tokenhub_sync_personal_token_balance()")
	require.Contains(t, sql, "CREATE CONSTRAINT TRIGGER tokenhub_wallet_journal_balance_check")
	require.Contains(t, sql, "CREATE TRIGGER tokenhub_wallet_entries_immutable")
	require.Contains(t, sql, "tokenhub_withdrawal_fund_lots")
	require.Contains(t, sql, "CHECK (amount <> 0)")
	require.GreaterOrEqual(t, strings.Count(sql, "ON CONFLICT"), 7)
}

func TestWithdrawalEvidenceMigrationExpandsSafeImageTypes(t *testing.T) {
	content, err := FS.ReadFile("193_expand_withdrawal_evidence_types.sql")
	require.NoError(t, err)
	sql := string(content)
	for _, mediaType := range []string{
		"image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp", "image/tiff",
		"image/avif", "image/heic", "image/heif", "application/pdf",
	} {
		require.Contains(t, sql, "'"+mediaType+"'")
	}
	require.NotContains(t, sql, "image/svg+xml")
}
