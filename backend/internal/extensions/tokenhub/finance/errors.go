package finance

import (
	"net/http"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrFinanceKeyRequired         = infraerrors.New(http.StatusServiceUnavailable, "FINANCE_KEY_REQUIRED", "资金功能尚未配置持久化加密密钥")
	ErrPaymentPasswordNotSet      = infraerrors.New(http.StatusPreconditionFailed, "PAYMENT_PASSWORD_NOT_SET", "请先设置支付密码")
	ErrPaymentPasswordAlreadySet  = infraerrors.New(http.StatusConflict, "PAYMENT_PASSWORD_ALREADY_SET", "支付密码已设置")
	ErrPaymentPasswordInvalid     = infraerrors.New(http.StatusBadRequest, "PAYMENT_PASSWORD_INVALID", "支付密码错误")
	ErrPaymentPasswordLocked      = infraerrors.New(http.StatusLocked, "PAYMENT_PASSWORD_LOCKED", "支付密码已锁定")
	ErrPaymentPasswordDisabled    = infraerrors.New(http.StatusForbidden, "PAYMENT_PASSWORD_DISABLED", "资金操作已被冻结")
	ErrPaymentPasswordRateLimited = infraerrors.New(http.StatusTooManyRequests, "PAYMENT_PASSWORD_RATE_LIMITED", "支付密码尝试过于频繁")
	ErrPaymentPasswordWeak        = infraerrors.New(http.StatusBadRequest, "PAYMENT_PASSWORD_WEAK", "请勿使用弱支付密码")
	ErrPaymentPasswordReused      = infraerrors.New(http.StatusBadRequest, "PAYMENT_PASSWORD_REUSED", "不能使用最近使用过的支付密码")
	ErrPaymentPasswordMismatch    = infraerrors.New(http.StatusBadRequest, "PAYMENT_PASSWORD_MISMATCH", "两次输入的支付密码不一致")
	ErrPaymentCodeInvalid         = infraerrors.New(http.StatusBadRequest, "PAYMENT_EMAIL_CODE_INVALID", "邮箱验证码无效或已过期")
	ErrPaymentCodeTooFrequent     = infraerrors.New(http.StatusTooManyRequests, "PAYMENT_EMAIL_CODE_TOO_FREQUENT", "验证码发送过于频繁")
	ErrPaymentCodeDailyLimit      = infraerrors.New(http.StatusTooManyRequests, "PAYMENT_EMAIL_CODE_DAILY_LIMIT", "今日支付密码验证码发送次数已达上限")
	ErrPaymentCodeAttempts        = infraerrors.New(http.StatusTooManyRequests, "PAYMENT_EMAIL_CODE_MAX_ATTEMPTS", "验证码错误次数过多，请重新获取")
	ErrPaymentPurposeInvalid      = infraerrors.New(http.StatusBadRequest, "PAYMENT_EMAIL_CODE_PURPOSE_INVALID", "验证码用途无效")
	ErrAllocationCooldown         = infraerrors.New(http.StatusForbidden, "ALLOCATION_COOLDOWN", "支付密码重置后暂时不能转入 Token 钱包")
	ErrWithdrawalCooldown         = infraerrors.New(http.StatusForbidden, "WITHDRAWAL_COOLDOWN", "支付密码重置后暂时不能提现")
	ErrWithdrawalDisabled         = infraerrors.New(http.StatusForbidden, "WITHDRAWAL_DISABLED", "人工提现功能暂未开启")
	ErrWithdrawalNotReady         = infraerrors.New(http.StatusServiceUnavailable, "WITHDRAWAL_NOT_READY", "提现凭证存储或备份尚未就绪")
	ErrWithdrawalRateUnavailable  = infraerrors.New(http.StatusServiceUnavailable, "WITHDRAWAL_RATE_UNAVAILABLE", "人民币提现汇率尚未配置")
	ErrWithdrawalRecipientInvalid = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_RECIPIENT_INVALID", "收款人真实姓名格式无效，请输入 2-64 个中文、英文字母或姓名常用符号")
	ErrWithdrawalLimit            = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_AMOUNT_LIMIT", "提现金额超出允许范围")
	ErrInsufficientCash           = infraerrors.New(http.StatusBadRequest, "CASH_BALANCE_NOT_ENOUGH", "资金钱包余额不足")
	ErrInsufficientToken          = infraerrors.New(http.StatusBadRequest, "TOKEN_BALANCE_NOT_ENOUGH", "Token 钱包余额不足")
	ErrInsufficientWithdrawable   = infraerrors.New(http.StatusBadRequest, "WITHDRAWABLE_BALANCE_NOT_ENOUGH", "可提现余额不足")
	ErrAmountInvalid              = infraerrors.New(http.StatusBadRequest, "AMOUNT_INVALID", "金额格式无效")
	ErrIdempotencyRequired        = infraerrors.New(http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "缺少幂等键")
	ErrIdempotencyConflict        = infraerrors.New(http.StatusConflict, "IDEMPOTENCY_CONFLICT", "幂等键对应的请求内容不一致")
	ErrCredentialChanged          = infraerrors.New(http.StatusConflict, "PAYMENT_CREDENTIAL_CHANGED", "支付密码已发生变化，请重新操作")
	ErrWithdrawalNotFound         = infraerrors.New(http.StatusNotFound, "WITHDRAWAL_NOT_FOUND", "提现申请不存在")
	ErrWithdrawalState            = infraerrors.New(http.StatusConflict, "WITHDRAWAL_STATE_INVALID", "当前提现状态不允许此操作")
	ErrEvidenceRequired           = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_EVIDENCE_REQUIRED", "确认付款成功前必须上传转账凭证")
	ErrEvidenceInvalid            = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_EVIDENCE_INVALID", "转账凭证文件无效")
	ErrEvidenceLimit              = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_EVIDENCE_LIMIT", "每次付款最多上传 5 份凭证")
	ErrPayoutOrderRequired        = infraerrors.New(http.StatusBadRequest, "ALIPAY_ORDER_NO_REQUIRED", "支付宝订单号不能为空")
	ErrPayoutOrderInvalid         = infraerrors.New(http.StatusBadRequest, "ALIPAY_ORDER_NO_INVALID", "支付宝订单号格式无效")
	ErrPayoutOrderDuplicate       = infraerrors.New(http.StatusConflict, "ALIPAY_ORDER_NO_DUPLICATE", "支付宝订单号已用于其他提现单")
	ErrPayoutTimeInvalid          = infraerrors.New(http.StatusBadRequest, "PAYOUT_TRANSFERRED_AT_INVALID", "转账时间无效")
)

var (
	ErrWithdrawalAccountKindInvalid = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_ACCOUNT_KIND_INVALID", "收款账号类型无效")
	ErrWithdrawalAlipayInvalid      = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_ALIPAY_INVALID", "支付宝账号格式无效，请输入 5-128 位字母、数字或 @ . _ + -")
	ErrWithdrawalMobileInvalid      = infraerrors.New(http.StatusBadRequest, "WITHDRAWAL_MOBILE_INVALID", "支付宝绑定手机号格式无效，请输入 11 位中国大陆手机号")
)
