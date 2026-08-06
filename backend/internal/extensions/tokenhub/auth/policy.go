package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/google/wire"
)

type Policy struct {
	db        *sql.DB
	ownership *OwnershipResolver
}

func NewPolicy(db *sql.DB, ownership *OwnershipResolver) *Policy {
	return &Policy{db: db, ownership: ownership}
}

func (p *Policy) AuthorizeAPIKey(ctx context.Context, request extension.APIKeyAuthRequest) (extension.APIKeyAuthDecision, error) {
	organizationID, owned, err := p.ownership.ResolveOrganizationID(ctx, request.APIKeyID)
	if err != nil {
		return extension.APIKeyAuthDecision{}, err
	}
	if !owned {
		return extension.APIKeyAuthDecision{}, nil
	}

	decision := extension.APIKeyAuthDecision{
		Handled:  true,
		Subject:  extension.SubjectRef{Namespace: "organization", ID: organizationID},
		Metadata: map[string]any{"organization_id": organizationID},
	}
	if p == nil || p.db == nil {
		return decision, errors.New("tokenhub authorization database is not configured")
	}

	var (
		organizationName    string
		organizationStatus  string
		organizationBalance float64
		defaultBudget       float64
		defaultRPM          int
	)
	var deleted bool
	err = p.db.QueryRowContext(ctx, `
		SELECT name, status, balance, default_monthly_budget_usd, default_rpm_limit, deleted_at IS NOT NULL
		FROM organizations
		WHERE id = $1
	`, organizationID).Scan(&organizationName, &organizationStatus, &organizationBalance, &defaultBudget, &defaultRPM, &deleted)
	if errors.Is(err, sql.ErrNoRows) || deleted || !strings.EqualFold(organizationStatus, "active") {
		return decision, authorizationError(http.StatusForbidden, "ORGANIZATION_INACTIVE", "Organization is not active")
	}
	if err != nil {
		return decision, err
	}

	var (
		memberRole   string
		memberStatus string
		memberBudget sql.NullFloat64
		memberRPM    sql.NullInt64
	)
	err = p.db.QueryRowContext(ctx, `
		SELECT role, status, monthly_budget_usd, rpm_limit
		FROM organization_members
		WHERE organization_id = $1 AND user_id = $2
	`, organizationID, request.UserID).Scan(&memberRole, &memberStatus, &memberBudget, &memberRPM)
	if errors.Is(err, sql.ErrNoRows) || !strings.EqualFold(memberStatus, "active") {
		return decision, authorizationError(http.StatusForbidden, "ORGANIZATION_MEMBER_INACTIVE", "Organization member is not active")
	}
	if err != nil {
		return decision, err
	}
	decision.Billing = &extension.APIKeyBillingSnapshot{
		ID: organizationID, Name: organizationName, Status: organizationStatus,
		Balance: organizationBalance, MemberRole: memberRole, MemberStatus: memberStatus,
		DefaultMonthlyBudgetUSD: defaultBudget, DefaultRPMLimit: defaultRPM,
		PlatformQuotas: make(map[string]extension.PlatformQuotaSnapshot),
	}
	if memberBudget.Valid {
		value := memberBudget.Float64
		decision.Billing.MemberMonthlyBudgetUSD = &value
	}
	if memberRPM.Valid {
		value := int(memberRPM.Int64)
		decision.Billing.MemberRPMLimit = &value
	}

	if request.GroupID > 0 {
		var exclusive bool
		var subscriptionType string
		err = p.db.QueryRowContext(ctx, `
			SELECT is_exclusive, subscription_type
			FROM groups
			WHERE id = $1 AND deleted_at IS NULL
		`, request.GroupID).Scan(&exclusive, &subscriptionType)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return decision, err
		}
		if err == nil && exclusive && !strings.EqualFold(strings.TrimSpace(subscriptionType), "subscription") {
			var allowed bool
			err = p.db.QueryRowContext(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM organization_allowed_groups
					WHERE organization_id = $1 AND group_id = $2
				)
			`, organizationID, request.GroupID).Scan(&allowed)
			if err != nil {
				return decision, err
			}
			if !allowed {
				return decision, authorizationError(http.StatusForbidden, "GROUP_NOT_ALLOWED", "API Key 所属专属分组不再允许当前企业使用")
			}
		}
	}
	if err := p.hydrateBillingSnapshot(ctx, organizationID, request.UserID, request.GroupID, decision.Billing, &decision); err != nil {
		return decision, err
	}

	decision.Authorized = true
	return decision, nil
}

func (p *Policy) hydrateBillingSnapshot(ctx context.Context, organizationID, userID, groupID int64, billing *extension.APIKeyBillingSnapshot, decision *extension.APIKeyAuthDecision) error {
	rows, err := p.db.QueryContext(ctx, `
		SELECT group_id FROM organization_allowed_groups WHERE organization_id = $1 ORDER BY group_id
	`, organizationID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var allowedGroupID int64
		if err := rows.Scan(&allowedGroupID); err != nil {
			_ = rows.Close()
			return err
		}
		billing.AllowedGroups = append(billing.AllowedGroups, allowedGroupID)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}

	quotaRows, err := p.db.QueryContext(ctx, `
		SELECT platform, daily_limit_usd, weekly_limit_usd, monthly_limit_usd,
		       daily_usage_usd, weekly_usage_usd, monthly_usage_usd,
		       daily_window_start, weekly_window_start, monthly_window_start
		FROM organization_platform_quotas
		WHERE organization_id = $1 AND deleted_at IS NULL
	`, organizationID)
	if err != nil {
		return err
	}
	for quotaRows.Next() {
		var (
			platform                              string
			dailyLimit, weeklyLimit, monthlyLimit sql.NullFloat64
			dailyUsage, weeklyUsage, monthlyUsage float64
			dailyStart, weeklyStart, monthlyStart sql.NullTime
		)
		if err := quotaRows.Scan(&platform, &dailyLimit, &weeklyLimit, &monthlyLimit, &dailyUsage, &weeklyUsage, &monthlyUsage, &dailyStart, &weeklyStart, &monthlyStart); err != nil {
			_ = quotaRows.Close()
			return err
		}
		billing.PlatformQuotas[platform] = extension.PlatformQuotaSnapshot{
			DailyLimitUSD: nullFloatPointer(dailyLimit), WeeklyLimitUSD: nullFloatPointer(weeklyLimit), MonthlyLimitUSD: nullFloatPointer(monthlyLimit),
			DailyUsageUSD: dailyUsage, WeeklyUsageUSD: weeklyUsage, MonthlyUsageUSD: monthlyUsage,
			DailyWindowStart: nullTimePointer(dailyStart), WeeklyWindowStart: nullTimePointer(weeklyStart), MonthlyWindowStart: nullTimePointer(monthlyStart),
		}
	}
	if err := quotaRows.Close(); err != nil {
		return err
	}
	if err := quotaRows.Err(); err != nil {
		return err
	}

	err = p.db.QueryRowContext(ctx, `
		SELECT used_usd
		FROM organization_member_monthly_usage
		WHERE organization_id = $1 AND user_id = $2
		  AND month_start >= date_trunc('month', NOW() AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai'
		ORDER BY month_start DESC LIMIT 1
	`, organizationID, userID).Scan(&billing.MonthlyUsedUSD)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if groupID <= 0 {
		return nil
	}
	var snapshot extension.SubscriptionSnapshot
	var dailyStart, weeklyStart, monthlyStart, deletedAt sql.NullTime
	var assignedBy sql.NullInt64
	err = p.db.QueryRowContext(ctx, `
		SELECT id, organization_id, group_id, starts_at, expires_at, status,
		       daily_window_start, weekly_window_start, monthly_window_start,
		       daily_usage_usd, weekly_usage_usd, monthly_usage_usd,
		       assigned_by, assigned_at, created_at, updated_at, deleted_at
		FROM organization_subscriptions
		WHERE organization_id = $1 AND group_id = $2 AND status = 'active'
		  AND expires_at > NOW() AND deleted_at IS NULL
		ORDER BY expires_at DESC LIMIT 1
	`, organizationID, groupID).Scan(
		&snapshot.ID, &snapshot.SubjectID, &snapshot.GroupID, &snapshot.StartsAt, &snapshot.ExpiresAt, &snapshot.Status,
		&dailyStart, &weeklyStart, &monthlyStart, &snapshot.DailyUsageUSD, &snapshot.WeeklyUsageUSD, &snapshot.MonthlyUsageUSD,
		&assignedBy, &snapshot.AssignedAt, &snapshot.CreatedAt, &snapshot.UpdatedAt, &deletedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	snapshot.DailyWindowStart, snapshot.WeeklyWindowStart, snapshot.MonthlyWindowStart = nullTimePointer(dailyStart), nullTimePointer(weeklyStart), nullTimePointer(monthlyStart)
	snapshot.DeletedAt = nullTimePointer(deletedAt)
	if assignedBy.Valid {
		value := assignedBy.Int64
		snapshot.AssignedBy = &value
	}
	normalizeSubscriptionWindows(&snapshot, time.Now())
	decision.Subscription = &snapshot
	return nil
}

func nullFloatPointer(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	result := value.Float64
	return &result
}

func nullTimePointer(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}

func normalizeSubscriptionWindows(snapshot *extension.SubscriptionSnapshot, now time.Time) {
	if snapshot.DailyWindowStart != nil && now.Sub(*snapshot.DailyWindowStart) >= 24*time.Hour {
		snapshot.DailyUsageUSD = 0
		value := now
		snapshot.DailyWindowStart = &value
	}
	if snapshot.WeeklyWindowStart != nil && now.Sub(*snapshot.WeeklyWindowStart) >= 7*24*time.Hour {
		snapshot.WeeklyUsageUSD = 0
		value := now
		snapshot.WeeklyWindowStart = &value
	}
	if snapshot.MonthlyWindowStart != nil && now.Sub(*snapshot.MonthlyWindowStart) >= 30*24*time.Hour {
		snapshot.MonthlyUsageUSD = 0
		value := now
		snapshot.MonthlyWindowStart = &value
	}
}

func authorizationError(status int, code, message string) error {
	return &extension.AuthorizationError{Status: status, Code: code, Message: message}
}

var WireSet = wire.NewSet(NewOwnershipResolver, NewPolicy, NewLoginObserver)
