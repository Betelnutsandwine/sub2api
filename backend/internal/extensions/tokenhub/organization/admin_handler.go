package organization

import (
	"context"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type AdminHandler struct{ service *OrganizationService }

func NewAdminHandler(s *OrganizationService) *AdminHandler {
	return &AdminHandler{service: s}
}

func (h *AdminHandler) List(c *gin.Context) {
	items, err := h.service.AdminList(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}
func (h *AdminHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	var req struct {
		Name            *string  `json:"name"`
		Status          *string  `json:"status"`
		MaxMembers      *int     `json:"max_members"`
		AllowedGroupIDs *[]int64 `json:"allowed_group_ids"`
	}
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	actorID := getAdminIDFromContext(c)
	var actor *int64
	if actorID > 0 {
		actor = &actorID
	}
	item, err := h.service.AdminUpdate(c.Request.Context(), id, AdminUpdateOrganizationInput{Name: req.Name, Status: req.Status, MaxMembers: req.MaxMembers, AllowedGroupIDs: req.AllowedGroupIDs, ActorUserID: actor})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

type organizationRechargeRequest struct {
	Balance float64 `json:"balance" binding:"required,gt=0"`
	Notes   string  `json:"notes"`
}

func (h *AdminHandler) Recharge(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	var req organizationRechargeRequest
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	payload := struct {
		OrganizationID int64                       `json:"organization_id"`
		Body           organizationRechargeRequest `json:"body"`
	}{OrganizationID: id, Body: req}
	executeAdminIdempotentJSON(c, "admin.organizations.balance.recharge", payload, service.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		return h.service.AdminRecharge(ctx, id, getAdminIDFromContext(c), req.Balance, req.Notes)
	})
}

func (h *AdminHandler) Refund(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	var req organizationRechargeRequest
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	payload := struct {
		OrganizationID int64                       `json:"organization_id"`
		Body           organizationRechargeRequest `json:"body"`
	}{OrganizationID: id, Body: req}
	executeAdminIdempotentJSON(c, "admin.organizations.balance.refund", payload, service.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		return h.service.AdminRefund(ctx, id, getAdminIDFromContext(c), req.Balance, req.Notes)
	})
}

func (h *AdminHandler) BalanceHistory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.service.AdminListBalanceTransactions(c.Request.Context(), id, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *AdminHandler) PlatformQuotas(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	items, err := h.service.AdminListPlatformQuotas(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"platform_quotas": items})
}

func (h *AdminHandler) UpdatePlatformQuotas(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	var req struct {
		Quotas []AdminOrganizationPlatformQuotaInput `json:"quotas" binding:"required"`
	}
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	items, err := h.service.AdminUpdatePlatformQuotas(c.Request.Context(), id, req.Quotas)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"platform_quotas": items})
}

func (h *AdminHandler) ResetPlatformQuota(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid organization ID")
		return
	}
	var req struct {
		Platform string `json:"platform" binding:"required"`
		Window   string `json:"window" binding:"required,oneof=daily weekly monthly"`
	}
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	items, err := h.service.AdminResetPlatformQuota(c.Request.Context(), id, req.Platform, req.Window)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"platform_quotas": items})
}
