package trading

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type Handler struct {
	service *Service
	payment *coreservice.PaymentService
	config  *coreservice.PaymentConfigService
	stepUp  servermiddleware.StepUpAuthMiddleware
}

func NewHandler(service *Service, paymentService *coreservice.PaymentService, config *coreservice.PaymentConfigService, stepUp servermiddleware.StepUpAuthMiddleware) *Handler {
	return &Handler{service: service, payment: paymentService, config: config, stepUp: stepUp}
}
func (h *Handler) StepUp() gin.HandlerFunc { return gin.HandlerFunc(h.stepUp) }

func currentUser(c *gin.Context) (int64, bool) {
	subject, ok := servermiddleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}
func parseID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "资源编号无效")
		return 0, false
	}
	return id, true
}
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		response.BadRequest(c, "请求参数无效")
		return false
	}
	return true
}
func meta(c *gin.Context) RequestMeta {
	return RequestMeta{IP: servermiddleware.SecurityClientIP(c), UserAgent: c.Request.UserAgent()}
}

func (h *Handler) Config(c *gin.Context) {
	cfg, err := h.service.GetSettings(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	paymentCfg, err := h.config.GetPaymentConfig(c.Request.Context())
	methods := []string{}
	paymentEnabled := false
	gatewayFee := float64(0)
	if err == nil && paymentCfg != nil {
		paymentEnabled = paymentCfg.Enabled
		gatewayFee = paymentCfg.RechargeFeeRate
		if paymentEnabled {
			for _, method := range paymentCfg.EnabledTypes {
				currency, e := h.config.ValidateMethodCurrencyConsistency(c.Request.Context(), method)
				if e == nil && (strings.EqualFold(currency, "USD") || strings.EqualFold(currency, "CNY")) {
					methods = append(methods, method)
				}
			}
		}
	}
	response.Success(c, gin.H{"enabled": cfg.Enabled, "seller_fee_rate": cfg.SellerFeeRate, "usd_to_cny_rate": cfg.USDToCNYRate, "online_payment_enabled": paymentEnabled && len(methods) > 0, "online_payment_methods": methods, "gateway_fee_rate": gatewayFee})
}

func (h *Handler) Market(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	v, err := h.service.ListMarket(c.Request.Context(), uid, page, size, c.Query("sort"))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) MyListings(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	v, err := h.service.ListListings(c.Request.Context(), uid, c.Query("status"), page, size, false)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) CreateListing(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	var in struct {
		Quantity        string `json:"quantity" binding:"required"`
		UnitPrice       string `json:"unit_price_usd" binding:"required"`
		PaymentPassword string `json:"payment_password" binding:"required"`
		IdempotencyKey  string `json:"idempotency_key" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	v, err := h.service.CreateListing(c.Request.Context(), uid, CreateListingInput{Quantity: in.Quantity, UnitPriceUSD: in.UnitPrice, PaymentPassword: in.PaymentPassword, IdempotencyKey: in.IdempotencyKey}, meta(c))
	in.PaymentPassword = ""
	if response.ErrorFrom(c, err) {
		return
	}
	response.Created(c, v)
}
func (h *Handler) CancelListing(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	v, err := h.service.CancelListing(c.Request.Context(), uid, id, false, "seller_cancelled")
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}

func (h *Handler) Purchase(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	listingID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var in struct {
		Quantity        string `json:"quantity" binding:"required"`
		PaymentMethod   string `json:"payment_method" binding:"required"`
		PaymentPassword string `json:"payment_password"`
		IdempotencyKey  string `json:"idempotency_key" binding:"required"`
		ReturnURL       string `json:"return_url"`
		IsMobile        bool   `json:"is_mobile"`
	}
	if !bind(c, &in) {
		return
	}
	method := strings.TrimSpace(in.PaymentMethod)
	storedMethod := method
	currency := ""
	if method != "cash_wallet" {
		paymentCfg, configErr := h.config.GetPaymentConfig(c.Request.Context())
		if configErr != nil {
			response.ErrorFrom(c, configErr)
			return
		}
		allowed := paymentCfg != nil && paymentCfg.Enabled
		if allowed {
			allowed = false
			for _, enabledMethod := range paymentCfg.EnabledTypes {
				if strings.EqualFold(strings.TrimSpace(enabledMethod), method) {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			response.BadRequest(c, "该在线支付方式当前不可用")
			return
		}
		var currencyErr error
		currency, currencyErr = h.config.ValidateMethodCurrencyConsistency(c.Request.Context(), method)
		if currencyErr != nil {
			response.ErrorFrom(c, currencyErr)
			return
		}
		if !strings.EqualFold(currency, "USD") && !strings.EqualFold(currency, "CNY") {
			response.ErrorFrom(c, ErrCurrencyUnsupported)
			return
		}
		storedMethod = "online:" + method
	}
	tradeOrder, err := h.service.PreparePurchase(c.Request.Context(), uid, listingID, PurchaseInput{Quantity: in.Quantity, PaymentMethod: storedMethod, PaymentPassword: in.PaymentPassword, IdempotencyKey: in.IdempotencyKey}, meta(c))
	in.PaymentPassword = ""
	if response.ErrorFrom(c, err) {
		return
	}
	if method == "cash_wallet" {
		response.Created(c, gin.H{"trade_order": tradeOrder})
		return
	}
	if tradeOrder.PaymentOrderID != nil {
		existingPayment, getErr := h.payment.GetOrder(c.Request.Context(), *tradeOrder.PaymentOrderID, uid)
		if getErr != nil {
			response.ErrorFrom(c, getErr)
			return
		}
		paymentPayload := gin.H{
			"order_id": existingPayment.ID, "amount": existingPayment.Amount,
			"pay_amount": existingPayment.PayAmount, "fee_rate": existingPayment.FeeRate,
			"status": existingPayment.Status, "payment_type": existingPayment.PaymentType,
			"out_trade_no": existingPayment.OutTradeNo, "expires_at": existingPayment.ExpiresAt,
			"currency": coreservice.PaymentOrderCurrency(existingPayment),
		}
		if existingPayment.PayURL != nil {
			paymentPayload["pay_url"] = *existingPayment.PayURL
		}
		if existingPayment.QrCode != nil {
			paymentPayload["qr_code"] = *existingPayment.QrCode
		}
		response.Created(c, gin.H{"trade_order": tradeOrder, "payment": paymentPayload})
		return
	}
	gross, _ := decimal.NewFromString(tradeOrder.GrossAmountUSD)
	gateway, rate, err := h.service.GatewayAmount(c.Request.Context(), currency, gross)
	if err != nil {
		_ = h.service.FailOnlineOrder(c.Request.Context(), uid, tradeOrder.ID, err.Error())
		response.ErrorFrom(c, err)
		return
	}
	grossFloat, err := decimalFloat(gross)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	gatewayFloat, err := decimalFloat(gateway)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	paymentResult, err := h.payment.CreateOrder(c.Request.Context(), coreservice.CreateOrderRequest{UserID: uid, Subject: extension.SubjectRef{Namespace: "token_trade", ID: tradeOrder.ID}, Amount: grossFloat, GatewayAmount: gatewayFloat, PaymentType: method, ClientIP: c.ClientIP(), IsMobile: in.IsMobile, IsWeChatBrowser: strings.Contains(strings.ToLower(c.Request.UserAgent()), "micromessenger"), SrcHost: c.Request.Host, SrcURL: c.Request.Referer(), ReturnURL: in.ReturnURL, PaymentSource: "frontend-user-trading", OrderType: payment.OrderTypeTokenTrade, ExtensionOrder: true, ProductName: "Token 交易", Locale: c.GetHeader("Accept-Language")})
	if err != nil {
		_ = h.service.FailOnlineOrder(c.Request.Context(), uid, tradeOrder.ID, err.Error())
		response.ErrorFrom(c, err)
		return
	}
	if paymentResult.OrderID <= 0 {
		_ = h.service.FailOnlineOrder(c.Request.Context(), uid, tradeOrder.ID, "payment order was not created")
		response.BadRequest(c, "当前支付环境暂不支持该交易方式")
		return
	}
	if err = h.service.AttachPayment(c.Request.Context(), uid, tradeOrder.ID, paymentResult.OrderID, currency, rate, gateway, paymentResult.ExpiresAt); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	updated, _ := h.service.GetOrder(c.Request.Context(), uid, tradeOrder.ID, false)
	response.Created(c, gin.H{"trade_order": updated, "payment": paymentResult})
}

func (h *Handler) MyOrders(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	v, err := h.service.ListOrders(c.Request.Context(), uid, c.Query("role"), c.Query("status"), page, size, false)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) OrderDetail(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	v, err := h.service.GetOrderDetail(c.Request.Context(), uid, id, false)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) CancelOrder(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	order, err := h.service.GetOrder(c.Request.Context(), uid, id, false)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if order.PaymentOrderID != nil {
		outcome, cancelErr := h.payment.CancelOrder(c.Request.Context(), *order.PaymentOrderID, uid)
		if cancelErr != nil {
			response.ErrorFrom(c, cancelErr)
			return
		}
		if outcome == "already_paid" {
			updated, _ := h.service.GetOrder(c.Request.Context(), uid, id, false)
			response.Success(c, gin.H{"cancelled": false, "already_paid": true, "trade_order": updated})
			return
		}
		response.Success(c, gin.H{"cancelled": true, "release_pending": true})
		return
	}
	if err = h.service.CancelOrder(c.Request.Context(), uid, id); response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"cancelled": true, "release_pending": false})
}

func (h *Handler) AdminSettings(c *gin.Context) {
	v, err := h.service.GetSettings(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) AdminUpdateSettings(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	var in struct {
		Enabled       bool   `json:"enabled"`
		SellerFeeRate string `json:"seller_fee_rate" binding:"required"`
		USDToCNYRate  string `json:"usd_to_cny_rate"`
	}
	if !bind(c, &in) {
		return
	}
	v, err := h.service.UpdateSettings(c.Request.Context(), uid, in.Enabled, in.SellerFeeRate, in.USDToCNYRate)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) AdminStats(c *gin.Context) {
	v, err := h.service.Stats(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) AdminListings(c *gin.Context) {
	page, size := response.ParsePagination(c)
	v, err := h.service.ListListings(c.Request.Context(), 0, c.Query("status"), page, size, true)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) AdminRemoveListing(c *gin.Context) {
	uid, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	v, err := h.service.CancelListing(c.Request.Context(), uid, id, true, in.Reason)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) AdminOrders(c *gin.Context) {
	page, size := response.ParsePagination(c)
	v, err := h.service.ListOrders(c.Request.Context(), 0, "", c.Query("status"), page, size, true)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
func (h *Handler) AdminOrderDetail(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	v, err := h.service.GetOrderDetail(c.Request.Context(), 0, id, true)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, v)
}
