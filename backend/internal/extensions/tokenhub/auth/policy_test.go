package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/stretchr/testify/require"
)

func TestPolicyBuildsOrganizationBillingSnapshot(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	now := time.Now().UTC()

	expectOwnedKey(mock, 9, 42)
	mock.ExpectQuery(`SELECT name, status, balance, default_monthly_budget_usd, default_rpm_limit`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"name", "status", "balance", "default_monthly_budget_usd", "default_rpm_limit", "deleted"}).
			AddRow("Acme", "active", 88.5, 20.0, 120, false))
	mock.ExpectQuery(`SELECT role, status, monthly_budget_usd, rpm_limit`).
		WithArgs(int64(42), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"role", "status", "monthly_budget_usd", "rpm_limit"}).
			AddRow("admin", "active", 12.0, 60))
	mock.ExpectQuery(`SELECT group_id FROM organization_allowed_groups`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(5)).AddRow(int64(8)))
	mock.ExpectQuery(`SELECT platform, daily_limit_usd`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{
			"platform", "daily_limit_usd", "weekly_limit_usd", "monthly_limit_usd",
			"daily_usage_usd", "weekly_usage_usd", "monthly_usage_usd",
			"daily_window_start", "weekly_window_start", "monthly_window_start",
		}).AddRow("openai", 5.0, nil, 50.0, 1.5, 2.5, 3.5, now, nil, now))
	mock.ExpectQuery(`SELECT used_usd\s+FROM organization_member_monthly_usage`).
		WithArgs(int64(42), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"used_usd"}).AddRow(4.25))

	decision, err := NewPolicy(db, NewOwnershipResolver(db)).AuthorizeAPIKey(context.Background(), extension.APIKeyAuthRequest{
		APIKeyID: 9, UserID: 3,
	})
	require.NoError(t, err)
	require.True(t, decision.Handled)
	require.True(t, decision.Authorized)
	require.Equal(t, extension.SubjectRef{Namespace: "organization", ID: 42}, decision.Subject)
	require.NotNil(t, decision.Billing)
	require.Equal(t, "Acme", decision.Billing.Name)
	require.Equal(t, 88.5, decision.Billing.Balance)
	require.Equal(t, []int64{5, 8}, decision.Billing.AllowedGroups)
	require.Equal(t, 12.0, *decision.Billing.MemberMonthlyBudgetUSD)
	require.Equal(t, 60, *decision.Billing.MemberRPMLimit)
	require.Equal(t, 4.25, decision.Billing.MonthlyUsedUSD)
	require.Equal(t, 5.0, *decision.Billing.PlatformQuotas["openai"].DailyLimitUSD)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPolicyRejectsInactiveMember(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	expectOwnedKey(mock, 9, 42)
	mock.ExpectQuery(`SELECT name, status, balance`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"name", "status", "balance", "budget", "rpm", "deleted"}).
			AddRow("Acme", "active", 1.0, 0.0, 0, false))
	mock.ExpectQuery(`SELECT role, status, monthly_budget_usd, rpm_limit`).WithArgs(int64(42), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"role", "status", "budget", "rpm"}).AddRow("member", "removed", nil, nil))

	decision, err := NewPolicy(db, NewOwnershipResolver(db)).AuthorizeAPIKey(context.Background(), extension.APIKeyAuthRequest{APIKeyID: 9, UserID: 3})
	require.False(t, decision.Authorized)
	var authErr *extension.AuthorizationError
	require.True(t, errors.As(err, &authErr))
	require.Equal(t, "ORGANIZATION_MEMBER_INACTIVE", authErr.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPolicyRejectsUnauthorizedExclusiveGroup(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	expectOwnedKey(mock, 9, 42)
	mock.ExpectQuery(`SELECT name, status, balance`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"name", "status", "balance", "budget", "rpm", "deleted"}).
			AddRow("Acme", "active", 1.0, 0.0, 0, false))
	mock.ExpectQuery(`SELECT role, status, monthly_budget_usd, rpm_limit`).WithArgs(int64(42), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"role", "status", "budget", "rpm"}).AddRow("member", "active", nil, nil))
	mock.ExpectQuery(`SELECT is_exclusive, subscription_type`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"is_exclusive", "subscription_type"}).AddRow(true, "standard"))
	mock.ExpectQuery(`SELECT EXISTS`).WithArgs(int64(42), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	_, err = NewPolicy(db, NewOwnershipResolver(db)).AuthorizeAPIKey(context.Background(), extension.APIKeyAuthRequest{APIKeyID: 9, UserID: 3, GroupID: 7})
	var authErr *extension.AuthorizationError
	require.True(t, errors.As(err, &authErr))
	require.Equal(t, "GROUP_NOT_ALLOWED", authErr.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}

func expectOwnedKey(mock sqlmock.Sqlmock, apiKeyID, organizationID int64) {
	mock.ExpectQuery(`SELECT organization_id\s+FROM tokenhub_api_key_owners`).
		WithArgs(int64(apiKeyID)).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(int64(organizationID)))
}
