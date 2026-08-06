package finance

import (
	"mime"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	stepUp  servermiddleware.StepUpAuthMiddleware
}

func NewHandler(service *Service, stepUp servermiddleware.StepUpAuthMiddleware) *Handler {
	return &Handler{service: service, stepUp: stepUp}
}

func (h *Handler) StepUp() gin.HandlerFunc { return gin.HandlerFunc(h.stepUp) }

func authUser(c *gin.Context) (int64, bool) {
	subject, ok := servermiddleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

func requestMeta(c *gin.Context) RequestMeta {
	return RequestMeta{IP: servermiddleware.SecurityClientIP(c), UserAgent: c.Request.UserAgent()}
}

func bindJSON(c *gin.Context, value any) bool {
	if err := c.ShouldBindJSON(value); err != nil {
		response.BadRequest(c, "请求参数无效")
		return false
	}
	return true
}

func pathID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "资源编号无效")
		return 0, false
	}
	return id, true
}

func (h *Handler) PaymentPasswordStatus(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	result, err := h.service.Status(c.Request.Context(), userID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *Handler) SendPaymentPasswordCode(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	var input struct {
		Purpose string `json:"purpose" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	if response.ErrorFrom(c, h.service.SendPaymentCode(c.Request.Context(), userID, input.Purpose, servermiddleware.SecurityClientIP(c))) {
		return
	}
	response.Success(c, gin.H{"sent": true, "expires_in_seconds": 600})
}

func (h *Handler) SetPaymentPassword(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	var input struct {
		EmailCode  string `json:"email_code" binding:"required"`
		NewPIN     string `json:"new_payment_password" binding:"required"`
		ConfirmPIN string `json:"confirm_payment_password" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	err := h.service.SetPaymentPassword(c.Request.Context(), userID, input.EmailCode, input.NewPIN, input.ConfirmPIN, requestMeta(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"updated": true})
}
func (h *Handler) ChangePaymentPassword(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	var input struct {
		OldPIN     string `json:"old_payment_password" binding:"required"`
		EmailCode  string `json:"email_code" binding:"required"`
		NewPIN     string `json:"new_payment_password" binding:"required"`
		ConfirmPIN string `json:"confirm_payment_password" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	err := h.service.ChangePaymentPassword(c.Request.Context(), userID, input.OldPIN, input.EmailCode, input.NewPIN, input.ConfirmPIN, requestMeta(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"updated": true})
}
func (h *Handler) ResetPaymentPassword(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	var input struct {
		EmailCode  string `json:"email_code" binding:"required"`
		NewPIN     string `json:"new_payment_password" binding:"required"`
		ConfirmPIN string `json:"confirm_payment_password" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	err := h.service.ResetPaymentPassword(c.Request.Context(), userID, input.EmailCode, input.NewPIN, input.ConfirmPIN, requestMeta(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"updated": true})
}

func (h *Handler) WalletSummary(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	result, err := h.service.WalletSummary(c.Request.Context(), userID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) WalletTransactions(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	result, err := h.service.WalletTransactions(c.Request.Context(), userID, page, size)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) Allocate(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	var input struct {
		Amount          string `json:"amount" binding:"required"`
		PaymentPassword string `json:"payment_password" binding:"required"`
		IdempotencyKey  string `json:"idempotency_key" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	result, err := h.service.Allocate(c.Request.Context(), userID, AllocationInput{Amount: input.Amount, PaymentPassword: input.PaymentPassword, IdempotencyKey: input.IdempotencyKey}, requestMeta(c))
	input.PaymentPassword = ""
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *Handler) ApplyWithdrawal(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	var input struct {
		Amount          string `json:"amount" binding:"required"`
		AccountKind     string `json:"account_kind" binding:"required"`
		AccountValue    string `json:"account_value" binding:"required"`
		RecipientName   string `json:"recipient_name" binding:"required"`
		PaymentPassword string `json:"payment_password" binding:"required"`
		IdempotencyKey  string `json:"idempotency_key" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	result, err := h.service.ApplyWithdrawal(c.Request.Context(), userID, WithdrawalInput{Amount: input.Amount, AccountKind: input.AccountKind, AccountValue: input.AccountValue, RecipientName: input.RecipientName, PaymentPassword: input.PaymentPassword, IdempotencyKey: input.IdempotencyKey}, requestMeta(c))
	input.PaymentPassword = ""
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, result)
}
func (h *Handler) ListWithdrawals(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	result, err := h.service.ListWithdrawals(c.Request.Context(), userID, c.Query("status"), page, size, false)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) GetWithdrawal(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	result, err := h.service.GetWithdrawal(c.Request.Context(), userID, id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) CancelWithdrawal(c *gin.Context) {
	userID, ok := authUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	result, err := h.service.CancelWithdrawal(c.Request.Context(), userID, id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *Handler) AdminListWithdrawals(c *gin.Context) {
	_, ok := authUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	result, err := h.service.ListWithdrawals(c.Request.Context(), 0, c.Query("status"), page, size, true)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) AdminGetWithdrawalSettings(c *gin.Context) {
	if _, ok := authUser(c); !ok {
		return
	}
	result, err := h.service.WithdrawalSettings(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) AdminUpdateWithdrawalSettings(c *gin.Context) {
	if _, ok := authUser(c); !ok {
		return
	}
	var input struct {
		Enabled      *bool    `json:"enabled"`
		ExchangeRate *float64 `json:"exchange_rate"`
	}
	if !bindJSON(c, &input) {
		return
	}
	if input.Enabled == nil || input.ExchangeRate == nil {
		response.BadRequest(c, "请输入完整的提现设置")
		return
	}
	result, err := h.service.UpdateWithdrawalSettings(c.Request.Context(), *input.Enabled, *input.ExchangeRate)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) AdminGetWithdrawal(c *gin.Context) {
	_, ok := authUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	result, err := h.service.GetWithdrawalAdmin(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) AdminReview(c *gin.Context) {
	adminID, ok := authUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var input struct {
		Decision string `json:"decision" binding:"required"`
		Note     string `json:"note"`
	}
	if !bindJSON(c, &input) {
		return
	}
	decision := strings.ToLower(strings.TrimSpace(input.Decision))
	if decision != "approve" && decision != "reject" {
		response.BadRequest(c, "审核决定无效")
		return
	}
	result, err := h.service.ReviewWithdrawal(c.Request.Context(), adminID, id, decision == "approve", input.Note)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) AdminRevealRecipient(c *gin.Context) {
	_, ok := authUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	result, err := h.service.RevealRecipient(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, result)
}
func (h *Handler) AdminStartPayout(c *gin.Context) {
	adminID, ok := authUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	result, err := h.service.StartPayout(c.Request.Context(), adminID, id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, result)
}
func (h *Handler) AdminUploadEvidence(c *gin.Context) {
	adminID, ok := authUser(c)
	if !ok {
		return
	}
	withdrawalID, ok := pathID(c, "id")
	if !ok {
		return
	}
	attemptID, ok := pathID(c, "attempt_id")
	if !ok {
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择转账凭证")
		return
	}
	defer file.Close()
	result, err := h.service.SaveEvidence(c.Request.Context(), adminID, withdrawalID, attemptID, header, file)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, result)
}
func (h *Handler) AdminListEvidence(c *gin.Context) {
	_, ok := authUser(c)
	if !ok {
		return
	}
	withdrawalID, ok := pathID(c, "id")
	if !ok {
		return
	}
	attemptID, ok := pathID(c, "attempt_id")
	if !ok {
		return
	}
	result, err := h.service.ListEvidence(c.Request.Context(), withdrawalID, attemptID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
func (h *Handler) AdminDownloadEvidence(c *gin.Context) {
	_, ok := authUser(c)
	if !ok {
		return
	}
	evidenceID, ok := pathID(c, "evidence_id")
	if !ok {
		return
	}
	download, err := h.service.EvidenceDownload(c.Request.Context(), evidenceID)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Content-Type", download.MediaType)
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": download.Name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
	c.File(download.Path)
}
func (h *Handler) AdminCompletePayout(c *gin.Context) {
	adminID, ok := authUser(c)
	if !ok {
		return
	}
	withdrawalID, ok := pathID(c, "id")
	if !ok {
		return
	}
	attemptID, ok := pathID(c, "attempt_id")
	if !ok {
		return
	}
	var input struct {
		Status        string     `json:"status" binding:"required"`
		AlipayOrderNo string     `json:"alipay_order_no"`
		TransferredAt *time.Time `json:"transferred_at"`
		Note          string     `json:"note"`
	}
	if !bindJSON(c, &input) {
		return
	}
	result, err := h.service.CompletePayout(c.Request.Context(), adminID, withdrawalID, attemptID, input.Status, input.AlipayOrderNo, input.TransferredAt, input.Note)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
