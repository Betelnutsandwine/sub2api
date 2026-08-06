package finance

import "time"

const (
	walletCash  = "cash"
	walletToken = "token"

	withdrawalPendingReview = "PENDING_REVIEW"
	withdrawalCancelled     = "CANCELLED"
	withdrawalRejected      = "REJECTED"
	withdrawalApproved      = "APPROVED"
	withdrawalProcessing    = "PROCESSING"
	withdrawalFailed        = "FAILED"
	withdrawalUncertain     = "PAYMENT_UNCERTAIN"
	withdrawalSucceeded     = "SUCCEEDED"
)

type RequestMeta struct {
	IP        string
	UserAgent string
}

type PaymentPasswordStatus struct {
	IsSet                   bool       `json:"is_set"`
	Status                  string     `json:"status,omitempty"`
	IsLocked                bool       `json:"is_locked"`
	LockedUntil             *time.Time `json:"locked_until,omitempty"`
	AllocationCooldownUntil *time.Time `json:"allocation_cooldown_until,omitempty"`
	WithdrawalCooldownUntil *time.Time `json:"withdrawal_cooldown_until,omitempty"`
}

type WalletBalance struct {
	Available string `json:"available"`
	Frozen    string `json:"frozen"`
	Currency  string `json:"currency"`
}

type WalletSummary struct {
	Cash                   WalletBalance `json:"cash_wallet"`
	Token                  WalletBalance `json:"token_wallet"`
	Withdrawable           string        `json:"withdrawable_amount"`
	WithdrawalEnabled      bool          `json:"withdrawal_enabled"`
	WithdrawalCurrency     string        `json:"withdrawal_currency"`
	WithdrawalExchangeRate string        `json:"withdrawal_exchange_rate"`
	WithdrawalMinAmount    string        `json:"withdrawal_min_amount"`
	WithdrawalMaxAmount    string        `json:"withdrawal_max_amount"`
}

type WithdrawalSettings struct {
	Enabled        bool   `json:"enabled"`
	Currency       string `json:"currency"`
	WalletCurrency string `json:"wallet_currency"`
	ExchangeRate   string `json:"exchange_rate"`
}

type WalletTransaction struct {
	JournalNo         string    `json:"journal_no"`
	BusinessType      string    `json:"business_type"`
	BusinessReference string    `json:"business_reference"`
	WalletKind        string    `json:"wallet_kind"`
	BalanceBucket     string    `json:"balance_bucket"`
	Amount            string    `json:"amount"`
	AvailableAfter    string    `json:"available_after"`
	FrozenAfter       string    `json:"frozen_after"`
	PostedAt          time.Time `json:"posted_at"`
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Pages    int   `json:"pages"`
}

type AllocationInput struct {
	Amount          string
	PaymentPassword string
	IdempotencyKey  string
}

type AllocationResult struct {
	JournalNo string        `json:"journal_no"`
	Amount    string        `json:"amount"`
	Summary   WalletSummary `json:"wallets"`
}

type WithdrawalInput struct {
	Amount          string
	AccountKind     string
	AccountValue    string
	RecipientName   string
	PaymentPassword string
	IdempotencyKey  string
}

type Withdrawal struct {
	ID                  int64      `json:"id"`
	WithdrawalNo        string     `json:"withdrawal_no"`
	UserID              int64      `json:"user_id,omitempty"`
	Amount              string     `json:"amount"`
	FeeAmount           string     `json:"fee_amount"`
	Currency            string     `json:"currency"`
	WalletAmount        string     `json:"wallet_amount"`
	WalletCurrency      string     `json:"wallet_currency"`
	ExchangeRate        string     `json:"exchange_rate"`
	Status              string     `json:"status"`
	AccountKind         string     `json:"account_kind"`
	AccountValueMasked  string     `json:"account_value_masked"`
	RecipientNameMasked string     `json:"recipient_name_masked"`
	ReviewedBy          *int64     `json:"reviewed_by,omitempty"`
	PaidBy              *int64     `json:"paid_by,omitempty"`
	ReviewedAt          *time.Time `json:"reviewed_at,omitempty"`
	PaidAt              *time.Time `json:"paid_at,omitempty"`
	CompletedAt         *time.Time `json:"completed_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type WithdrawalDetail struct {
	Withdrawal
	Events   []WithdrawalEvent `json:"events"`
	Attempts []PayoutAttempt   `json:"payout_attempts"`
}

type WithdrawalEvent struct {
	ID          int64     `json:"id"`
	FromStatus  *string   `json:"from_status,omitempty"`
	ToStatus    string    `json:"to_status"`
	ActorUserID *int64    `json:"actor_user_id,omitempty"`
	ActorRole   string    `json:"actor_role"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

type PayoutAttempt struct {
	ID            int64      `json:"id"`
	AttemptNo     string     `json:"attempt_no"`
	Status        string     `json:"status"`
	AlipayOrderNo string     `json:"alipay_order_no,omitempty"`
	TransferredAt *time.Time `json:"transferred_at,omitempty"`
	Note          string     `json:"note"`
	CreatedBy     int64      `json:"created_by"`
	EvidenceCount int        `json:"evidence_count"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type RevealedRecipient struct {
	AccountKind   string `json:"account_kind"`
	AccountValue  string `json:"account_value"`
	RecipientName string `json:"recipient_name"`
}

type Evidence struct {
	ID           int64     `json:"id"`
	WithdrawalID int64     `json:"withdrawal_id"`
	AttemptID    int64     `json:"payout_attempt_id"`
	OriginalName string    `json:"original_name"`
	MediaType    string    `json:"media_type"`
	ByteSize     int64     `json:"byte_size"`
	SHA256       string    `json:"sha256"`
	CreatedAt    time.Time `json:"created_at"`
}
