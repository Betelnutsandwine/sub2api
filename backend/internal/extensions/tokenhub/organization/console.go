package organization

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	entdialect "entgo.io/ent/dialect"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/ent/usagelog"
	"github.com/Wei-Shaw/sub2api/ent/user"
	tokenhubent "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationauditlog"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationmember"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationmembermonthlyusage"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationplatformquota"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/predicate"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
)

type OrganizationConsolePeriodStats struct {
	SuccessfulRequests int64   `json:"successful_requests"`
	FailedRequests     int64   `json:"failed_requests"`
	TotalRequests      int64   `json:"total_requests"`
	SuccessRate        float64 `json:"success_rate"`
	QualityAvailable   bool    `json:"quality_available"`
	InputTokens        int64   `json:"input_tokens"`
	OutputTokens       int64   `json:"output_tokens"`
	CacheTokens        int64   `json:"cache_tokens"`
	TotalTokens        int64   `json:"total_tokens"`
	ActualCostUSD      float64 `json:"actual_cost_usd"`
	AverageDurationMS  float64 `json:"average_duration_ms"`
	P95DurationMS      float64 `json:"p95_duration_ms"`
}

type OrganizationTrendPoint struct {
	Bucket             time.Time `json:"bucket"`
	SuccessfulRequests int64     `json:"successful_requests"`
	FailedRequests     int64     `json:"failed_requests"`
	TotalRequests      int64     `json:"total_requests"`
	TotalTokens        int64     `json:"total_tokens"`
	ActualCostUSD      float64   `json:"actual_cost_usd"`
	AverageDurationMS  float64   `json:"average_duration_ms"`
}

type OrganizationRankingItem struct {
	ID                 int64   `json:"id"`
	Name               string  `json:"name"`
	SuccessfulRequests int64   `json:"successful_requests"`
	FailedRequests     int64   `json:"failed_requests"`
	TotalRequests      int64   `json:"total_requests"`
	TotalTokens        int64   `json:"total_tokens"`
	ActualCostUSD      float64 `json:"actual_cost_usd"`
	QualityAvailable   bool    `json:"quality_available"`
}

type OrganizationAlert struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Message    string `json:"message"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	TargetID   int64  `json:"target_id,omitempty"`
}

type OrganizationPlatformQuotaView struct {
	Platform string                    `json:"platform"`
	Daily    OrganizationLimitProgress `json:"daily"`
	Weekly   OrganizationLimitProgress `json:"weekly"`
	Monthly  OrganizationLimitProgress `json:"monthly"`
}

type OrganizationDashboard struct {
	Organization   *Organization                   `json:"organization"`
	Role           string                          `json:"role"`
	Scope          string                          `json:"scope"`
	Range          string                          `json:"range"`
	Current        OrganizationConsolePeriodStats  `json:"current"`
	Previous       OrganizationConsolePeriodStats  `json:"previous"`
	Trend          []OrganizationTrendPoint        `json:"trend"`
	TopModels      []OrganizationRankingItem       `json:"top_models"`
	TopAPIKeys     []OrganizationRankingItem       `json:"top_api_keys"`
	TopMembers     []OrganizationRankingItem       `json:"top_members"`
	MemberCount    int                             `json:"member_count"`
	APIKeyCount    int                             `json:"api_key_count"`
	MemberBudget   *OrganizationLimitProgress      `json:"member_budget,omitempty"`
	Financial      *OrganizationBillingOverview    `json:"financial,omitempty"`
	PlatformQuotas []OrganizationPlatformQuotaView `json:"platform_quotas"`
	Alerts         []OrganizationAlert             `json:"alerts"`
	CollectedAt    time.Time                       `json:"collected_at"`
}

type organizationConsoleWindow struct {
	Key    string
	Start  time.Time
	End    time.Time
	Bucket string
}

func resolveOrganizationConsoleWindow(raw string, now time.Time) organizationConsoleWindow {
	key := strings.ToLower(strings.TrimSpace(raw))
	window := organizationConsoleWindow{Key: "7d", Start: now.AddDate(0, 0, -7), End: now, Bucket: "day"}
	switch key {
	case "1h":
		window.Key, window.Start, window.Bucket = key, now.Add(-time.Hour), "5 minutes"
	case "24h":
		window.Key, window.Start, window.Bucket = key, now.Add(-24*time.Hour), "hour"
	case "30d":
		window.Key, window.Start, window.Bucket = key, now.AddDate(0, 0, -30), "day"
	case "7d", "":
	default:
		window.Key = "7d"
	}
	return window
}

func previousOrganizationConsoleWindow(window organizationConsoleWindow) organizationConsoleWindow {
	duration := window.End.Sub(window.Start)
	return organizationConsoleWindow{Key: window.Key, Start: window.Start.Add(-duration), End: window.Start, Bucket: window.Bucket}
}

func organizationScopeUserID(member *tokenhubent.OrganizationMember, userID int64) *int64 {
	if member != nil && member.Role == OrganizationRoleMember {
		value := userID
		return &value
	}
	return nil
}

func appendOrganizationScope(query string, args []any, userID *int64, field string) (string, []any) {
	if userID == nil {
		return query, args
	}
	args = append(args, *userID)
	return query + fmt.Sprintf(" AND %s = $%d", field, len(args)), args
}

// organizationAnalyticsFilter is deliberately kept separate from the member
// scope.  The scope is enforced from the authenticated membership, while the
// remaining fields are optional drill-down filters supplied by the caller.
// Every aggregate (stats, trend and rankings) must use the same filter so the
// cards and charts cannot disagree with the record list.
type organizationAnalyticsFilter struct {
	Model    string
	APIKeyID *int64
	Status   string
}

func (s *OrganizationService) organizationSQLite() bool {
	return s != nil && s.client != nil && s.client.Driver().Dialect() == entdialect.SQLite
}

func appendOrganizationAnalyticsFilters(query string, args []any, filter organizationAnalyticsFilter, table string) (string, []any) {
	if model := strings.TrimSpace(filter.Model); model != "" {
		args = append(args, model)
		query += fmt.Sprintf(" AND COALESCE(NULLIF(%s.requested_model, ''), %s.model) = $%d", table, table, len(args))
	}
	if filter.APIKeyID != nil {
		args = append(args, *filter.APIKeyID)
		query += fmt.Sprintf(" AND %s.api_key_id = $%d", table, len(args))
	}
	return query, args
}

func (s *OrganizationService) organizationPeriodStats(ctx context.Context, organizationID int64, userID *int64, start, end time.Time, quality bool, filter organizationAnalyticsFilter) (OrganizationConsolePeriodStats, error) {
	result := OrganizationConsolePeriodStats{QualityAvailable: quality}
	if filter.Status != "failed" {
		costExpression := "COALESCE(SUM(actual_cost), 0)::double precision"
		averageExpression := "COALESCE(AVG(duration_ms) FILTER (WHERE duration_ms IS NOT NULL), 0)::double precision"
		p95Expression := "COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms) FILTER (WHERE duration_ms IS NOT NULL), 0)::double precision"
		if s.organizationSQLite() {
			costExpression = "COALESCE(SUM(actual_cost), 0)"
			averageExpression = "COALESCE(AVG(CASE WHEN duration_ms IS NOT NULL THEN duration_ms END), 0)"
			p95Expression = "0"
		}
		query := fmt.Sprintf(`SELECT COUNT(*),
       COALESCE(SUM(input_tokens), 0),
       COALESCE(SUM(output_tokens), 0),
       COALESCE(SUM(cache_creation_tokens + cache_read_tokens), 0),
       COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0),
       %s,
       %s,
       %s
FROM usage_logs
WHERE organization_id = $1 AND created_at >= $2 AND created_at < $3`, costExpression, averageExpression, p95Expression)
		args := []any{organizationID, start, end}
		query, args = appendOrganizationScope(query, args, userID, "user_id")
		query, args = appendOrganizationAnalyticsFilters(query, args, filter, "usage_logs")
		rows, err := s.client.QueryContext(ctx, query, args...)
		if err != nil {
			return result, err
		}
		if rows.Next() {
			err = rows.Scan(&result.SuccessfulRequests, &result.InputTokens, &result.OutputTokens, &result.CacheTokens, &result.TotalTokens, &result.ActualCostUSD, &result.AverageDurationMS, &result.P95DurationMS)
		}
		closeErr := rows.Close()
		if err != nil {
			return result, err
		}
		if closeErr != nil {
			return result, closeErr
		}
		if s.organizationSQLite() {
			result.P95DurationMS, err = s.organizationSQLiteP95Duration(ctx, organizationID, userID, start, end, filter)
			if err != nil {
				return result, err
			}
		}
	}
	if quality && filter.Status != "success" {
		failureQuery := `SELECT COUNT(*) FROM ops_error_logs WHERE organization_id = $1 AND created_at >= $2 AND created_at < $3`
		failureArgs := []any{organizationID, start, end}
		failureQuery, failureArgs = appendOrganizationScope(failureQuery, failureArgs, userID, "user_id")
		failureQuery, failureArgs = appendOrganizationAnalyticsFilters(failureQuery, failureArgs, filter, "ops_error_logs")
		failureRows, failureErr := s.client.QueryContext(ctx, failureQuery, failureArgs...)
		if failureErr != nil {
			result.QualityAvailable = false
		} else {
			if failureRows.Next() {
				failureErr = failureRows.Scan(&result.FailedRequests)
			}
			_ = failureRows.Close()
			if failureErr != nil {
				result.QualityAvailable = false
				result.FailedRequests = 0
			}
		}
	}
	result.TotalRequests = result.SuccessfulRequests + result.FailedRequests
	if result.QualityAvailable && result.TotalRequests > 0 {
		result.SuccessRate = float64(result.SuccessfulRequests) / float64(result.TotalRequests) * 100
	}
	return result, nil
}

func (s *OrganizationService) organizationSQLiteP95Duration(ctx context.Context, organizationID int64, userID *int64, start, end time.Time, filter organizationAnalyticsFilter) (float64, error) {
	query := `SELECT duration_ms FROM usage_logs WHERE organization_id = $1 AND created_at >= $2 AND created_at < $3 AND duration_ms IS NOT NULL`
	args := []any{organizationID, start, end}
	query, args = appendOrganizationScope(query, args, userID, "user_id")
	query, args = appendOrganizationAnalyticsFilters(query, args, filter, "usage_logs")
	query += " ORDER BY duration_ms ASC"
	rows, err := s.client.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	durations := make([]float64, 0)
	for rows.Next() {
		var value float64
		if err = rows.Scan(&value); err != nil {
			return 0, err
		}
		durations = append(durations, value)
	}
	if err = rows.Err(); err != nil || len(durations) == 0 {
		return 0, err
	}
	index := int(math.Ceil(float64(len(durations))*0.95)) - 1
	if index < 0 {
		index = 0
	}
	return durations[index], nil
}

func organizationBucketExpression(bucket string) string {
	return organizationBucketExpressionForDialect(bucket, false)
}

func organizationBucketExpressionForDialect(bucket string, sqlite bool) string {
	if sqlite {
		seconds := "86400"
		switch bucket {
		case "5 minutes":
			seconds = "300"
		case "hour":
			seconds = "3600"
		}
		return fmt.Sprintf("(CAST(strftime('%%s', created_at) AS INTEGER) / %s) * %s", seconds, seconds)
	}
	switch bucket {
	case "5 minutes":
		return "date_bin(INTERVAL '5 minutes', created_at, TIMESTAMPTZ '1970-01-01 00:00:00+00')"
	case "hour":
		return "date_trunc('hour', created_at)"
	default:
		return "date_trunc('day', created_at)"
	}
}

func (s *OrganizationService) organizationTrend(ctx context.Context, organizationID int64, userID *int64, window organizationConsoleWindow, quality bool, filter organizationAnalyticsFilter) ([]OrganizationTrendPoint, error) {
	points := make(map[time.Time]*OrganizationTrendPoint)
	sqlite := s.organizationSQLite()
	if filter.Status != "failed" {
		bucketExpression := organizationBucketExpressionForDialect(window.Bucket, sqlite)
		costExpression := "COALESCE(SUM(actual_cost), 0)::double precision"
		averageExpression := "COALESCE(AVG(duration_ms) FILTER (WHERE duration_ms IS NOT NULL), 0)::double precision"
		if sqlite {
			costExpression = "COALESCE(SUM(actual_cost), 0)"
			averageExpression = "COALESCE(AVG(CASE WHEN duration_ms IS NOT NULL THEN duration_ms END), 0)"
		}
		query := fmt.Sprintf(`SELECT %s AS bucket,
       COUNT(*),
       COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0),
       %s,
       %s
FROM usage_logs
WHERE organization_id = $1 AND created_at >= $2 AND created_at < $3`, bucketExpression, costExpression, averageExpression)
		args := []any{organizationID, window.Start, window.End}
		query, args = appendOrganizationScope(query, args, userID, "user_id")
		query, args = appendOrganizationAnalyticsFilters(query, args, filter, "usage_logs")
		query += " GROUP BY bucket ORDER BY bucket ASC"
		rows, err := s.client.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			point := &OrganizationTrendPoint{}
			var bucketUnix int64
			if sqlite {
				err = rows.Scan(&bucketUnix, &point.SuccessfulRequests, &point.TotalTokens, &point.ActualCostUSD, &point.AverageDurationMS)
				point.Bucket = time.Unix(bucketUnix, 0).UTC()
			} else {
				err = rows.Scan(&point.Bucket, &point.SuccessfulRequests, &point.TotalTokens, &point.ActualCostUSD, &point.AverageDurationMS)
			}
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			point.TotalRequests = point.SuccessfulRequests
			points[point.Bucket] = point
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
	}
	if quality && filter.Status != "success" {
		bucketExpression := organizationBucketExpressionForDialect(window.Bucket, sqlite)
		failureQuery := fmt.Sprintf(`SELECT %s AS bucket, COUNT(*) FROM ops_error_logs WHERE organization_id = $1 AND created_at >= $2 AND created_at < $3`, bucketExpression)
		failureArgs := []any{organizationID, window.Start, window.End}
		failureQuery, failureArgs = appendOrganizationScope(failureQuery, failureArgs, userID, "user_id")
		failureQuery, failureArgs = appendOrganizationAnalyticsFilters(failureQuery, failureArgs, filter, "ops_error_logs")
		failureQuery += " GROUP BY bucket ORDER BY bucket ASC"
		failureRows, failureErr := s.client.QueryContext(ctx, failureQuery, failureArgs...)
		if failureErr == nil {
			for failureRows.Next() {
				var bucket time.Time
				var bucketUnix int64
				var count int64
				if sqlite {
					failureErr = failureRows.Scan(&bucketUnix, &count)
					bucket = time.Unix(bucketUnix, 0).UTC()
				} else {
					failureErr = failureRows.Scan(&bucket, &count)
				}
				if failureErr != nil {
					break
				}
				point := points[bucket]
				if point == nil {
					point = &OrganizationTrendPoint{Bucket: bucket}
					points[bucket] = point
				}
				point.FailedRequests = count
				point.TotalRequests = point.SuccessfulRequests + count
			}
			_ = failureRows.Close()
		}
	}
	out := make([]OrganizationTrendPoint, 0, len(points))
	for _, point := range points {
		out = append(out, *point)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bucket.Before(out[j].Bucket) })
	return out, nil
}

func rankingKey(id int64, name string) string { return fmt.Sprintf("%d:%s", id, name) }

func (s *OrganizationService) organizationRanking(ctx context.Context, organizationID int64, userID *int64, start, end time.Time, dimension string, quality bool, limit int, filter organizationAnalyticsFilter) ([]OrganizationRankingItem, error) {
	if limit <= 0 {
		limit = 5
	}
	idExpression, nameExpression, joins, errorID, errorName, errorJoins := "0", "COALESCE(NULLIF(requested_model, ''), model)", "", "0", "COALESCE(NULLIF(requested_model, ''), model)", ""
	switch dimension {
	case "key":
		idExpression, nameExpression, joins = "usage_logs.api_key_id", "COALESCE(api_keys.name, '已删除密钥')", " LEFT JOIN api_keys ON api_keys.id = usage_logs.api_key_id"
		errorID, errorName, errorJoins = "COALESCE(ops_error_logs.api_key_id, 0)", "COALESCE(api_keys.name, ops_error_logs.deleted_key_name, '已删除密钥')", " LEFT JOIN api_keys ON api_keys.id = ops_error_logs.api_key_id"
	case "member":
		idExpression, nameExpression, joins = "usage_logs.user_id", "COALESCE(NULLIF(users.username, ''), users.email, '未知成员')", " LEFT JOIN users ON users.id = usage_logs.user_id"
		errorID, errorName, errorJoins = "COALESCE(ops_error_logs.user_id, 0)", "COALESCE(NULLIF(users.username, ''), users.email, '未知成员')", " LEFT JOIN users ON users.id = ops_error_logs.user_id"
	}
	items := make(map[string]*OrganizationRankingItem)
	if filter.Status != "failed" {
		costExpression := "COALESCE(SUM(actual_cost), 0)::double precision"
		if s.organizationSQLite() {
			costExpression = "COALESCE(SUM(actual_cost), 0)"
		}
		query := fmt.Sprintf(`SELECT %s AS item_id, %s AS item_name, COUNT(*),
       COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0),
       %s
FROM usage_logs%s
WHERE usage_logs.organization_id = $1 AND usage_logs.created_at >= $2 AND usage_logs.created_at < $3`, idExpression, nameExpression, costExpression, joins)
		args := []any{organizationID, start, end}
		query, args = appendOrganizationScope(query, args, userID, "usage_logs.user_id")
		query, args = appendOrganizationAnalyticsFilters(query, args, filter, "usage_logs")
		query += " GROUP BY item_id, item_name ORDER BY 5 DESC, 3 DESC LIMIT " + fmt.Sprintf("%d", limit)
		rows, err := s.client.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			item := &OrganizationRankingItem{QualityAvailable: quality}
			if err = rows.Scan(&item.ID, &item.Name, &item.SuccessfulRequests, &item.TotalTokens, &item.ActualCostUSD); err != nil {
				_ = rows.Close()
				return nil, err
			}
			item.TotalRequests = item.SuccessfulRequests
			items[rankingKey(item.ID, item.Name)] = item
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
	}
	if quality && filter.Status != "success" {
		failureQuery := fmt.Sprintf(`SELECT %s AS item_id, %s AS item_name, COUNT(*)
FROM ops_error_logs%s
WHERE ops_error_logs.organization_id = $1 AND ops_error_logs.created_at >= $2 AND ops_error_logs.created_at < $3`, errorID, errorName, errorJoins)
		failureArgs := []any{organizationID, start, end}
		failureQuery, failureArgs = appendOrganizationScope(failureQuery, failureArgs, userID, "ops_error_logs.user_id")
		failureQuery, failureArgs = appendOrganizationAnalyticsFilters(failureQuery, failureArgs, filter, "ops_error_logs")
		failureQuery += " GROUP BY item_id, item_name ORDER BY 3 DESC LIMIT " + fmt.Sprintf("%d", limit)
		failureRows, failureErr := s.client.QueryContext(ctx, failureQuery, failureArgs...)
		if failureErr == nil {
			for failureRows.Next() {
				var id, count int64
				var name string
				if failureErr = failureRows.Scan(&id, &name, &count); failureErr != nil {
					break
				}
				key := rankingKey(id, name)
				item := items[key]
				if item == nil {
					item = &OrganizationRankingItem{ID: id, Name: name, QualityAvailable: true}
					items[key] = item
				}
				item.FailedRequests = count
				item.TotalRequests = item.SuccessfulRequests + count
			}
			_ = failureRows.Close()
		}
	}
	out := make([]OrganizationRankingItem, 0, len(items))
	for _, item := range items {
		out = append(out, *item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ActualCostUSD == out[j].ActualCostUSD {
			return out[i].TotalRequests > out[j].TotalRequests
		}
		return out[i].ActualCostUSD > out[j].ActualCostUSD
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

var organizationQuotaPlatforms = coreservice.AllowedQuotaPlatforms

func (s *OrganizationService) PlatformQuotas(ctx context.Context, organizationID, userID int64) ([]OrganizationPlatformQuotaView, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	if _, err := s.membership(ctx, organizationID, userID); err != nil {
		return nil, err
	}
	rows, err := s.client.OrganizationPlatformQuota.Query().Where(
		organizationplatformquota.OrganizationIDEQ(organizationID),
		organizationplatformquota.DeletedAtIsNil(),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	byPlatform := make(map[string]*tokenhubent.OrganizationPlatformQuota, len(rows))
	for _, row := range rows {
		byPlatform[row.Platform] = row
	}
	now := timezone.Now()
	out := make([]OrganizationPlatformQuotaView, 0, len(organizationQuotaPlatforms))
	for _, platform := range organizationQuotaPlatforms {
		dailyStart, weeklyStart, monthlyStart := timezone.StartOfDay(now), timezone.StartOfWeek(now), timezone.StartOfMonth(now)
		var dailyLimit, weeklyLimit, monthlyLimit *float64
		var dailyUsed, weeklyUsed, monthlyUsed float64
		if row := byPlatform[platform]; row != nil {
			dailyLimit, weeklyLimit, monthlyLimit = row.DailyLimitUsd, row.WeeklyLimitUsd, row.MonthlyLimitUsd
			dailyUsed, weeklyUsed, monthlyUsed = row.DailyUsageUsd, row.WeeklyUsageUsd, row.MonthlyUsageUsd
			if row.DailyWindowStart != nil {
				dailyStart = *row.DailyWindowStart
			}
			if row.WeeklyWindowStart != nil {
				weeklyStart = *row.WeeklyWindowStart
			}
			if row.MonthlyWindowStart != nil {
				monthlyStart = *row.MonthlyWindowStart
			}
		}
		dailyReset, weeklyReset, monthlyReset := dailyStart.AddDate(0, 0, 1), weeklyStart.AddDate(0, 0, 7), monthlyStart.AddDate(0, 1, 0)
		out = append(out, OrganizationPlatformQuotaView{
			Platform: platform,
			Daily:    organizationLimitProgress("platform", dailyLimit, dailyUsed, dailyStart, &dailyReset),
			Weekly:   organizationLimitProgress("platform", weeklyLimit, weeklyUsed, weeklyStart, &weeklyReset),
			Monthly:  organizationLimitProgress("platform", monthlyLimit, monthlyUsed, monthlyStart, &monthlyReset),
		})
	}
	return out, nil
}

func (s *OrganizationService) effectiveMemberBudget(ctx context.Context, member *tokenhubent.OrganizationMember) (*OrganizationLimitProgress, error) {
	if member == nil || member.Edges.Organization == nil {
		return nil, ErrOrganizationNotFound
	}
	start := monthStartShanghai(time.Now())
	reset := start.AddDate(0, 1, 0)
	used := 0.0
	usage, err := s.client.OrganizationMemberMonthlyUsage.Query().Where(
		organizationmembermonthlyusage.OrganizationIDEQ(member.OrganizationID),
		organizationmembermonthlyusage.UserIDEQ(member.UserID),
		organizationmembermonthlyusage.MonthStartEQ(start),
	).Only(ctx)
	if err == nil {
		used = usage.UsedUsd
	} else if !tokenhubent.IsNotFound(err) {
		return nil, err
	}
	limit := member.MonthlyBudgetUsd
	source := "member"
	if limit == nil {
		inherited := member.Edges.Organization.DefaultMonthlyBudgetUsd
		limit = &inherited
		source = "organization"
	}
	progress := organizationLimitProgress(source, limit, used, start, &reset)
	return &progress, nil
}

func organizationAlertSeverity(progress OrganizationLimitProgress) string {
	if progress.Percentage == nil {
		return ""
	}
	if *progress.Percentage >= 100 {
		return "critical"
	}
	if *progress.Percentage >= 80 {
		return "warning"
	}
	return ""
}

func appendHighestOrganizationAlert(alerts map[string]OrganizationAlert, key string, alert OrganizationAlert) {
	current, exists := alerts[key]
	if !exists || (current.Severity == "warning" && alert.Severity == "critical") {
		alerts[key] = alert
	}
}

func (s *OrganizationService) organizationAlerts(ctx context.Context, member *tokenhubent.OrganizationMember, platformQuotas []OrganizationPlatformQuotaView, financial *OrganizationBillingOverview) ([]OrganizationAlert, error) {
	alerts := make(map[string]OrganizationAlert)
	organizationID := member.OrganizationID
	if member.Edges.Organization.Status != OrganizationStatusActive {
		appendHighestOrganizationAlert(alerts, "organization", OrganizationAlert{ID: "organization-status", Severity: "critical", Kind: "organization_status", Title: "企业空间已暂停", Message: "当前企业空间不可调用 API，请联系所有者处理。", Action: "settings", TargetType: "organization", TargetID: organizationID})
	}

	membersQuery := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive)).WithOrganization()
	if member.Role == OrganizationRoleMember {
		membersQuery.Where(organizationmember.UserIDEQ(member.UserID))
	}
	members, err := membersQuery.All(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range members {
		progress, progressErr := s.effectiveMemberBudget(ctx, item)
		if progressErr != nil {
			return nil, progressErr
		}
		if severity := organizationAlertSeverity(*progress); severity != "" {
			appendHighestOrganizationAlert(alerts, fmt.Sprintf("member:%d", item.UserID), OrganizationAlert{ID: fmt.Sprintf("member-budget-%d", item.UserID), Severity: severity, Kind: "member_budget", Title: "成员月预算接近上限", Message: fmt.Sprintf("已使用 %.1f%%，将在下月重置。", *progress.Percentage), Action: "members", TargetType: "member", TargetID: item.UserID})
		}
	}

	keysQuery := s.core.APIKey.Query().Where(organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil())
	if member.Role == OrganizationRoleMember {
		keysQuery.Where(apikey.UserIDEQ(member.UserID))
	}
	keys, err := keysQuery.All(ctx)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		limit := key.Quota
		progress := organizationLimitProgress("key", &limit, key.QuotaUsed, key.CreatedAt, nil)
		if severity := organizationAlertSeverity(progress); severity != "" {
			appendHighestOrganizationAlert(alerts, fmt.Sprintf("key:%d", key.ID), OrganizationAlert{ID: fmt.Sprintf("key-quota-%d", key.ID), Severity: severity, Kind: "key_quota", Title: "密钥额度接近上限", Message: fmt.Sprintf("%s 已使用 %.1f%%。", key.Name, *progress.Percentage), Action: "keys", TargetType: "key", TargetID: key.ID})
		}
	}

	for _, quota := range platformQuotas {
		for window, progress := range map[string]OrganizationLimitProgress{"daily": quota.Daily, "weekly": quota.Weekly, "monthly": quota.Monthly} {
			if severity := organizationAlertSeverity(progress); severity != "" {
				appendHighestOrganizationAlert(alerts, "platform:"+quota.Platform, OrganizationAlert{ID: "platform-quota-" + quota.Platform, Severity: severity, Kind: "platform_quota", Title: "共享平台额度接近上限", Message: fmt.Sprintf("%s %s额度已使用 %.1f%%。", quota.Platform, window, *progress.Percentage), Action: "usage", TargetType: "platform"})
			}
		}
	}

	if financial != nil {
		if days := financial.Analytics.BalanceAvailableDays; days != nil && *days <= 7 {
			severity := "warning"
			if *days <= 3 {
				severity = "critical"
			}
			appendHighestOrganizationAlert(alerts, "balance", OrganizationAlert{ID: "balance-days", Severity: severity, Kind: "balance", Title: "企业余额预计不足", Message: fmt.Sprintf("按近 7 日消费速度，余额预计可用 %.1f 天。", *days), Action: "billing", TargetType: "organization", TargetID: organizationID})
		}
		for _, subscription := range financial.Subscriptions {
			if subscription.DaysUntilExpiry >= 0 && subscription.DaysUntilExpiry <= 7 {
				appendHighestOrganizationAlert(alerts, fmt.Sprintf("subscription:%d", subscription.ID), OrganizationAlert{ID: fmt.Sprintf("subscription-expiry-%d", subscription.ID), Severity: "warning", Kind: "subscription_expiry", Title: "订阅即将到期", Message: fmt.Sprintf("%s 将在 %d 天后到期。", subscription.GroupName, subscription.DaysUntilExpiry), Action: "billing", TargetType: "subscription", TargetID: subscription.ID})
			}
		}
	}
	out := make([]OrganizationAlert, 0, len(alerts))
	for _, alert := range alerts {
		out = append(out, alert)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Severity == out[j].Severity {
			return out[i].ID < out[j].ID
		}
		return out[i].Severity == "critical"
	})
	return out, nil
}

func (s *OrganizationService) Dashboard(ctx context.Context, organizationID, userID int64, rangeKey string) (*OrganizationDashboard, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	window := resolveOrganizationConsoleWindow(rangeKey, now)
	previousWindow := previousOrganizationConsoleWindow(window)
	scopeUserID := organizationScopeUserID(member, userID)
	quality := s.settings != nil && s.settings.IsUserErrorViewAllowed(ctx)
	current, err := s.organizationPeriodStats(ctx, organizationID, scopeUserID, window.Start, window.End, quality, organizationAnalyticsFilter{})
	if err != nil {
		return nil, err
	}
	previous, err := s.organizationPeriodStats(ctx, organizationID, scopeUserID, previousWindow.Start, previousWindow.End, quality, organizationAnalyticsFilter{})
	if err != nil {
		return nil, err
	}
	trend, err := s.organizationTrend(ctx, organizationID, scopeUserID, window, quality, organizationAnalyticsFilter{})
	if err != nil {
		return nil, err
	}
	topModels, err := s.organizationRanking(ctx, organizationID, scopeUserID, window.Start, window.End, "model", quality, 5, organizationAnalyticsFilter{})
	if err != nil {
		return nil, err
	}
	topKeys, err := s.organizationRanking(ctx, organizationID, scopeUserID, window.Start, window.End, "key", quality, 5, organizationAnalyticsFilter{})
	if err != nil {
		return nil, err
	}
	topMembers := []OrganizationRankingItem{}
	if member.Role != OrganizationRoleMember {
		topMembers, err = s.organizationRanking(ctx, organizationID, nil, window.Start, window.End, "member", quality, 5, organizationAnalyticsFilter{})
		if err != nil {
			return nil, err
		}
	}
	memberCount, err := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive)).Count(ctx)
	if err != nil {
		return nil, err
	}
	keyCountQuery := s.core.APIKey.Query().Where(organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil())
	if scopeUserID != nil {
		keyCountQuery.Where(apikey.UserIDEQ(*scopeUserID))
	}
	keyCount, err := keyCountQuery.Count(ctx)
	if err != nil {
		return nil, err
	}
	platformQuotas, err := s.PlatformQuotas(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	includeFinance := member.Role == OrganizationRoleOwner || member.Role == OrganizationRoleAdmin
	organizationView := organizationFromEntity(member.Edges.Organization, member.Role, memberCount, includeFinance)
	out := &OrganizationDashboard{
		Organization: organizationView, Role: member.Role, Scope: "organization", Range: window.Key,
		Current: current, Previous: previous, Trend: trend, TopModels: topModels, TopAPIKeys: topKeys, TopMembers: topMembers,
		MemberCount: memberCount, APIKeyCount: keyCount, PlatformQuotas: platformQuotas, CollectedAt: now,
	}
	if member.Role == OrganizationRoleMember {
		out.Scope = "self"
		out.MemberCount = 0
		out.MemberBudget, err = s.effectiveMemberBudget(ctx, member)
		if err != nil {
			return nil, err
		}
	} else {
		out.Financial, err = s.BillingOverview(ctx, organizationID, userID)
		if err != nil {
			return nil, err
		}
	}
	out.Alerts, err = s.organizationAlerts(ctx, member, platformQuotas, out.Financial)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type OrganizationUsageAnalyticsParams struct {
	Start    time.Time
	End      time.Time
	Model    string
	APIKeyID *int64
	UserID   *int64
	Status   string
}

type OrganizationUsageAnalytics struct {
	Start            time.Time                      `json:"start"`
	End              time.Time                      `json:"end"`
	Stats            OrganizationConsolePeriodStats `json:"stats"`
	Trend            []OrganizationTrendPoint       `json:"trend"`
	TopModels        []OrganizationRankingItem      `json:"top_models"`
	TopAPIKeys       []OrganizationRankingItem      `json:"top_api_keys"`
	TopMembers       []OrganizationRankingItem      `json:"top_members"`
	QualityAvailable bool                           `json:"quality_available"`
}

func validateOrganizationAnalyticsRange(start, end time.Time) error {
	if start.IsZero() || end.IsZero() || !start.Before(end) {
		return infraerrors.BadRequest("INVALID_TIME_RANGE", "start must be before end")
	}
	if end.Sub(start) > 366*24*time.Hour {
		return infraerrors.BadRequest("TIME_RANGE_TOO_LARGE", "analytics range cannot exceed 366 days")
	}
	return nil
}

func (s *OrganizationService) UsageAnalytics(ctx context.Context, organizationID, userID int64, params OrganizationUsageAnalyticsParams) (*OrganizationUsageAnalytics, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	if err = validateOrganizationAnalyticsRange(params.Start, params.End); err != nil {
		return nil, err
	}
	scopeUserID := organizationScopeUserID(member, userID)
	if scopeUserID == nil && params.UserID != nil {
		scopeUserID = params.UserID
	}
	quality := s.settings != nil && s.settings.IsUserErrorViewAllowed(ctx)
	filter := organizationAnalyticsFilter{Model: params.Model, APIKeyID: params.APIKeyID, Status: strings.ToLower(strings.TrimSpace(params.Status))}
	stats, err := s.organizationPeriodStats(ctx, organizationID, scopeUserID, params.Start, params.End, quality, filter)
	if err != nil {
		return nil, err
	}
	duration := params.End.Sub(params.Start)
	bucket := "day"
	if duration <= time.Hour {
		bucket = "5 minutes"
	} else if duration <= 48*time.Hour {
		bucket = "hour"
	}
	window := organizationConsoleWindow{Start: params.Start, End: params.End, Bucket: bucket}
	trend, err := s.organizationTrend(ctx, organizationID, scopeUserID, window, quality, filter)
	if err != nil {
		return nil, err
	}
	models, err := s.organizationRanking(ctx, organizationID, scopeUserID, params.Start, params.End, "model", quality, 10, filter)
	if err != nil {
		return nil, err
	}
	keys, err := s.organizationRanking(ctx, organizationID, scopeUserID, params.Start, params.End, "key", quality, 10, filter)
	if err != nil {
		return nil, err
	}
	members := []OrganizationRankingItem{}
	if member.Role != OrganizationRoleMember {
		members, err = s.organizationRanking(ctx, organizationID, scopeUserID, params.Start, params.End, "member", quality, 10, filter)
		if err != nil {
			return nil, err
		}
	}
	// Status is applied at the source-query level above. Keep the response
	// counters internally consistent for unavailable failure data as well.
	switch strings.ToLower(params.Status) {
	case "success":
		stats.FailedRequests = 0
		stats.TotalRequests = stats.SuccessfulRequests
		if quality && stats.TotalRequests > 0 {
			stats.SuccessRate = 100
		}
	case "failed":
		stats.SuccessfulRequests, stats.InputTokens, stats.OutputTokens, stats.CacheTokens, stats.TotalTokens, stats.ActualCostUSD = 0, 0, 0, 0, 0, 0
		stats.TotalRequests = stats.FailedRequests
		stats.SuccessRate = 0
	}
	return &OrganizationUsageAnalytics{Start: params.Start, End: params.End, Stats: stats, Trend: trend, TopModels: models, TopAPIKeys: keys, TopMembers: members, QualityAvailable: stats.QualityAvailable}, nil
}

type OrganizationUsageRecord struct {
	Kind         string    `json:"kind"`
	ID           int64     `json:"id"`
	RequestID    string    `json:"request_id"`
	APIKeyID     *int64    `json:"api_key_id,omitempty"`
	APIKeyName   string    `json:"api_key_name"`
	UserID       *int64    `json:"user_id,omitempty"`
	MemberName   string    `json:"member_name"`
	Model        string    `json:"model"`
	Status       string    `json:"status"`
	StatusCode   *int      `json:"status_code,omitempty"`
	Category     string    `json:"category,omitempty"`
	Message      string    `json:"message,omitempty"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	TotalTokens  int       `json:"total_tokens"`
	CostUSD      float64   `json:"cost_usd"`
	DurationMS   *int      `json:"duration_ms,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type OrganizationUsageRecordsParams struct {
	Page     int
	PageSize int
	Start    time.Time
	End      time.Time
	Search   string
	Model    string
	APIKeyID *int64
	UserID   *int64
	Status   string
}

type OrganizationUsageRecordDetail struct {
	OrganizationUsageRecord
	ErrorBody          string `json:"error_body,omitempty"`
	UpstreamStatusCode *int   `json:"upstream_status_code,omitempty"`
}

func organizationUsageLogRecord(row *dbent.UsageLog) OrganizationUsageRecord {
	model := row.Model
	if row.RequestedModel != nil && strings.TrimSpace(*row.RequestedModel) != "" {
		model = *row.RequestedModel
	}
	apiKeyID, userID := row.APIKeyID, row.UserID
	record := OrganizationUsageRecord{Kind: "success", ID: row.ID, RequestID: row.RequestID, APIKeyID: &apiKeyID, UserID: &userID, Model: model, Status: "success", InputTokens: row.InputTokens, OutputTokens: row.OutputTokens, TotalTokens: row.InputTokens + row.OutputTokens + row.CacheCreationTokens + row.CacheReadTokens, CostUSD: row.ActualCost, DurationMS: row.DurationMs, CreatedAt: row.CreatedAt}
	if row.Edges.APIKey != nil {
		record.APIKeyName = row.Edges.APIKey.Name
	}
	if row.Edges.User != nil {
		record.MemberName = row.Edges.User.Username
		if strings.TrimSpace(record.MemberName) == "" {
			record.MemberName = row.Edges.User.Email
		}
	}
	return record
}

func (s *OrganizationService) failedOrganizationRecords(ctx context.Context, organizationID int64, scopeUserID *int64, params OrganizationUsageRecordsParams, limit int) ([]OrganizationUsageRecord, int64, error) {
	base := ` FROM ops_error_logs
LEFT JOIN api_keys ON api_keys.id = ops_error_logs.api_key_id
LEFT JOIN users ON users.id = ops_error_logs.user_id
WHERE ops_error_logs.organization_id = $1 AND ops_error_logs.created_at >= $2 AND ops_error_logs.created_at < $3`
	args := []any{organizationID, params.Start, params.End}
	base, args = appendOrganizationScope(base, args, scopeUserID, "ops_error_logs.user_id")
	if value := strings.TrimSpace(params.Model); value != "" {
		args = append(args, value)
		base += fmt.Sprintf(" AND COALESCE(NULLIF(ops_error_logs.requested_model, ''), ops_error_logs.model) = $%d", len(args))
	}
	if params.APIKeyID != nil {
		args = append(args, *params.APIKeyID)
		base += fmt.Sprintf(" AND ops_error_logs.api_key_id = $%d", len(args))
	}
	if scopeUserID == nil && params.UserID != nil {
		args = append(args, *params.UserID)
		base += fmt.Sprintf(" AND ops_error_logs.user_id = $%d", len(args))
	}
	if value := strings.TrimSpace(params.Search); value != "" {
		args = append(args, "%"+value+"%")
		base += fmt.Sprintf(" AND (LOWER(ops_error_logs.request_id) LIKE LOWER($%d) OR LOWER(ops_error_logs.client_request_id) LIKE LOWER($%d) OR LOWER(ops_error_logs.model) LIKE LOWER($%d) OR LOWER(api_keys.name) LIKE LOWER($%d))", len(args), len(args), len(args), len(args))
	}
	countRows, err := s.client.QueryContext(ctx, "SELECT COUNT(*)"+base, args...)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if countRows.Next() {
		err = countRows.Scan(&total)
	}
	_ = countRows.Close()
	if err != nil || limit <= 0 {
		return nil, total, err
	}
	query := `SELECT ops_error_logs.id,
       COALESCE(NULLIF(ops_error_logs.request_id, ''), ops_error_logs.client_request_id, ''),
       ops_error_logs.api_key_id, COALESCE(api_keys.name, ops_error_logs.deleted_key_name, '已删除密钥'),
       ops_error_logs.user_id, COALESCE(NULLIF(users.username, ''), users.email, ''),
       COALESCE(NULLIF(ops_error_logs.requested_model, ''), ops_error_logs.model, ''),
       ops_error_logs.status_code, ops_error_logs.error_phase, ops_error_logs.error_type,
       COALESCE(ops_error_logs.error_message, ''), ops_error_logs.duration_ms, ops_error_logs.created_at` + base + " ORDER BY ops_error_logs.created_at DESC, ops_error_logs.id DESC" + fmt.Sprintf(" LIMIT %d", limit)
	rows, err := s.client.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationUsageRecord, 0, limit)
	for rows.Next() {
		var record OrganizationUsageRecord
		var apiKeyID, memberID stdsql.NullInt64
		var statusCode, duration stdsql.NullInt64
		var phase, errorType string
		if err = rows.Scan(&record.ID, &record.RequestID, &apiKeyID, &record.APIKeyName, &memberID, &record.MemberName, &record.Model, &statusCode, &phase, &errorType, &record.Message, &duration, &record.CreatedAt); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		record.Kind, record.Status = "failed", "failed"
		record.Category = coreservice.MapUserErrorCategory(phase, errorType)
		if apiKeyID.Valid {
			value := apiKeyID.Int64
			record.APIKeyID = &value
		}
		if memberID.Valid {
			value := memberID.Int64
			record.UserID = &value
		}
		if statusCode.Valid {
			value := int(statusCode.Int64)
			record.StatusCode = &value
		}
		if duration.Valid {
			value := int(duration.Int64)
			record.DurationMS = &value
		}
		out = append(out, record)
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *OrganizationService) UsageRecords(ctx context.Context, organizationID, userID int64, params OrganizationUsageRecordsParams) ([]OrganizationUsageRecord, int64, bool, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, false, err
	}
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, false, err
	}
	if err = validateOrganizationAnalyticsRange(params.Start, params.End); err != nil {
		return nil, 0, false, err
	}
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize <= 0 || params.PageSize > 500 {
		params.PageSize = 20
	}
	offset := (params.Page - 1) * params.PageSize
	fetchLimit := offset + params.PageSize
	scopeUserID := organizationScopeUserID(member, userID)
	q := s.core.UsageLog.Query().Where(organizationUsagePredicate(organizationID), usagelog.CreatedAtGTE(params.Start), usagelog.CreatedAtLT(params.End))
	if scopeUserID != nil {
		q.Where(usagelog.UserIDEQ(*scopeUserID))
	} else if params.UserID != nil {
		q.Where(usagelog.UserIDEQ(*params.UserID))
	}
	if params.Model != "" {
		q.Where(usagelog.Or(
			usagelog.RequestedModelEQ(params.Model),
			usagelog.And(
				usagelog.Or(usagelog.RequestedModelIsNil(), usagelog.RequestedModelEQ("")),
				usagelog.ModelEQ(params.Model),
			),
		))
	}
	if params.APIKeyID != nil {
		q.Where(usagelog.APIKeyIDEQ(*params.APIKeyID))
	}
	if search := strings.TrimSpace(params.Search); search != "" {
		q.Where(usagelog.Or(usagelog.RequestIDContainsFold(search), usagelog.ModelContainsFold(search), usagelog.RequestedModelContainsFold(search), usagelog.HasAPIKeyWith(apikey.NameContainsFold(search))))
	}
	successTotal := 0
	successes := []OrganizationUsageRecord{}
	if strings.ToLower(params.Status) != "failed" {
		successTotal, err = q.Clone().Count(ctx)
		if err != nil {
			return nil, 0, false, err
		}
		rows, queryErr := q.WithAPIKey().WithUser().Order(dbent.Desc(usagelog.FieldCreatedAt), dbent.Desc(usagelog.FieldID)).Limit(fetchLimit).All(ctx)
		if queryErr != nil {
			return nil, 0, false, queryErr
		}
		successes = make([]OrganizationUsageRecord, 0, len(rows))
		for _, row := range rows {
			successes = append(successes, organizationUsageLogRecord(row))
		}
	}
	quality := s.settings != nil && s.settings.IsUserErrorViewAllowed(ctx)
	failures := []OrganizationUsageRecord{}
	var failureTotal int64
	if quality && strings.ToLower(params.Status) != "success" {
		failures, failureTotal, err = s.failedOrganizationRecords(ctx, organizationID, scopeUserID, params, fetchLimit)
		if err != nil {
			quality = false
			failures, failureTotal = []OrganizationUsageRecord{}, 0
		}
	}
	combined := append(successes, failures...)
	sort.SliceStable(combined, func(i, j int) bool {
		if combined[i].CreatedAt.Equal(combined[j].CreatedAt) {
			return combined[i].ID > combined[j].ID
		}
		return combined[i].CreatedAt.After(combined[j].CreatedAt)
	})
	if offset >= len(combined) {
		combined = []OrganizationUsageRecord{}
	} else {
		end := offset + params.PageSize
		if end > len(combined) {
			end = len(combined)
		}
		combined = combined[offset:end]
	}
	return combined, int64(successTotal) + failureTotal, quality, nil
}

func (s *OrganizationService) UsageRecordDetail(ctx context.Context, organizationID, userID int64, kind string, recordID int64) (*OrganizationUsageRecordDetail, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	scopeUserID := organizationScopeUserID(member, userID)
	if strings.EqualFold(kind, "success") {
		q := s.core.UsageLog.Query().Where(usagelog.IDEQ(recordID), organizationUsagePredicate(organizationID))
		if scopeUserID != nil {
			q.Where(usagelog.UserIDEQ(*scopeUserID))
		}
		row, queryErr := q.WithAPIKey().WithUser().Only(ctx)
		if dbent.IsNotFound(queryErr) {
			return nil, infraerrors.NotFound("ORGANIZATION_USAGE_RECORD_NOT_FOUND", "usage record not found")
		}
		if queryErr != nil {
			return nil, queryErr
		}
		return &OrganizationUsageRecordDetail{OrganizationUsageRecord: organizationUsageLogRecord(row)}, nil
	}
	if !strings.EqualFold(kind, "failed") {
		return nil, infraerrors.BadRequest("INVALID_RECORD_KIND", "record kind must be success or failed")
	}
	if s.settings == nil || !s.settings.IsUserErrorViewAllowed(ctx) {
		return nil, infraerrors.Forbidden("ERROR_REQUESTS_DISABLED", "failed request details are unavailable")
	}
	query := `SELECT ops_error_logs.id,
       COALESCE(NULLIF(ops_error_logs.request_id, ''), ops_error_logs.client_request_id, ''),
       ops_error_logs.api_key_id, COALESCE(api_keys.name, ops_error_logs.deleted_key_name, '已删除密钥'),
       ops_error_logs.user_id, COALESCE(NULLIF(users.username, ''), users.email, ''),
       COALESCE(NULLIF(ops_error_logs.requested_model, ''), ops_error_logs.model, ''),
       ops_error_logs.status_code, ops_error_logs.error_phase, ops_error_logs.error_type,
       COALESCE(ops_error_logs.error_message, ''), ops_error_logs.duration_ms, ops_error_logs.created_at,
       COALESCE(ops_error_logs.error_body, ''), ops_error_logs.upstream_status_code
FROM ops_error_logs
LEFT JOIN api_keys ON api_keys.id = ops_error_logs.api_key_id
LEFT JOIN users ON users.id = ops_error_logs.user_id
WHERE ops_error_logs.organization_id = $1 AND ops_error_logs.id = $2`
	args := []any{organizationID, recordID}
	query, args = appendOrganizationScope(query, args, scopeUserID, "ops_error_logs.user_id")
	rows, err := s.client.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, infraerrors.NotFound("ORGANIZATION_USAGE_RECORD_NOT_FOUND", "usage record not found")
	}
	var detail OrganizationUsageRecordDetail
	var apiKeyID, memberID, statusCode, duration, upstreamStatus stdsql.NullInt64
	var phase, errorType string
	if err = rows.Scan(&detail.ID, &detail.RequestID, &apiKeyID, &detail.APIKeyName, &memberID, &detail.MemberName, &detail.Model, &statusCode, &phase, &errorType, &detail.Message, &duration, &detail.CreatedAt, &detail.ErrorBody, &upstreamStatus); err != nil {
		return nil, err
	}
	detail.Kind, detail.Status, detail.Category = "failed", "failed", coreservice.MapUserErrorCategory(phase, errorType)
	if apiKeyID.Valid {
		value := apiKeyID.Int64
		detail.APIKeyID = &value
	}
	if memberID.Valid {
		value := memberID.Int64
		detail.UserID = &value
	}
	if statusCode.Valid {
		value := int(statusCode.Int64)
		detail.StatusCode = &value
	}
	if duration.Valid {
		value := int(duration.Int64)
		detail.DurationMS = &value
	}
	if upstreamStatus.Valid {
		value := int(upstreamStatus.Int64)
		detail.UpstreamStatusCode = &value
	}
	return &detail, nil
}

type OrganizationAuditLogView struct {
	ID             int64                  `json:"id"`
	OrganizationID int64                  `json:"organization_id"`
	ActorUserID    *int64                 `json:"actor_user_id,omitempty"`
	ActorName      string                 `json:"actor_name"`
	ActorType      string                 `json:"actor_type"`
	Category       string                 `json:"category"`
	Action         string                 `json:"action"`
	TargetType     string                 `json:"target_type"`
	TargetID       string                 `json:"target_id"`
	Changes        map[string]interface{} `json:"changes"`
	Summary        string                 `json:"summary"`
	CreatedAt      time.Time              `json:"created_at"`
}

type OrganizationAuditLogParams struct {
	Page        int
	PageSize    int
	Category    string
	Action      string
	ActorUserID *int64
	Start       *time.Time
	End         *time.Time
}

func (s *OrganizationService) AuditLogs(ctx context.Context, organizationID, userID int64, params OrganizationAuditLogParams) ([]OrganizationAuditLogView, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	if err = requireOrganizationRole(member, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	predicates := []predicate.OrganizationAuditLog{organizationauditlog.OrganizationIDEQ(organizationID)}
	if member.Role == OrganizationRoleAdmin {
		predicates = append(predicates, organizationauditlog.CategoryNEQ("billing"))
	}
	if params.Category != "" {
		if member.Role == OrganizationRoleAdmin && params.Category == "billing" {
			return []OrganizationAuditLogView{}, 0, nil
		}
		predicates = append(predicates, organizationauditlog.CategoryEQ(params.Category))
	}
	if params.Action != "" {
		predicates = append(predicates, organizationauditlog.ActionEQ(params.Action))
	}
	if params.ActorUserID != nil {
		predicates = append(predicates, organizationauditlog.ActorUserIDEQ(*params.ActorUserID))
	}
	if params.Start != nil {
		predicates = append(predicates, organizationauditlog.CreatedAtGTE(*params.Start))
	}
	if params.End != nil {
		predicates = append(predicates, organizationauditlog.CreatedAtLT(*params.End))
	}
	q := s.client.OrganizationAuditLog.Query().Where(predicates...)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Order(tokenhubent.Desc(organizationauditlog.FieldCreatedAt), tokenhubent.Desc(organizationauditlog.FieldID)).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationAuditLogView, 0, len(rows))
	for _, row := range rows {
		view := OrganizationAuditLogView{ID: row.ID, OrganizationID: row.OrganizationID, ActorUserID: row.ActorUserID, ActorType: row.ActorType, Category: row.Category, Action: row.Action, TargetType: row.TargetType, TargetID: row.TargetID, Changes: row.Changes, Summary: row.Summary, CreatedAt: row.CreatedAt}
		if row.ActorUserID != nil {
			actor, _ := s.core.User.Get(ctx, *row.ActorUserID)
			if actor != nil {
				view.ActorName = actor.Username
				if strings.TrimSpace(view.ActorName) == "" {
					view.ActorName = actor.Email
				}
			}
		}
		out = append(out, view)
	}
	return out, int64(total), nil
}

type OrganizationOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle,omitempty"`
	Status   string `json:"status"`
}

func (s *OrganizationService) MemberOptions(ctx context.Context, organizationID, userID int64, page, pageSize int, search string) ([]OrganizationOption, int64, error) {
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	if err = requireOrganizationRole(member, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizeOrganizationPage(page, pageSize)
	q := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive))
	if value := strings.TrimSpace(search); value != "" {
		userIDs, lookupErr := s.core.User.Query().Where(user.Or(user.UsernameContainsFold(value), user.EmailContainsFold(value))).IDs(ctx)
		if lookupErr != nil {
			return nil, 0, lookupErr
		}
		if len(userIDs) == 0 {
			return []OrganizationOption{}, 0, nil
		}
		q.Where(organizationmember.UserIDIn(userIDs...))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Order(tokenhubent.Desc(organizationmember.FieldJoinedAt)).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationOption, 0, len(rows))
	for _, row := range rows {
		name, subtitle := "", ""
		coreUser, _ := s.core.User.Get(ctx, row.UserID)
		if coreUser != nil {
			name, subtitle = coreUser.Username, coreUser.Email
			if strings.TrimSpace(name) == "" {
				name = subtitle
			}
		}
		out = append(out, OrganizationOption{ID: row.UserID, Name: name, Subtitle: subtitle, Status: row.Status})
	}
	return out, int64(total), nil
}

func (s *OrganizationService) APIKeyOptions(ctx context.Context, organizationID, userID int64, page, pageSize int, search string) ([]OrganizationOption, int64, error) {
	member, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizeOrganizationPage(page, pageSize)
	q := s.core.APIKey.Query().Where(organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil())
	if member.Role == OrganizationRoleMember {
		q.Where(apikey.UserIDEQ(userID))
	}
	if value := strings.TrimSpace(search); value != "" {
		q.Where(apikey.NameContainsFold(value))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Order(dbent.Desc(apikey.FieldCreatedAt)).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationOption, 0, len(rows))
	for _, row := range rows {
		out = append(out, OrganizationOption{ID: row.ID, Name: row.Name, Status: row.Status})
	}
	return out, int64(total), nil
}

type OrganizationAuditInput struct {
	OrganizationID int64
	ActorUserID    *int64
	ActorType      string
	Category       string
	Action         string
	TargetType     string
	TargetID       string
	Changes        map[string]interface{}
	Summary        string
}

func writeOrganizationAudit(ctx context.Context, client *tokenhubent.Client, input OrganizationAuditInput) error {
	if client == nil {
		return fmt.Errorf("organization audit client is unavailable")
	}
	actorType := strings.TrimSpace(input.ActorType)
	if actorType == "" {
		actorType = "user"
	}
	changes := input.Changes
	if changes == nil {
		changes = map[string]interface{}{}
	}
	builder := client.OrganizationAuditLog.Create().
		SetOrganizationID(input.OrganizationID).
		SetNillableActorUserID(input.ActorUserID).
		SetActorType(actorType).
		SetCategory(input.Category).
		SetAction(input.Action).
		SetTargetType(input.TargetType).
		SetTargetID(input.TargetID).
		SetChanges(changes).
		SetSummary(input.Summary)
	_, err := builder.Save(ctx)
	return err
}
