package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestGetUserConsolePeriodUsageStatsCountsZeroCostSuccessfulRows(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 21, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	mock.ExpectQuery(`(?s)FROM usage_logs ul\s+WHERE ul.user_id = \$1 AND ul.created_at >= \$2 AND ul.created_at < \$3\s+AND NOT EXISTS.*oe.request_id = ul.request_id`).
		WithArgs(int64(9), start, end).
		WillReturnRows(sqlmock.NewRows([]string{
			"successful_requests", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens",
			"total_tokens", "actual_cost", "average_duration_ms", "p95_duration_ms",
		}).AddRow(int64(1), int64(0), int64(0), int64(0), int64(0), int64(0), 0.0, 42.0, 42.0))

	stats, err := repo.GetUserConsolePeriodUsageStats(context.Background(), 9, start, end)
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.SuccessfulRequests)
	require.Zero(t, stats.ActualCost)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetUserConsoleAPIKeyRankingIsUserScoped(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 21, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)

	mock.ExpectQuery(`(?s)LEFT JOIN api_keys k ON k.id = ul.api_key_id AND k.user_id = \$1.*WHERE ul.user_id = \$1.*LIMIT \$4`).
		WithArgs(int64(12), start, end, 5).
		WillReturnRows(sqlmock.NewRows([]string{"api_key_id", "api_key_name", "requests", "total_tokens", "actual_cost"}).
			AddRow(int64(7), "production", int64(3), int64(120), 1.25))

	items, err := repo.GetUserConsoleAPIKeyRanking(context.Background(), 12, start, end, 5)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "production", items[0].APIKeyName)
	require.NoError(t, mock.ExpectationsWereMet())
}
