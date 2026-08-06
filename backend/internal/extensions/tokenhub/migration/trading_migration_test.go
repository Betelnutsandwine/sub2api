package migration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTradingMigrationDefinesMarketplaceStateAndGuards(t *testing.T) {
	content, err := FS.ReadFile("194_token_trading.sql")
	require.NoError(t, err)
	sql := string(content)
	for _, table := range []string{
		"tokenhub_trade_settings", "tokenhub_trade_listings", "tokenhub_trade_listing_lots",
		"tokenhub_trade_orders", "tokenhub_trade_events",
	} {
		require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS "+table)
	}
	require.Contains(t, sql, "DEFAULT FALSE")
	require.Contains(t, sql, "buyer_user_id <> seller_user_id")
	require.Contains(t, sql, "available_quantity + reserved_quantity + sold_quantity + released_quantity = total_quantity")
	require.Contains(t, sql, "UNIQUE(buyer_user_id, idempotency_key)")
	require.Contains(t, sql, "subject_namespace ~ '^[a-z][a-z0-9_]{0,31}$'")
}
