package organization

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func organizationGroupResponse(g *dbent.Group) gin.H {
	return gin.H{"id": g.ID, "name": g.Name, "platform": g.Platform, "subscription_type": g.SubscriptionType, "is_exclusive": g.IsExclusive, "rate_multiplier": g.RateMultiplier}
}

func organizationAPIKeyResponse(k *dbent.APIKey, organizationID int64) gin.H {
	result := gin.H{"id": k.ID, "user_id": k.UserID, "organization_id": organizationID, "key": k.Key, "name": k.Name, "group_id": k.GroupID, "status": k.Status, "quota": k.Quota, "quota_used": k.QuotaUsed, "expires_at": k.ExpiresAt, "created_at": k.CreatedAt, "updated_at": k.UpdatedAt}
	progress := gin.H{"source": "key", "limit_usd": nil, "used_usd": k.QuotaUsed, "remaining_usd": nil, "percentage": nil, "window_start": k.CreatedAt, "resets_at": nil}
	if k.Quota > 0 {
		remaining := k.Quota - k.QuotaUsed
		if remaining < 0 {
			remaining = 0
		}
		progress["limit_usd"] = k.Quota
		progress["remaining_usd"] = remaining
		progress["percentage"] = k.QuotaUsed / k.Quota * 100
	}
	result["quota_progress"] = progress
	if k.Edges.User != nil {
		result["owner"] = gin.H{"id": k.Edges.User.ID, "email": k.Edges.User.Email, "username": k.Edges.User.Username}
	}
	if k.Edges.Group != nil {
		result["group"] = organizationGroupResponse(k.Edges.Group)
	}
	return result
}

func organizationUsageResponse(row *dbent.UsageLog) gin.H {
	result := gin.H{"id": row.ID, "user_id": row.UserID, "api_key_id": row.APIKeyID, "request_id": row.RequestID, "model": row.Model, "requested_model": row.RequestedModel, "input_tokens": row.InputTokens, "output_tokens": row.OutputTokens, "total_cost": row.TotalCost, "actual_cost": row.ActualCost, "billing_type": row.BillingType, "duration_ms": row.DurationMs, "created_at": row.CreatedAt}
	if row.Edges.APIKey != nil {
		result["api_key"] = gin.H{"id": row.Edges.APIKey.ID, "name": row.Edges.APIKey.Name}
	}
	return result
}

type OrganizationHandler struct{ service *OrganizationService }

func NewOrganizationHandler(s *OrganizationService) *OrganizationHandler {
	return &OrganizationHandler{service: s}
}

func organizationSubject(c *gin.Context) (int64, bool) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

func organizationID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("organization_id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return 0, false
	}
	return id, true
}

func organizationPagination(c *gin.Context) (int, int) {
	page, pageSize := response.ParsePagination(c)
	if page < 1 {
		page = 1
	}
	if pageSize != 10 && pageSize != 20 && pageSize != 50 {
		pageSize = 20
	}
	return page, pageSize
}

func optionalOrganizationInt64(c *gin.Context, name string) *int64 {
	raw := c.Query(name)
	if raw == "" {
		return nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return nil
	}
	return &value
}

func organizationPages(total int64, pageSize int) int {
	pages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if pages < 1 {
		return 1
	}
	return pages
}

func pathInt64(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid "+name)
		return 0, false
	}
	return id, true
}

func (h *OrganizationHandler) List(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.List(c.Request.Context(), uid, OrganizationListParams{Page: page, PageSize: pageSize, Search: c.Query("search"), Status: c.Query("status"), Role: c.Query("role"), SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) Create(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Create(c.Request.Context(), uid, req.Name)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) Get(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	item, err := h.service.Get(c.Request.Context(), oid, uid)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) Update(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	var req struct {
		Name                    *string  `json:"name"`
		DefaultMonthlyBudgetUSD *float64 `json:"default_monthly_budget_usd"`
		DefaultRPMLimit         *int     `json:"default_rpm_limit"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Update(c.Request.Context(), oid, uid, UpdateOrganizationInput{Name: req.Name, DefaultMonthlyBudgetUSD: req.DefaultMonthlyBudgetUSD, DefaultRPMLimit: req.DefaultRPMLimit})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) TransferOwnership(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	var req struct {
		UserID int64 `json:"user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if err := h.service.TransferOwnership(c.Request.Context(), oid, uid, req.UserID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "ownership transferred"})
}

func (h *OrganizationHandler) ListMembers(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.ListMembers(c.Request.Context(), oid, uid, OrganizationMemberListParams{Page: page, PageSize: pageSize, Search: c.Query("search"), Role: c.Query("role"), SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) UpdateMember(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	target, ok := pathInt64(c, "user_id")
	if !ok {
		return
	}
	var req struct {
		Role             *string  `json:"role"`
		MonthlyBudgetUSD *float64 `json:"monthly_budget_usd"`
		ClearBudget      bool     `json:"clear_budget"`
		RPMLimit         *int     `json:"rpm_limit"`
		ClearRPMLimit    bool     `json:"clear_rpm_limit"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.UpdateMember(c.Request.Context(), oid, uid, target, UpdateOrganizationMemberInput{Role: req.Role, MonthlyBudgetUSD: req.MonthlyBudgetUSD, ClearBudget: req.ClearBudget, RPMLimit: req.RPMLimit, ClearRPMLimit: req.ClearRPMLimit})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) RemoveMember(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	target, ok := pathInt64(c, "user_id")
	if !ok {
		return
	}
	if err := h.service.RemoveMember(c.Request.Context(), oid, uid, target); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "member removed"})
}

func (h *OrganizationHandler) Leave(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	if err := h.service.Leave(c.Request.Context(), oid, uid); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "left organization"})
}

func (h *OrganizationHandler) ListInvitations(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.ListInvitations(c.Request.Context(), oid, uid, OrganizationInvitationListParams{Page: page, PageSize: pageSize, Search: c.Query("search"), Status: c.Query("status"), Role: c.Query("role"), SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) Invite(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	var req struct {
		Email string `json:"email" binding:"required,email"`
		Role  string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Invite(c.Request.Context(), oid, uid, req.Email, req.Role)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) RevokeInvitation(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	iid, ok := pathInt64(c, "invitation_id")
	if !ok {
		return
	}
	if err := h.service.RevokeInvitation(c.Request.Context(), oid, uid, iid); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "invitation revoked"})
}

func (h *OrganizationHandler) AcceptInvitation(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	item, err := h.service.AcceptInvitation(c.Request.Context(), uid, c.Param("token"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) ListMyInvitations(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.ListMyInvitations(c.Request.Context(), uid, OrganizationInvitationListParams{Page: page, PageSize: pageSize})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) GetMyInvitation(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	item, err := h.service.GetMyInvitationByToken(c.Request.Context(), uid, c.Param("token"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) RespondToInvitation(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	var req struct {
		InvitationID int64  `json:"invitation_id" binding:"required,gt=0"`
		Action       string `json:"action" binding:"required,oneof=accept decline"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.RespondToInvitation(c.Request.Context(), uid, req.InvitationID, req.Action)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) AvailableGroups(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	items, err := h.service.GetAvailableGroups(c.Request.Context(), oid, uid)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, item := range items {
		out = append(out, organizationGroupResponse(item))
	}
	response.Success(c, out)
}

func (h *OrganizationHandler) ListAPIKeys(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.ListAPIKeys(c.Request.Context(), oid, uid, OrganizationAPIKeyListParams{Page: page, PageSize: pageSize, Search: c.Query("search"), Status: c.Query("status"), GroupID: optionalOrganizationInt64(c, "group_id"), OwnerID: optionalOrganizationInt64(c, "owner_id"), SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, item := range items {
		out = append(out, organizationAPIKeyResponse(item, oid))
	}
	response.Paginated(c, out, total, page, pageSize)
}

func (h *OrganizationHandler) CreateAPIKey(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	var req struct {
		Name          string   `json:"name" binding:"required"`
		OwnerID       *int64   `json:"owner_id"`
		GroupID       *int64   `json:"group_id"`
		Quota         float64  `json:"quota"`
		ExpiresInDays *int     `json:"expires_in_days"`
		IPWhitelist   []string `json:"ip_whitelist"`
		IPBlacklist   []string `json:"ip_blacklist"`
		RateLimit5h   float64  `json:"rate_limit_5h"`
		RateLimit1d   float64  `json:"rate_limit_1d"`
		RateLimit7d   float64  `json:"rate_limit_7d"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.CreateAPIKey(c.Request.Context(), oid, uid, CreateOrganizationAPIKeyInput{Name: req.Name, OwnerID: req.OwnerID, GroupID: req.GroupID, Quota: req.Quota, ExpiresInDays: req.ExpiresInDays, IPWhitelist: req.IPWhitelist, IPBlacklist: req.IPBlacklist, RateLimit5h: req.RateLimit5h, RateLimit1d: req.RateLimit1d, RateLimit7d: req.RateLimit7d})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, organizationAPIKeyResponse(item, oid))
}

func (h *OrganizationHandler) UpdateAPIKey(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	kid, ok := pathInt64(c, "key_id")
	if !ok {
		return
	}
	var req struct {
		Name        *string    `json:"name"`
		GroupID     *int64     `json:"group_id"`
		ClearGroup  bool       `json:"clear_group"`
		Status      *string    `json:"status"`
		Quota       *float64   `json:"quota"`
		ResetQuota  bool       `json:"reset_quota"`
		ExpiresAt   *time.Time `json:"expires_at"`
		ClearExpiry bool       `json:"clear_expiry"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.UpdateAPIKey(c.Request.Context(), oid, uid, kid, UpdateOrganizationAPIKeyInput{Name: req.Name, GroupID: req.GroupID, ClearGroup: req.ClearGroup, Status: req.Status, Quota: req.Quota, ResetQuota: req.ResetQuota, ExpiresAt: req.ExpiresAt, ClearExpiry: req.ClearExpiry})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, organizationAPIKeyResponse(item, oid))
}

func (h *OrganizationHandler) DeleteAPIKey(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	kid, ok := pathInt64(c, "key_id")
	if !ok {
		return
	}
	if err := h.service.DeleteAPIKey(c.Request.Context(), oid, uid, kid); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "api key deleted"})
}

func (h *OrganizationHandler) TransferAPIKey(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	kid, ok := pathInt64(c, "key_id")
	if !ok {
		return
	}
	var req struct {
		UserID int64 `json:"user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	item, err := h.service.TransferAPIKey(c.Request.Context(), oid, uid, kid, req.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, organizationAPIKeyResponse(item, oid))
}

func (h *OrganizationHandler) Usage(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	end := time.Now()
	start := monthStartForHandler(end)
	if raw := c.Query("start"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			start = parsed
		}
	}
	if raw := c.Query("end"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			end = parsed
		}
	}
	page, pageSize := organizationPagination(c)
	items, summary, total, err := h.service.Usage(c.Request.Context(), oid, uid, OrganizationUsageListParams{Page: page, PageSize: pageSize, Search: c.Query("search"), Model: c.Query("model"), APIKeyID: optionalOrganizationInt64(c, "api_key_id"), UserID: optionalOrganizationInt64(c, "user_id"), Start: start, End: end, SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, item := range items {
		out = append(out, organizationUsageResponse(item))
	}
	response.Success(c, gin.H{"items": out, "summary": summary, "total": total, "page": page, "page_size": pageSize, "pages": organizationPages(total, pageSize)})
}

func monthStartForHandler(now time.Time) time.Time {
	loc := time.FixedZone("Asia/Shanghai", 8*60*60)
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc)
}

func (h *OrganizationHandler) Billing(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	item, err := h.service.BillingOverview(c.Request.Context(), oid, uid)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) ListBalanceTransactions(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	params := OrganizationTransactionListParams{Page: page, PageSize: pageSize, Type: c.Query("type"), SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order")}
	if raw := c.Query("start"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			params.Start = &parsed
		}
	}
	if raw := c.Query("end"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			params.End = &parsed
		}
	}
	items, total, err := h.service.ListBalanceTransactions(c.Request.Context(), oid, uid, params)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) Redeem(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	item, err := h.service.Redeem(c.Request.Context(), oid, uid, req.Code)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func organizationAnalyticsRange(c *gin.Context, defaultDays int) (time.Time, time.Time) {
	end := time.Now()
	start := end.AddDate(0, 0, -defaultDays)
	if raw := c.Query("start"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			start = parsed
		}
	}
	if raw := c.Query("end"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			end = parsed
		}
	}
	return start, end
}

func (h *OrganizationHandler) Dashboard(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	item, err := h.service.Dashboard(c.Request.Context(), oid, uid, c.Query("range"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) UsageAnalytics(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	start, end := organizationAnalyticsRange(c, 30)
	item, err := h.service.UsageAnalytics(c.Request.Context(), oid, uid, OrganizationUsageAnalyticsParams{Start: start, End: end, Model: c.Query("model"), APIKeyID: optionalOrganizationInt64(c, "api_key_id"), UserID: optionalOrganizationInt64(c, "user_id"), Status: c.Query("status")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func organizationUsageRecordsParams(c *gin.Context, page, pageSize int) OrganizationUsageRecordsParams {
	start, end := organizationAnalyticsRange(c, 30)
	return OrganizationUsageRecordsParams{Page: page, PageSize: pageSize, Start: start, End: end, Search: c.Query("search"), Model: c.Query("model"), APIKeyID: optionalOrganizationInt64(c, "api_key_id"), UserID: optionalOrganizationInt64(c, "user_id"), Status: c.Query("status")}
}

func (h *OrganizationHandler) UsageRecords(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, quality, err := h.service.UsageRecords(c.Request.Context(), oid, uid, organizationUsageRecordsParams(c, page, pageSize))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": pageSize, "pages": organizationPages(total, pageSize), "quality_available": quality})
}

func (h *OrganizationHandler) UsageRecordDetail(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	recordID, ok := pathInt64(c, "record_id")
	if !ok {
		return
	}
	item, err := h.service.UsageRecordDetail(c.Request.Context(), oid, uid, c.Param("kind"), recordID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *OrganizationHandler) PlatformQuotas(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	items, err := h.service.PlatformQuotas(c.Request.Context(), oid, uid)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}

func (h *OrganizationHandler) AuditLogs(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	params := OrganizationAuditLogParams{Page: page, PageSize: pageSize, Category: c.Query("category"), Action: c.Query("action"), ActorUserID: optionalOrganizationInt64(c, "actor_user_id")}
	if raw := c.Query("start"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			params.Start = &parsed
		}
	}
	if raw := c.Query("end"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			params.End = &parsed
		}
	}
	items, total, err := h.service.AuditLogs(c.Request.Context(), oid, uid, params)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) MemberOptions(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.MemberOptions(c.Request.Context(), oid, uid, page, pageSize, c.Query("search"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *OrganizationHandler) APIKeyOptions(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	page, pageSize := organizationPagination(c)
	items, total, err := h.service.APIKeyOptions(c.Request.Context(), oid, uid, page, pageSize, c.Query("search"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func csvIntPointer(value *int) string {
	if value == nil {
		return ""
	}
	return strconv.Itoa(*value)
}

func csvInt64Pointer(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func (h *OrganizationHandler) ExportUsageCSV(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	params := organizationUsageRecordsParams(c, 1, 500)
	// Validate authorization and range before committing CSV headers.
	first, total, _, err := h.service.UsageRecords(c.Request.Context(), oid, uid, params)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=organization-%d-usage.csv", oid))
	_, _ = c.Writer.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{"时间", "状态", "请求ID", "模型", "密钥", "成员", "输入Token", "输出Token", "总Token", "费用(USD)", "耗时(ms)", "错误分类", "错误信息"})
	written := int64(0)
	writeItems := func(items []OrganizationUsageRecord) bool {
		for _, item := range items {
			if err := writer.Write([]string{item.CreatedAt.Format(time.RFC3339), item.Status, item.RequestID, item.Model, item.APIKeyName, item.MemberName, strconv.Itoa(item.InputTokens), strconv.Itoa(item.OutputTokens), strconv.Itoa(item.TotalTokens), strconv.FormatFloat(item.CostUSD, 'f', 8, 64), csvIntPointer(item.DurationMS), item.Category, item.Message}); err != nil {
				return false
			}
			written++
		}
		writer.Flush()
		c.Writer.Flush()
		return writer.Error() == nil
	}
	if !writeItems(first) {
		return
	}
	for page := 2; written < total; page++ {
		params.Page = page
		items, _, _, pageErr := h.service.UsageRecords(c.Request.Context(), oid, uid, params)
		if pageErr != nil || len(items) == 0 || !writeItems(items) {
			return
		}
	}
}

func (h *OrganizationHandler) ExportBalanceTransactionsCSV(c *gin.Context) {
	uid, ok := organizationSubject(c)
	if !ok {
		return
	}
	oid, ok := organizationID(c)
	if !ok {
		return
	}
	params := OrganizationTransactionListParams{Page: 1, PageSize: 50, Type: c.Query("type"), SortBy: "created_at", SortOrder: "desc"}
	items, total, err := h.service.ListBalanceTransactions(c.Request.Context(), oid, uid, params)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=organization-%d-balance-transactions.csv", oid))
	_, _ = c.Writer.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{"时间", "类型", "金额", "余额", "操作者", "关联类型", "关联ID", "备注"})
	written := int64(0)
	for {
		for _, item := range items {
			_ = writer.Write([]string{item.CreatedAt.Format(time.RFC3339), item.Type, strconv.FormatFloat(item.Amount, 'f', 8, 64), strconv.FormatFloat(item.BalanceAfter, 'f', 8, 64), csvInt64Pointer(item.ActorUserID), item.ReferenceType, item.ReferenceID, item.Notes})
			written++
		}
		writer.Flush()
		c.Writer.Flush()
		if writer.Error() != nil || written >= total || len(items) == 0 {
			return
		}
		params.Page++
		items, _, err = h.service.ListBalanceTransactions(c.Request.Context(), oid, uid, params)
		if err != nil {
			return
		}
	}
}
