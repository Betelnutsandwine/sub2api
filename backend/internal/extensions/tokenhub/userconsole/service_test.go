package userconsole

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	. "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPersonalRedemptionsFiltersSourcesAndSanitizesResponse(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	manualUsedAt := time.Date(2026, 7, 28, 10, 0, 0, 0, time.UTC)
	adminUsedAt := manualUsedAt.Add(-time.Hour)
	subscriptionUsedAt := adminUsedAt.Add(-time.Hour)
	mock.ExpectQuery(`(?s)FROM redeem_codes rc.*WHERE rc.used_by = \$1.*rc.type IN \('balance', 'concurrency', 'subscription', 'admin_balance', 'admin_concurrency'\).*FROM payment_orders po.*po.recharge_code = rc.code.*FROM tokenhub_redeem_targets target.*target.subject_namespace = 'organization'.*ORDER BY rc.used_at DESC, rc.id DESC.*LIMIT \$2`).
		WithArgs(int64(7), 8).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "type", "value", "used_at", "code", "notes", "group_id", "group_name", "validity_days",
		}).
			AddRow(int64(31), RedeemTypeBalance, 20.5, manualUsedAt, "PERSONAL-CODE-1234", "internal note", nil, nil, 30).
			AddRow(int64(30), AdjustmentTypeAdminBalance, -3.25, adminUsedAt, "ADMIN-CODE-5678", "人工冲正", nil, nil, 30).
			AddRow(int64(29), RedeemTypeSubscription, 0, subscriptionUsedAt, "SUB-CODE-9012", nil, int64(5), "专业套餐", 60))

	out, err := (&UserConsoleService{db: db}).PersonalRedemptions(context.Background(), 7, 0)
	require.NoError(t, err)
	require.Len(t, out.Items, 3)
	require.Equal(t, "PERSONAL...", out.Items[0].CodePreview)
	require.Empty(t, out.Items[0].Notes, "non-admin notes must not be exposed")
	require.Equal(t, "ADMIN-CO...", out.Items[1].CodePreview)
	require.Equal(t, "人工冲正", out.Items[1].Notes)
	require.Equal(t, int64(5), *out.Items[2].GroupID)
	require.Equal(t, "专业套餐", out.Items[2].GroupName)
	require.Equal(t, 60, out.Items[2].ValidityDays)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestNormalizePersonalRedemptionLimit(t *testing.T) {
	require.Equal(t, 8, normalizePersonalRedemptionLimit(0))
	require.Equal(t, 1, normalizePersonalRedemptionLimit(-10))
	require.Equal(t, 12, normalizePersonalRedemptionLimit(12))
	require.Equal(t, 25, normalizePersonalRedemptionLimit(100))
}

func TestFinalizeUserConsolePeriodStats(t *testing.T) {
	tests := []struct {
		name             string
		successful       int64
		failed           int64
		qualityAvailable bool
		wantTotal        int64
		wantRate         float64
	}{
		{name: "zero data", qualityAvailable: true, wantTotal: 0, wantRate: 0},
		{name: "only successful including zero cost", successful: 4, qualityAvailable: true, wantTotal: 4, wantRate: 100},
		{name: "only failed", failed: 3, qualityAvailable: true, wantTotal: 3, wantRate: 0},
		{name: "mixed", successful: 8, failed: 2, qualityAvailable: true, wantTotal: 10, wantRate: 80},
		{name: "quality unavailable", successful: 5, failed: 0, qualityAvailable: false, wantTotal: 5, wantRate: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stats := UserConsolePeriodStats{UserConsolePeriodUsageStats: UserConsolePeriodUsageStats{SuccessfulRequests: tt.successful}}
			finalizeUserConsolePeriodStats(&stats, tt.failed, tt.qualityAvailable)
			require.Equal(t, tt.wantTotal, stats.TotalRequests)
			require.Equal(t, tt.failed, stats.FailedRequests)
			require.Equal(t, tt.qualityAvailable, stats.QualityAvailable)
			require.InDelta(t, tt.wantRate, stats.SuccessRate, 0.0001)
		})
	}
}

func TestResolveUserConsoleUsageWindowAndPreviousPeriod(t *testing.T) {
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
	tests := []struct {
		rangeKey string
		duration time.Duration
	}{
		{rangeKey: "1h", duration: time.Hour},
		{rangeKey: "24h", duration: 24 * time.Hour},
		{rangeKey: "7d", duration: 7 * 24 * time.Hour},
		{rangeKey: "30d", duration: 30 * 24 * time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.rangeKey, func(t *testing.T) {
			current := resolveUserConsoleUsageWindow(tt.rangeKey, now)
			previous := previousUserConsoleUsageWindow(current)
			require.Equal(t, tt.rangeKey, current.Key)
			require.Equal(t, tt.duration, current.End.Sub(current.Start))
			require.Equal(t, current.Start, previous.End)
			require.Equal(t, current.End.Sub(current.Start), previous.End.Sub(previous.Start))
		})
	}
}
