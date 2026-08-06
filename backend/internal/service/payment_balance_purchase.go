package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const cashWalletPaymentType = "cash_wallet"

var balancePurchaseIdempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)

type PurchasePlanWithCashWalletRequest struct {
	UserID         int64
	PlanID         int64
	IdempotencyKey string
	ClientIP       string
	SrcHost        string
	SrcURL         string
	Locale         string
}

type PurchasePlanWithCashWalletResponse struct {
	OrderID               int64     `json:"order_id"`
	PlanID                int64     `json:"plan_id"`
	PlanName              string    `json:"plan_name"`
	Amount                float64   `json:"amount"`
	Currency              string    `json:"currency"`
	BalanceAfter          float64   `json:"balance_after"`
	SubscriptionID        int64     `json:"subscription_id"`
	SubscriptionExpiresAt time.Time `json:"subscription_expires_at"`
	Extended              bool      `json:"extended"`
}

func (s *PaymentService) PurchasePlanWithCashWallet(ctx context.Context, req PurchasePlanWithCashWalletRequest) (*PurchasePlanWithCashWalletResponse, error) {
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	if req.UserID <= 0 || req.PlanID <= 0 || !balancePurchaseIdempotencyKeyPattern.MatchString(req.IdempotencyKey) {
		return nil, infraerrors.BadRequest("INVALID_INPUT", "a valid plan and idempotency key are required")
	}
	if s.subscriptionSvc == nil || s.entClient == nil || s.userRepo == nil || s.configService == nil {
		return nil, errors.New("cash wallet subscription purchase is unavailable")
	}
	outTradeNo := balancePurchaseOutTradeNo(req.UserID, req.IdempotencyKey)
	if result, found, lookupErr := s.findCompletedBalancePurchase(ctx, req.UserID, req.PlanID, outTradeNo, ""); lookupErr != nil {
		return nil, lookupErr
	} else if found {
		return result, nil
	}

	plan, err := s.validateSubOrder(ctx, CreateOrderRequest{UserID: req.UserID, OrderType: payment.OrderTypeSubscription, PlanID: req.PlanID})
	if err != nil {
		return nil, err
	}
	if math.IsNaN(plan.Price) || math.IsInf(plan.Price, 0) || plan.Price <= 0 {
		return nil, infraerrors.BadRequest("PLAN_NOT_AVAILABLE", "plan price must be a positive number")
	}
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("get payment config: %w", err)
	}
	if !cfg.Enabled {
		return nil, infraerrors.Forbidden("PAYMENT_DISABLED", "payment system is disabled")
	}
	cashAmount := calculateSubscriptionGatewayBaseAmount(plan.Price, cfg.SubscriptionUSDToCNYRate, payment.DefaultPaymentCurrency)
	if math.IsNaN(cashAmount) || math.IsInf(cashAmount, 0) || cashAmount <= 0 {
		return nil, infraerrors.BadRequest("PLAN_NOT_AVAILABLE", "plan cash wallet price must be a positive number")
	}
	user, err := s.userRepo.GetByID(ctx, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user.Status != payment.EntityStatusActive {
		return nil, infraerrors.Forbidden("USER_INACTIVE", "user account is disabled")
	}
	if s.notificationEmailService != nil {
		s.notificationEmailService.RememberRecipientLocale(ctx, req.UserID, user.Email, req.Locale)
	}

	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin balance purchase transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	currentUser, err := s.userRepo.GetByID(txCtx, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("reload balance purchase user: %w", err)
	}
	if currentUser.Status != payment.EntityStatusActive {
		return nil, infraerrors.Forbidden("USER_INACTIVE", "user account is disabled")
	}

	orderBuilder := tx.PaymentOrder.Create().
		SetUserID(req.UserID).
		SetUserEmail(user.Email).
		SetUserName(user.Username).
		SetNillableUserNotes(psNilIfEmpty(user.Notes)).
		SetAmount(plan.Price).
		SetPayAmount(cashAmount).
		SetFeeRate(0).
		SetRechargeCode("").
		SetOutTradeNo(outTradeNo).
		SetPaymentType(cashWalletPaymentType).
		SetPaymentTradeNo(outTradeNo).
		SetOrderType(payment.OrderTypeSubscription).
		SetPlanID(plan.ID).
		SetSubscriptionGroupID(plan.GroupID).
		SetSubscriptionDays(psComputeValidityDays(plan.ValidityDays, plan.ValidityUnit)).
		SetStatus(OrderStatusPending).
		SetExpiresAt(now.Add(5 * time.Minute)).
		SetClientIP(req.ClientIP).
		SetSrcHost(req.SrcHost)
	if req.SrcURL != "" {
		orderBuilder.SetSrcURL(req.SrcURL)
	}
	order, err := orderBuilder.Save(txCtx)
	if err != nil {
		_ = tx.Rollback()
		if dbent.IsConstraintError(err) {
			if result, found, lookupErr := s.findCompletedBalancePurchase(ctx, req.UserID, req.PlanID, outTradeNo, plan.Name); lookupErr != nil {
				return nil, lookupErr
			} else if found {
				return result, nil
			}
		}
		return nil, fmt.Errorf("create balance purchase order: %w", err)
	}

	balanceAfter := float64(0)
	balanceHandled := false
	if s.extensions != nil {
		balanceResult, balanceErr := s.extensions.HandlePaymentSubject(txCtx, extension.PaymentSubjectCommand{
			Operation: extension.PaymentSubjectPurchaseSubscription,
			Subject:   extension.SubjectRef{Namespace: "personal", ID: req.UserID},
			UserID:    req.UserID, OrderID: order.ID, GroupID: plan.GroupID, Amount: cashAmount,
			Reference: outTradeNo, Executor: tx.Client(),
		})
		if balanceErr != nil {
			return nil, balanceErr
		}
		balanceHandled = balanceResult.Handled
		balanceAfter = balanceResult.Balance
	}
	if !balanceHandled {
		return nil, infraerrors.ServiceUnavailable("CASH_WALLET_UNAVAILABLE", "cash wallet payment is unavailable")
	}

	validityDays := psComputeValidityDays(plan.ValidityDays, plan.ValidityUnit)
	subscription, extended, err := s.subscriptionSvc.assignOrExtendSubscription(txCtx, &AssignSubscriptionInput{
		UserID:       req.UserID,
		GroupID:      plan.GroupID,
		ValidityDays: validityDays,
		AssignedBy:   0,
		Notes:        paymentSubscriptionOrderNote(order.ID),
	}, true)
	if err != nil {
		return nil, fmt.Errorf("assign balance-purchased subscription: %w", err)
	}

	detail, _ := json.Marshal(map[string]any{"groupID": plan.GroupID, "validityDays": validityDays, "paymentType": cashWalletPaymentType, "cashAmount": cashAmount, "currency": payment.DefaultPaymentCurrency, "extended": extended})
	if _, err = tx.PaymentAuditLog.Create().
		SetOrderID(strconv.FormatInt(order.ID, 10)).
		SetAction("SUBSCRIPTION_ASSIGNED").
		SetDetail(string(detail)).
		SetOperator("cash_wallet").
		Save(txCtx); err != nil {
		return nil, fmt.Errorf("record balance purchase assignment: %w", err)
	}
	if _, err = tx.PaymentAuditLog.Create().
		SetOrderID(strconv.FormatInt(order.ID, 10)).
		SetAction("SUBSCRIPTION_SUCCESS").
		SetDetail(string(detail)).
		SetOperator("cash_wallet").
		Save(txCtx); err != nil {
		return nil, fmt.Errorf("record balance purchase completion: %w", err)
	}
	order, err = tx.PaymentOrder.UpdateOneID(order.ID).
		SetStatus(OrderStatusCompleted).
		SetPaidAt(now).
		SetCompletedAt(now).
		Save(txCtx)
	if err != nil {
		return nil, fmt.Errorf("complete balance purchase order: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit balance purchase transaction: %w", err)
	}

	s.invalidateBalancePurchaseCaches(req.UserID, plan.GroupID)
	s.dispatchPaymentFulfillmentNotification(order, "SUBSCRIPTION_SUCCESS")
	return &PurchasePlanWithCashWalletResponse{
		OrderID: order.ID, PlanID: req.PlanID, PlanName: plan.Name, Amount: cashAmount, Currency: payment.DefaultPaymentCurrency,
		BalanceAfter: balanceAfter, SubscriptionID: subscription.ID,
		SubscriptionExpiresAt: subscription.ExpiresAt, Extended: extended,
	}, nil
}

func balancePurchaseOutTradeNo(userID int64, idempotencyKey string) string {
	sum := sha256.Sum256([]byte(strconv.FormatInt(userID, 10) + ":" + idempotencyKey))
	return "balance_" + hex.EncodeToString(sum[:])[:48]
}

func (s *PaymentService) findCompletedBalancePurchase(ctx context.Context, userID, planID int64, outTradeNo, planName string) (*PurchasePlanWithCashWalletResponse, bool, error) {
	order, err := s.entClient.PaymentOrder.Query().Where(paymentorder.OutTradeNoEQ(outTradeNo)).Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("lookup balance purchase: %w", err)
	}
	if order.UserID != userID || order.PlanID == nil || *order.PlanID != planID || order.PaymentType != cashWalletPaymentType {
		return nil, false, infraerrors.Conflict("IDEMPOTENCY_KEY_CONFLICT", "idempotency key was used for another purchase")
	}
	if order.Status != OrderStatusCompleted || order.SubscriptionGroupID == nil {
		return nil, false, infraerrors.Conflict("PURCHASE_IN_PROGRESS", "purchase is still being processed")
	}
	balanceAfter := float64(0)
	if s.extensions == nil {
		return nil, false, infraerrors.ServiceUnavailable("CASH_WALLET_UNAVAILABLE", "cash wallet payment is unavailable")
	}
	balanceResult, err := s.extensions.HandlePaymentSubject(ctx, extension.PaymentSubjectCommand{
		Operation: extension.PaymentSubjectCashBalance,
		Subject:   extension.SubjectRef{Namespace: "personal", ID: userID},
		UserID:    userID,
	})
	if err != nil {
		return nil, false, fmt.Errorf("get cash wallet balance: %w", err)
	}
	if !balanceResult.Handled {
		return nil, false, infraerrors.ServiceUnavailable("CASH_WALLET_UNAVAILABLE", "cash wallet payment is unavailable")
	}
	balanceAfter = balanceResult.Balance
	subscription, err := s.subscriptionSvc.userSubRepo.GetByUserIDAndGroupID(ctx, userID, *order.SubscriptionGroupID)
	if err != nil {
		return nil, false, fmt.Errorf("get balance purchase subscription: %w", err)
	}
	return &PurchasePlanWithCashWalletResponse{
		OrderID: order.ID, PlanID: planID, PlanName: planName, Amount: order.PayAmount, Currency: payment.DefaultPaymentCurrency,
		BalanceAfter: balanceAfter, SubscriptionID: subscription.ID,
		SubscriptionExpiresAt: subscription.ExpiresAt, Extended: false,
	}, true, nil
}

func (s *PaymentService) invalidateBalancePurchaseCaches(userID, groupID int64) {
	if err := s.subscriptionSvc.invalidateSubscriptionCaches(userID, groupID); err != nil {
		slog.Warn("invalidate balance purchase subscription cache failed", "user_id", userID, "group_id", groupID, "err", err)
	}
	if s.subscriptionSvc.billingCacheService != nil {
		cacheCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.subscriptionSvc.billingCacheService.InvalidateUserBalance(cacheCtx, userID); err != nil {
			slog.Warn("invalidate balance purchase user cache failed", "user_id", userID, "err", err)
		}
	}
}
