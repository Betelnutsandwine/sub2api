package migration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSidecarCompatibilityMigrationIsIdempotentAndComplete(t *testing.T) {
	content, err := FS.ReadFile("190_sidecar_compatibility.sql")
	require.NoError(t, err)
	sql := string(content)

	for _, table := range []string{
		"tokenhub_api_key_owners",
		"tokenhub_usage_attributions",
		"tokenhub_payment_targets",
		"tokenhub_redeem_targets",
		"tokenhub_batch_image_owners",
		"tokenhub_subscription_plan_targets",
		"tokenhub_user_profiles",
	} {
		require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS "+table)
	}
	for _, trigger := range []string{
		"tokenhub_api_keys_owner_sync",
		"tokenhub_usage_attribution_sync",
		"tokenhub_payment_target_sync",
		"tokenhub_redeem_target_sync",
		"tokenhub_batch_image_owner_sync",
		"tokenhub_subscription_plan_target_sync",
		"tokenhub_user_profile_sync",
	} {
		require.Contains(t, sql, "DROP TRIGGER IF EXISTS "+trigger)
		require.Contains(t, sql, "CREATE TRIGGER "+trigger)
	}
	require.GreaterOrEqual(t, strings.Count(sql, "ON CONFLICT"), 12)
	require.NotContains(t, strings.ToUpper(sql), "DROP COLUMN")
}
