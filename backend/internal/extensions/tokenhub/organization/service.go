package organization

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	entdialect "entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/ent/authidentity"
	"github.com/Wei-Shaw/sub2api/ent/group"
	corepredicate "github.com/Wei-Shaw/sub2api/ent/predicate"
	"github.com/Wei-Shaw/sub2api/ent/redeemcode"
	"github.com/Wei-Shaw/sub2api/ent/usagelog"
	"github.com/Wei-Shaw/sub2api/ent/user"
	tokenhubent "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organization"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationallowedgroup"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationbalancetransaction"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationinvitation"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationmember"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationmembermonthlyusage"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationplatformquota"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationsubscription"
	tokenhubpredicate "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/predicate"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	OrganizationRoleOwner  = "owner"
	OrganizationRoleAdmin  = "admin"
	OrganizationRoleMember = "member"

	OrganizationStatusActive    = "active"
	OrganizationStatusSuspended = "suspended"
	OrganizationStatusClosed    = "closed"
	OrganizationMemberActive    = "active"
	OrganizationMemberRemoved   = "removed"

	OrganizationInvitationPending  = "pending"
	OrganizationInvitationAccepted = "accepted"
	OrganizationInvitationDeclined = "declined"
	OrganizationInvitationRevoked  = "revoked"
	OrganizationInvitationExpired  = "expired"
)

var (
	ErrOrganizationDisabled          = infraerrors.Forbidden("ORGANIZATION_DISABLED", "enterprise workspaces are disabled")
	ErrOrganizationNotFound          = infraerrors.NotFound("ORGANIZATION_NOT_FOUND", "organization not found")
	ErrOrganizationForbidden         = infraerrors.Forbidden("ORGANIZATION_FORBIDDEN", "you do not have permission to access this organization")
	ErrOrganizationInactive          = infraerrors.Forbidden("ORGANIZATION_INACTIVE", "organization is not active")
	ErrOrganizationOwnerExists       = infraerrors.Conflict("ORGANIZATION_OWNER_EXISTS", "user already owns an active organization")
	ErrOrganizationSeatLimit         = infraerrors.Conflict("ORGANIZATION_SEAT_LIMIT", "organization member limit reached")
	ErrOrganizationInvitationInvalid = infraerrors.BadRequest("ORGANIZATION_INVITATION_INVALID", "invitation is invalid or expired")
	ErrOrganizationInvitationEmail   = infraerrors.Forbidden("ORGANIZATION_INVITATION_EMAIL_MISMATCH", "invitation email does not match the signed-in user")
	ErrOrganizationLastOwner         = infraerrors.Conflict("ORGANIZATION_LAST_OWNER", "organization owner must transfer ownership before leaving")
	ErrOrganizationBudgetExceeded    = infraerrors.Forbidden("ORGANIZATION_MEMBER_BUDGET_EXCEEDED", "organization member monthly budget exceeded")
)

type Organization struct {
	ID                      int64     `json:"id"`
	Name                    string    `json:"name"`
	Status                  string    `json:"status"`
	Balance                 float64   `json:"balance,omitempty"`
	FrozenBalance           float64   `json:"frozen_balance,omitempty"`
	DefaultMonthlyBudgetUSD float64   `json:"default_monthly_budget_usd"`
	DefaultRPMLimit         int       `json:"default_rpm_limit"`
	MaxMembers              int       `json:"max_members"`
	MemberCount             int       `json:"member_count"`
	Role                    string    `json:"role"`
	CreatedAt               time.Time `json:"created_at"`
}

type OrganizationMember struct {
	ID                        int64                     `json:"id"`
	OrganizationID            int64                     `json:"organization_id"`
	UserID                    int64                     `json:"user_id"`
	Email                     string                    `json:"email"`
	Username                  string                    `json:"username"`
	Role                      string                    `json:"role"`
	Status                    string                    `json:"status"`
	MonthlyBudgetUSD          *float64                  `json:"monthly_budget_usd"`
	RPMLimit                  *int                      `json:"rpm_limit"`
	MonthlyUsedUSD            float64                   `json:"monthly_used_usd"`
	EffectiveMonthlyBudgetUSD *float64                  `json:"effective_monthly_budget_usd"`
	MonthlyBudgetSource       string                    `json:"monthly_budget_source"`
	MonthlyBudgetProgress     OrganizationLimitProgress `json:"monthly_budget_progress"`
	EffectiveRPMLimit         *int                      `json:"effective_rpm_limit"`
	RPMLimitSource            string                    `json:"rpm_limit_source"`
	JoinedAt                  time.Time                 `json:"joined_at"`
}

// OrganizationLimitProgress is the shared external representation for every
// monetary limit. A nil limit means unlimited; callers must not render a fake
// zero percent progress bar in that case.
type OrganizationLimitProgress struct {
	Source       string     `json:"source"`
	LimitUSD     *float64   `json:"limit_usd"`
	UsedUSD      float64    `json:"used_usd"`
	RemainingUSD *float64   `json:"remaining_usd"`
	Percentage   *float64   `json:"percentage"`
	WindowStart  time.Time  `json:"window_start"`
	ResetsAt     *time.Time `json:"resets_at"`
}

type OrganizationInvitation struct {
	ID               int64      `json:"id"`
	OrganizationID   int64      `json:"organization_id"`
	OrganizationName string     `json:"organization_name,omitempty"`
	Email            string     `json:"email"`
	Role             string     `json:"role"`
	Status           string     `json:"status"`
	ExpiresAt        time.Time  `json:"expires_at"`
	InvitedBy        int64      `json:"invited_by"`
	InviterName      string     `json:"inviter_name,omitempty"`
	AcceptedBy       *int64     `json:"accepted_by,omitempty"`
	DeclinedAt       *time.Time `json:"declined_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	Token            string     `json:"token,omitempty"`
}

type OrganizationInvitationResponse struct {
	Invitation   OrganizationInvitation `json:"invitation"`
	Organization *Organization          `json:"organization,omitempty"`
}

type OrganizationUsageSummary struct {
	OrganizationID int64     `json:"organization_id"`
	UserID         *int64    `json:"user_id,omitempty"`
	TotalCostUSD   float64   `json:"total_cost_usd"`
	RequestCount   int       `json:"request_count"`
	MonthStart     time.Time `json:"month_start"`
}

type OrganizationBillingOverview struct {
	OrganizationID int64                            `json:"organization_id"`
	Balance        float64                          `json:"balance"`
	FrozenBalance  float64                          `json:"frozen_balance"`
	Subscriptions  []OrganizationSubscriptionView   `json:"subscriptions"`
	Transactions   []OrganizationBalanceTransaction `json:"transactions"`
	Analytics      OrganizationFinancialAnalytics   `json:"analytics"`
}

type OrganizationFinancialAnalytics struct {
	TodaySpendUSD          float64  `json:"today_spend_usd"`
	MonthSpendUSD          float64  `json:"month_spend_usd"`
	PreviousComparableUSD  float64  `json:"previous_comparable_usd"`
	AverageDailySpend7DUSD float64  `json:"average_daily_spend_7d_usd"`
	ProjectedMonthEndUSD   float64  `json:"projected_month_end_usd"`
	BalanceAvailableDays   *float64 `json:"balance_available_days"`
}

type OrganizationSubscriptionView struct {
	ID              int64                     `json:"id"`
	GroupID         int64                     `json:"group_id"`
	GroupName       string                    `json:"group_name"`
	Status          string                    `json:"status"`
	StartsAt        time.Time                 `json:"starts_at"`
	ExpiresAt       time.Time                 `json:"expires_at"`
	DailyUsageUSD   float64                   `json:"daily_usage_usd"`
	WeeklyUsageUSD  float64                   `json:"weekly_usage_usd"`
	MonthlyUsageUSD float64                   `json:"monthly_usage_usd"`
	DailyProgress   OrganizationLimitProgress `json:"daily_progress"`
	WeeklyProgress  OrganizationLimitProgress `json:"weekly_progress"`
	MonthlyProgress OrganizationLimitProgress `json:"monthly_progress"`
	DaysUntilExpiry int                       `json:"days_until_expiry"`
}

type OrganizationBalanceTransaction struct {
	ID            int64     `json:"id"`
	ActorUserID   *int64    `json:"actor_user_id,omitempty"`
	Type          string    `json:"type"`
	ReferenceType string    `json:"reference_type,omitempty"`
	ReferenceID   string    `json:"reference_id,omitempty"`
	Amount        float64   `json:"amount"`
	BalanceAfter  float64   `json:"balance_after"`
	Notes         string    `json:"notes,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type OrganizationListParams struct {
	Page      int
	PageSize  int
	Search    string
	Status    string
	Role      string
	SortBy    string
	SortOrder string
}

type OrganizationMemberListParams struct {
	Page      int
	PageSize  int
	Search    string
	Role      string
	SortBy    string
	SortOrder string
}

type OrganizationInvitationListParams struct {
	Page      int
	PageSize  int
	Search    string
	Status    string
	Role      string
	SortBy    string
	SortOrder string
}

type OrganizationAPIKeyListParams struct {
	Page      int
	PageSize  int
	Search    string
	Status    string
	GroupID   *int64
	OwnerID   *int64
	SortBy    string
	SortOrder string
}

type OrganizationUsageListParams struct {
	Page      int
	PageSize  int
	Search    string
	Model     string
	APIKeyID  *int64
	UserID    *int64
	Start     time.Time
	End       time.Time
	SortBy    string
	SortOrder string
}

type OrganizationTransactionListParams struct {
	Page      int
	PageSize  int
	Type      string
	Start     *time.Time
	End       *time.Time
	SortBy    string
	SortOrder string
}

func normalizeOrganizationPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize != 10 && pageSize != 20 && pageSize != 50 {
		pageSize = 20
	}
	return page, pageSize
}

func organizationDescending(order string) bool {
	return !strings.EqualFold(strings.TrimSpace(order), "asc")
}

func organizationLimitProgress(source string, limit *float64, used float64, windowStart time.Time, resetsAt *time.Time) OrganizationLimitProgress {
	progress := OrganizationLimitProgress{Source: source, UsedUSD: used, WindowStart: windowStart, ResetsAt: resetsAt}
	if limit == nil || *limit <= 0 {
		return progress
	}
	value := *limit
	remaining := math.Max(value-used, 0)
	percentage := used / value * 100
	progress.LimitUSD = &value
	progress.RemainingUSD = &remaining
	progress.Percentage = &percentage
	return progress
}

func positiveIntPointer(value int) *int {
	if value <= 0 {
		return nil
	}
	copy := value
	return &copy
}

func organizationMemberCoreUserOrder(field string, desc bool) organizationmember.OrderOption {
	return func(selector *sql.Selector) {
		direction := "ASC"
		if desc {
			direction = "DESC"
		}
		expression := "(SELECT " + field + " FROM users WHERE users.id = " + selector.C(organizationmember.FieldUserID) + ")"
		selector.OrderExpr(sql.Expr(expression + " " + direction + " NULLS LAST"))
	}
}

func organizationAPIKeyPredicate(organizationID int64) corepredicate.APIKey {
	return func(selector *sql.Selector) {
		apiKeyID := selector.C(apikey.FieldID)
		legacyOrganizationID := selector.C("organization_id")
		selector.Where(sql.P(func(builder *sql.Builder) {
			builder.WriteString("(EXISTS (SELECT 1 FROM tokenhub_api_key_owners owner WHERE owner.api_key_id = ")
			builder.WriteString(apiKeyID)
			builder.WriteString(" AND owner.organization_id = ").Arg(organizationID)
			builder.WriteString(") OR (NOT EXISTS (SELECT 1 FROM tokenhub_api_key_owners owner WHERE owner.api_key_id = ")
			builder.WriteString(apiKeyID)
			builder.WriteString(") AND ").WriteString(legacyOrganizationID).WriteString(" = ").Arg(organizationID).WriteString("))")
		}))
	}
}

func organizationUsagePredicate(organizationID int64) corepredicate.UsageLog {
	return func(selector *sql.Selector) {
		usageLogID := selector.C(usagelog.FieldID)
		legacyOrganizationID := selector.C("organization_id")
		selector.Where(sql.P(func(builder *sql.Builder) {
			builder.WriteString("(EXISTS (SELECT 1 FROM tokenhub_usage_attributions attribution WHERE attribution.usage_log_id = ")
			builder.WriteString(usageLogID)
			builder.WriteString(" AND attribution.organization_id = ").Arg(organizationID)
			builder.WriteString(") OR (NOT EXISTS (SELECT 1 FROM tokenhub_usage_attributions attribution WHERE attribution.usage_log_id = ")
			builder.WriteString(usageLogID)
			builder.WriteString(") AND ").WriteString(legacyOrganizationID).WriteString(" = ").Arg(organizationID).WriteString("))")
		}))
	}
}

func coreClientInTokenHubTx(tx *tokenhubent.Tx) *dbent.Client {
	if tx == nil {
		return nil
	}
	return dbent.NewClient(dbent.Driver(tx.Client().Driver()))
}

func persistAPIKeyOrganization(ctx context.Context, client *tokenhubent.Client, apiKeyID, organizationID int64) error {
	if client == nil {
		return errors.New("tokenhub transaction client is unavailable")
	}
	legacyQuery := `UPDATE api_keys SET organization_id = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`
	sidecarQuery := `INSERT INTO tokenhub_api_key_owners (api_key_id, organization_id, created_at, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (api_key_id) DO UPDATE SET organization_id = excluded.organization_id, updated_at = CURRENT_TIMESTAMP`
	if client.Driver().Dialect() == entdialect.Postgres {
		legacyQuery = `UPDATE api_keys SET organization_id = $1, updated_at = NOW() WHERE id = $2`
		sidecarQuery = `INSERT INTO tokenhub_api_key_owners (api_key_id, organization_id, created_at, updated_at)
			VALUES ($1, $2, NOW(), NOW())
			ON CONFLICT (api_key_id) DO UPDATE SET organization_id = EXCLUDED.organization_id, updated_at = NOW()`
	}
	if _, err := client.ExecContext(ctx, legacyQuery, organizationID, apiKeyID); err != nil {
		return err
	}
	_, err := client.ExecContext(ctx, sidecarQuery, apiKeyID, organizationID)
	return err
}

type OrganizationService struct {
	client        *tokenhubent.Client
	core          *dbent.Client
	settings      *coreservice.SettingService
	apiKeyService *coreservice.APIKeyService
}

func NewOrganizationService(client *tokenhubent.Client, core *dbent.Client, settings *coreservice.SettingService, apiKeyService *coreservice.APIKeyService) *OrganizationService {
	return &OrganizationService{client: client, core: core, settings: settings, apiKeyService: apiKeyService}
}

func (s *OrganizationService) ensureEnabled(ctx context.Context) error {
	if s.settings == nil || !s.settings.IsOrganizationEnabled(ctx) {
		return ErrOrganizationDisabled
	}
	return nil
}

func monthStartShanghai(now time.Time) time.Time {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("Asia/Shanghai", 8*60*60)
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func normalizeOrganizationRole(role string) (string, error) {
	role = strings.ToLower(strings.TrimSpace(role))
	if role != OrganizationRoleAdmin && role != OrganizationRoleMember {
		return "", infraerrors.BadRequest("INVALID_ORGANIZATION_ROLE", "role must be admin or member")
	}
	return role, nil
}

func (s *OrganizationService) membership(ctx context.Context, organizationID, userID int64) (*tokenhubent.OrganizationMember, error) {
	m, err := s.client.OrganizationMember.Query().
		Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.UserIDEQ(userID), organizationmember.StatusEQ(OrganizationMemberActive)).
		WithOrganization().Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationForbidden
	}
	if err != nil {
		return nil, err
	}
	if m.Edges.Organization == nil || m.Edges.Organization.DeletedAt != nil {
		return nil, ErrOrganizationNotFound
	}
	return m, nil
}

func requireOrganizationRole(m *tokenhubent.OrganizationMember, roles ...string) error {
	for _, role := range roles {
		if m != nil && m.Role == role {
			return nil
		}
	}
	return ErrOrganizationForbidden
}

func organizationFromEntity(org *tokenhubent.Organization, role string, count int, includeFinance bool) *Organization {
	view := &Organization{ID: org.ID, Name: org.Name, Status: org.Status, DefaultMonthlyBudgetUSD: org.DefaultMonthlyBudgetUsd, DefaultRPMLimit: org.DefaultRpmLimit, MaxMembers: org.MaxMembers, MemberCount: count, Role: role, CreatedAt: org.CreatedAt}
	if includeFinance {
		view.Balance, view.FrozenBalance = org.Balance, org.FrozenBalance
	}
	return view
}

func (s *OrganizationService) List(ctx context.Context, userID int64, params OrganizationListParams) ([]Organization, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.client.OrganizationMember.Query().Where(
		organizationmember.UserIDEQ(userID),
		organizationmember.StatusEQ(OrganizationMemberActive),
		organizationmember.HasOrganizationWith(organization.DeletedAtIsNil(), organization.StatusNEQ(OrganizationStatusClosed)),
	)
	if search := strings.TrimSpace(params.Search); search != "" {
		q.Where(organizationmember.HasOrganizationWith(organization.NameContainsFold(search)))
	}
	if params.Status != "" {
		q.Where(organizationmember.HasOrganizationWith(organization.StatusEQ(params.Status)))
	}
	if params.Role != "" {
		q.Where(organizationmember.RoleEQ(params.Role))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	var order organizationmember.OrderOption
	desc := organizationDescending(params.SortOrder)
	switch params.SortBy {
	case "name":
		if desc {
			order = organizationmember.ByOrganizationField(organization.FieldName, sql.OrderDesc())
		} else {
			order = organizationmember.ByOrganizationField(organization.FieldName)
		}
	case "role":
		if desc {
			order = organizationmember.ByRole(sql.OrderDesc())
		} else {
			order = organizationmember.ByRole()
		}
	default:
		if desc {
			order = organizationmember.ByJoinedAt(sql.OrderDesc())
		} else {
			order = organizationmember.ByJoinedAt()
		}
	}
	memberships, err := q.WithOrganization().Order(order).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	organizationIDs := make([]int64, 0, len(memberships))
	for _, membership := range memberships {
		organizationIDs = append(organizationIDs, membership.OrganizationID)
	}
	memberCounts := make(map[int64]int, len(organizationIDs))
	if len(organizationIDs) > 0 {
		var rows []struct {
			OrganizationID int64 `json:"organization_id"`
			Count          int   `json:"count"`
		}
		if err = s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDIn(organizationIDs...), organizationmember.StatusEQ(OrganizationMemberActive)).GroupBy(organizationmember.FieldOrganizationID).Aggregate(tokenhubent.As(tokenhubent.Count(), "count")).Scan(ctx, &rows); err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			memberCounts[row.OrganizationID] = row.Count
		}
	}
	out := make([]Organization, 0, len(memberships))
	for _, m := range memberships {
		org := m.Edges.Organization
		if org != nil {
			includeFinance := m.Role == OrganizationRoleOwner || m.Role == OrganizationRoleAdmin
			out = append(out, *organizationFromEntity(org, m.Role, memberCounts[org.ID], includeFinance))
		}
	}
	return out, int64(total), nil
}

func (s *OrganizationService) Create(ctx context.Context, userID int64, name string) (*Organization, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 120 {
		return nil, infraerrors.BadRequest("INVALID_ORGANIZATION_NAME", "organization name is required and must not exceed 120 characters")
	}
	user, err := s.core.User.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(user.Email) == "" {
		return nil, infraerrors.Forbidden("VERIFIED_EMAIL_REQUIRED", "a verified email is required")
	}
	verified, err := s.core.AuthIdentity.Query().Where(authidentity.UserIDEQ(userID), authidentity.VerifiedAtNotNil()).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if !verified {
		return nil, infraerrors.Forbidden("VERIFIED_EMAIL_REQUIRED", "a verified email identity is required")
	}
	exists, err := s.client.OrganizationMember.Query().Where(organizationmember.UserIDEQ(userID), organizationmember.RoleEQ(OrganizationRoleOwner), organizationmember.StatusEQ(OrganizationMemberActive)).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrOrganizationOwnerExists
	}
	maxMembers := 20
	if s.settings != nil {
		maxMembers, _ = s.settings.GetOrganizationDefaults(ctx)
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	org, err := tx.Organization.Create().SetName(html.EscapeString(name)).SetCreatedBy(userID).SetMaxMembers(maxMembers).Save(ctx)
	if err != nil {
		if dbent.IsConstraintError(err) {
			return nil, ErrOrganizationOwnerExists
		}
		return nil, err
	}
	if _, err = tx.OrganizationMember.Create().SetOrganizationID(org.ID).SetUserID(userID).SetRole(OrganizationRoleOwner).SetStatus(OrganizationMemberActive).Save(ctx); err != nil {
		if dbent.IsConstraintError(err) {
			return nil, ErrOrganizationOwnerExists
		}
		return nil, err
	}
	actorID := userID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: org.ID, ActorUserID: &actorID, Category: "organization", Action: "organization.created", TargetType: "organization", TargetID: fmt.Sprintf("%d", org.ID), Changes: map[string]interface{}{"name": org.Name, "max_members": org.MaxMembers}, Summary: "创建企业空间"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return organizationFromEntity(org, OrganizationRoleOwner, 1, true), nil
}

func (s *OrganizationService) Get(ctx context.Context, organizationID, userID int64) (*Organization, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	count, err := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive)).Count(ctx)
	if err != nil {
		return nil, err
	}
	includeFinance := m.Role == OrganizationRoleOwner || m.Role == OrganizationRoleAdmin
	return organizationFromEntity(m.Edges.Organization, m.Role, count, includeFinance), nil
}

type UpdateOrganizationInput struct {
	Name                    *string
	DefaultMonthlyBudgetUSD *float64
	DefaultRPMLimit         *int
}

func (s *OrganizationService) Update(ctx context.Context, organizationID, userID int64, in UpdateOrganizationInput) (*Organization, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	if err = requireOrganizationRole(m, OrganizationRoleOwner); err != nil {
		return nil, err
	}
	changes := map[string]interface{}{}
	var normalizedName *string
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len([]rune(name)) > 120 {
			return nil, infraerrors.BadRequest("INVALID_ORGANIZATION_NAME", "invalid organization name")
		}
		escaped := html.EscapeString(name)
		normalizedName = &escaped
		changes["name"] = map[string]interface{}{"from": m.Edges.Organization.Name, "to": escaped}
	}
	if in.DefaultMonthlyBudgetUSD != nil {
		if *in.DefaultMonthlyBudgetUSD < 0 {
			return nil, infraerrors.BadRequest("INVALID_BUDGET", "budget cannot be negative")
		}
		changes["default_monthly_budget_usd"] = map[string]interface{}{"from": m.Edges.Organization.DefaultMonthlyBudgetUsd, "to": *in.DefaultMonthlyBudgetUSD}
	}
	if in.DefaultRPMLimit != nil {
		if *in.DefaultRPMLimit < 0 {
			return nil, infraerrors.BadRequest("INVALID_RPM", "rpm cannot be negative")
		}
		changes["default_rpm_limit"] = map[string]interface{}{"from": m.Edges.Organization.DefaultRpmLimit, "to": *in.DefaultRPMLimit}
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	u := tx.Organization.UpdateOneID(organizationID)
	if normalizedName != nil {
		u.SetName(*normalizedName)
	}
	if in.DefaultMonthlyBudgetUSD != nil {
		u.SetDefaultMonthlyBudgetUsd(*in.DefaultMonthlyBudgetUSD)
	}
	if in.DefaultRPMLimit != nil {
		u.SetDefaultRpmLimit(*in.DefaultRPMLimit)
	}
	org, err := u.Save(ctx)
	if err != nil {
		return nil, err
	}
	actorID := userID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "organization", Action: "organization.updated", TargetType: "organization", TargetID: fmt.Sprintf("%d", organizationID), Changes: changes, Summary: "更新企业设置"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil && (in.DefaultMonthlyBudgetUSD != nil || in.DefaultRPMLimit != nil) {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	count, _ := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive)).Count(ctx)
	return organizationFromEntity(org, m.Role, count, true), nil
}

func (s *OrganizationService) ListMembers(ctx context.Context, organizationID, userID int64, params OrganizationMemberListParams) ([]OrganizationMember, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	actor, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	if err = requireOrganizationRole(actor, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive))
	if search := strings.TrimSpace(params.Search); search != "" {
		userIDs, lookupErr := s.core.User.Query().Where(user.Or(user.UsernameContainsFold(search), user.EmailContainsFold(search))).IDs(ctx)
		if lookupErr != nil {
			return nil, 0, lookupErr
		}
		if len(userIDs) == 0 {
			return []OrganizationMember{}, 0, nil
		}
		q.Where(organizationmember.UserIDIn(userIDs...))
	}
	if params.Role != "" {
		q.Where(organizationmember.RoleEQ(params.Role))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	desc := organizationDescending(params.SortOrder)
	var order organizationmember.OrderOption
	switch params.SortBy {
	case "username":
		order = organizationMemberCoreUserOrder(user.FieldUsername, desc)
	case "email":
		order = organizationMemberCoreUserOrder(user.FieldEmail, desc)
	case "role":
		if desc {
			order = organizationmember.ByRole(sql.OrderDesc())
		} else {
			order = organizationmember.ByRole()
		}
	default:
		if desc {
			order = organizationmember.ByJoinedAt(sql.OrderDesc())
		} else {
			order = organizationmember.ByJoinedAt()
		}
	}
	rows, err := q.Order(order).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	start := monthStartShanghai(time.Now())
	reset := start.AddDate(0, 1, 0)
	userIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		userIDs = append(userIDs, row.UserID)
	}
	usageByUser := make(map[int64]float64, len(userIDs))
	if len(userIDs) > 0 {
		usageRows, usageErr := s.client.OrganizationMemberMonthlyUsage.Query().Where(
			organizationmembermonthlyusage.OrganizationIDEQ(organizationID),
			organizationmembermonthlyusage.UserIDIn(userIDs...),
			organizationmembermonthlyusage.MonthStartEQ(start),
		).All(ctx)
		if usageErr != nil {
			return nil, 0, usageErr
		}
		for _, usageRow := range usageRows {
			usageByUser[usageRow.UserID] = usageRow.UsedUsd
		}
	}
	out := make([]OrganizationMember, 0, len(rows))
	for _, row := range rows {
		view := OrganizationMember{ID: row.ID, OrganizationID: row.OrganizationID, UserID: row.UserID, Role: row.Role, Status: row.Status, MonthlyBudgetUSD: row.MonthlyBudgetUsd, RPMLimit: row.RpmLimit, JoinedAt: row.JoinedAt}
		coreUser, _ := s.core.User.Get(ctx, row.UserID)
		if coreUser != nil {
			view.Email, view.Username = coreUser.Email, coreUser.Username
		}
		view.MonthlyUsedUSD = usageByUser[row.UserID]
		budget := row.MonthlyBudgetUsd
		view.MonthlyBudgetSource = "member"
		if budget == nil {
			inherited := actor.Edges.Organization.DefaultMonthlyBudgetUsd
			budget = &inherited
			view.MonthlyBudgetSource = "organization"
		}
		if budget != nil && *budget > 0 {
			value := *budget
			view.EffectiveMonthlyBudgetUSD = &value
		}
		view.MonthlyBudgetProgress = organizationLimitProgress(view.MonthlyBudgetSource, budget, view.MonthlyUsedUSD, start, &reset)
		view.RPMLimitSource = "member"
		if row.RpmLimit != nil {
			view.EffectiveRPMLimit = positiveIntPointer(*row.RpmLimit)
		} else {
			view.RPMLimitSource = "organization"
			view.EffectiveRPMLimit = positiveIntPointer(actor.Edges.Organization.DefaultRpmLimit)
		}
		out = append(out, view)
	}
	return out, int64(total), nil
}

type UpdateOrganizationMemberInput struct {
	Role             *string
	MonthlyBudgetUSD *float64
	ClearBudget      bool
	RPMLimit         *int
	ClearRPMLimit    bool
}

func (s *OrganizationService) UpdateMember(ctx context.Context, organizationID, actorUserID, targetUserID int64, in UpdateOrganizationMemberInput) (*OrganizationMember, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	actor, err := s.membership(ctx, organizationID, actorUserID)
	if err != nil {
		return nil, err
	}
	if err = requireOrganizationRole(actor, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, err
	}
	target, err := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.UserIDEQ(targetUserID), organizationmember.StatusEQ(OrganizationMemberActive)).Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationNotFound
	}
	if err != nil {
		return nil, err
	}
	if target.Role == OrganizationRoleOwner {
		return nil, ErrOrganizationForbidden
	}
	if actor.Role == OrganizationRoleAdmin && target.Role != OrganizationRoleMember {
		return nil, ErrOrganizationForbidden
	}
	changes := map[string]interface{}{}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	u := tx.OrganizationMember.UpdateOneID(target.ID)
	if in.Role != nil {
		if actor.Role != OrganizationRoleOwner {
			return nil, ErrOrganizationForbidden
		}
		role, roleErr := normalizeOrganizationRole(*in.Role)
		if roleErr != nil {
			return nil, roleErr
		}
		changes["role"] = map[string]interface{}{"from": target.Role, "to": role}
		u.SetRole(role)
		target.Role = role
	}
	if in.ClearBudget {
		changes["monthly_budget_usd"] = map[string]interface{}{"from": target.MonthlyBudgetUsd, "to": nil}
		u.ClearMonthlyBudgetUsd()
		target.MonthlyBudgetUsd = nil
	} else if in.MonthlyBudgetUSD != nil {
		if *in.MonthlyBudgetUSD < 0 {
			return nil, infraerrors.BadRequest("INVALID_BUDGET", "budget cannot be negative")
		}
		changes["monthly_budget_usd"] = map[string]interface{}{"from": target.MonthlyBudgetUsd, "to": *in.MonthlyBudgetUSD}
		u.SetMonthlyBudgetUsd(*in.MonthlyBudgetUSD)
		target.MonthlyBudgetUsd = in.MonthlyBudgetUSD
	}
	if in.ClearRPMLimit {
		changes["rpm_limit"] = map[string]interface{}{"from": target.RpmLimit, "to": nil}
		u.ClearRpmLimit()
		target.RpmLimit = nil
	} else if in.RPMLimit != nil {
		if *in.RPMLimit < 0 {
			return nil, infraerrors.BadRequest("INVALID_RPM", "rpm cannot be negative")
		}
		changes["rpm_limit"] = map[string]interface{}{"from": target.RpmLimit, "to": *in.RPMLimit}
		u.SetRpmLimit(*in.RPMLimit)
		target.RpmLimit = in.RPMLimit
	}
	updated, err := u.Save(ctx)
	if err != nil {
		return nil, err
	}
	actorID := actorUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "member", Action: "member.updated", TargetType: "member", TargetID: fmt.Sprintf("%d", targetUserID), Changes: changes, Summary: "更新成员权限或限额"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	view := &OrganizationMember{ID: updated.ID, OrganizationID: updated.OrganizationID, UserID: updated.UserID, Role: updated.Role, Status: updated.Status, MonthlyBudgetUSD: updated.MonthlyBudgetUsd, RPMLimit: updated.RpmLimit, JoinedAt: updated.JoinedAt}
	coreUser, _ := s.core.User.Get(ctx, target.UserID)
	if coreUser != nil {
		view.Email, view.Username = coreUser.Email, coreUser.Username
	}
	monthStart := monthStartShanghai(time.Now())
	monthReset := monthStart.AddDate(0, 1, 0)
	budget := updated.MonthlyBudgetUsd
	view.MonthlyBudgetSource = "member"
	if budget == nil {
		inherited := actor.Edges.Organization.DefaultMonthlyBudgetUsd
		budget = &inherited
		view.MonthlyBudgetSource = "organization"
	}
	if budget != nil && *budget > 0 {
		value := *budget
		view.EffectiveMonthlyBudgetUSD = &value
	}
	view.MonthlyBudgetProgress = organizationLimitProgress(view.MonthlyBudgetSource, budget, 0, monthStart, &monthReset)
	view.RPMLimitSource = "member"
	if updated.RpmLimit != nil {
		view.EffectiveRPMLimit = positiveIntPointer(*updated.RpmLimit)
	} else {
		view.RPMLimitSource = "organization"
		view.EffectiveRPMLimit = positiveIntPointer(actor.Edges.Organization.DefaultRpmLimit)
	}
	return view, nil
}

func (s *OrganizationService) RemoveMember(ctx context.Context, organizationID, actorUserID, targetUserID int64) error {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	actor, err := s.membership(ctx, organizationID, actorUserID)
	if err != nil {
		return err
	}
	if err = requireOrganizationRole(actor, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return err
	}
	target, err := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.UserIDEQ(targetUserID), organizationmember.StatusEQ(OrganizationMemberActive)).Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return ErrOrganizationNotFound
	}
	if err != nil {
		return err
	}
	if target.Role == OrganizationRoleOwner {
		return ErrOrganizationLastOwner
	}
	if actor.Role == OrganizationRoleAdmin && target.Role != OrganizationRoleMember {
		return ErrOrganizationForbidden
	}
	return s.removeMemberAndDisableKeys(ctx, organizationID, target, actorUserID, "member.removed")
}

func (s *OrganizationService) Leave(ctx context.Context, organizationID, userID int64) error {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	target, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return err
	}
	if target.Role == OrganizationRoleOwner {
		return ErrOrganizationLastOwner
	}
	return s.removeMemberAndDisableKeys(ctx, organizationID, target, userID, "member.left")
}

func (s *OrganizationService) removeMemberAndDisableKeys(ctx context.Context, organizationID int64, target *tokenhubent.OrganizationMember, actorUserID int64, action string) error {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.OrganizationMember.UpdateOneID(target.ID).SetStatus(OrganizationMemberRemoved).SetRemovedAt(time.Now()).Save(ctx); err != nil {
		return err
	}
	keys, err := coreClientInTokenHubTx(tx).APIKey.Query().Where(organizationAPIKeyPredicate(organizationID), apikey.UserIDEQ(target.UserID), apikey.DeletedAtIsNil()).All(ctx)
	if err != nil {
		return err
	}
	// A removed member must immediately lose every key they created or own in
	// this organization. Keep the disabled state on the soft-deleted row for
	// audit/history while normal queries and authentication stop seeing it.
	if _, err = coreClientInTokenHubTx(tx).APIKey.Update().
		Where(organizationAPIKeyPredicate(organizationID), apikey.UserIDEQ(target.UserID), apikey.DeletedAtIsNil()).
		SetStatus(coreservice.StatusAPIKeyDisabled).
		SetDeletedAt(time.Now()).
		Save(ctx); err != nil {
		return err
	}
	actorID := actorUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "member", Action: action, TargetType: "member", TargetID: fmt.Sprintf("%d", target.UserID), Changes: map[string]interface{}{"status": map[string]interface{}{"from": OrganizationMemberActive, "to": OrganizationMemberRemoved}, "disabled_key_count": len(keys)}, Summary: "成员退出企业空间"}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, key := range keys {
		if s.apiKeyService != nil {
			s.apiKeyService.InvalidateAuthCacheByKey(ctx, key.Key)
		}
	}
	return nil
}

func (s *OrganizationService) TransferOwnership(ctx context.Context, organizationID, ownerUserID, targetUserID int64) error {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	owner, err := s.membership(ctx, organizationID, ownerUserID)
	if err != nil {
		return err
	}
	if err = requireOrganizationRole(owner, OrganizationRoleOwner); err != nil {
		return err
	}
	if ownerUserID == targetUserID {
		return nil
	}
	target, err := s.membership(ctx, organizationID, targetUserID)
	if err != nil {
		return err
	}
	owned, err := s.client.OrganizationMember.Query().Where(organizationmember.UserIDEQ(targetUserID), organizationmember.RoleEQ(OrganizationRoleOwner), organizationmember.StatusEQ(OrganizationMemberActive)).Exist(ctx)
	if err != nil {
		return err
	}
	if owned {
		return ErrOrganizationOwnerExists
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.OrganizationMember.UpdateOneID(owner.ID).SetRole(OrganizationRoleAdmin).Save(ctx); err != nil {
		return err
	}
	if _, err = tx.OrganizationMember.UpdateOneID(target.ID).SetRole(OrganizationRoleOwner).Save(ctx); err != nil {
		if dbent.IsConstraintError(err) {
			return ErrOrganizationOwnerExists
		}
		return err
	}
	actorID := ownerUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "organization", Action: "organization.ownership_transferred", TargetType: "member", TargetID: fmt.Sprintf("%d", targetUserID), Changes: map[string]interface{}{"previous_owner_user_id": ownerUserID, "new_owner_user_id": targetUserID}, Summary: "转移企业所有权"}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	return nil
}

func secureOrganizationInvitationToken() (raw, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:]), nil
}

func (s *OrganizationService) invitationView(ctx context.Context, inv *tokenhubent.OrganizationInvitation, token string) OrganizationInvitation {
	view := OrganizationInvitation{
		ID: inv.ID, OrganizationID: inv.OrganizationID, Email: inv.Email, Role: inv.Role,
		Status: inv.Status, ExpiresAt: inv.ExpiresAt, InvitedBy: inv.InvitedBy,
		AcceptedBy: inv.AcceptedBy, DeclinedAt: inv.DeclinedAt, CreatedAt: inv.CreatedAt, Token: token,
	}
	if inv.Edges.Organization != nil {
		view.OrganizationName = inv.Edges.Organization.Name
	}
	inviter, _ := s.core.User.Get(ctx, inv.InvitedBy)
	if inviter != nil {
		view.InviterName = strings.TrimSpace(inviter.Username)
		if view.InviterName == "" {
			view.InviterName = inviter.Email
		}
	}
	return view
}

func organizationInvitationRecipient(ctx context.Context, client *dbent.Client, userID int64) (*dbent.User, string, error) {
	userEntity, err := client.User.Get(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	email := strings.ToLower(strings.TrimSpace(userEntity.Email))
	if email == "" {
		return nil, "", infraerrors.Forbidden("VERIFIED_EMAIL_REQUIRED", "a verified email identity is required")
	}
	verified, err := client.AuthIdentity.Query().Where(
		authidentity.UserIDEQ(userID),
		authidentity.ProviderTypeEQ("email"),
		authidentity.ProviderKeyEQ("email"),
		authidentity.ProviderSubjectEQ(email),
		authidentity.VerifiedAtNotNil(),
	).Exist(ctx)
	if err != nil {
		return nil, "", err
	}
	if !verified {
		return nil, "", infraerrors.Forbidden("VERIFIED_EMAIL_REQUIRED", "a verified email identity is required")
	}
	return userEntity, email, nil
}

func expireOrganizationInvitations(ctx context.Context, client *tokenhubent.Client, predicates ...tokenhubpredicate.OrganizationInvitation) error {
	where := append([]tokenhubpredicate.OrganizationInvitation{
		organizationinvitation.StatusEQ(OrganizationInvitationPending),
		organizationinvitation.ExpiresAtLTE(time.Now()),
	}, predicates...)
	_, err := client.OrganizationInvitation.Update().Where(where...).SetStatus(OrganizationInvitationExpired).Save(ctx)
	return err
}

func (s *OrganizationService) ListInvitations(ctx context.Context, organizationID, userID int64, params OrganizationInvitationListParams) ([]OrganizationInvitation, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	actor, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	if err = requireOrganizationRole(actor, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, 0, err
	}
	if err = expireOrganizationInvitations(ctx, s.client, organizationinvitation.OrganizationIDEQ(organizationID)); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.client.OrganizationInvitation.Query().Where(organizationinvitation.OrganizationIDEQ(organizationID))
	if search := strings.TrimSpace(params.Search); search != "" {
		q.Where(organizationinvitation.EmailContainsFold(search))
	}
	if params.Status != "" {
		q.Where(organizationinvitation.StatusEQ(params.Status))
	}
	if params.Role != "" {
		q.Where(organizationinvitation.RoleEQ(params.Role))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	desc := organizationDescending(params.SortOrder)
	var order organizationinvitation.OrderOption
	switch params.SortBy {
	case "email":
		if desc {
			order = organizationinvitation.ByEmail(sql.OrderDesc())
		} else {
			order = organizationinvitation.ByEmail()
		}
	case "expires_at":
		if desc {
			order = organizationinvitation.ByExpiresAt(sql.OrderDesc())
		} else {
			order = organizationinvitation.ByExpiresAt()
		}
	default:
		if desc {
			order = organizationinvitation.ByCreatedAt(sql.OrderDesc())
		} else {
			order = organizationinvitation.ByCreatedAt()
		}
	}
	rows, err := q.WithOrganization().Order(order).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationInvitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.invitationView(ctx, row, ""))
	}
	return out, int64(total), nil
}

func (s *OrganizationService) ListMyInvitations(ctx context.Context, userID int64, params OrganizationInvitationListParams) ([]OrganizationInvitation, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	_, email, err := organizationInvitationRecipient(ctx, s.core, userID)
	if err != nil {
		return nil, 0, err
	}
	if err = expireOrganizationInvitations(ctx, s.client, organizationinvitation.EmailEqualFold(email)); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.client.OrganizationInvitation.Query().Where(
		organizationinvitation.EmailEqualFold(email),
		organizationinvitation.StatusEQ(OrganizationInvitationPending),
		organizationinvitation.ExpiresAtGT(time.Now()),
	)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.WithOrganization().Order(organizationinvitation.ByCreatedAt(sql.OrderDesc())).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationInvitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.invitationView(ctx, row, ""))
	}
	return out, int64(total), nil
}

func (s *OrganizationService) GetMyInvitationByToken(ctx context.Context, userID int64, rawToken string) (*OrganizationInvitation, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	_, email, err := organizationInvitationRecipient(ctx, s.core, userID)
	if err != nil {
		return nil, err
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, ErrOrganizationInvitationInvalid
	}
	sum := sha256.Sum256([]byte(rawToken))
	hash := hex.EncodeToString(sum[:])
	inv, err := s.client.OrganizationInvitation.Query().Where(organizationinvitation.TokenHashEQ(hash)).WithOrganization().Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationInvitationInvalid
	}
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(inv.Email), email) {
		return nil, ErrOrganizationInvitationEmail
	}
	if inv.Status == OrganizationInvitationPending && !inv.ExpiresAt.After(time.Now()) {
		inv, err = s.client.OrganizationInvitation.UpdateOneID(inv.ID).SetStatus(OrganizationInvitationExpired).Save(ctx)
		if err != nil {
			return nil, err
		}
		inv, err = s.client.OrganizationInvitation.Query().Where(organizationinvitation.IDEQ(inv.ID)).WithOrganization().Only(ctx)
		if err != nil {
			return nil, err
		}
	}
	view := s.invitationView(ctx, inv, "")
	return &view, nil
}

func (s *OrganizationService) Invite(ctx context.Context, organizationID, actorUserID int64, email, role string) (*OrganizationInvitation, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	actor, err := s.membership(ctx, organizationID, actorUserID)
	if err != nil {
		return nil, err
	}
	if err = requireOrganizationRole(actor, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, err
	}
	role, err = normalizeOrganizationRole(role)
	if err != nil {
		return nil, err
	}
	if actor.Role == OrganizationRoleAdmin && role != OrganizationRoleMember {
		return nil, ErrOrganizationForbidden
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, infraerrors.BadRequest("INVALID_EMAIL", "valid email is required")
	}
	org := actor.Edges.Organization
	count, err := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive)).Count(ctx)
	if err != nil {
		return nil, err
	}
	if count >= org.MaxMembers {
		return nil, ErrOrganizationSeatLimit
	}
	if existing, _ := s.core.User.Query().Where(user.EmailEqualFold(email)).Only(ctx); existing != nil {
		joined, _ := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.UserIDEQ(existing.ID), organizationmember.StatusEQ(OrganizationMemberActive)).Exist(ctx)
		if joined {
			return nil, infraerrors.Conflict("ORGANIZATION_MEMBER_EXISTS", "user is already an organization member")
		}
	}
	pending, _ := s.client.OrganizationInvitation.Query().Where(organizationinvitation.OrganizationIDEQ(organizationID), organizationinvitation.EmailEqualFold(email), organizationinvitation.StatusEQ(OrganizationInvitationPending)).Exist(ctx)
	if pending {
		return nil, infraerrors.Conflict("ORGANIZATION_INVITATION_EXISTS", "a pending invitation already exists for this email")
	}
	raw, hash, err := secureOrganizationInvitationToken()
	if err != nil {
		return nil, err
	}
	_, expiryDays := s.settings.GetOrganizationDefaults(ctx)
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	inv, err := tx.OrganizationInvitation.Create().SetOrganizationID(organizationID).SetEmail(email).SetRole(role).SetStatus(OrganizationInvitationPending).SetTokenHash(hash).SetInvitedBy(actorUserID).SetExpiresAt(time.Now().AddDate(0, 0, expiryDays)).Save(ctx)
	if err != nil {
		if dbent.IsConstraintError(err) {
			return nil, infraerrors.Conflict("ORGANIZATION_INVITATION_EXISTS", "a pending invitation already exists")
		}
		return nil, err
	}
	actorID := actorUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "invitation", Action: "invitation.created", TargetType: "invitation", TargetID: fmt.Sprintf("%d", inv.ID), Changes: map[string]interface{}{"email": email, "role": role, "expires_at": inv.ExpiresAt}, Summary: "创建企业邀请"}); err != nil {
		return nil, err
	}
	inv, err = tx.OrganizationInvitation.Query().Where(organizationinvitation.IDEQ(inv.ID)).WithOrganization().Only(ctx)
	if err != nil {
		return nil, err
	}
	view := s.invitationView(ctx, inv, raw)
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *OrganizationService) RevokeInvitation(ctx context.Context, organizationID, actorUserID, invitationID int64) error {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	actor, err := s.membership(ctx, organizationID, actorUserID)
	if err != nil {
		return err
	}
	if err = requireOrganizationRole(actor, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return err
	}
	inv, err := s.client.OrganizationInvitation.Query().Where(organizationinvitation.IDEQ(invitationID), organizationinvitation.OrganizationIDEQ(organizationID), organizationinvitation.StatusEQ(OrganizationInvitationPending)).Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return ErrOrganizationInvitationInvalid
	}
	if err != nil {
		return err
	}
	if actor.Role == OrganizationRoleAdmin && inv.Role != OrganizationRoleMember {
		return ErrOrganizationForbidden
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.OrganizationInvitation.UpdateOneID(invitationID).SetStatus(OrganizationInvitationRevoked).SetRevokedAt(time.Now()).Save(ctx); err != nil {
		return err
	}
	actorID := actorUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "invitation", Action: "invitation.revoked", TargetType: "invitation", TargetID: fmt.Sprintf("%d", invitationID), Changes: map[string]interface{}{"status": map[string]interface{}{"from": OrganizationInvitationPending, "to": OrganizationInvitationRevoked}}, Summary: "撤销企业邀请"}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *OrganizationService) AcceptInvitation(ctx context.Context, userID int64, rawToken string) (*Organization, error) {
	return s.acceptInvitation(ctx, userID, 0, rawToken)
}

func (s *OrganizationService) acceptInvitation(ctx context.Context, userID, invitationID int64, rawToken string) (*Organization, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, email, err := organizationInvitationRecipient(ctx, coreClientInTokenHubTx(tx), userID)
	if err != nil {
		return nil, err
	}
	q := tx.OrganizationInvitation.Query().Where(organizationinvitation.StatusEQ(OrganizationInvitationPending))
	if invitationID > 0 {
		q.Where(organizationinvitation.IDEQ(invitationID))
	} else {
		rawToken = strings.TrimSpace(rawToken)
		if rawToken == "" {
			return nil, ErrOrganizationInvitationInvalid
		}
		sum := sha256.Sum256([]byte(rawToken))
		hash := hex.EncodeToString(sum[:])
		q.Where(organizationinvitation.TokenHashEQ(hash))
	}
	if tx.Client().Driver().Dialect() != entdialect.SQLite {
		q = q.ForUpdate()
	}
	inv, err := q.Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationInvitationInvalid
	}
	if err != nil {
		return nil, err
	}
	if !inv.ExpiresAt.After(time.Now()) {
		_, _ = tx.OrganizationInvitation.UpdateOneID(inv.ID).SetStatus(OrganizationInvitationExpired).Save(ctx)
		_ = tx.Commit()
		return nil, ErrOrganizationInvitationInvalid
	}
	if !strings.EqualFold(email, strings.TrimSpace(inv.Email)) {
		return nil, ErrOrganizationInvitationEmail
	}
	orgQuery := tx.Organization.Query().Where(organization.IDEQ(inv.OrganizationID), organization.DeletedAtIsNil())
	if tx.Client().Driver().Dialect() != entdialect.SQLite {
		orgQuery = orgQuery.ForUpdate()
	}
	org, err := orgQuery.Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationInactive
	}
	if err != nil {
		return nil, err
	}
	if org.Status != OrganizationStatusActive {
		return nil, ErrOrganizationInactive
	}
	count, err := tx.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(org.ID), organizationmember.StatusEQ(OrganizationMemberActive)).Count(ctx)
	if err != nil {
		return nil, err
	}
	if count >= org.MaxMembers {
		return nil, ErrOrganizationSeatLimit
	}
	existing, queryErr := tx.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(org.ID), organizationmember.UserIDEQ(userID)).Only(ctx)
	if queryErr == nil {
		if existing.Status == OrganizationMemberActive {
			return nil, infraerrors.Conflict("ORGANIZATION_MEMBER_EXISTS", "user is already a member")
		}
		if _, err = tx.OrganizationMember.UpdateOneID(existing.ID).SetStatus(OrganizationMemberActive).SetRole(inv.Role).SetJoinedAt(time.Now()).ClearRemovedAt().Save(ctx); err != nil {
			return nil, err
		}
	} else if tokenhubent.IsNotFound(queryErr) {
		if _, err = tx.OrganizationMember.Create().SetOrganizationID(org.ID).SetUserID(userID).SetRole(inv.Role).SetStatus(OrganizationMemberActive).Save(ctx); err != nil {
			return nil, err
		}
	} else {
		return nil, queryErr
	}
	if _, err = tx.OrganizationInvitation.UpdateOneID(inv.ID).SetStatus(OrganizationInvitationAccepted).SetAcceptedBy(userID).SetAcceptedAt(time.Now()).Save(ctx); err != nil {
		return nil, err
	}
	actorID := userID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: org.ID, ActorUserID: &actorID, Category: "invitation", Action: "invitation.accepted", TargetType: "invitation", TargetID: fmt.Sprintf("%d", inv.ID), Changes: map[string]interface{}{"member_user_id": userID, "role": inv.Role}, Summary: "接受企业邀请"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return organizationFromEntity(org, inv.Role, count+1, false), nil
}

func (s *OrganizationService) RespondToInvitation(ctx context.Context, userID, invitationID int64, action string) (*OrganizationInvitationResponse, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if invitationID <= 0 || (action != "accept" && action != "decline") {
		return nil, infraerrors.BadRequest("INVALID_ORGANIZATION_INVITATION_ACTION", "action must be accept or decline")
	}
	if action == "accept" {
		organizationView, err := s.acceptInvitation(ctx, userID, invitationID, "")
		if err != nil {
			return nil, err
		}
		invitation, err := s.myInvitationByID(ctx, userID, invitationID)
		if err != nil {
			return nil, err
		}
		return &OrganizationInvitationResponse{Invitation: *invitation, Organization: organizationView}, nil
	}

	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, email, err := organizationInvitationRecipient(ctx, coreClientInTokenHubTx(tx), userID)
	if err != nil {
		return nil, err
	}
	invQuery := tx.OrganizationInvitation.Query().Where(organizationinvitation.IDEQ(invitationID), organizationinvitation.StatusEQ(OrganizationInvitationPending))
	if tx.Client().Driver().Dialect() != entdialect.SQLite {
		invQuery = invQuery.ForUpdate()
	}
	inv, err := invQuery.Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationInvitationInvalid
	}
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(email, strings.TrimSpace(inv.Email)) {
		return nil, ErrOrganizationInvitationEmail
	}
	if !inv.ExpiresAt.After(time.Now()) {
		_, _ = tx.OrganizationInvitation.UpdateOneID(inv.ID).SetStatus(OrganizationInvitationExpired).Save(ctx)
		_ = tx.Commit()
		return nil, ErrOrganizationInvitationInvalid
	}
	if _, err = tx.OrganizationInvitation.UpdateOneID(inv.ID).SetStatus(OrganizationInvitationDeclined).SetDeclinedAt(time.Now()).Save(ctx); err != nil {
		return nil, err
	}
	actorID := userID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: inv.OrganizationID, ActorUserID: &actorID, Category: "invitation", Action: "invitation.declined", TargetType: "invitation", TargetID: fmt.Sprintf("%d", inv.ID), Changes: map[string]interface{}{"status": map[string]interface{}{"from": OrganizationInvitationPending, "to": OrganizationInvitationDeclined}}, Summary: "拒绝企业邀请"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	invitation, err := s.myInvitationByID(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	return &OrganizationInvitationResponse{Invitation: *invitation}, nil
}

func (s *OrganizationService) myInvitationByID(ctx context.Context, userID, invitationID int64) (*OrganizationInvitation, error) {
	_, email, err := organizationInvitationRecipient(ctx, s.core, userID)
	if err != nil {
		return nil, err
	}
	inv, err := s.client.OrganizationInvitation.Query().Where(organizationinvitation.IDEQ(invitationID)).WithOrganization().Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationInvitationInvalid
	}
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(email, strings.TrimSpace(inv.Email)) {
		return nil, ErrOrganizationInvitationEmail
	}
	view := s.invitationView(ctx, inv, "")
	return &view, nil
}

func (s *OrganizationService) GetAvailableGroups(ctx context.Context, organizationID, userID int64) ([]*dbent.Group, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	if m.Edges.Organization.Status != OrganizationStatusActive {
		return nil, ErrOrganizationInactive
	}
	groups, err := s.core.Group.Query().Where(group.StatusEQ(coreservice.StatusActive), group.DeletedAtIsNil()).All(ctx)
	if err != nil {
		return nil, err
	}
	allowedRows, _ := s.client.OrganizationAllowedGroup.Query().Where(organizationallowedgroup.OrganizationIDEQ(organizationID)).All(ctx)
	allowed := map[int64]bool{}
	for _, row := range allowedRows {
		allowed[row.GroupID] = true
	}
	subs, _ := s.client.OrganizationSubscription.Query().Where(organizationsubscription.OrganizationIDEQ(organizationID), organizationsubscription.StatusEQ("active"), organizationsubscription.ExpiresAtGT(time.Now()), organizationsubscription.DeletedAtIsNil()).All(ctx)
	subscribed := map[int64]bool{}
	for _, sub := range subs {
		subscribed[sub.GroupID] = true
	}
	out := make([]*dbent.Group, 0, len(groups))
	for _, g := range groups {
		if g.SubscriptionType == coreservice.SubscriptionTypeSubscription {
			if subscribed[g.ID] {
				out = append(out, g)
			}
			continue
		}
		if !g.IsExclusive || allowed[g.ID] {
			out = append(out, g)
		}
	}
	return out, nil
}

func (s *OrganizationService) canBindGroup(ctx context.Context, organizationID, userID, groupID int64) (*dbent.Group, error) {
	groups, err := s.GetAvailableGroups(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		if g.ID == groupID {
			return g, nil
		}
	}
	return nil, coreservice.ErrGroupNotAllowed
}

type CreateOrganizationAPIKeyInput struct {
	Name          string
	OwnerID       *int64
	GroupID       *int64
	Quota         float64
	ExpiresInDays *int
	IPWhitelist   []string
	IPBlacklist   []string
	RateLimit5h   float64
	RateLimit1d   float64
	RateLimit7d   float64
}

func (s *OrganizationService) CreateAPIKey(ctx context.Context, organizationID, userID int64, in CreateOrganizationAPIKeyInput) (*dbent.APIKey, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	if m.Edges.Organization.Status != OrganizationStatusActive {
		return nil, ErrOrganizationInactive
	}
	targetUserID := userID
	if in.OwnerID != nil {
		if err = requireOrganizationRole(m, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
			return nil, err
		}
		target, targetErr := s.membership(ctx, organizationID, *in.OwnerID)
		if targetErr != nil {
			return nil, targetErr
		}
		targetUserID = target.UserID
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, infraerrors.BadRequest("INVALID_API_KEY_NAME", "api key name is required and must not exceed 100 characters")
	}
	if in.Quota < 0 || in.RateLimit5h < 0 || in.RateLimit1d < 0 || in.RateLimit7d < 0 {
		return nil, infraerrors.BadRequest("INVALID_API_KEY_LIMIT", "api key limits cannot be negative")
	}
	if in.GroupID != nil {
		if _, err = s.canBindGroup(ctx, organizationID, targetUserID, *in.GroupID); err != nil {
			return nil, err
		}
	}
	key, err := s.apiKeyService.GenerateKey()
	if err != nil {
		return nil, err
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	b := coreClientInTokenHubTx(tx).APIKey.Create().SetUserID(targetUserID).SetKey(key).SetName(html.EscapeString(name)).SetStatus(coreservice.StatusAPIKeyActive).
		SetQuota(in.Quota).SetIPWhitelist(in.IPWhitelist).SetIPBlacklist(in.IPBlacklist).SetRateLimit5h(in.RateLimit5h).SetRateLimit1d(in.RateLimit1d).SetRateLimit7d(in.RateLimit7d)
	if in.GroupID != nil {
		b.SetGroupID(*in.GroupID)
	}
	if in.ExpiresInDays != nil && *in.ExpiresInDays > 0 {
		b.SetExpiresAt(time.Now().AddDate(0, 0, *in.ExpiresInDays))
	}
	created, err := b.Save(ctx)
	if err != nil {
		return nil, err
	}
	if err = persistAPIKeyOrganization(ctx, tx.Client(), created.ID, organizationID); err != nil {
		return nil, err
	}
	actorID := userID
	changes := map[string]interface{}{"name": created.Name, "owner_user_id": targetUserID, "quota": in.Quota, "rate_limit_5h": in.RateLimit5h, "rate_limit_1d": in.RateLimit1d, "rate_limit_7d": in.RateLimit7d}
	if in.GroupID != nil {
		changes["group_id"] = *in.GroupID
	}
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "api_key", Action: "api_key.created", TargetType: "api_key", TargetID: fmt.Sprintf("%d", created.ID), Changes: changes, Summary: "创建企业密钥"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByKey(ctx, created.Key)
	}
	return created, nil
}

func (s *OrganizationService) ListAPIKeys(ctx context.Context, organizationID, userID int64, params OrganizationAPIKeyListParams) ([]*dbent.APIKey, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.core.APIKey.Query().Where(organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil()).WithUser().WithGroup()
	if m.Role == OrganizationRoleMember {
		q.Where(apikey.UserIDEQ(userID))
	} else if params.OwnerID != nil {
		q.Where(apikey.UserIDEQ(*params.OwnerID))
	}
	if search := strings.TrimSpace(params.Search); search != "" {
		q.Where(apikey.Or(apikey.NameContainsFold(search), apikey.KeyContainsFold(search), apikey.HasUserWith(user.Or(user.UsernameContainsFold(search), user.EmailContainsFold(search)))))
	}
	if params.Status != "" {
		q.Where(apikey.StatusEQ(params.Status))
	}
	if params.GroupID != nil {
		q.Where(apikey.GroupIDEQ(*params.GroupID))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	desc := organizationDescending(params.SortOrder)
	var order apikey.OrderOption
	switch params.SortBy {
	case "name":
		if desc {
			order = apikey.ByName(sql.OrderDesc())
		} else {
			order = apikey.ByName()
		}
	case "status":
		if desc {
			order = apikey.ByStatus(sql.OrderDesc())
		} else {
			order = apikey.ByStatus()
		}
	case "owner":
		if desc {
			order = apikey.ByUserField(user.FieldUsername, sql.OrderDesc())
		} else {
			order = apikey.ByUserField(user.FieldUsername)
		}
	default:
		if desc {
			order = apikey.ByCreatedAt(sql.OrderDesc())
		} else {
			order = apikey.ByCreatedAt()
		}
	}
	rows, err := q.Order(order).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	return rows, int64(total), err
}

type UpdateOrganizationAPIKeyInput struct {
	Name        *string
	GroupID     *int64
	ClearGroup  bool
	Status      *string
	Quota       *float64
	ResetQuota  bool
	ExpiresAt   *time.Time
	ClearExpiry bool
}

func (s *OrganizationService) organizationAPIKeyAccess(ctx context.Context, organizationID, actorUserID, keyID int64, adminRequired bool) (*tokenhubent.OrganizationMember, *dbent.APIKey, error) {
	m, err := s.membership(ctx, organizationID, actorUserID)
	if err != nil {
		return nil, nil, err
	}
	key, err := s.core.APIKey.Query().Where(apikey.IDEQ(keyID), organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil()).Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, nil, coreservice.ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	isAdmin := m.Role == OrganizationRoleOwner || m.Role == OrganizationRoleAdmin
	if adminRequired && !isAdmin {
		return nil, nil, ErrOrganizationForbidden
	}
	if !isAdmin && key.UserID != actorUserID {
		return nil, nil, ErrOrganizationForbidden
	}
	return m, key, nil
}

func (s *OrganizationService) UpdateAPIKey(ctx context.Context, organizationID, actorUserID, keyID int64, in UpdateOrganizationAPIKeyInput) (*dbent.APIKey, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	_, key, err := s.organizationAPIKeyAccess(ctx, organizationID, actorUserID, keyID, false)
	if err != nil {
		return nil, err
	}
	changes := map[string]interface{}{}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	u := coreClientInTokenHubTx(tx).APIKey.UpdateOneID(keyID)
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len([]rune(n)) > 100 {
			return nil, infraerrors.BadRequest("INVALID_API_KEY_NAME", "invalid api key name")
		}
		changes["name"] = map[string]interface{}{"from": key.Name, "to": html.EscapeString(n)}
		u.SetName(html.EscapeString(n))
	}
	if in.GroupID != nil {
		if _, err = s.canBindGroup(ctx, organizationID, key.UserID, *in.GroupID); err != nil {
			return nil, err
		}
		changes["group_id"] = map[string]interface{}{"from": key.GroupID, "to": *in.GroupID}
		u.SetGroupID(*in.GroupID)
	} else if in.ClearGroup {
		changes["group_id"] = map[string]interface{}{"from": key.GroupID, "to": nil}
		u.ClearGroupID()
	}
	if in.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*in.Status))
		if status != coreservice.StatusAPIKeyActive && status != coreservice.StatusAPIKeyDisabled {
			return nil, infraerrors.BadRequest("INVALID_API_KEY_STATUS", "status must be active or disabled")
		}
		changes["status"] = map[string]interface{}{"from": key.Status, "to": status}
		u.SetStatus(status)
	}
	if in.Quota != nil {
		if *in.Quota < 0 {
			return nil, infraerrors.BadRequest("INVALID_API_KEY_LIMIT", "quota cannot be negative")
		}
		changes["quota"] = map[string]interface{}{"from": key.Quota, "to": *in.Quota}
		u.SetQuota(*in.Quota)
	}
	if in.ResetQuota {
		changes["quota_used"] = map[string]interface{}{"from": key.QuotaUsed, "to": 0}
		u.SetQuotaUsed(0)
	}
	if in.ExpiresAt != nil {
		changes["expires_at"] = map[string]interface{}{"from": key.ExpiresAt, "to": *in.ExpiresAt}
		u.SetExpiresAt(*in.ExpiresAt)
	} else if in.ClearExpiry {
		changes["expires_at"] = map[string]interface{}{"from": key.ExpiresAt, "to": nil}
		u.ClearExpiresAt()
	}
	updated, err := u.Save(ctx)
	if err != nil {
		return nil, err
	}
	actorID := actorUserID
	action := "api_key.updated"
	if in.ResetQuota && len(changes) == 1 {
		action = "api_key.quota_reset"
	}
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "api_key", Action: action, TargetType: "api_key", TargetID: fmt.Sprintf("%d", keyID), Changes: changes, Summary: "更新企业密钥"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByKey(ctx, key.Key)
	}
	return updated, nil
}

func (s *OrganizationService) DeleteAPIKey(ctx context.Context, organizationID, actorUserID, keyID int64) error {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	_, key, err := s.organizationAPIKeyAccess(ctx, organizationID, actorUserID, keyID, false)
	if err != nil {
		return err
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = coreClientInTokenHubTx(tx).APIKey.DeleteOneID(keyID).Exec(ctx); err != nil {
		return err
	}
	actorID := actorUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "api_key", Action: "api_key.deleted", TargetType: "api_key", TargetID: fmt.Sprintf("%d", keyID), Changes: map[string]interface{}{"name": key.Name, "owner_user_id": key.UserID, "status": key.Status}, Summary: "删除企业密钥"}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByKey(ctx, key.Key)
	}
	return nil
}

func (s *OrganizationService) TransferAPIKey(ctx context.Context, organizationID, actorUserID, keyID, targetUserID int64) (*dbent.APIKey, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	_, key, err := s.organizationAPIKeyAccess(ctx, organizationID, actorUserID, keyID, true)
	if err != nil {
		return nil, err
	}
	target, err := s.membership(ctx, organizationID, targetUserID)
	if err != nil {
		return nil, err
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	updated, err := coreClientInTokenHubTx(tx).APIKey.UpdateOneID(keyID).SetUserID(target.UserID).SetStatus(coreservice.StatusAPIKeyDisabled).Save(ctx)
	if err != nil {
		return nil, err
	}
	actorID := actorUserID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "api_key", Action: "api_key.transferred", TargetType: "api_key", TargetID: fmt.Sprintf("%d", keyID), Changes: map[string]interface{}{"owner_user_id": map[string]interface{}{"from": key.UserID, "to": target.UserID}, "status": map[string]interface{}{"from": key.Status, "to": coreservice.StatusAPIKeyDisabled}}, Summary: "转移企业密钥"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByKey(ctx, key.Key)
	}
	return updated, nil
}

func (s *OrganizationService) Usage(ctx context.Context, organizationID, userID int64, params OrganizationUsageListParams) ([]*dbent.UsageLog, *OrganizationUsageSummary, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, nil, 0, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.core.UsageLog.Query().Where(organizationUsagePredicate(organizationID), usagelog.CreatedAtGTE(params.Start), usagelog.CreatedAtLT(params.End))
	var summaryUserID *int64
	if m.Role == OrganizationRoleMember {
		q.Where(usagelog.UserIDEQ(userID))
		summaryUserID = &userID
	} else if params.UserID != nil {
		q.Where(usagelog.UserIDEQ(*params.UserID))
		summaryUserID = params.UserID
	}
	if search := strings.TrimSpace(params.Search); search != "" {
		q.Where(usagelog.Or(usagelog.RequestIDContainsFold(search), usagelog.ModelContainsFold(search), usagelog.HasAPIKeyWith(apikey.NameContainsFold(search))))
	}
	if params.Model != "" {
		q.Where(usagelog.ModelEQ(params.Model))
	}
	if params.APIKeyID != nil {
		q.Where(usagelog.APIKeyIDEQ(*params.APIKeyID))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, nil, 0, err
	}
	summary := &OrganizationUsageSummary{OrganizationID: organizationID, UserID: summaryUserID, MonthStart: params.Start, RequestCount: total}
	if total > 0 {
		var sums []struct {
			Total float64 `json:"total"`
		}
		if err = q.Clone().Aggregate(dbent.As(dbent.Sum(usagelog.FieldActualCost), "total")).Scan(ctx, &sums); err != nil {
			return nil, nil, 0, err
		}
		if len(sums) > 0 {
			summary.TotalCostUSD = sums[0].Total
		}
	}
	desc := organizationDescending(params.SortOrder)
	var order usagelog.OrderOption
	switch params.SortBy {
	case "model":
		if desc {
			order = usagelog.ByModel(sql.OrderDesc())
		} else {
			order = usagelog.ByModel()
		}
	case "actual_cost":
		if desc {
			order = usagelog.ByActualCost(sql.OrderDesc())
		} else {
			order = usagelog.ByActualCost()
		}
	case "duration_ms":
		if desc {
			order = usagelog.ByDurationMs(sql.OrderDesc())
		} else {
			order = usagelog.ByDurationMs()
		}
	default:
		if desc {
			order = usagelog.ByCreatedAt(sql.OrderDesc())
		} else {
			order = usagelog.ByCreatedAt()
		}
	}
	rows, err := q.WithAPIKey().Order(order).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, nil, 0, err
	}
	return rows, summary, int64(total), nil
}

func (s *OrganizationService) BillingOverview(ctx context.Context, organizationID, userID int64) (*OrganizationBillingOverview, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	if err = requireOrganizationRole(m, OrganizationRoleOwner, OrganizationRoleAdmin); err != nil {
		return nil, err
	}
	org := m.Edges.Organization
	subs, err := s.client.OrganizationSubscription.Query().Where(organizationsubscription.OrganizationIDEQ(organizationID), organizationsubscription.DeletedAtIsNil()).All(ctx)
	if err != nil {
		return nil, err
	}
	subscriptionViews := make([]OrganizationSubscriptionView, 0, len(subs))
	for _, sub := range subs {
		now := timezone.Now()
		dailyStart := timezone.StartOfDay(now)
		weeklyStart := timezone.StartOfWeek(now)
		monthlyStart := timezone.StartOfMonth(now)
		if sub.DailyWindowStart != nil {
			dailyStart = *sub.DailyWindowStart
		}
		if sub.WeeklyWindowStart != nil {
			weeklyStart = *sub.WeeklyWindowStart
		}
		if sub.MonthlyWindowStart != nil {
			monthlyStart = *sub.MonthlyWindowStart
		}
		dailyReset := dailyStart.AddDate(0, 0, 1)
		weeklyReset := weeklyStart.AddDate(0, 0, 7)
		monthlyReset := monthlyStart.AddDate(0, 1, 0)
		view := OrganizationSubscriptionView{
			ID: sub.ID, GroupID: sub.GroupID, Status: sub.Status, StartsAt: sub.StartsAt, ExpiresAt: sub.ExpiresAt,
			DailyUsageUSD: sub.DailyUsageUsd, WeeklyUsageUSD: sub.WeeklyUsageUsd, MonthlyUsageUSD: sub.MonthlyUsageUsd,
			DaysUntilExpiry: int(math.Ceil(sub.ExpiresAt.Sub(now).Hours() / 24)),
		}
		coreGroup, _ := s.core.Group.Get(ctx, sub.GroupID)
		if coreGroup != nil {
			view.GroupName = coreGroup.Name
			view.DailyProgress = organizationLimitProgress("group", coreGroup.DailyLimitUsd, sub.DailyUsageUsd, dailyStart, &dailyReset)
			view.WeeklyProgress = organizationLimitProgress("group", coreGroup.WeeklyLimitUsd, sub.WeeklyUsageUsd, weeklyStart, &weeklyReset)
			view.MonthlyProgress = organizationLimitProgress("group", coreGroup.MonthlyLimitUsd, sub.MonthlyUsageUsd, monthlyStart, &monthlyReset)
		}
		subscriptionViews = append(subscriptionViews, view)
	}
	transactionViews := make([]OrganizationBalanceTransaction, 0)
	if m.Role == OrganizationRoleOwner {
		txs, queryErr := s.client.OrganizationBalanceTransaction.Query().Where(organizationbalancetransaction.OrganizationIDEQ(organizationID)).Order(tokenhubent.Desc(organizationbalancetransaction.FieldCreatedAt)).Limit(100).All(ctx)
		if queryErr != nil {
			return nil, queryErr
		}
		transactionViews = make([]OrganizationBalanceTransaction, 0, len(txs))
		for _, row := range txs {
			transactionViews = append(transactionViews, OrganizationBalanceTransaction{
				ID: row.ID, ActorUserID: row.ActorUserID, Type: row.Type, ReferenceType: row.ReferenceType,
				ReferenceID: row.ReferenceID, Amount: row.Amount, BalanceAfter: row.BalanceAfter, Notes: row.Notes, CreatedAt: row.CreatedAt,
			})
		}
	}
	analytics, err := s.organizationFinancialAnalytics(ctx, organizationID, org.Balance)
	if err != nil {
		return nil, err
	}
	return &OrganizationBillingOverview{OrganizationID: organizationID, Balance: org.Balance, FrozenBalance: org.FrozenBalance, Subscriptions: subscriptionViews, Transactions: transactionViews, Analytics: analytics}, nil
}

func (s *OrganizationService) organizationUsageCost(ctx context.Context, organizationID int64, start, end time.Time) (float64, error) {
	query := s.core.UsageLog.Query().Where(organizationUsagePredicate(organizationID), usagelog.CreatedAtGTE(start), usagelog.CreatedAtLT(end))
	exists, err := query.Clone().Exist(ctx)
	if err != nil || !exists {
		return 0, err
	}
	var rows []struct {
		Total float64 `json:"total"`
	}
	if err = query.Aggregate(dbent.As(dbent.Sum(usagelog.FieldActualCost), "total")).Scan(ctx, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Total, nil
}

func (s *OrganizationService) organizationFinancialAnalytics(ctx context.Context, organizationID int64, balance float64) (OrganizationFinancialAnalytics, error) {
	now := timezone.Now()
	todayStart := timezone.StartOfDay(now)
	monthStart := timezone.StartOfMonth(now)
	previousMonthStart := monthStart.AddDate(0, -1, 0)
	previousComparableEnd := previousMonthStart.Add(now.Sub(monthStart))
	if nextMonth := monthStart; previousComparableEnd.After(nextMonth) {
		previousComparableEnd = nextMonth
	}
	lastSevenCompleteStart := todayStart.AddDate(0, 0, -7)
	values := make([]float64, 4)
	ranges := [][2]time.Time{{todayStart, now}, {monthStart, now}, {previousMonthStart, previousComparableEnd}, {lastSevenCompleteStart, todayStart}}
	for i, item := range ranges {
		value, err := s.organizationUsageCost(ctx, organizationID, item[0], item[1])
		if err != nil {
			return OrganizationFinancialAnalytics{}, err
		}
		values[i] = value
	}
	average := values[3] / 7
	result := OrganizationFinancialAnalytics{
		TodaySpendUSD: values[0], MonthSpendUSD: values[1], PreviousComparableUSD: values[2], AverageDailySpend7DUSD: average,
	}
	if average > 0 {
		remainingDays := math.Max(timezone.StartOfMonth(monthStart.AddDate(0, 1, 0)).Sub(todayStart).Hours()/24-1, 0)
		result.ProjectedMonthEndUSD = values[1] + average*remainingDays
		days := math.Max(balance, 0) / average
		result.BalanceAvailableDays = &days
	} else {
		result.ProjectedMonthEndUSD = values[1]
	}
	return result, nil
}

func (s *OrganizationService) ListBalanceTransactions(ctx context.Context, organizationID, userID int64, params OrganizationTransactionListParams) ([]OrganizationBalanceTransaction, int64, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, 0, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, 0, err
	}
	if err = requireOrganizationRole(m, OrganizationRoleOwner); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeOrganizationPage(params.Page, params.PageSize)
	q := s.client.OrganizationBalanceTransaction.Query().Where(organizationbalancetransaction.OrganizationIDEQ(organizationID))
	if params.Type != "" {
		q.Where(organizationbalancetransaction.TypeEQ(params.Type))
	}
	if params.Start != nil {
		q.Where(organizationbalancetransaction.CreatedAtGTE(*params.Start))
	}
	if params.End != nil {
		q.Where(organizationbalancetransaction.CreatedAtLT(*params.End))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	desc := organizationDescending(params.SortOrder)
	var order organizationbalancetransaction.OrderOption
	switch params.SortBy {
	case "amount":
		if desc {
			order = organizationbalancetransaction.ByAmount(sql.OrderDesc())
		} else {
			order = organizationbalancetransaction.ByAmount()
		}
	case "type":
		if desc {
			order = organizationbalancetransaction.ByType(sql.OrderDesc())
		} else {
			order = organizationbalancetransaction.ByType()
		}
	default:
		if desc {
			order = organizationbalancetransaction.ByCreatedAt(sql.OrderDesc())
		} else {
			order = organizationbalancetransaction.ByCreatedAt()
		}
	}
	rows, err := q.Order(order).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationBalanceTransaction, 0, len(rows))
	for _, row := range rows {
		out = append(out, OrganizationBalanceTransaction{ID: row.ID, ActorUserID: row.ActorUserID, Type: row.Type, ReferenceType: row.ReferenceType, ReferenceID: row.ReferenceID, Amount: row.Amount, BalanceAfter: row.BalanceAfter, Notes: row.Notes, CreatedAt: row.CreatedAt})
	}
	return out, int64(total), nil
}

func (s *OrganizationService) Redeem(ctx context.Context, organizationID, userID int64, code string) (*OrganizationBillingOverview, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	if err = requireOrganizationRole(m, OrganizationRoleOwner); err != nil {
		return nil, err
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil, coreservice.ErrRedeemCodeNotFound
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rc, err := coreClientInTokenHubTx(tx).RedeemCode.Query().Where(redeemcode.CodeEQ(code)).ForUpdate().Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, coreservice.ErrRedeemCodeNotFound
	}
	if err != nil {
		return nil, err
	}
	if rc.Status != coreservice.StatusUnused {
		return nil, coreservice.ErrRedeemCodeUsed
	}
	if rc.ExpiresAt != nil && !rc.ExpiresAt.After(time.Now()) {
		return nil, coreservice.ErrRedeemCodeExpired
	}
	now := time.Now()
	switch rc.Type {
	case coreservice.RedeemTypeBalance:
		org, updateErr := tx.Organization.UpdateOneID(organizationID).AddBalance(rc.Value).Save(ctx)
		if updateErr != nil {
			return nil, updateErr
		}
		if _, updateErr = tx.OrganizationBalanceTransaction.Create().SetOrganizationID(organizationID).SetActorUserID(userID).SetType("redeem").SetReferenceType("redeem_code").SetReferenceID(fmt.Sprintf("%d", rc.ID)).SetAmount(rc.Value).SetBalanceAfter(org.Balance).Save(ctx); updateErr != nil {
			return nil, updateErr
		}
	case coreservice.RedeemTypeSubscription:
		if rc.GroupID == nil || rc.ValidityDays <= 0 {
			return nil, infraerrors.BadRequest("INVALID_REDEEM_CODE", "subscription redeem code is missing group or validity")
		}
		existing, lookupErr := tx.OrganizationSubscription.Query().Where(organizationsubscription.OrganizationIDEQ(organizationID), organizationsubscription.GroupIDEQ(*rc.GroupID), organizationsubscription.DeletedAtIsNil()).Only(ctx)
		if lookupErr == nil {
			base := existing.ExpiresAt
			if base.Before(now) {
				base = now
			}
			if _, err = tx.OrganizationSubscription.UpdateOneID(existing.ID).SetStatus(coreservice.SubscriptionStatusActive).SetExpiresAt(base.AddDate(0, 0, rc.ValidityDays)).Save(ctx); err != nil {
				return nil, err
			}
		} else if tokenhubent.IsNotFound(lookupErr) {
			if _, err = tx.OrganizationSubscription.Create().SetOrganizationID(organizationID).SetGroupID(*rc.GroupID).SetStartsAt(now).SetExpiresAt(now.AddDate(0, 0, rc.ValidityDays)).SetStatus(coreservice.SubscriptionStatusActive).SetAssignedBy(userID).Save(ctx); err != nil {
				return nil, err
			}
		} else {
			return nil, lookupErr
		}
	default:
		return nil, infraerrors.BadRequest("INVALID_REDEEM_CODE", "redeem code type is not supported for organizations")
	}
	if _, err = coreClientInTokenHubTx(tx).RedeemCode.UpdateOneID(rc.ID).SetStatus(coreservice.StatusUsed).SetUsedBy(userID).SetUsedAt(now).Save(ctx); err != nil {
		return nil, err
	}
	if _, err = tx.Client().ExecContext(ctx, `UPDATE redeem_codes SET organization_id = $1 WHERE id = $2`, organizationID, rc.ID); err != nil {
		return nil, err
	}
	if _, err = tx.Client().ExecContext(ctx, `
		INSERT INTO tokenhub_redeem_targets
			(redeem_code_id, subject_namespace, subject_id, created_at, updated_at)
		VALUES ($1, 'organization', $2, NOW(), NOW())
		ON CONFLICT (redeem_code_id) DO UPDATE SET
			subject_namespace = EXCLUDED.subject_namespace,
			subject_id = EXCLUDED.subject_id,
			updated_at = NOW()
	`, rc.ID, organizationID); err != nil {
		return nil, err
	}
	actorID := userID
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: &actorID, Category: "billing", Action: "billing.redeemed", TargetType: "redeem_code", TargetID: fmt.Sprintf("%d", rc.ID), Changes: map[string]interface{}{"type": rc.Type, "value": rc.Value, "group_id": rc.GroupID, "validity_days": rc.ValidityDays}, Summary: "企业兑换到账"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	return s.BillingOverview(ctx, organizationID, userID)
}

type AdminUpdateOrganizationInput struct {
	Name            *string
	Status          *string
	MaxMembers      *int
	AllowedGroupIDs *[]int64
	ActorUserID     *int64
}

type AdminOrganization struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Status        string    `json:"status"`
	Balance       float64   `json:"balance"`
	FrozenBalance float64   `json:"frozen_balance"`
	MemberCount   int       `json:"member_count"`
	MaxMembers    int       `json:"max_members"`
	CreatedBy     int64     `json:"created_by"`
	OwnerEmail    string    `json:"owner_email"`
	CreatedAt     time.Time `json:"created_at"`
}

func adminOrganizationFromEntity(org *tokenhubent.Organization) AdminOrganization {
	item := AdminOrganization{
		ID: org.ID, Name: org.Name, Status: org.Status, Balance: org.Balance,
		FrozenBalance: org.FrozenBalance, MemberCount: len(org.Edges.Members),
		MaxMembers: org.MaxMembers, CreatedBy: org.CreatedBy, CreatedAt: org.CreatedAt,
	}
	return item
}

func (s *OrganizationService) AdminList(ctx context.Context) ([]AdminOrganization, error) {
	rows, err := s.client.Organization.Query().
		WithMembers(func(q *tokenhubent.OrganizationMemberQuery) {
			q.Where(organizationmember.StatusEQ(OrganizationMemberActive))
		}).
		Order(tokenhubent.Desc(organization.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]AdminOrganization, 0, len(rows))
	for _, row := range rows {
		item := adminOrganizationFromEntity(row)
		creator, _ := s.core.User.Get(ctx, row.CreatedBy)
		if creator != nil {
			item.OwnerEmail = creator.Email
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *OrganizationService) AdminRecharge(ctx context.Context, organizationID, actorUserID int64, amount float64, notes string) (*tokenhubent.Organization, error) {
	return s.adminAdjustBalance(ctx, organizationID, actorUserID, amount, notes, false)
}

func (s *OrganizationService) AdminRefund(ctx context.Context, organizationID, actorUserID int64, amount float64, notes string) (*tokenhubent.Organization, error) {
	return s.adminAdjustBalance(ctx, organizationID, actorUserID, amount, notes, true)
}

func (s *OrganizationService) adminAdjustBalance(ctx context.Context, organizationID, actorUserID int64, amount float64, notes string, subtract bool) (*tokenhubent.Organization, error) {
	if amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return nil, infraerrors.BadRequest("INVALID_BALANCE_AMOUNT", "balance amount must be a positive finite number")
	}

	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	org, err := tx.Organization.Query().Where(
		organization.IDEQ(organizationID),
		organization.DeletedAtIsNil(),
	).Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, ErrOrganizationNotFound
	}
	if err != nil {
		return nil, err
	}
	delta := amount
	transactionType := "admin_recharge"
	if subtract {
		if org.Balance < amount {
			return nil, infraerrors.Conflict("INSUFFICIENT_ORGANIZATION_BALANCE", "organization balance is insufficient")
		}
		delta = -amount
		transactionType = "admin_refund"
	}
	org, err = tx.Organization.UpdateOne(org).AddBalance(delta).Save(ctx)
	if err != nil {
		return nil, err
	}
	create := tx.OrganizationBalanceTransaction.Create().
		SetOrganizationID(organizationID).
		SetType(transactionType).
		SetAmount(delta).
		SetBalanceAfter(org.Balance).
		SetNotes(strings.TrimSpace(notes))
	if actorUserID > 0 {
		create.SetActorUserID(actorUserID)
	}
	if _, err = create.Save(ctx); err != nil {
		return nil, err
	}
	var actorID *int64
	if actorUserID > 0 {
		value := actorUserID
		actorID = &value
	}
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: actorID, ActorType: "platform_admin", Category: "billing", Action: "billing." + strings.TrimPrefix(transactionType, "admin_"), TargetType: "organization", TargetID: fmt.Sprintf("%d", organizationID), Changes: map[string]interface{}{"amount": delta, "balance_after": org.Balance, "notes": strings.TrimSpace(notes)}, Summary: "平台管理员调整企业余额"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	return org, nil
}

func (s *OrganizationService) AdminListBalanceTransactions(ctx context.Context, organizationID int64, page, pageSize int) ([]OrganizationBalanceTransaction, int64, error) {
	if _, err := s.client.Organization.Query().Where(organization.IDEQ(organizationID), organization.DeletedAtIsNil()).Only(ctx); err != nil {
		if tokenhubent.IsNotFound(err) {
			return nil, 0, ErrOrganizationNotFound
		}
		return nil, 0, err
	}
	page, pageSize = normalizeOrganizationPage(page, pageSize)
	q := s.client.OrganizationBalanceTransaction.Query().Where(organizationbalancetransaction.OrganizationIDEQ(organizationID))
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Order(dbent.Desc(organizationbalancetransaction.FieldCreatedAt)).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OrganizationBalanceTransaction, 0, len(rows))
	for _, row := range rows {
		out = append(out, OrganizationBalanceTransaction{ID: row.ID, ActorUserID: row.ActorUserID, Type: row.Type, ReferenceType: row.ReferenceType, ReferenceID: row.ReferenceID, Amount: row.Amount, BalanceAfter: row.BalanceAfter, Notes: row.Notes, CreatedAt: row.CreatedAt})
	}
	return out, int64(total), nil
}

type AdminOrganizationPlatformQuotaInput struct {
	Platform        string   `json:"platform"`
	DailyLimitUSD   *float64 `json:"daily_limit_usd"`
	WeeklyLimitUSD  *float64 `json:"weekly_limit_usd"`
	MonthlyLimitUSD *float64 `json:"monthly_limit_usd"`
}

type AdminOrganizationPlatformQuota struct {
	AdminOrganizationPlatformQuotaInput
	DailyUsageUSD      float64    `json:"daily_usage_usd"`
	WeeklyUsageUSD     float64    `json:"weekly_usage_usd"`
	MonthlyUsageUSD    float64    `json:"monthly_usage_usd"`
	DailyWindowStart   *time.Time `json:"daily_window_start,omitempty"`
	WeeklyWindowStart  *time.Time `json:"weekly_window_start,omitempty"`
	MonthlyWindowStart *time.Time `json:"monthly_window_start,omitempty"`
}

func validateOrganizationPlatformQuotaInput(input AdminOrganizationPlatformQuotaInput) error {
	if !coreservice.IsAllowedQuotaPlatform(input.Platform) {
		return infraerrors.BadRequest("INVALID_PLATFORM", "platform is not supported")
	}
	for _, limit := range []*float64{input.DailyLimitUSD, input.WeeklyLimitUSD, input.MonthlyLimitUSD} {
		if limit != nil && (*limit < 0 || math.IsNaN(*limit) || math.IsInf(*limit, 0)) {
			return infraerrors.BadRequest("INVALID_PLATFORM_QUOTA", "platform quota limit must be a finite non-negative number")
		}
	}
	return nil
}

func (s *OrganizationService) AdminListPlatformQuotas(ctx context.Context, organizationID int64) ([]AdminOrganizationPlatformQuota, error) {
	if _, err := s.client.Organization.Query().Where(organization.IDEQ(organizationID), organization.DeletedAtIsNil()).Only(ctx); err != nil {
		if tokenhubent.IsNotFound(err) {
			return nil, ErrOrganizationNotFound
		}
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
	out := make([]AdminOrganizationPlatformQuota, 0, len(coreservice.AllowedQuotaPlatforms))
	for _, platform := range coreservice.AllowedQuotaPlatforms {
		view := AdminOrganizationPlatformQuota{AdminOrganizationPlatformQuotaInput: AdminOrganizationPlatformQuotaInput{Platform: platform}}
		if row := byPlatform[platform]; row != nil {
			view.DailyLimitUSD, view.WeeklyLimitUSD, view.MonthlyLimitUSD = row.DailyLimitUsd, row.WeeklyLimitUsd, row.MonthlyLimitUsd
			view.DailyUsageUSD, view.WeeklyUsageUSD, view.MonthlyUsageUSD = row.DailyUsageUsd, row.WeeklyUsageUsd, row.MonthlyUsageUsd
			view.DailyWindowStart, view.WeeklyWindowStart, view.MonthlyWindowStart = row.DailyWindowStart, row.WeeklyWindowStart, row.MonthlyWindowStart
			if row.DailyWindowStart == nil || row.DailyWindowStart.Before(timezone.StartOfDay(now)) {
				view.DailyUsageUSD = 0
			}
			if row.WeeklyWindowStart == nil || row.WeeklyWindowStart.Before(timezone.StartOfWeek(now)) {
				view.WeeklyUsageUSD = 0
			}
			if row.MonthlyWindowStart == nil || row.MonthlyWindowStart.Before(timezone.StartOfMonth(now)) {
				view.MonthlyUsageUSD = 0
			}
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *OrganizationService) AdminUpdatePlatformQuotas(ctx context.Context, organizationID int64, inputs []AdminOrganizationPlatformQuotaInput) ([]AdminOrganizationPlatformQuota, error) {
	if _, err := s.client.Organization.Query().Where(organization.IDEQ(organizationID), organization.DeletedAtIsNil()).Only(ctx); err != nil {
		if tokenhubent.IsNotFound(err) {
			return nil, ErrOrganizationNotFound
		}
		return nil, err
	}
	seen := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		if err := validateOrganizationPlatformQuotaInput(input); err != nil {
			return nil, err
		}
		if _, exists := seen[input.Platform]; exists {
			return nil, infraerrors.BadRequest("DUPLICATE_PLATFORM", "platform quota contains duplicates")
		}
		seen[input.Platform] = struct{}{}
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := timezone.Now()
	for _, input := range inputs {
		row, queryErr := tx.OrganizationPlatformQuota.Query().Where(
			organizationplatformquota.OrganizationIDEQ(organizationID),
			organizationplatformquota.PlatformEQ(input.Platform),
			organizationplatformquota.DeletedAtIsNil(),
		).Only(ctx)
		if queryErr != nil && !tokenhubent.IsNotFound(queryErr) {
			return nil, queryErr
		}
		if tokenhubent.IsNotFound(queryErr) {
			_, err = tx.OrganizationPlatformQuota.Create().
				SetOrganizationID(organizationID).
				SetPlatform(input.Platform).
				SetNillableDailyLimitUsd(input.DailyLimitUSD).
				SetNillableWeeklyLimitUsd(input.WeeklyLimitUSD).
				SetNillableMonthlyLimitUsd(input.MonthlyLimitUSD).
				SetDailyWindowStart(timezone.StartOfDay(now)).
				SetWeeklyWindowStart(timezone.StartOfWeek(now)).
				SetMonthlyWindowStart(timezone.StartOfMonth(now)).
				Save(ctx)
		} else {
			update := tx.OrganizationPlatformQuota.UpdateOne(row)
			if input.DailyLimitUSD == nil {
				update.ClearDailyLimitUsd()
			} else {
				update.SetDailyLimitUsd(*input.DailyLimitUSD)
			}
			if input.WeeklyLimitUSD == nil {
				update.ClearWeeklyLimitUsd()
			} else {
				update.SetWeeklyLimitUsd(*input.WeeklyLimitUSD)
			}
			if input.MonthlyLimitUSD == nil {
				update.ClearMonthlyLimitUsd()
			} else {
				update.SetMonthlyLimitUsd(*input.MonthlyLimitUSD)
			}
			_, err = update.Save(ctx)
		}
		if err != nil {
			return nil, err
		}
	}
	auditChanges := make(map[string]interface{}, len(inputs))
	for _, input := range inputs {
		auditChanges[input.Platform] = map[string]interface{}{"daily_limit_usd": input.DailyLimitUSD, "weekly_limit_usd": input.WeeklyLimitUSD, "monthly_limit_usd": input.MonthlyLimitUSD}
	}
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorType: "platform_admin", Category: "quota", Action: "platform_quota.updated", TargetType: "platform_quota", TargetID: "all", Changes: auditChanges, Summary: "调整企业平台配额"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	return s.AdminListPlatformQuotas(ctx, organizationID)
}

func (s *OrganizationService) AdminResetPlatformQuota(ctx context.Context, organizationID int64, platform, window string) ([]AdminOrganizationPlatformQuota, error) {
	if !coreservice.IsAllowedQuotaPlatform(platform) {
		return nil, infraerrors.BadRequest("INVALID_PLATFORM", "platform is not supported")
	}
	row, err := s.client.OrganizationPlatformQuota.Query().Where(
		organizationplatformquota.OrganizationIDEQ(organizationID),
		organizationplatformquota.PlatformEQ(platform),
		organizationplatformquota.DeletedAtIsNil(),
	).Only(ctx)
	if tokenhubent.IsNotFound(err) {
		return nil, infraerrors.BadRequest("PLATFORM_QUOTA_NOT_FOUND", "platform quota is not configured")
	}
	if err != nil {
		return nil, err
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	update := tx.OrganizationPlatformQuota.UpdateOneID(row.ID)
	now := timezone.Now()
	switch window {
	case "daily":
		update.SetDailyUsageUsd(0).SetDailyWindowStart(timezone.StartOfDay(now))
	case "weekly":
		update.SetWeeklyUsageUsd(0).SetWeeklyWindowStart(timezone.StartOfWeek(now))
	case "monthly":
		update.SetMonthlyUsageUsd(0).SetMonthlyWindowStart(timezone.StartOfMonth(now))
	default:
		return nil, infraerrors.BadRequest("INVALID_QUOTA_WINDOW", "quota window must be daily, weekly, or monthly")
	}
	if _, err = update.Save(ctx); err != nil {
		return nil, err
	}
	if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorType: "platform_admin", Category: "quota", Action: "platform_quota.reset", TargetType: "platform_quota", TargetID: platform, Changes: map[string]interface{}{"window": window, "usage_usd": 0}, Summary: "重置企业平台配额"}); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.apiKeyService != nil {
		s.apiKeyService.InvalidateAuthCacheByOrganizationID(ctx, organizationID)
	}
	return s.AdminListPlatformQuotas(ctx, organizationID)
}

func (s *OrganizationService) AdminUpdate(ctx context.Context, organizationID int64, in AdminUpdateOrganizationInput) (*tokenhubent.Organization, error) {
	current, err := s.client.Organization.Get(ctx, organizationID)
	if err != nil {
		if tokenhubent.IsNotFound(err) {
			return nil, ErrOrganizationNotFound
		}
		return nil, err
	}
	changes := make(map[string]interface{})
	var normalizedStatus *string
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len([]rune(name)) > 120 {
			return nil, infraerrors.BadRequest("INVALID_ORGANIZATION_NAME", "organization name is required and must not exceed 120 characters")
		}
		escaped := html.EscapeString(name)
		if current.Name != escaped {
			changes["name"] = map[string]interface{}{"from": current.Name, "to": escaped}
		}
	}
	if in.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*in.Status))
		if status != OrganizationStatusActive && status != OrganizationStatusSuspended && status != OrganizationStatusClosed {
			return nil, infraerrors.BadRequest("INVALID_ORGANIZATION_STATUS", "invalid organization status")
		}
		normalizedStatus = &status
		if current.Status != status {
			changes["status"] = map[string]interface{}{"from": current.Status, "to": status}
		}
	}
	if in.MaxMembers != nil {
		if *in.MaxMembers <= 0 {
			return nil, infraerrors.BadRequest("INVALID_MAX_MEMBERS", "max_members must be positive")
		}
		active, err := s.client.OrganizationMember.Query().Where(organizationmember.OrganizationIDEQ(organizationID), organizationmember.StatusEQ(OrganizationMemberActive)).Count(ctx)
		if err != nil {
			return nil, err
		}
		if *in.MaxMembers < active {
			return nil, infraerrors.Conflict("MAX_MEMBERS_BELOW_ACTIVE", "max_members cannot be less than active member count")
		}
		if current.MaxMembers != *in.MaxMembers {
			changes["max_members"] = map[string]interface{}{"from": current.MaxMembers, "to": *in.MaxMembers}
		}
	}
	var previousGroupIDs []int64
	if in.AllowedGroupIDs != nil {
		groups, groupErr := s.client.OrganizationAllowedGroup.Query().Where(organizationallowedgroup.OrganizationIDEQ(organizationID)).All(ctx)
		if groupErr != nil {
			return nil, groupErr
		}
		previousGroupIDs = make([]int64, 0, len(groups))
		for _, group := range groups {
			previousGroupIDs = append(previousGroupIDs, group.GroupID)
		}
		sort.Slice(previousGroupIDs, func(i, j int) bool { return previousGroupIDs[i] < previousGroupIDs[j] })
		nextGroupIDs := append([]int64(nil), (*in.AllowedGroupIDs)...)
		sort.Slice(nextGroupIDs, func(i, j int) bool { return nextGroupIDs[i] < nextGroupIDs[j] })
		if !reflect.DeepEqual(previousGroupIDs, nextGroupIDs) {
			changes["allowed_group_ids"] = map[string]interface{}{"from": previousGroupIDs, "to": nextGroupIDs}
		}
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	org := current
	// Apply all settings, allowed groups, key disabling and the audit row on the
	// same transaction so a failed audit rolls back the administrative change.
	txUpdate := tx.Organization.UpdateOneID(organizationID)
	if in.Name != nil {
		txUpdate.SetName(html.EscapeString(strings.TrimSpace(*in.Name)))
	}
	if normalizedStatus != nil {
		txUpdate.SetStatus(*normalizedStatus)
	}
	if in.MaxMembers != nil {
		txUpdate.SetMaxMembers(*in.MaxMembers)
	}
	if in.Name != nil || normalizedStatus != nil || in.MaxMembers != nil {
		org, err = txUpdate.Save(ctx)
		if err != nil {
			return nil, err
		}
	}
	if in.AllowedGroupIDs != nil {
		if _, err = tx.OrganizationAllowedGroup.Delete().Where(organizationallowedgroup.OrganizationIDEQ(organizationID)).Exec(ctx); err != nil {
			return nil, err
		}
		for _, groupID := range *in.AllowedGroupIDs {
			if _, err = tx.OrganizationAllowedGroup.Create().SetOrganizationID(organizationID).SetGroupID(groupID).Save(ctx); err != nil {
				return nil, err
			}
		}
	}
	if normalizedStatus != nil && *normalizedStatus != OrganizationStatusActive {
		if _, err = coreClientInTokenHubTx(tx).APIKey.Update().Where(organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil()).SetStatus(coreservice.StatusAPIKeyDisabled).Save(ctx); err != nil {
			return nil, err
		}
	}
	if len(changes) > 0 {
		var actor *int64
		if in.ActorUserID != nil {
			value := *in.ActorUserID
			actor = &value
		}
		if err = writeOrganizationAudit(ctx, tx.Client(), OrganizationAuditInput{OrganizationID: organizationID, ActorUserID: actor, ActorType: "platform_admin", Category: "organization", Action: "organization.admin_updated", TargetType: "organization", TargetID: fmt.Sprintf("%d", organizationID), Changes: changes, Summary: "平台管理员更新企业设置"}); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if normalizedStatus != nil || in.AllowedGroupIDs != nil {
		keys, _ := s.core.APIKey.Query().Where(organizationAPIKeyPredicate(organizationID), apikey.DeletedAtIsNil()).All(ctx)
		for _, key := range keys {
			if s.apiKeyService != nil {
				s.apiKeyService.InvalidateAuthCacheByKey(ctx, key.Key)
			}
		}
	}
	return org, nil
}
