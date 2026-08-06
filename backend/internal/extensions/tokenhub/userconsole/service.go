package userconsole

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	. "github.com/Wei-Shaw/sub2api/internal/service"
)

// UserConsoleService aggregates user-facing dashboard data from backend services.
type UserConsoleService struct {
	db                   *sql.DB
	userService          *UserService
	usageService         *UsageService
	apiKeyService        *APIKeyService
	channelService       *ChannelService
	monitorService       *ChannelMonitorService
	announcementService  *AnnouncementService
	settingService       *SettingService
	paymentConfigService *PaymentConfigService
	paymentService       *PaymentService
	subscriptionService  *SubscriptionService
	opsService           *OpsService
}

// NewUserConsoleService creates a user console aggregation service.
func NewUserConsoleService(
	db *sql.DB,
	userService *UserService,
	usageService *UsageService,
	apiKeyService *APIKeyService,
	channelService *ChannelService,
	monitorService *ChannelMonitorService,
	announcementService *AnnouncementService,
	settingService *SettingService,
	paymentConfigService *PaymentConfigService,
	paymentService *PaymentService,
	subscriptionService *SubscriptionService,
	opsService *OpsService,
) *UserConsoleService {
	return &UserConsoleService{
		db:                   db,
		userService:          userService,
		usageService:         usageService,
		apiKeyService:        apiKeyService,
		channelService:       channelService,
		monitorService:       monitorService,
		announcementService:  announcementService,
		settingService:       settingService,
		paymentConfigService: paymentConfigService,
		paymentService:       paymentService,
		subscriptionService:  subscriptionService,
		opsService:           opsService,
	}
}

const (
	defaultPersonalRedemptionLimit = 8
	maxPersonalRedemptionLimit     = 25
)

type UserConsoleRedemption struct {
	ID           int64     `json:"id"`
	Type         string    `json:"type"`
	Value        float64   `json:"value"`
	UsedAt       time.Time `json:"used_at"`
	CodePreview  string    `json:"code_preview"`
	Notes        string    `json:"notes,omitempty"`
	GroupID      *int64    `json:"group_id,omitempty"`
	GroupName    string    `json:"group_name,omitempty"`
	ValidityDays int       `json:"validity_days"`
}

type UserConsoleRedemptions struct {
	Items []UserConsoleRedemption `json:"items"`
}

func normalizePersonalRedemptionLimit(limit int) int {
	if limit == 0 {
		return defaultPersonalRedemptionLimit
	}
	if limit < 1 {
		return 1
	}
	if limit > maxPersonalRedemptionLimit {
		return maxPersonalRedemptionLimit
	}
	return limit
}

func personalRedemptionCodePreview(code string) string {
	runes := []rune(code)
	if len(runes) <= 8 {
		return code
	}
	return string(runes[:8]) + "..."
}

// PersonalRedemptions returns recent personal redemption activity for the
// standalone user console. Payment fulfillment codes and organization-owned
// redemptions are filtered before ordering and limiting so they cannot hide
// genuine personal redemption activity.
func (s *UserConsoleService) PersonalRedemptions(ctx context.Context, userID int64, limit int) (*UserConsoleRedemptions, error) {
	limit = normalizePersonalRedemptionLimit(limit)
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("user console redemption history is unavailable")
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT rc.id,
       rc.type,
       rc.value::double precision,
       rc.used_at,
       rc.code,
       rc.notes,
       rc.group_id,
       g.name,
       rc.validity_days
FROM redeem_codes rc
LEFT JOIN groups g ON g.id = rc.group_id
WHERE rc.used_by = $1
  AND rc.status = 'used'
  AND rc.used_at IS NOT NULL
  AND rc.type IN ('balance', 'concurrency', 'subscription', 'admin_balance', 'admin_concurrency')
  AND NOT EXISTS (
      SELECT 1
      FROM payment_orders po
      WHERE po.user_id = $1
        AND po.recharge_code = rc.code
  )
  AND NOT EXISTS (
      SELECT 1
      FROM tokenhub_redeem_targets target
      WHERE target.redeem_code_id = rc.id
        AND target.subject_namespace = 'organization'
  )
ORDER BY rc.used_at DESC, rc.id DESC
LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("query personal redemption history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]UserConsoleRedemption, 0, limit)
	for rows.Next() {
		var (
			item      UserConsoleRedemption
			code      string
			notes     sql.NullString
			groupID   sql.NullInt64
			groupName sql.NullString
		)
		if err := rows.Scan(
			&item.ID,
			&item.Type,
			&item.Value,
			&item.UsedAt,
			&code,
			&notes,
			&groupID,
			&groupName,
			&item.ValidityDays,
		); err != nil {
			return nil, fmt.Errorf("scan personal redemption history: %w", err)
		}
		item.CodePreview = personalRedemptionCodePreview(code)
		if item.Type == AdjustmentTypeAdminBalance || item.Type == AdjustmentTypeAdminConcurrency {
			item.Notes = notes.String
		}
		if groupID.Valid {
			value := groupID.Int64
			item.GroupID = &value
		}
		if groupName.Valid {
			item.GroupName = groupName.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate personal redemption history: %w", err)
	}

	return &UserConsoleRedemptions{Items: items}, nil
}

type UserConsoleOverview struct {
	User          UserConsoleUser                `json:"user"`
	Stats         *usagestats.UserDashboardStats `json:"stats"`
	Trend         []usagestats.TrendDataPoint    `json:"trend"`
	Models        []usagestats.ModelStat         `json:"models"`
	RecentUsage   []UserConsoleUsageLog          `json:"recent_usage"`
	RecentRecords []UserConsoleRecentRecord      `json:"recent_records"`
	PeriodStats   UserConsolePeriodStats         `json:"period_stats"`
	PreviousStats UserConsolePeriodStats         `json:"previous_period_stats"`
	APIKeyRanking []UserConsoleAPIKeyRankingItem `json:"api_key_ranking"`
	Subscriptions UserConsoleSubscriptionSummary `json:"subscription_summary"`
	Channels      []UserAvailableChannel         `json:"channels"`
	Monitors      []UserConsoleMonitorView       `json:"monitors"`
	Announcements UserConsoleAnnouncements       `json:"announcements"`
	Payment       UserConsolePayment             `json:"payment"`
	Settings      UserConsolePublicSettings      `json:"settings"`
	Warnings      []string                       `json:"warnings"`
	Range         string                         `json:"range"`
	CollectedAt   time.Time                      `json:"collected_at"`
}

type UserConsolePeriodStats struct {
	UserConsolePeriodUsageStats
	TotalRequests    int64   `json:"total_requests"`
	FailedRequests   int64   `json:"failed_requests"`
	SuccessRate      float64 `json:"success_rate"`
	QualityAvailable bool    `json:"quality_available"`
}

type UserConsoleSubscriptionSummary struct {
	ActiveCount int                     `json:"active_count"`
	Items       []*SubscriptionProgress `json:"items"`
}

type UserConsoleRecentRecord struct {
	Kind       string    `json:"kind"`
	ID         int64     `json:"id"`
	RequestID  string    `json:"request_id"`
	APIKeyName string    `json:"api_key_name"`
	Model      string    `json:"model"`
	Status     string    `json:"status"`
	Tokens     int       `json:"tokens"`
	Cost       float64   `json:"cost"`
	DurationMs *int      `json:"duration_ms,omitempty"`
	ErrorText  string    `json:"error_text,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type UserConsoleUser struct {
	ID             int64      `json:"id"`
	Email          string     `json:"email"`
	Username       string     `json:"username"`
	AvatarURL      string     `json:"avatar_url"`
	Role           string     `json:"role"`
	Balance        float64    `json:"balance"`
	Concurrency    int        `json:"concurrency"`
	Status         string     `json:"status"`
	RPMLimit       int        `json:"rpm_limit"`
	TotalRecharged float64    `json:"total_recharged"`
	LastLoginAt    *time.Time `json:"last_login_at,omitempty"`
	LastActiveAt   *time.Time `json:"last_active_at,omitempty"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type UserConsoleUsageLog struct {
	ID                  int64     `json:"id"`
	RequestID           string    `json:"request_id"`
	APIKeyID            int64     `json:"api_key_id"`
	APIKeyName          string    `json:"api_key_name,omitempty"`
	Model               string    `json:"model"`
	RequestedModel      string    `json:"requested_model"`
	UpstreamModel       *string   `json:"upstream_model,omitempty"`
	GroupID             *int64    `json:"group_id,omitempty"`
	GroupName           string    `json:"group_name,omitempty"`
	InputTokens         int       `json:"input_tokens"`
	OutputTokens        int       `json:"output_tokens"`
	CacheCreationTokens int       `json:"cache_creation_tokens"`
	CacheReadTokens     int       `json:"cache_read_tokens"`
	TotalTokens         int       `json:"total_tokens"`
	TotalCost           float64   `json:"total_cost"`
	ActualCost          float64   `json:"actual_cost"`
	BillingMode         *string   `json:"billing_mode,omitempty"`
	RequestType         string    `json:"request_type"`
	DurationMs          *int      `json:"duration_ms,omitempty"`
	FirstTokenMs        *int      `json:"first_token_ms,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

type UserConsoleAnnouncement struct {
	ID        int64      `json:"id"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	StartsAt  *time.Time `json:"starts_at,omitempty"`
	EndsAt    *time.Time `json:"ends_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type UserConsoleAnnouncements struct {
	Items       []UserConsoleAnnouncement `json:"items"`
	UnreadCount int                       `json:"unread_count"`
}

type UserConsoleMonitorView struct {
	ID                   int64                             `json:"id"`
	Name                 string                            `json:"name"`
	Provider             string                            `json:"provider"`
	GroupName            string                            `json:"group_name"`
	PrimaryModel         string                            `json:"primary_model"`
	PrimaryStatus        string                            `json:"primary_status"`
	PrimaryLatencyMs     *int                              `json:"primary_latency_ms"`
	PrimaryPingLatencyMs *int                              `json:"primary_ping_latency_ms"`
	Availability7d       float64                           `json:"availability_7d"`
	ExtraModels          []UserConsoleExtraModelStatus     `json:"extra_models"`
	Timeline             []UserConsoleMonitorTimelinePoint `json:"timeline"`
}

type UserConsoleExtraModelStatus struct {
	Model     string `json:"model"`
	Status    string `json:"status"`
	LatencyMs *int   `json:"latency_ms"`
}

type UserConsoleMonitorTimelinePoint struct {
	Status        string    `json:"status"`
	LatencyMs     *int      `json:"latency_ms"`
	PingLatencyMs *int      `json:"ping_latency_ms"`
	CheckedAt     time.Time `json:"checked_at"`
}

type UserConsolePayment struct {
	Enabled                   bool                      `json:"enabled"`
	BalanceDisabled           bool                      `json:"balance_disabled"`
	BalanceRechargeMultiplier float64                   `json:"balance_recharge_multiplier"`
	RechargeFeeRate           float64                   `json:"recharge_fee_rate"`
	GlobalMin                 float64                   `json:"global_min"`
	GlobalMax                 float64                   `json:"global_max"`
	Methods                   map[string]MethodLimits   `json:"methods"`
	Plans                     []UserConsolePaymentPlan  `json:"plans"`
	RecentOrders              []UserConsolePaymentOrder `json:"recent_orders"`
	HelpText                  string                    `json:"help_text"`
	HelpImageURL              string                    `json:"help_image_url"`
	StripePublishableKey      string                    `json:"stripe_publishable_key,omitempty"`
	AlipayForceQRCode         bool                      `json:"alipay_force_qrcode"`
}

type UserConsolePaymentPlan struct {
	ID                 int64    `json:"id"`
	GroupID            int64    `json:"group_id"`
	GroupPlatform      string   `json:"group_platform"`
	GroupName          string   `json:"group_name"`
	RateMultiplier     float64  `json:"rate_multiplier"`
	PeakRateEnabled    bool     `json:"peak_rate_enabled"`
	PeakStart          string   `json:"peak_start"`
	PeakEnd            string   `json:"peak_end"`
	PeakRateMultiplier float64  `json:"peak_rate_multiplier"`
	DailyLimitUSD      *float64 `json:"daily_limit_usd"`
	WeeklyLimitUSD     *float64 `json:"weekly_limit_usd"`
	MonthlyLimitUSD    *float64 `json:"monthly_limit_usd"`
	ModelScopes        []string `json:"supported_model_scopes"`
	Name               string   `json:"name"`
	TargetType         string   `json:"target_type"`
	Description        string   `json:"description"`
	Price              float64  `json:"price"`
	OriginalPrice      *float64 `json:"original_price,omitempty"`
	ValidityDays       int      `json:"validity_days"`
	ValidityUnit       string   `json:"validity_unit"`
	Features           []string `json:"features"`
	ProductName        string   `json:"product_name"`
	SortOrder          int      `json:"sort_order"`
}

type UserConsolePaymentOrder struct {
	ID          int64      `json:"id"`
	Amount      float64    `json:"amount"`
	PayAmount   float64    `json:"pay_amount"`
	FeeRate     float64    `json:"fee_rate"`
	PaymentType string     `json:"payment_type"`
	OrderType   string     `json:"order_type"`
	Status      string     `json:"status"`
	OutTradeNo  string     `json:"out_trade_no"`
	PlanID      *int64     `json:"plan_id,omitempty"`
	ExpiresAt   time.Time  `json:"expires_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type UserConsolePublicSettings struct {
	SiteName                    string `json:"site_name"`
	SiteLogo                    string `json:"site_logo"`
	SiteSubtitle                string `json:"site_subtitle"`
	APIBaseURL                  string `json:"api_base_url"`
	DocURL                      string `json:"doc_url"`
	ContactInfo                 string `json:"contact_info"`
	PaymentEnabled              bool   `json:"payment_enabled"`
	AvailableChannelsEnabled    bool   `json:"available_channels_enabled"`
	ChannelMonitorEnabled       bool   `json:"channel_monitor_enabled"`
	PurchaseSubscriptionURL     string `json:"purchase_subscription_url"`
	PurchaseSubscriptionEnabled bool   `json:"purchase_subscription_enabled"`
}

func (s *UserConsoleService) Overview(ctx context.Context, userID int64, rangeKey string) (*UserConsoleOverview, error) {
	user, err := s.userService.GetProfile(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user profile: %w", err)
	}
	stats, err := s.usageService.GetUserDashboardStats(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user dashboard stats: %w", err)
	}

	window := resolveUserConsoleUsageWindow(rangeKey, time.Now())
	out := &UserConsoleOverview{
		User:          userConsoleUserFromService(user),
		Stats:         stats,
		Trend:         []usagestats.TrendDataPoint{},
		Models:        []usagestats.ModelStat{},
		RecentUsage:   []UserConsoleUsageLog{},
		RecentRecords: []UserConsoleRecentRecord{},
		APIKeyRanking: []UserConsoleAPIKeyRankingItem{},
		Subscriptions: UserConsoleSubscriptionSummary{Items: []*SubscriptionProgress{}},
		Channels:      []UserAvailableChannel{},
		Monitors:      []UserConsoleMonitorView{},
		Announcements: UserConsoleAnnouncements{
			Items: []UserConsoleAnnouncement{},
		},
		Payment: UserConsolePayment{
			Methods:      map[string]MethodLimits{},
			Plans:        []UserConsolePaymentPlan{},
			RecentOrders: []UserConsolePaymentOrder{},
		},
		Warnings:    []string{},
		Range:       window.Key,
		CollectedAt: time.Now(),
	}

	s.collectSettings(ctx, out)
	s.collectUsageSlices(ctx, userID, window, out)
	s.collectPeriodStats(ctx, userID, window, out)
	s.collectRecentRecords(ctx, userID, out)
	s.collectAPIKeyRanking(ctx, userID, window, out)
	s.collectSubscriptions(ctx, userID, out)
	s.collectChannels(ctx, userID, out)
	s.collectMonitors(ctx, out)
	s.collectAnnouncements(ctx, userID, out)
	s.collectPayment(ctx, userID, out)

	return out, nil
}

func (s *UserConsoleService) collectSettings(ctx context.Context, out *UserConsoleOverview) {
	if s.settingService == nil {
		out.Warnings = append(out.Warnings, "settings service unavailable")
		return
	}
	settings, err := s.settingService.GetPublicSettings(ctx)
	if err != nil {
		out.Warnings = append(out.Warnings, "settings unavailable")
		return
	}
	out.Settings = UserConsolePublicSettings{
		SiteName:                    settings.SiteName,
		SiteLogo:                    settings.SiteLogo,
		SiteSubtitle:                settings.SiteSubtitle,
		APIBaseURL:                  settings.APIBaseURL,
		DocURL:                      settings.DocURL,
		ContactInfo:                 settings.ContactInfo,
		PaymentEnabled:              settings.PaymentEnabled,
		AvailableChannelsEnabled:    settings.AvailableChannelsEnabled,
		ChannelMonitorEnabled:       settings.ChannelMonitorEnabled,
		PurchaseSubscriptionURL:     settings.PurchaseSubscriptionURL,
		PurchaseSubscriptionEnabled: settings.PurchaseSubscriptionEnabled,
	}
}

type userConsoleUsageWindow struct {
	Key         string
	Start       time.Time
	End         time.Time
	Granularity string
}

func resolveUserConsoleUsageWindow(raw string, now time.Time) userConsoleUsageWindow {
	key := strings.ToLower(strings.TrimSpace(raw))
	window := userConsoleUsageWindow{
		Key:         "24h",
		Start:       now.Add(-24 * time.Hour),
		End:         now,
		Granularity: "hour",
	}
	switch key {
	case "1h":
		window.Key = key
		window.Start = now.Add(-1 * time.Hour)
		window.Granularity = "minute"
	case "7d":
		window.Key = key
		window.Start = now.AddDate(0, 0, -7)
		window.Granularity = "day"
	case "30d":
		window.Key = key
		window.Start = now.AddDate(0, 0, -30)
		window.Granularity = "day"
	case "24h":
		// Keep the default.
	}
	return window
}

func previousUserConsoleUsageWindow(window userConsoleUsageWindow) userConsoleUsageWindow {
	duration := window.End.Sub(window.Start)
	return userConsoleUsageWindow{
		Key:         window.Key,
		Start:       window.Start.Add(-duration),
		End:         window.Start,
		Granularity: window.Granularity,
	}
}

func finalizeUserConsolePeriodStats(stats *UserConsolePeriodStats, failed int64, qualityAvailable bool) {
	if stats == nil {
		return
	}
	stats.FailedRequests = failed
	stats.TotalRequests = stats.SuccessfulRequests + failed
	stats.QualityAvailable = qualityAvailable
	if qualityAvailable && stats.TotalRequests > 0 {
		stats.SuccessRate = float64(stats.SuccessfulRequests) / float64(stats.TotalRequests) * 100
	}
}

func (s *UserConsoleService) collectPeriodStats(ctx context.Context, userID int64, window userConsoleUsageWindow, out *UserConsoleOverview) {
	current, err := s.usageService.GetUserConsolePeriodUsageStats(ctx, userID, window.Start, window.End)
	if err != nil {
		out.Warnings = append(out.Warnings, "period usage stats unavailable")
	} else if current != nil {
		out.PeriodStats.UserConsolePeriodUsageStats = *current
	}

	previousWindow := previousUserConsoleUsageWindow(window)
	previous, err := s.usageService.GetUserConsolePeriodUsageStats(ctx, userID, previousWindow.Start, previousWindow.End)
	if err != nil {
		out.Warnings = append(out.Warnings, "previous period usage stats unavailable")
	} else if previous != nil {
		out.PreviousStats.UserConsolePeriodUsageStats = *previous
	}

	if s.opsService == nil {
		finalizeUserConsolePeriodStats(&out.PeriodStats, 0, false)
		finalizeUserConsolePeriodStats(&out.PreviousStats, 0, false)
		out.Warnings = append(out.Warnings, "request quality stats unavailable")
		return
	}

	currentErrors, currentErr := s.opsService.ListUserErrorRequests(ctx, userID, &OpsErrorLogFilter{
		StartTime: &window.Start,
		EndTime:   &window.End,
		Page:      1,
		PageSize:  1,
	})
	previousErrors, previousErr := s.opsService.ListUserErrorRequests(ctx, userID, &OpsErrorLogFilter{
		StartTime: &previousWindow.Start,
		EndTime:   &previousWindow.End,
		Page:      1,
		PageSize:  1,
	})
	if currentErr != nil || previousErr != nil {
		finalizeUserConsolePeriodStats(&out.PeriodStats, 0, false)
		finalizeUserConsolePeriodStats(&out.PreviousStats, 0, false)
		out.Warnings = append(out.Warnings, "request quality stats unavailable")
		return
	}
	finalizeUserConsolePeriodStats(&out.PeriodStats, int64(currentErrors.Total), true)
	finalizeUserConsolePeriodStats(&out.PreviousStats, int64(previousErrors.Total), true)
}

func (s *UserConsoleService) collectUsageSlices(ctx context.Context, userID int64, window userConsoleUsageWindow, out *UserConsoleOverview) {
	filters := usagestats.UsageLogFilters{
		UserID:            userID,
		StartTime:         &window.Start,
		EndTime:           &window.End,
		ModelFilterSource: usagestats.ModelSourceRequested,
	}

	trend, err := s.usageService.GetUsageTrendWithFilters(ctx, window.Start, window.End, window.Granularity, filters)
	if err != nil {
		out.Warnings = append(out.Warnings, "usage trend unavailable")
	} else {
		out.Trend = trend
	}

	models, err := s.usageService.GetModelStatsWithFiltersBySource(ctx, window.Start, window.End, filters, usagestats.ModelSourceRequested)
	if err != nil {
		out.Warnings = append(out.Warnings, "model stats unavailable")
	} else {
		out.Models = models
	}

	logs, _, err := s.usageService.ListWithFilters(ctx, pagination.PaginationParams{
		Page:      1,
		PageSize:  5,
		SortBy:    "created_at",
		SortOrder: "desc",
	}, usagestats.UsageLogFilters{
		UserID:            userID,
		ModelFilterSource: usagestats.ModelSourceRequested,
	})
	if err != nil {
		out.Warnings = append(out.Warnings, "recent usage unavailable")
		return
	}
	out.RecentUsage = make([]UserConsoleUsageLog, 0, len(logs))
	for i := range logs {
		out.RecentUsage = append(out.RecentUsage, userConsoleUsageFromService(&logs[i]))
	}
}

func (s *UserConsoleService) collectRecentRecords(ctx context.Context, userID int64, out *UserConsoleOverview) {
	records := make([]UserConsoleRecentRecord, 0, 10)
	for _, log := range out.RecentUsage {
		records = append(records, UserConsoleRecentRecord{
			Kind:       "success",
			ID:         log.ID,
			RequestID:  log.RequestID,
			APIKeyName: log.APIKeyName,
			Model:      log.RequestedModel,
			Status:     "success",
			Tokens:     log.TotalTokens,
			Cost:       log.ActualCost,
			DurationMs: log.DurationMs,
			CreatedAt:  log.CreatedAt,
		})
	}

	if s.opsService != nil && (s.settingService == nil || s.settingService.IsUserErrorViewAllowed(ctx)) {
		errors, err := s.opsService.ListUserErrorRequests(ctx, userID, &OpsErrorLogFilter{Page: 1, PageSize: 5, SortBy: "created_at", SortOrder: "desc"})
		if err != nil {
			out.Warnings = append(out.Warnings, "recent failed requests unavailable")
		} else {
			for _, item := range errors.Items {
				requestID := item.RequestID
				if requestID == "" {
					requestID = item.ClientRequestID
				}
				records = append(records, UserConsoleRecentRecord{
					Kind:       "failed",
					ID:         item.ID,
					RequestID:  requestID,
					APIKeyName: item.KeyName,
					Model:      item.Model,
					Status:     "failed",
					ErrorText:  item.Message,
					CreatedAt:  item.CreatedAt,
				})
			}
		}
	}
	failedRequestIDs := make(map[string]struct{})
	for _, record := range records {
		if record.Kind == "failed" && record.RequestID != "" {
			failedRequestIDs[record.RequestID] = struct{}{}
		}
	}
	if len(failedRequestIDs) > 0 {
		filtered := records[:0]
		for _, record := range records {
			if record.Kind == "success" {
				if _, duplicate := failedRequestIDs[record.RequestID]; duplicate {
					continue
				}
			}
			filtered = append(filtered, record)
		}
		records = filtered
	}

	sort.SliceStable(records, func(i, j int) bool { return records[i].CreatedAt.After(records[j].CreatedAt) })
	if len(records) > 5 {
		records = records[:5]
	}
	out.RecentRecords = records
}

func (s *UserConsoleService) collectAPIKeyRanking(ctx context.Context, userID int64, window userConsoleUsageWindow, out *UserConsoleOverview) {
	items, err := s.usageService.GetUserConsoleAPIKeyRanking(ctx, userID, window.Start, window.End, 5)
	if err != nil {
		out.Warnings = append(out.Warnings, "api key ranking unavailable")
		return
	}
	if s.opsService == nil {
		out.APIKeyRanking = items
		return
	}
	qualityAvailable := true
	for i := range items {
		apiKeyID := items[i].APIKeyID
		failed, err := s.opsService.ListUserErrorRequests(ctx, userID, &OpsErrorLogFilter{
			StartTime: &window.Start,
			EndTime:   &window.End,
			APIKeyID:  &apiKeyID,
			Page:      1,
			PageSize:  1,
		})
		if err != nil {
			qualityAvailable = false
			continue
		}
		items[i].FailedRequests = int64(failed.Total)
		items[i].QualityAvailable = true
	}
	if !qualityAvailable {
		out.Warnings = append(out.Warnings, "api key failure counts unavailable")
	}
	out.APIKeyRanking = items
}

func (s *UserConsoleService) collectSubscriptions(ctx context.Context, userID int64, out *UserConsoleOverview) {
	if s.subscriptionService == nil {
		return
	}
	subscriptions, err := s.subscriptionService.ListActiveUserSubscriptions(ctx, userID)
	if err != nil {
		out.Warnings = append(out.Warnings, "subscription summary unavailable")
		return
	}
	out.Subscriptions.ActiveCount = len(subscriptions)
	for i := range subscriptions {
		progress, err := s.subscriptionService.GetSubscriptionProgress(ctx, subscriptions[i].ID)
		if err != nil {
			out.Warnings = append(out.Warnings, "subscription progress unavailable")
			continue
		}
		out.Subscriptions.Items = append(out.Subscriptions.Items, progress)
	}
}

func (s *UserConsoleService) collectChannels(ctx context.Context, userID int64, out *UserConsoleOverview) {
	if s.settingService == nil || !s.settingService.GetAvailableChannelsRuntime(ctx).Enabled {
		return
	}
	groups, err := s.apiKeyService.GetAvailableGroups(ctx, userID)
	if err != nil {
		out.Warnings = append(out.Warnings, "available groups unavailable")
		return
	}
	channels, err := s.channelService.ListUserAvailableChannels(ctx, groups)
	if err != nil {
		out.Warnings = append(out.Warnings, "available channels unavailable")
		return
	}
	out.Channels = channels
}

func (s *UserConsoleService) collectMonitors(ctx context.Context, out *UserConsoleOverview) {
	if s.settingService == nil || !s.settingService.GetChannelMonitorRuntime(ctx).Enabled {
		return
	}
	monitors, err := s.monitorService.ListUserView(ctx)
	if err != nil {
		out.Warnings = append(out.Warnings, "channel monitors unavailable")
		return
	}
	out.Monitors = userConsoleMonitorsFromService(monitors)
}

func (s *UserConsoleService) collectAnnouncements(ctx context.Context, userID int64, out *UserConsoleOverview) {
	if s.announcementService == nil {
		return
	}
	announcements, err := s.announcementService.ListForUser(ctx, userID, false)
	if err != nil {
		out.Warnings = append(out.Warnings, "announcements unavailable")
		return
	}
	limit := 5
	if len(announcements) < limit {
		limit = len(announcements)
	}
	items := make([]UserConsoleAnnouncement, 0, limit)
	unread := 0
	for i := range announcements {
		if announcements[i].ReadAt == nil {
			unread++
		}
		if i >= limit {
			continue
		}
		items = append(items, userConsoleAnnouncementFromService(announcements[i]))
	}
	out.Announcements = UserConsoleAnnouncements{
		Items:       items,
		UnreadCount: unread,
	}
}

func (s *UserConsoleService) collectPayment(ctx context.Context, userID int64, out *UserConsoleOverview) {
	if s.paymentConfigService == nil || s.paymentService == nil {
		return
	}
	cfg, err := s.paymentConfigService.GetPaymentConfig(ctx)
	if err != nil {
		out.Warnings = append(out.Warnings, "payment config unavailable")
		return
	}
	out.Payment.Enabled = cfg.Enabled
	out.Payment.BalanceDisabled = cfg.BalanceDisabled
	out.Payment.BalanceRechargeMultiplier = cfg.BalanceRechargeMultiplier
	out.Payment.RechargeFeeRate = cfg.RechargeFeeRate
	out.Payment.HelpText = cfg.HelpText
	out.Payment.HelpImageURL = cfg.HelpImageURL
	out.Payment.StripePublishableKey = cfg.StripePublishableKey
	out.Payment.AlipayForceQRCode = cfg.AlipayForceQRCode
	if !cfg.Enabled {
		return
	}

	if limits, err := s.paymentConfigService.GetAvailableMethodLimits(ctx); err != nil {
		out.Warnings = append(out.Warnings, "payment methods unavailable")
	} else {
		out.Payment.Methods = limits.Methods
		out.Payment.GlobalMin = limits.GlobalMin
		out.Payment.GlobalMax = limits.GlobalMax
	}

	plans, err := s.paymentConfigService.ListPlansForSale(ctx)
	if err != nil {
		out.Warnings = append(out.Warnings, "payment plans unavailable")
	} else {
		out.Payment.Plans = s.userConsolePlans(ctx, plans)
	}

	orders, _, err := s.paymentService.GetUserOrders(ctx, userID, OrderListParams{Page: 1, PageSize: 5})
	if err != nil {
		out.Warnings = append(out.Warnings, "recent orders unavailable")
		return
	}
	out.Payment.RecentOrders = make([]UserConsolePaymentOrder, 0, len(orders))
	for _, order := range orders {
		out.Payment.RecentOrders = append(out.Payment.RecentOrders, userConsoleOrderFromEnt(order))
	}
}

func (s *UserConsoleService) userConsolePlans(ctx context.Context, plans []*SubscriptionPlan) []UserConsolePaymentPlan {
	groupInfo := s.paymentConfigService.GetGroupInfoMap(ctx, plans)
	out := make([]UserConsolePaymentPlan, 0, len(plans))
	for _, p := range plans {
		gi := groupInfo[p.GroupID]
		out = append(out, UserConsolePaymentPlan{
			ID:                 int64(p.ID),
			GroupID:            p.GroupID,
			GroupPlatform:      gi.Platform,
			GroupName:          gi.Name,
			RateMultiplier:     gi.RateMultiplier,
			PeakRateEnabled:    gi.PeakRateEnabled,
			PeakStart:          gi.PeakStart,
			PeakEnd:            gi.PeakEnd,
			PeakRateMultiplier: gi.PeakRateMultiplier,
			DailyLimitUSD:      gi.DailyLimitUSD,
			WeeklyLimitUSD:     gi.WeeklyLimitUSD,
			MonthlyLimitUSD:    gi.MonthlyLimitUSD,
			ModelScopes:        gi.ModelScopes,
			Name:               p.Name,
			TargetType:         p.TargetType,
			Description:        p.Description,
			Price:              p.Price,
			OriginalPrice:      p.OriginalPrice,
			ValidityDays:       p.ValidityDays,
			ValidityUnit:       p.ValidityUnit,
			Features:           splitUserConsoleFeatures(p.Features),
			ProductName:        p.ProductName,
			SortOrder:          p.SortOrder,
		})
	}
	return out
}

func userConsoleMonitorsFromService(items []*UserMonitorView) []UserConsoleMonitorView {
	out := make([]UserConsoleMonitorView, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		extras := make([]UserConsoleExtraModelStatus, 0, len(item.ExtraModels))
		for _, extra := range item.ExtraModels {
			extras = append(extras, UserConsoleExtraModelStatus{
				Model:     extra.Model,
				Status:    extra.Status,
				LatencyMs: extra.LatencyMs,
			})
		}
		timeline := make([]UserConsoleMonitorTimelinePoint, 0, len(item.Timeline))
		for _, point := range item.Timeline {
			timeline = append(timeline, UserConsoleMonitorTimelinePoint{
				Status:        point.Status,
				LatencyMs:     point.LatencyMs,
				PingLatencyMs: point.PingLatencyMs,
				CheckedAt:     point.CheckedAt,
			})
		}
		out = append(out, UserConsoleMonitorView{
			ID:                   item.ID,
			Name:                 item.Name,
			Provider:             item.Provider,
			GroupName:            item.GroupName,
			PrimaryModel:         item.PrimaryModel,
			PrimaryStatus:        item.PrimaryStatus,
			PrimaryLatencyMs:     item.PrimaryLatencyMs,
			PrimaryPingLatencyMs: item.PrimaryPingLatencyMs,
			Availability7d:       item.Availability7d,
			ExtraModels:          extras,
			Timeline:             timeline,
		})
	}
	return out
}

func userConsoleUserFromService(u *User) UserConsoleUser {
	if u == nil {
		return UserConsoleUser{}
	}
	return UserConsoleUser{
		ID:             u.ID,
		Email:          u.Email,
		Username:       u.Username,
		AvatarURL:      u.AvatarURL,
		Role:           u.Role,
		Balance:        u.Balance,
		Concurrency:    u.Concurrency,
		Status:         u.Status,
		RPMLimit:       u.RPMLimit,
		TotalRecharged: u.TotalRecharged,
		LastLoginAt:    u.LastLoginAt,
		LastActiveAt:   u.LastActiveAt,
		LastUsedAt:     u.LastUsedAt,
		CreatedAt:      u.CreatedAt,
		UpdatedAt:      u.UpdatedAt,
	}
}

func userConsoleUsageFromService(log *UsageLog) UserConsoleUsageLog {
	if log == nil {
		return UserConsoleUsageLog{}
	}
	model := log.RequestedModel
	if model == "" {
		model = log.Model
	}
	groupName := ""
	if log.Group != nil {
		groupName = log.Group.Name
	}
	apiKeyName := ""
	if log.APIKey != nil {
		apiKeyName = log.APIKey.Name
	}
	return UserConsoleUsageLog{
		ID:                  log.ID,
		RequestID:           log.RequestID,
		APIKeyID:            log.APIKeyID,
		APIKeyName:          apiKeyName,
		Model:               log.Model,
		RequestedModel:      model,
		UpstreamModel:       log.UpstreamModel,
		GroupID:             log.GroupID,
		GroupName:           groupName,
		InputTokens:         log.InputTokens,
		OutputTokens:        log.OutputTokens,
		CacheCreationTokens: log.CacheCreationTokens,
		CacheReadTokens:     log.CacheReadTokens,
		TotalTokens:         log.TotalTokens(),
		TotalCost:           log.TotalCost,
		ActualCost:          log.ActualCost,
		BillingMode:         log.BillingMode,
		RequestType:         log.EffectiveRequestType().String(),
		DurationMs:          log.DurationMs,
		FirstTokenMs:        log.FirstTokenMs,
		CreatedAt:           log.CreatedAt,
	}
}

func userConsoleAnnouncementFromService(a UserAnnouncement) UserConsoleAnnouncement {
	ann := a.Announcement
	return UserConsoleAnnouncement{
		ID:        ann.ID,
		Title:     ann.Title,
		Content:   ann.Content,
		ReadAt:    a.ReadAt,
		StartsAt:  ann.StartsAt,
		EndsAt:    ann.EndsAt,
		CreatedAt: ann.CreatedAt,
	}
}

func userConsoleOrderFromEnt(o *dbent.PaymentOrder) UserConsolePaymentOrder {
	if o == nil {
		return UserConsolePaymentOrder{}
	}
	return UserConsolePaymentOrder{
		ID:          int64(o.ID),
		Amount:      o.Amount,
		PayAmount:   o.PayAmount,
		FeeRate:     o.FeeRate,
		PaymentType: o.PaymentType,
		OrderType:   o.OrderType,
		Status:      o.Status,
		OutTradeNo:  o.OutTradeNo,
		PlanID:      o.PlanID,
		ExpiresAt:   o.ExpiresAt,
		PaidAt:      o.PaidAt,
		CompletedAt: o.CompletedAt,
		CreatedAt:   o.CreatedAt,
	}
}

func splitUserConsoleFeatures(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	out := make([]string, 0, 4)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}
