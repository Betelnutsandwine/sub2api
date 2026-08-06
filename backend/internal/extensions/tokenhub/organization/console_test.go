package organization

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOrganizationLimitProgressUnlimitedAndThresholds(t *testing.T) {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	reset := start.AddDate(0, 1, 0)
	zero := 0.0
	unlimited := organizationLimitProgress("organization", &zero, 12, start, &reset)
	require.Nil(t, unlimited.LimitUSD)
	require.Nil(t, unlimited.RemainingUSD)
	require.Nil(t, unlimited.Percentage)
	require.Equal(t, "", organizationAlertSeverity(unlimited))

	limit := 100.0
	warning := organizationLimitProgress("member", &limit, 80, start, &reset)
	require.Equal(t, 20.0, *warning.RemainingUSD)
	require.Equal(t, 80.0, *warning.Percentage)
	require.Equal(t, "warning", organizationAlertSeverity(warning))

	critical := organizationLimitProgress("key", &limit, 105, start, nil)
	require.Zero(t, *critical.RemainingUSD)
	require.Equal(t, 105.0, *critical.Percentage)
	require.Equal(t, "critical", organizationAlertSeverity(critical))
}

func TestAppendHighestOrganizationAlertKeepsCritical(t *testing.T) {
	alerts := map[string]OrganizationAlert{}
	appendHighestOrganizationAlert(alerts, "key:1", OrganizationAlert{Severity: "warning", Message: "80%"})
	appendHighestOrganizationAlert(alerts, "key:1", OrganizationAlert{Severity: "critical", Message: "100%"})
	appendHighestOrganizationAlert(alerts, "key:1", OrganizationAlert{Severity: "warning", Message: "90%"})
	require.Equal(t, "critical", alerts["key:1"].Severity)
	require.Equal(t, "100%", alerts["key:1"].Message)
}

func TestResolveOrganizationConsoleWindow(t *testing.T) {
	now := time.Date(2026, 7, 22, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		key      string
		duration time.Duration
		bucket   string
	}{{"1h", time.Hour, "5 minutes"}, {"24h", 24 * time.Hour, "hour"}, {"7d", 7 * 24 * time.Hour, "day"}, {"30d", 30 * 24 * time.Hour, "day"}}
	for _, test := range tests {
		window := resolveOrganizationConsoleWindow(test.key, now)
		require.Equal(t, test.key, window.Key)
		require.Equal(t, test.duration, window.End.Sub(window.Start))
		require.Equal(t, test.bucket, window.Bucket)
	}
}

func TestValidateOrganizationAnalyticsRange(t *testing.T) {
	start := time.Now()
	require.NoError(t, validateOrganizationAnalyticsRange(start, start.Add(366*24*time.Hour)))
	require.Error(t, validateOrganizationAnalyticsRange(start, start.Add(366*24*time.Hour+time.Second)))
	require.Error(t, validateOrganizationAnalyticsRange(start, start))
}

func TestOrganizationAnalyticsFiltersAppendAllDimensions(t *testing.T) {
	keyID := int64(42)
	query, args := appendOrganizationAnalyticsFilters("WHERE 1=1", []any{"org"}, organizationAnalyticsFilter{Model: "gpt-4o", APIKeyID: &keyID}, "usage_logs")
	require.Contains(t, query, "usage_logs.requested_model")
	require.Contains(t, query, "usage_logs.api_key_id")
	require.Equal(t, []any{"org", "gpt-4o", int64(42)}, args)
}
