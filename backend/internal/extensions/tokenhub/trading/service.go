package trading

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/finance"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const reservationSafetyWindow = 30 * time.Minute

type Service struct {
	db      *sql.DB
	finance *finance.Service
}

func NewService(db *sql.DB, financeService *finance.Service) *Service {
	return &Service{db: db, finance: financeService}
}

func parseDecimal(raw string, scale int32) (decimal.Decimal, error) {
	v, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || !v.IsPositive() || v.Exponent() < -scale || v.GreaterThan(decimal.New(1, 18)) {
		return decimal.Zero, ErrInvalidAmount
	}
	return v, nil
}

func amountString(v decimal.Decimal) string { return v.StringFixed(8) }
func rateString(v decimal.Decimal) string   { return v.StringFixed(4) }

func pagination(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	return page, size
}

func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	var out Settings
	var fee decimal.Decimal
	var rate sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT enabled,seller_fee_rate,usd_to_cny_rate::text,updated_at FROM tokenhub_trade_settings WHERE singleton=TRUE`).Scan(&out.Enabled, &fee, &rate, &out.UpdatedAt)
	if err != nil {
		return out, err
	}
	out.SellerFeeRate = rateString(fee)
	if rate.Valid {
		out.USDToCNYRate = rate.String
	}
	return out, nil
}

func (s *Service) UpdateSettings(ctx context.Context, adminID int64, enabled bool, feeRaw, exchangeRaw string) (Settings, error) {
	fee, err := decimal.NewFromString(strings.TrimSpace(feeRaw))
	if err != nil || fee.IsNegative() || !fee.LessThan(decimal.NewFromInt(100)) || fee.Exponent() < -4 {
		return Settings{}, ErrInvalidAmount
	}
	var exchange any
	if strings.TrimSpace(exchangeRaw) != "" {
		rate, parseErr := parseDecimal(exchangeRaw, 8)
		if parseErr != nil {
			return Settings{}, ErrInvalidAmount
		}
		exchange = rate
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tokenhub_trade_settings SET enabled=$1,seller_fee_rate=$2,usd_to_cny_rate=$3,updated_by=$4,updated_at=NOW() WHERE singleton=TRUE`, enabled, fee, exchange, adminID)
	if err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx)
}

func (s *Service) ensureEnabled(ctx context.Context) (Settings, error) {
	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return cfg, err
	}
	if !cfg.Enabled {
		return cfg, ErrDisabled
	}
	return cfg, nil
}

func (s *Service) CreateListing(ctx context.Context, userID int64, input CreateListingInput, meta RequestMeta) (Listing, error) {
	cfg, err := s.ensureEnabled(ctx)
	if err != nil {
		return Listing{}, err
	}
	quantity, err := parseDecimal(input.Quantity, 8)
	if err != nil {
		return Listing{}, err
	}
	price, err := parseDecimal(input.UnitPriceUSD, 8)
	if err != nil {
		return Listing{}, err
	}
	if quantity.Mul(price).Round(8).LessThan(decimal.NewFromInt(1).Div(decimal.NewFromInt(100))) {
		return Listing{}, ErrInvalidAmount
	}
	key := strings.TrimSpace(input.IdempotencyKey)
	if _, err = uuid.Parse(key); err != nil {
		return Listing{}, finance.ErrIdempotencyRequired
	}
	if existing, found, lookupErr := s.findListingByIdempotency(ctx, userID, key); lookupErr != nil || found {
		if lookupErr != nil {
			return Listing{}, lookupErr
		}
		if !decimal.RequireFromString(existing.TotalQuantity).Equal(quantity) || !decimal.RequireFromString(existing.UnitPriceUSD).Equal(price) {
			return Listing{}, ErrIdempotency
		}
		return existing, nil
	}
	version, err := s.finance.AuthorizeFundOperation(ctx, userID, input.PaymentPassword, finance.RequestMeta{IP: meta.IP, UserAgent: meta.UserAgent}, "trade_listing")
	if err != nil {
		return Listing{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Listing{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("trade_listing:%d:%s", userID, key)); err != nil {
		return Listing{}, err
	}
	var duplicateListingID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM tokenhub_trade_listings WHERE seller_user_id=$1 AND idempotency_key=$2`, userID, key).Scan(&duplicateListingID)
	if err == nil {
		_ = tx.Rollback()
		existing, getErr := s.GetListing(ctx, userID, duplicateListingID, false)
		if getErr != nil {
			return Listing{}, getErr
		}
		if !decimal.RequireFromString(existing.TotalQuantity).Equal(quantity) || !decimal.RequireFromString(existing.UnitPriceUSD).Equal(price) {
			return Listing{}, ErrIdempotency
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Listing{}, err
	}
	if err = s.finance.VerifyCredentialVersion(ctx, tx, userID, version); err != nil {
		return Listing{}, err
	}
	if err = ensureWallets(ctx, tx, userID); err != nil {
		return Listing{}, err
	}
	var tokenID int64
	var available, frozen decimal.Decimal
	if err = tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='token' FOR UPDATE`, userID).Scan(&tokenID, &available, &frozen); err != nil {
		return Listing{}, err
	}
	if available.LessThan(quantity) {
		return Listing{}, finance.ErrInsufficientToken
	}
	fee, err := decimal.NewFromString(cfg.SellerFeeRate)
	if err != nil {
		fee = decimal.Zero
	}
	var journalID int64
	journalNo := uuid.New()
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,idempotency_key,metadata) VALUES($1,$2,'trade_listing_freeze',$3,$4,jsonb_build_object('quantity',$5::text,'unit_price_usd',$6::text,'credential_version',$7::integer)) RETURNING id`, journalNo, userID, "trade_listing:"+key, key, amountString(quantity), amountString(price), version).Scan(&journalID); err != nil {
		return Listing{}, err
	}
	availableAfter, frozenAfter := available.Sub(quantity), frozen.Add(quantity)
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, availableAfter, frozenAfter, tokenID); err != nil {
		return Listing{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after) VALUES($1,$2,'available',$3,$4,$5),($1,$2,'frozen',$6,$4,$5)`, journalID, tokenID, quantity.Neg(), availableAfter, frozenAfter, quantity); err != nil {
		return Listing{}, err
	}
	var listingID int64
	listingNo := uuid.New()
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_trade_listings(listing_no,seller_user_id,total_quantity,available_quantity,unit_price_usd,seller_fee_rate,status,idempotency_key,freeze_journal_id) VALUES($1,$2,$3,$3,$4,$5,'ACTIVE',$6,$7) RETURNING id`, listingNo, userID, quantity, price, fee, key, journalID).Scan(&listingID); err != nil {
		return Listing{}, err
	}
	remaining := quantity
	rows, err := tx.QueryContext(ctx, `SELECT l.id,l.token_remaining-COALESCE((SELECT SUM(ll.remaining_quantity) FROM tokenhub_trade_listing_lots ll JOIN tokenhub_trade_listings x ON x.id=ll.listing_id WHERE ll.fund_lot_id=l.id AND x.status IN('ACTIVE','CLOSING')),0) AS free_quantity FROM tokenhub_wallet_fund_lots l WHERE l.user_id=$1 AND l.token_remaining>0 ORDER BY l.created_at,l.id FOR UPDATE`, userID)
	if err != nil {
		return Listing{}, err
	}
	type availableLot struct {
		id     int64
		amount decimal.Decimal
	}
	lots := make([]availableLot, 0)
	for rows.Next() {
		var lot availableLot
		if err = rows.Scan(&lot.id, &lot.amount); err != nil {
			_ = rows.Close()
			return Listing{}, err
		}
		lots = append(lots, lot)
	}
	if err = rows.Close(); err != nil {
		return Listing{}, err
	}
	for _, lot := range lots {
		if !remaining.IsPositive() {
			break
		}
		if !lot.amount.IsPositive() {
			continue
		}
		take := decimal.Min(lot.amount, remaining)
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_trade_listing_lots(listing_id,fund_lot_id,frozen_quantity,remaining_quantity) VALUES($1,$2,$3,$3)`, listingID, lot.id, take); err != nil {
			return Listing{}, err
		}
		remaining = remaining.Sub(take)
	}
	if remaining.IsPositive() {
		return Listing{}, finance.ErrInsufficientToken
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, availableAfter, frozenAfter, userID); err != nil {
		return Listing{}, err
	}
	if err = insertEvent(ctx, tx, &listingID, nil, "LISTING_CREATED", userID, "user", map[string]any{"quantity": amountString(quantity), "unit_price_usd": amountString(price)}); err != nil {
		return Listing{}, err
	}
	if err = tx.Commit(); err != nil {
		return Listing{}, err
	}
	s.finance.InvalidateBalanceCache(ctx, userID)
	return s.GetListing(ctx, userID, listingID, false)
}

func (s *Service) findListingByIdempotency(ctx context.Context, userID int64, key string) (Listing, bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM tokenhub_trade_listings WHERE seller_user_id=$1 AND idempotency_key=$2`, userID, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Listing{}, false, nil
	}
	if err != nil {
		return Listing{}, false, err
	}
	v, err := s.GetListing(ctx, userID, id, false)
	return v, true, err
}

func ensureWallets(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, userID int64) error {
	_, err := exec.ExecContext(ctx, `INSERT INTO tokenhub_wallet_accounts(owner_user_id,account_kind,currency) VALUES($1,'cash','CNY'),($1,'token','CNY') ON CONFLICT(owner_user_id,account_kind,currency) WHERE owner_user_id IS NOT NULL DO NOTHING`, userID)
	return err
}

func insertEvent(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, listingID, orderID *int64, event string, actor int64, role string, detail map[string]any) error {
	body, _ := json.Marshal(detail)
	var actorValue any
	if actor > 0 {
		actorValue = actor
	}
	_, err := exec.ExecContext(ctx, `INSERT INTO tokenhub_trade_events(listing_id,trade_order_id,event_type,actor_user_id,actor_role,detail) VALUES($1,$2,$3,$4,$5,$6)`, listingID, orderID, event, actorValue, role, body)
	return err
}

const listingSelect = `SELECT l.id,l.listing_no::text,l.seller_user_id,
COALESCE(NULLIF(u.username,''),'用户'||l.seller_user_id::text),l.total_quantity,l.available_quantity,
l.reserved_quantity,l.sold_quantity,l.released_quantity,l.unit_price_usd,l.seller_fee_rate,l.status,
l.close_reason,l.created_at,l.updated_at,l.closed_at FROM tokenhub_trade_listings l JOIN users u ON u.id=l.seller_user_id`

func scanListing(scanner interface{ Scan(...any) error }, admin bool) (Listing, error) {
	var v Listing
	var total, available, reserved, sold, released, price, fee decimal.Decimal
	err := scanner.Scan(&v.ID, &v.ListingNo, &v.SellerUserID, &v.SellerDisplay, &total, &available, &reserved, &sold, &released, &price, &fee, &v.Status, &v.CloseReason, &v.CreatedAt, &v.UpdatedAt, &v.ClosedAt)
	if err != nil {
		return v, err
	}
	v.TotalQuantity = amountString(total)
	v.AvailableQuantity = amountString(available)
	v.ReservedQuantity = amountString(reserved)
	v.SoldQuantity = amountString(sold)
	v.ReleasedQuantity = amountString(released)
	v.UnitPriceUSD = amountString(price)
	v.SellerFeeRate = rateString(fee)
	if !admin {
		hideListingSeller(&v)
	}
	return v, nil
}

func hideListingSeller(v *Listing) {
	if v == nil {
		return
	}
	v.SellerUserID = 0
	v.SellerFeeRate = ""
	if runes := []rune(v.SellerDisplay); len(runes) > 1 {
		v.SellerDisplay = string(runes[0]) + "***"
	}
}

func (s *Service) GetListing(ctx context.Context, userID, id int64, admin bool) (Listing, error) {
	v, err := scanListing(s.db.QueryRowContext(ctx, listingSelect+` WHERE l.id=$1`, id), true)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrListingNotFound
	}
	if err != nil {
		return v, err
	}
	if !admin && v.SellerUserID != userID {
		if v.Status != listingActive {
			return Listing{}, ErrListingNotFound
		}
		hideListingSeller(&v)
	}
	return v, nil
}

func (s *Service) ListMarket(ctx context.Context, userID int64, page, size int, sortBy string) (Page[Listing], error) {
	page, size = pagination(page, size)
	_ = s.releaseExpired(ctx)
	orderBy := "l.unit_price_usd ASC,l.created_at ASC,l.id ASC"
	if sortBy == "newest" {
		orderBy = "l.created_at DESC,l.id DESC"
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokenhub_trade_listings WHERE status='ACTIVE' AND available_quantity>0`).Scan(&total); err != nil {
		return Page[Listing]{}, err
	}
	rows, err := s.db.QueryContext(ctx, listingSelect+` WHERE l.status='ACTIVE' AND l.available_quantity>0 ORDER BY `+orderBy+` LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return Page[Listing]{}, err
	}
	defer rows.Close()
	items := make([]Listing, 0, size)
	for rows.Next() {
		v, e := scanListing(rows, true)
		if e != nil {
			return Page[Listing]{}, e
		}
		v.IsOwn = v.SellerUserID == userID
		hideListingSeller(&v)
		items = append(items, v)
	}
	return Page[Listing]{Items: items, Total: total, Page: page, PageSize: size, Pages: max(1, int(math.Ceil(float64(total)/float64(size))))}, rows.Err()
}

func (s *Service) ListListings(ctx context.Context, userID int64, status string, page, size int, admin bool) (Page[Listing], error) {
	page, size = pagination(page, size)
	_ = s.releaseExpired(ctx)
	where := " WHERE 1=1"
	args := []any{}
	if !admin {
		args = append(args, userID)
		where += fmt.Sprintf(" AND l.seller_user_id=$%d", len(args))
	}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.ToUpper(strings.TrimSpace(status)))
		where += fmt.Sprintf(" AND l.status=$%d", len(args))
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokenhub_trade_listings l`+where, args...).Scan(&total); err != nil {
		return Page[Listing]{}, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := s.db.QueryContext(ctx, listingSelect+where+fmt.Sprintf(" ORDER BY l.created_at DESC,l.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return Page[Listing]{}, err
	}
	defer rows.Close()
	items := make([]Listing, 0, size)
	for rows.Next() {
		v, e := scanListing(rows, admin || userID > 0)
		if e != nil {
			return Page[Listing]{}, e
		}
		items = append(items, v)
	}
	return Page[Listing]{Items: items, Total: total, Page: page, PageSize: size, Pages: max(1, int(math.Ceil(float64(total)/float64(size))))}, rows.Err()
}

func (s *Service) CancelListing(ctx context.Context, actorID, listingID int64, admin bool, reason string) (Listing, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Listing{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var sellerID int64
	var available, reserved, released decimal.Decimal
	var status string
	err = tx.QueryRowContext(ctx, `SELECT seller_user_id,available_quantity,reserved_quantity,released_quantity,status FROM tokenhub_trade_listings WHERE id=$1 FOR UPDATE`, listingID).Scan(&sellerID, &available, &reserved, &released, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return Listing{}, ErrListingNotFound
	}
	if err != nil {
		return Listing{}, err
	}
	if !admin && sellerID != actorID {
		return Listing{}, ErrListingNotFound
	}
	if status != listingActive {
		return Listing{}, ErrListingState
	}
	target := listingClosing
	if reserved.IsZero() {
		if admin {
			target = listingRemoved
		} else {
			target = listingCancelled
		}
	}
	var journalID any
	if available.IsPositive() {
		jid, e := s.releaseListingTokens(ctx, tx, listingID, sellerID, available, "trade_listing_release", fmt.Sprintf("trade_listing:%d:close", listingID))
		if e != nil {
			return Listing{}, e
		}
		journalID = jid
	}
	_, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_listings SET available_quantity=0,released_quantity=$1,status=$2::text,release_journal_id=COALESCE($3,release_journal_id),close_reason=$4,closed_at=CASE WHEN $2::text IN('CANCELLED','REMOVED') THEN NOW() ELSE closed_at END,updated_at=NOW() WHERE id=$5`, released.Add(available), target, journalID, strings.TrimSpace(reason), listingID)
	if err != nil {
		return Listing{}, err
	}
	role := "user"
	event := "LISTING_CANCELLED"
	if admin {
		role = "admin"
		event = "LISTING_REMOVED"
	}
	if err = insertEvent(ctx, tx, &listingID, nil, event, actorID, role, map[string]any{"reason": strings.TrimSpace(reason)}); err != nil {
		return Listing{}, err
	}
	if err = tx.Commit(); err != nil {
		return Listing{}, err
	}
	s.finance.InvalidateBalanceCache(ctx, sellerID)
	return s.GetListing(ctx, sellerID, listingID, true)
}

func (s *Service) releaseListingTokens(ctx context.Context, tx *sql.Tx, listingID, userID int64, quantity decimal.Decimal, businessType, reference string) (int64, error) {
	if err := ensureWallets(ctx, tx, userID); err != nil {
		return 0, err
	}
	var accountID int64
	var available, frozen decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind='token' FOR UPDATE`, userID).Scan(&accountID, &available, &frozen); err != nil {
		return 0, err
	}
	if frozen.LessThan(quantity) {
		return 0, fmt.Errorf("trade frozen token invariant violated")
	}
	var journalID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata) VALUES($1,$2,$3,$4,jsonb_build_object('quantity',$5::text)) RETURNING id`, uuid.New(), userID, businessType, reference, amountString(quantity)).Scan(&journalID); err != nil {
		return 0, err
	}
	afterAvailable, afterFrozen := available.Add(quantity), frozen.Sub(quantity)
	if _, err := tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, accountID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after) VALUES($1,$2,'frozen',$3,$4,$5),($1,$2,'available',$6,$4,$5)`, journalID, accountID, quantity.Neg(), afterAvailable, afterFrozen, quantity); err != nil {
		return 0, err
	}
	remaining := quantity
	rows, err := tx.QueryContext(ctx, `SELECT fund_lot_id,remaining_quantity FROM tokenhub_trade_listing_lots WHERE listing_id=$1 AND remaining_quantity>0 ORDER BY fund_lot_id DESC FOR UPDATE`, listingID)
	if err != nil {
		return 0, err
	}
	type frozenLot struct {
		id     int64
		amount decimal.Decimal
	}
	lots := make([]frozenLot, 0)
	for rows.Next() {
		var lot frozenLot
		if err = rows.Scan(&lot.id, &lot.amount); err != nil {
			_ = rows.Close()
			return 0, err
		}
		lots = append(lots, lot)
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	for _, lot := range lots {
		if !remaining.IsPositive() {
			break
		}
		take := decimal.Min(lot.amount, remaining)
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_listing_lots SET remaining_quantity=remaining_quantity-$1 WHERE listing_id=$2 AND fund_lot_id=$3`, take, listingID, lot.id); err != nil {
			return 0, err
		}
		remaining = remaining.Sub(take)
	}
	if remaining.IsPositive() {
		return 0, fmt.Errorf("trade listing lot invariant violated")
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, afterAvailable, afterFrozen, userID); err != nil {
		return 0, err
	}
	return journalID, nil
}

func (s *Service) PreparePurchase(ctx context.Context, buyerID, listingID int64, input PurchaseInput, meta RequestMeta) (Order, error) {
	if _, err := s.ensureEnabled(ctx); err != nil {
		return Order{}, err
	}
	quantity, err := parseDecimal(input.Quantity, 8)
	if err != nil {
		return Order{}, err
	}
	method := strings.TrimSpace(input.PaymentMethod)
	if method != "cash_wallet" && !strings.HasPrefix(method, "online:") {
		return Order{}, ErrInvalidAmount
	}
	key := strings.TrimSpace(input.IdempotencyKey)
	if _, err = uuid.Parse(key); err != nil {
		return Order{}, finance.ErrIdempotencyRequired
	}
	if existing, found, e := s.findOrderByIdempotency(ctx, buyerID, key); e != nil || found {
		if e != nil {
			return Order{}, e
		}
		if existing.ListingID != listingID || existing.PaymentMethod != method || !decimal.RequireFromString(existing.Quantity).Equal(quantity) {
			return Order{}, ErrIdempotency
		}
		return existing, nil
	}
	credentialVersion := 0
	if method == "cash_wallet" {
		credentialVersion, err = s.finance.AuthorizeFundOperation(ctx, buyerID, input.PaymentPassword, finance.RequestMeta{IP: meta.IP, UserAgent: meta.UserAgent}, "trade_purchase")
		if err != nil {
			return Order{}, err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("trade_purchase:%d:%s", buyerID, key)); err != nil {
		return Order{}, err
	}
	var duplicateOrderID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM tokenhub_trade_orders WHERE buyer_user_id=$1 AND idempotency_key=$2`, buyerID, key).Scan(&duplicateOrderID)
	if err == nil {
		_ = tx.Rollback()
		existing, getErr := s.GetOrder(ctx, buyerID, duplicateOrderID, false)
		if getErr != nil {
			return Order{}, getErr
		}
		if existing.ListingID != listingID || existing.PaymentMethod != method || !decimal.RequireFromString(existing.Quantity).Equal(quantity) {
			return Order{}, ErrIdempotency
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Order{}, err
	}
	var sellerID int64
	var available, reserved, price, feeRate decimal.Decimal
	var listingStatus string
	err = tx.QueryRowContext(ctx, `SELECT seller_user_id,available_quantity,reserved_quantity,unit_price_usd,seller_fee_rate,status FROM tokenhub_trade_listings WHERE id=$1 FOR UPDATE`, listingID).Scan(&sellerID, &available, &reserved, &price, &feeRate, &listingStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrListingNotFound
	}
	if err != nil {
		return Order{}, err
	}
	if listingStatus != listingActive {
		return Order{}, ErrListingState
	}
	if sellerID == buyerID {
		return Order{}, ErrSelfPurchase
	}
	if available.LessThan(quantity) {
		return Order{}, ErrInsufficientListing
	}
	gross := quantity.Mul(price).Round(8)
	if gross.LessThan(decimal.NewFromInt(1).Div(decimal.NewFromInt(100))) {
		return Order{}, ErrInvalidAmount
	}
	fee := gross.Mul(feeRate).Div(decimal.NewFromInt(100)).Round(8)
	net := gross.Sub(fee)
	if !net.IsPositive() {
		return Order{}, ErrInvalidAmount
	}
	if method == "cash_wallet" {
		if err = s.finance.VerifyCredentialVersion(ctx, tx, buyerID, credentialVersion); err != nil {
			return Order{}, err
		}
	}
	orderNo := uuid.New()
	expires := time.Now().Add(45 * time.Minute)
	status := orderPending
	var orderID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_trade_orders(order_no,listing_id,buyer_user_id,seller_user_id,quantity,unit_price_usd,gross_amount_usd,seller_fee_rate,seller_fee_usd,seller_net_usd,payment_method,status,idempotency_key,reservation_expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id`, orderNo, listingID, buyerID, sellerID, quantity, price, gross, feeRate, fee, net, method, status, key, expires).Scan(&orderID)
	if err != nil {
		return Order{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_listings SET available_quantity=available_quantity-$1,reserved_quantity=reserved_quantity+$1,updated_at=NOW() WHERE id=$2`, quantity, listingID); err != nil {
		return Order{}, err
	}
	if err = insertEvent(ctx, tx, &listingID, &orderID, "ORDER_RESERVED", buyerID, "user", map[string]any{"quantity": amountString(quantity), "payment_method": method}); err != nil {
		return Order{}, err
	}
	if method == "cash_wallet" {
		if err = s.settleTradeTx(ctx, tx, orderID, "cash_wallet"); err != nil {
			return Order{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Order{}, err
	}
	s.finance.InvalidateBalanceCache(ctx, buyerID)
	s.finance.InvalidateBalanceCache(ctx, sellerID)
	return s.GetOrder(ctx, buyerID, orderID, false)
}

func (s *Service) findOrderByIdempotency(ctx context.Context, userID int64, key string) (Order, bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM tokenhub_trade_orders WHERE buyer_user_id=$1 AND idempotency_key=$2`, userID, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, false, nil
	}
	if err != nil {
		return Order{}, false, err
	}
	v, e := s.GetOrder(ctx, userID, id, false)
	return v, true, e
}

func (s *Service) AttachPayment(ctx context.Context, buyerID, tradeOrderID, paymentOrderID int64, currency string, rate, gateway decimal.Decimal, expires time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE tokenhub_trade_orders SET payment_order_id=$1,provider_currency=$2,exchange_rate=$3,gateway_base_amount=$4,reservation_expires_at=$5,updated_at=NOW() WHERE id=$6 AND buyer_user_id=$7 AND status IN('PENDING_PAYMENT','COMPLETED') AND payment_method LIKE 'online:%'`, paymentOrderID, strings.ToUpper(currency), nullablePositive(rate), gateway, expires.Add(reservationSafetyWindow), tradeOrderID, buyerID)
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return ErrOrderState
	}
	return nil
}

func nullablePositive(v decimal.Decimal) any {
	if v.IsPositive() {
		return v
	}
	return nil
}

func (s *Service) FailOnlineOrder(ctx context.Context, buyerID, orderID int64, reason string) error {
	var paymentOrderID sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT payment_order_id FROM tokenhub_trade_orders WHERE id=$1 AND buyer_user_id=$2`, orderID, buyerID).Scan(&paymentOrderID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOrderNotFound
	}
	if err != nil {
		return err
	}
	if paymentOrderID.Valid {
		_, err = s.db.ExecContext(ctx, `UPDATE tokenhub_trade_orders SET cancel_reason=$1,updated_at=NOW() WHERE id=$2 AND status='PENDING_PAYMENT'`, strings.TrimSpace(reason), orderID)
		return err
	}
	return s.cancelOrder(ctx, buyerID, orderID, orderFailed, reason, false)
}
func (s *Service) CancelOrder(ctx context.Context, buyerID, orderID int64) error {
	return s.cancelOrder(ctx, buyerID, orderID, orderCancelled, "buyer_cancelled", false)
}

func (s *Service) cancelOrder(ctx context.Context, actorID, orderID int64, target, reason string, admin bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var listingID, buyerID int64
	var quantity decimal.Decimal
	var status string
	var paymentOrderID sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT listing_id,buyer_user_id,quantity,status,payment_order_id FROM tokenhub_trade_orders WHERE id=$1 FOR UPDATE`, orderID).Scan(&listingID, &buyerID, &quantity, &status, &paymentOrderID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOrderNotFound
	}
	if err != nil {
		return err
	}
	if !admin && buyerID != actorID {
		return ErrOrderNotFound
	}
	if status != orderPending {
		return ErrOrderState
	}
	if paymentOrderID.Valid {
		var paymentStatus string
		var paidAt sql.NullTime
		if err = tx.QueryRowContext(ctx, `SELECT status,paid_at FROM payment_orders WHERE id=$1`, paymentOrderID.Int64).Scan(&paymentStatus, &paidAt); err != nil {
			return err
		}
		if paymentBlocksTradeRelease(paymentStatus, paidAt.Valid) {
			return ErrOrderState
		}
	}
	if err = s.releaseReservationTx(ctx, tx, listingID, quantity); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_orders SET status=$1,cancel_reason=$2,cancelled_at=NOW(),updated_at=NOW() WHERE id=$3`, target, strings.TrimSpace(reason), orderID)
	if err != nil {
		return err
	}
	role := "user"
	if admin {
		role = "admin"
	}
	if err = insertEvent(ctx, tx, &listingID, &orderID, "ORDER_"+target, actorID, role, map[string]any{"reason": reason}); err != nil {
		return err
	}
	return tx.Commit()
}

func paymentBlocksTradeRelease(status string, wasPaid bool) bool {
	return wasPaid || status == payment.OrderStatusPaid || status == payment.OrderStatusRecharging || status == payment.OrderStatusCompleted
}

func (s *Service) releaseReservationTx(ctx context.Context, tx *sql.Tx, listingID int64, quantity decimal.Decimal) error {
	var status string
	var reserved decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT status,reserved_quantity FROM tokenhub_trade_listings WHERE id=$1 FOR UPDATE`, listingID).Scan(&status, &reserved); err != nil {
		return err
	}
	if reserved.LessThan(quantity) {
		return fmt.Errorf("trade reservation invariant violated")
	}
	if status == listingActive {
		_, err := tx.ExecContext(ctx, `UPDATE tokenhub_trade_listings SET reserved_quantity=reserved_quantity-$1,available_quantity=available_quantity+$1,updated_at=NOW() WHERE id=$2`, quantity, listingID)
		return err
	}
	newReserved := reserved.Sub(quantity)
	target := status
	if newReserved.IsZero() {
		if status == listingClosing {
			var removed bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tokenhub_trade_events WHERE listing_id=$1 AND event_type='LISTING_REMOVED')`, listingID).Scan(&removed); err != nil {
				return err
			}
			if removed {
				target = listingRemoved
			} else {
				target = listingCancelled
			}
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE tokenhub_trade_listings SET reserved_quantity=$1,released_quantity=released_quantity+$2,status=$3::text,closed_at=CASE WHEN $3::text IN('CANCELLED','REMOVED') THEN NOW() ELSE closed_at END,updated_at=NOW() WHERE id=$4`, newReserved, quantity, target, listingID)
	if err != nil {
		return err
	}
	// Closing listings retain only reserved lots. When a reservation is cancelled
	// its frozen Token can now be released to the seller.
	var sellerID int64
	if err = tx.QueryRowContext(ctx, `SELECT seller_user_id FROM tokenhub_trade_listings WHERE id=$1`, listingID).Scan(&sellerID); err != nil {
		return err
	}
	_, err = s.releaseListingTokens(ctx, tx, listingID, sellerID, quantity, "trade_reservation_release", fmt.Sprintf("trade_order_release:%d:%s", listingID, uuid.NewString()))
	return err
}

type walletState struct {
	cashID, tokenID                                        int64
	cashAvailable, cashFrozen, tokenAvailable, tokenFrozen decimal.Decimal
}

func loadWallets(ctx context.Context, tx *sql.Tx, userID int64) (walletState, error) {
	var out walletState
	if err := ensureWallets(ctx, tx, userID); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,account_kind,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id=$1 AND account_kind IN('cash','token') ORDER BY account_kind FOR UPDATE`, userID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind string
		var available, frozen decimal.Decimal
		if err = rows.Scan(&id, &kind, &available, &frozen); err != nil {
			return out, err
		}
		if kind == "cash" {
			out.cashID, out.cashAvailable, out.cashFrozen = id, available, frozen
		} else {
			out.tokenID, out.tokenAvailable, out.tokenFrozen = id, available, frozen
		}
	}
	return out, rows.Err()
}

func (s *Service) settleTradeTx(ctx context.Context, tx *sql.Tx, orderID int64, source string) error {
	var listingID, buyerID, sellerID int64
	var quantity, gross, fee, net decimal.Decimal
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT listing_id,buyer_user_id,seller_user_id,quantity,gross_amount_usd,seller_fee_usd,seller_net_usd,status FROM tokenhub_trade_orders WHERE id=$1 FOR UPDATE`, orderID).Scan(&listingID, &buyerID, &sellerID, &quantity, &gross, &fee, &net, &status); err != nil {
		return err
	}
	if status == orderCompleted {
		return nil
	}
	if status != orderPending && status != orderProcessing {
		return ErrOrderState
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("trade_settlement:%d", listingID)); err != nil {
		return err
	}
	var listingStatus string
	var available, reserved, sold decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT status,available_quantity,reserved_quantity,sold_quantity FROM tokenhub_trade_listings WHERE id=$1 FOR UPDATE`, listingID).Scan(&listingStatus, &available, &reserved, &sold); err != nil {
		return err
	}
	if reserved.LessThan(quantity) {
		return fmt.Errorf("trade reserved quantity invariant violated")
	}
	firstID, secondID := buyerID, sellerID
	if firstID > secondID {
		firstID, secondID = secondID, firstID
	}
	first, e := loadWallets(ctx, tx, firstID)
	if e != nil {
		return e
	}
	second, e := loadWallets(ctx, tx, secondID)
	if e != nil {
		return e
	}
	buyer, seller := first, second
	if firstID != buyerID {
		buyer, seller = second, first
	}
	if seller.tokenFrozen.LessThan(quantity) {
		return finance.ErrInsufficientToken
	}
	if source == "cash_wallet" && buyer.cashAvailable.LessThan(gross) {
		return finance.ErrInsufficientCash
	}
	var feeID int64
	var feeAvailable, feeFrozen decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL AND account_kind='fee' FOR UPDATE`).Scan(&feeID, &feeAvailable, &feeFrozen); err != nil {
		return err
	}
	clearingID := int64(0)
	clearingAvailable, clearingFrozen := decimal.Zero, decimal.Zero
	if source != "cash_wallet" {
		if err := tx.QueryRowContext(ctx, `SELECT id,available_balance,frozen_balance FROM tokenhub_wallet_accounts WHERE owner_user_id IS NULL AND account_kind='payment_clearing' FOR UPDATE`).Scan(&clearingID, &clearingAvailable, &clearingFrozen); err != nil {
			return err
		}
	}
	// Transfer the Token leg.
	var tokenJournalID int64
	reference := fmt.Sprintf("trade_order:%d", orderID)
	if err := tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata) VALUES($1,$2,'trade_token_settlement',$3,jsonb_build_object('quantity',$4::text,'buyer_user_id',$5::text,'seller_user_id',$6::text)) RETURNING id`, uuid.New(), buyerID, reference, amountString(quantity), buyerID, sellerID).Scan(&tokenJournalID); err != nil {
		return err
	}
	buyerTokenAfter := buyer.tokenAvailable.Add(quantity)
	sellerFrozenAfter := seller.tokenFrozen.Sub(quantity)
	if _, err := tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, buyerTokenAfter, buyer.tokenID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET frozen_balance=$1,updated_at=NOW() WHERE id=$2`, sellerFrozenAfter, seller.tokenID); err != nil {
		return err
	}
	var buyerTokenLotID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_fund_lots(user_id,source_type,source_reference,original_amount,token_remaining,withdrawable) VALUES($1,'trade_purchase',$2,$3,$3,FALSE) RETURNING id`, buyerID, reference+":buyer_token", quantity).Scan(&buyerTokenLotID); err != nil {
		return err
	}
	remaining := quantity
	lotRows, err := tx.QueryContext(ctx, `SELECT ll.fund_lot_id,ll.remaining_quantity FROM tokenhub_trade_listing_lots ll WHERE ll.listing_id=$1 AND ll.remaining_quantity>0 ORDER BY ll.fund_lot_id FOR UPDATE`, listingID)
	if err != nil {
		return err
	}
	type settlementLot struct {
		id     int64
		amount decimal.Decimal
	}
	settlementLots := make([]settlementLot, 0)
	for lotRows.Next() {
		var lot settlementLot
		if err = lotRows.Scan(&lot.id, &lot.amount); err != nil {
			_ = lotRows.Close()
			return err
		}
		settlementLots = append(settlementLots, lot)
	}
	if err = lotRows.Close(); err != nil {
		return err
	}
	for _, lot := range settlementLots {
		if !remaining.IsPositive() {
			break
		}
		take := decimal.Min(lot.amount, remaining)
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_listing_lots SET remaining_quantity=remaining_quantity-$1 WHERE listing_id=$2 AND fund_lot_id=$3`, take, listingID, lot.id); err != nil {
			return err
		}
		result, updateErr := tx.ExecContext(ctx, `UPDATE tokenhub_wallet_fund_lots SET token_remaining=token_remaining-$1,updated_at=NOW() WHERE id=$2 AND token_remaining>=$1`, take, lot.id)
		if updateErr != nil {
			return updateErr
		}
		affected, updateErr := result.RowsAffected()
		if updateErr != nil {
			return updateErr
		}
		if affected != 1 {
			return fmt.Errorf("trade source fund lot invariant violated")
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id) VALUES($1,$2,'frozen',$3,$4,$5,$6)`, tokenJournalID, seller.tokenID, take.Neg(), seller.tokenAvailable, sellerFrozenAfter, lot.id); err != nil {
			return err
		}
		remaining = remaining.Sub(take)
	}
	if remaining.IsPositive() {
		return fmt.Errorf("trade listing lot settlement invariant violated")
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id) VALUES($1,$2,'available',$3,$4,$5,$6)`, tokenJournalID, buyer.tokenID, quantity, buyerTokenAfter, buyer.tokenFrozen, buyerTokenLotID); err != nil {
		return err
	}
	// Transfer the cash leg. Online payments debit the external payment clearing
	// account; wallet purchases debit the buyer's cash wallet and its fund lots.
	var cashJournalID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_journals(journal_no,user_id,business_type,business_reference,metadata) VALUES($1,$2,'trade_cash_settlement',$3,jsonb_build_object('gross',$4::text,'fee',$5::text,'net',$6::text,'source',$7::text)) RETURNING id`, uuid.New(), sellerID, reference, amountString(gross), amountString(fee), amountString(net), source).Scan(&cashJournalID); err != nil {
		return err
	}
	sellerCashAfter := seller.cashAvailable.Add(net)
	feeAfter := feeAvailable.Add(fee)
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, sellerCashAfter, seller.cashID); err != nil {
		return err
	}
	if fee.IsPositive() {
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, feeAfter, feeID); err != nil {
			return err
		}
	}
	var sellerCashLotID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO tokenhub_wallet_fund_lots(user_id,source_type,source_reference,original_amount,cash_remaining,withdrawable) VALUES($1,'trade_sale',$2,$3,$3,TRUE) RETURNING id`, sellerID, reference+":seller_cash", net).Scan(&sellerCashLotID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id) VALUES($1,$2,'available',$3,$4,$5,$6)`, cashJournalID, seller.cashID, net, sellerCashAfter, seller.cashFrozen, sellerCashLotID); err != nil {
		return err
	}
	if fee.IsPositive() {
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after) VALUES($1,$2,'available',$3,$4,$5)`, cashJournalID, feeID, fee, feeAfter, feeFrozen); err != nil {
			return err
		}
	}
	if source == "cash_wallet" {
		buyerCashAfter := buyer.cashAvailable.Sub(gross)
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, buyerCashAfter, buyer.cashID); err != nil {
			return err
		}
		left := gross
		rows, err := tx.QueryContext(ctx, `SELECT id,cash_remaining FROM tokenhub_wallet_fund_lots WHERE user_id=$1 AND cash_remaining>0 ORDER BY created_at,id FOR UPDATE`, buyerID)
		if err != nil {
			return err
		}
		type cashLot struct {
			id     int64
			amount decimal.Decimal
		}
		cashLots := make([]cashLot, 0)
		for rows.Next() {
			var lot cashLot
			if err = rows.Scan(&lot.id, &lot.amount); err != nil {
				_ = rows.Close()
				return err
			}
			cashLots = append(cashLots, lot)
		}
		if err = rows.Close(); err != nil {
			return err
		}
		for _, lot := range cashLots {
			if !left.IsPositive() {
				break
			}
			take := decimal.Min(lot.amount, left)
			if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_fund_lots SET cash_remaining=cash_remaining-$1,updated_at=NOW() WHERE id=$2`, take, lot.id); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after,fund_lot_id) VALUES($1,$2,'available',$3,$4,$5,$6)`, cashJournalID, buyer.cashID, take.Neg(), buyerCashAfter, buyer.cashFrozen, lot.id); err != nil {
				return err
			}
			left = left.Sub(take)
		}
		if left.IsPositive() {
			return finance.ErrInsufficientCash
		}
	} else {
		clearingAfter := clearingAvailable.Sub(gross)
		if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_wallet_accounts SET available_balance=$1,updated_at=NOW() WHERE id=$2`, clearingAfter, clearingID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tokenhub_wallet_entries(journal_id,wallet_account_id,balance_bucket,amount,available_after,frozen_after) VALUES($1,$2,'available',$3,$4,$5)`, cashJournalID, clearingID, gross.Neg(), clearingAfter, clearingFrozen); err != nil {
			return err
		}
	}
	newReserved, newSold := reserved.Sub(quantity), sold.Add(quantity)
	newStatus := listingStatus
	if available.IsZero() && newReserved.IsZero() {
		if listingStatus == listingActive {
			newStatus = listingSoldOut
		} else {
			var removed bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tokenhub_trade_events WHERE listing_id=$1 AND event_type='LISTING_REMOVED')`, listingID).Scan(&removed); err != nil {
				return err
			}
			if removed {
				newStatus = listingRemoved
			} else {
				newStatus = listingCancelled
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_listings SET reserved_quantity=$1,sold_quantity=$2,status=$3::text,closed_at=CASE WHEN $3::text IN('SOLD_OUT','CANCELLED','REMOVED') THEN NOW() ELSE closed_at END,updated_at=NOW() WHERE id=$4`, newReserved, newSold, newStatus, listingID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE tokenhub_trade_orders SET status='COMPLETED',settlement_journal_id=$1,completed_at=NOW(),updated_at=NOW() WHERE id=$2`, cashJournalID, orderID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, buyerTokenAfter, buyer.tokenFrozen, buyerID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=$1,frozen_balance=$2,updated_at=NOW() WHERE id=$3`, seller.tokenAvailable, sellerFrozenAfter, sellerID); err != nil {
		return err
	}
	return insertEvent(ctx, tx, &listingID, &orderID, "ORDER_COMPLETED", 0, "system", map[string]any{"source": source, "gross_amount_usd": amountString(gross)})
}

func (s *Service) FulfillPaymentOrder(ctx context.Context, command extension.PaymentSubjectCommand) (extension.PaymentSubjectResult, error) {
	if command.Subject.Namespace != "token_trade" || command.OrderType != payment.OrderTypeTokenTrade {
		return extension.PaymentSubjectResult{}, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return extension.PaymentSubjectResult{Handled: true}, err
	}
	defer func() { _ = tx.Rollback() }()
	var tradeOrderID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM tokenhub_trade_orders WHERE id=$1 AND payment_order_id=$2 FOR UPDATE`, command.Subject.ID, command.OrderID).Scan(&tradeOrderID)
	if errors.Is(err, sql.ErrNoRows) {
		return extension.PaymentSubjectResult{Handled: true}, ErrOrderNotFound
	}
	if err != nil {
		return extension.PaymentSubjectResult{Handled: true}, err
	}
	if err = s.settleTradeTx(ctx, tx, tradeOrderID, "online"); err != nil {
		return extension.PaymentSubjectResult{Handled: true}, err
	}
	if err = tx.Commit(); err != nil {
		return extension.PaymentSubjectResult{Handled: true}, err
	}
	var buyerID, sellerID int64
	_ = s.db.QueryRowContext(ctx, `SELECT buyer_user_id,seller_user_id FROM tokenhub_trade_orders WHERE id=$1`, tradeOrderID).Scan(&buyerID, &sellerID)
	s.finance.InvalidateBalanceCache(ctx, buyerID)
	s.finance.InvalidateBalanceCache(ctx, sellerID)
	return extension.PaymentSubjectResult{Handled: true}, nil
}

func (s *Service) HandlePaymentSubject(ctx context.Context, command extension.PaymentSubjectCommand) (extension.PaymentSubjectResult, error) {
	if command.Operation == extension.PaymentSubjectSweepOrders {
		return extension.PaymentSubjectResult{Handled: true}, s.releaseExpired(ctx)
	}
	if command.Subject.Namespace != "token_trade" || command.OrderType != payment.OrderTypeTokenTrade {
		return extension.PaymentSubjectResult{}, nil
	}
	switch command.Operation {
	case extension.PaymentSubjectCreateOrder:
		if command.Executor == nil || command.Subject.ID <= 0 || command.OrderID <= 0 {
			return extension.PaymentSubjectResult{Handled: true}, ErrOrderNotFound
		}
		result, err := command.Executor.ExecContext(ctx, `
			UPDATE tokenhub_trade_orders
			SET payment_order_id=$1, updated_at=NOW()
			WHERE id=$2 AND buyer_user_id=$3 AND status='PENDING_PAYMENT'
			  AND payment_method LIKE 'online:%'
			  AND (payment_order_id IS NULL OR payment_order_id=$1)
		`, command.OrderID, command.Subject.ID, command.UserID)
		if err != nil {
			return extension.PaymentSubjectResult{Handled: true}, err
		}
		count, err := result.RowsAffected()
		if err != nil || count != 1 {
			if err == nil {
				err = ErrOrderState
			}
			return extension.PaymentSubjectResult{Handled: true}, err
		}
		return extension.PaymentSubjectResult{Handled: true}, nil
	case extension.PaymentSubjectFulfillOrder:
		return s.FulfillPaymentOrder(ctx, command)
	case extension.PaymentSubjectOrderTerminal:
		deadline := time.Now().Add(reservationSafetyWindow)
		if command.RecoverableUntil != nil && command.RecoverableUntil.After(deadline) {
			deadline = *command.RecoverableUntil
		}
		_, err := s.db.ExecContext(ctx, `
			UPDATE tokenhub_trade_orders
			SET reservation_expires_at=GREATEST(NOW(),$1), cancel_reason=$2, updated_at=NOW()
			WHERE id=$3 AND payment_order_id=$4 AND status='PENDING_PAYMENT'
		`, deadline, "payment_"+strings.ToLower(command.TerminalStatus), command.Subject.ID, command.OrderID)
		return extension.PaymentSubjectResult{Handled: true}, err
	default:
		return extension.PaymentSubjectResult{}, nil
	}
}

const orderSelect = `SELECT id,order_no::text,listing_id,buyer_user_id,seller_user_id,quantity,unit_price_usd,gross_amount_usd,seller_fee_rate,seller_fee_usd,seller_net_usd,payment_method,payment_order_id,COALESCE(provider_currency,''),COALESCE(exchange_rate::text,''),COALESCE(gateway_base_amount::text,''),status,reservation_expires_at,cancel_reason,completed_at,cancelled_at,created_at,updated_at FROM tokenhub_trade_orders`

func scanOrder(scanner interface{ Scan(...any) error }, admin bool) (Order, error) {
	var v Order
	var quantity, price, gross, feeRate, fee, net decimal.Decimal
	err := scanner.Scan(&v.ID, &v.OrderNo, &v.ListingID, &v.BuyerUserID, &v.SellerUserID, &quantity, &price, &gross, &feeRate, &fee, &net, &v.PaymentMethod, &v.PaymentOrderID, &v.ProviderCurrency, &v.ExchangeRate, &v.GatewayBaseAmount, &v.Status, &v.ReservationExpiresAt, &v.CancelReason, &v.CompletedAt, &v.CancelledAt, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		return v, err
	}
	v.Quantity = amountString(quantity)
	v.UnitPriceUSD = amountString(price)
	v.GrossAmountUSD = amountString(gross)
	v.SellerFeeRate = rateString(feeRate)
	v.SellerFeeUSD = amountString(fee)
	v.SellerNetUSD = amountString(net)
	if !admin {
		v.BuyerUserID = 0
		v.SellerUserID = 0
	}
	return v, nil
}

func (s *Service) GetOrder(ctx context.Context, userID, id int64, admin bool) (Order, error) {
	where := ` WHERE id=$1`
	args := []any{id}
	if !admin {
		where += ` AND (buyer_user_id=$2 OR seller_user_id=$2)`
		args = append(args, userID)
	}
	v, err := scanOrder(s.db.QueryRowContext(ctx, orderSelect+where, args...), admin)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrOrderNotFound
	}
	return v, err
}

func (s *Service) GetOrderDetail(ctx context.Context, userID, id int64, admin bool) (OrderDetail, error) {
	v, err := s.GetOrder(ctx, userID, id, admin)
	if err != nil {
		return OrderDetail{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,event_type,actor_user_id,actor_role,detail,created_at FROM tokenhub_trade_events WHERE trade_order_id=$1 ORDER BY created_at,id`, id)
	if err != nil {
		return OrderDetail{}, err
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		var item Event
		var raw []byte
		if err = rows.Scan(&item.ID, &item.EventType, &item.ActorUserID, &item.ActorRole, &raw, &item.CreatedAt); err != nil {
			return OrderDetail{}, err
		}
		_ = json.Unmarshal(raw, &item.Detail)
		events = append(events, item)
	}
	return OrderDetail{Order: v, Events: events}, rows.Err()
}

func (s *Service) ListOrders(ctx context.Context, userID int64, role, status string, page, size int, admin bool) (Page[Order], error) {
	page, size = pagination(page, size)
	_ = s.releaseExpired(ctx)
	where := " WHERE 1=1"
	args := []any{}
	if !admin {
		args = append(args, userID)
		if role == "seller" {
			where += fmt.Sprintf(" AND seller_user_id=$%d", len(args))
		} else {
			where += fmt.Sprintf(" AND buyer_user_id=$%d", len(args))
		}
	}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.ToUpper(strings.TrimSpace(status)))
		where += fmt.Sprintf(" AND status=$%d", len(args))
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokenhub_trade_orders`+where, args...).Scan(&total); err != nil {
		return Page[Order]{}, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := s.db.QueryContext(ctx, orderSelect+where+fmt.Sprintf(" ORDER BY created_at DESC,id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return Page[Order]{}, err
	}
	defer rows.Close()
	items := make([]Order, 0, size)
	for rows.Next() {
		v, e := scanOrder(rows, admin)
		if e != nil {
			return Page[Order]{}, e
		}
		items = append(items, v)
	}
	return Page[Order]{Items: items, Total: total, Page: page, PageSize: size, Pages: max(1, int(math.Ceil(float64(total)/float64(size))))}, rows.Err()
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	var out Stats
	var today, total, fees decimal.Decimal
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM tokenhub_trade_listings WHERE status='ACTIVE'),(SELECT COUNT(*) FROM tokenhub_trade_orders WHERE status IN('PENDING_PAYMENT','PROCESSING')),(SELECT COUNT(*) FROM tokenhub_trade_orders WHERE status='COMPLETED' AND completed_at>=date_trunc('day',NOW())),(SELECT COUNT(*) FROM tokenhub_trade_orders WHERE status='COMPLETED'),COALESCE((SELECT SUM(gross_amount_usd) FROM tokenhub_trade_orders WHERE status='COMPLETED' AND completed_at>=date_trunc('day',NOW())),0),COALESCE((SELECT SUM(gross_amount_usd) FROM tokenhub_trade_orders WHERE status='COMPLETED'),0),COALESCE((SELECT SUM(seller_fee_usd) FROM tokenhub_trade_orders WHERE status='COMPLETED'),0)`).Scan(&out.ActiveListings, &out.PendingOrders, &out.CompletedToday, &out.CompletedTotal, &today, &total, &fees)
	out.VolumeTodayUSD = amountString(today)
	out.VolumeTotalUSD = amountString(total)
	out.FeesTotalUSD = amountString(fees)
	return out, err
}

func (s *Service) releaseExpired(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id,buyer_user_id FROM tokenhub_trade_orders WHERE status='PENDING_PAYMENT' AND reservation_expires_at<NOW() ORDER BY id LIMIT 100`)
	if err != nil {
		return err
	}
	type target struct{ id, user int64 }
	targets := []target{}
	for rows.Next() {
		var t target
		if err = rows.Scan(&t.id, &t.user); err != nil {
			_ = rows.Close()
			return err
		}
		targets = append(targets, t)
	}
	_ = rows.Close()
	for _, t := range targets {
		if err := s.cancelOrder(ctx, t.user, t.id, orderExpired, "payment_expired", false); err != nil && !errors.Is(err, ErrOrderState) {
			return err
		}
	}
	return nil
}

func (s *Service) GatewayAmount(ctx context.Context, currency string, gross decimal.Decimal) (decimal.Decimal, decimal.Decimal, error) {
	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "USD":
		return gross, decimal.Zero, nil
	case "CNY":
		rate, parseErr := decimal.NewFromString(cfg.USDToCNYRate)
		if parseErr != nil || !rate.IsPositive() {
			return decimal.Zero, decimal.Zero, ErrRateRequired
		}
		return gross.Mul(rate).Round(2), rate, nil
	default:
		return decimal.Zero, decimal.Zero, ErrCurrencyUnsupported
	}
}

func decimalFloat(v decimal.Decimal) (float64, error) {
	f := v.InexactFloat64()
	if f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, ErrInvalidAmount
	}
	return f, nil
}
