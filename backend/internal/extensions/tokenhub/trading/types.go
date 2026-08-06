package trading

import "time"

const (
	listingActive    = "ACTIVE"
	listingClosing   = "CLOSING"
	listingSoldOut   = "SOLD_OUT"
	listingCancelled = "CANCELLED"
	listingRemoved   = "REMOVED"

	orderPending    = "PENDING_PAYMENT"
	orderProcessing = "PROCESSING"
	orderCompleted  = "COMPLETED"
	orderCancelled  = "CANCELLED"
	orderExpired    = "EXPIRED"
	orderFailed     = "FAILED"
)

type Settings struct {
	Enabled       bool      `json:"enabled"`
	SellerFeeRate string    `json:"seller_fee_rate"`
	USDToCNYRate  string    `json:"usd_to_cny_rate,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Listing struct {
	ID                int64      `json:"id"`
	ListingNo         string     `json:"listing_no"`
	SellerUserID      int64      `json:"seller_user_id,omitempty"`
	SellerDisplay     string     `json:"seller_display"`
	IsOwn             bool       `json:"is_own,omitempty"`
	TotalQuantity     string     `json:"total_quantity"`
	AvailableQuantity string     `json:"available_quantity"`
	ReservedQuantity  string     `json:"reserved_quantity"`
	SoldQuantity      string     `json:"sold_quantity"`
	ReleasedQuantity  string     `json:"released_quantity"`
	UnitPriceUSD      string     `json:"unit_price_usd"`
	SellerFeeRate     string     `json:"seller_fee_rate,omitempty"`
	Status            string     `json:"status"`
	CloseReason       string     `json:"close_reason,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	ClosedAt          *time.Time `json:"closed_at,omitempty"`
}

type Order struct {
	ID                   int64      `json:"id"`
	OrderNo              string     `json:"order_no"`
	ListingID            int64      `json:"listing_id"`
	BuyerUserID          int64      `json:"buyer_user_id,omitempty"`
	SellerUserID         int64      `json:"seller_user_id,omitempty"`
	Quantity             string     `json:"quantity"`
	UnitPriceUSD         string     `json:"unit_price_usd"`
	GrossAmountUSD       string     `json:"gross_amount_usd"`
	SellerFeeRate        string     `json:"seller_fee_rate"`
	SellerFeeUSD         string     `json:"seller_fee_usd"`
	SellerNetUSD         string     `json:"seller_net_usd"`
	PaymentMethod        string     `json:"payment_method"`
	PaymentOrderID       *int64     `json:"payment_order_id,omitempty"`
	ProviderCurrency     string     `json:"provider_currency,omitempty"`
	ExchangeRate         string     `json:"exchange_rate,omitempty"`
	GatewayBaseAmount    string     `json:"gateway_base_amount,omitempty"`
	Status               string     `json:"status"`
	ReservationExpiresAt *time.Time `json:"reservation_expires_at,omitempty"`
	CancelReason         string     `json:"cancel_reason,omitempty"`
	CompletedAt          *time.Time `json:"completed_at,omitempty"`
	CancelledAt          *time.Time `json:"cancelled_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type Event struct {
	ID          int64          `json:"id"`
	EventType   string         `json:"event_type"`
	ActorUserID *int64         `json:"actor_user_id,omitempty"`
	ActorRole   string         `json:"actor_role"`
	Detail      map[string]any `json:"detail"`
	CreatedAt   time.Time      `json:"created_at"`
}

type OrderDetail struct {
	Order
	Events []Event `json:"events"`
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Pages    int   `json:"pages"`
}

type Stats struct {
	ActiveListings int64  `json:"active_listings"`
	PendingOrders  int64  `json:"pending_orders"`
	CompletedToday int64  `json:"completed_today"`
	CompletedTotal int64  `json:"completed_total"`
	VolumeTodayUSD string `json:"volume_today_usd"`
	VolumeTotalUSD string `json:"volume_total_usd"`
	FeesTotalUSD   string `json:"fees_total_usd"`
}

type CreateListingInput struct{ Quantity, UnitPriceUSD, PaymentPassword, IdempotencyKey string }
type PurchaseInput struct{ Quantity, PaymentMethod, PaymentPassword, IdempotencyKey string }
type RequestMeta struct{ IP, UserAgent string }
