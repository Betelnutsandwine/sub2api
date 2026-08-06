package trading

import (
	"net/http"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrDisabled            = infraerrors.New(http.StatusForbidden, "TRADING_DISABLED", "交易市场尚未开放")
	ErrInvalidAmount       = infraerrors.New(http.StatusBadRequest, "TRADING_AMOUNT_INVALID", "Token 数量或价格无效")
	ErrListingNotFound     = infraerrors.New(http.StatusNotFound, "TRADING_LISTING_NOT_FOUND", "交易挂单不存在")
	ErrOrderNotFound       = infraerrors.New(http.StatusNotFound, "TRADING_ORDER_NOT_FOUND", "交易订单不存在")
	ErrListingState        = infraerrors.New(http.StatusConflict, "TRADING_LISTING_STATE_INVALID", "当前挂单状态不允许此操作")
	ErrOrderState          = infraerrors.New(http.StatusConflict, "TRADING_ORDER_STATE_INVALID", "当前交易订单状态不允许此操作")
	ErrSelfPurchase        = infraerrors.New(http.StatusBadRequest, "TRADING_SELF_PURCHASE", "不能购买自己的挂单")
	ErrInsufficientListing = infraerrors.New(http.StatusConflict, "TRADING_LISTING_NOT_ENOUGH", "挂单可购 Token 数量不足")
	ErrCurrencyUnsupported = infraerrors.New(http.StatusBadRequest, "TRADING_CURRENCY_UNSUPPORTED", "该支付通道币种暂不支持 Token 交易")
	ErrRateRequired        = infraerrors.New(http.StatusPreconditionFailed, "TRADING_EXCHANGE_RATE_REQUIRED", "请先配置交易 USD/CNY 汇率")
	ErrIdempotency         = infraerrors.New(http.StatusConflict, "TRADING_IDEMPOTENCY_CONFLICT", "幂等键已用于其他交易请求")
)
