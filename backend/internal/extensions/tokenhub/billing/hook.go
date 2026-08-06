package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	tokenhubauth "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/auth"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/finance"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/wire"
)

type Hook struct {
	ownership *tokenhubauth.OwnershipResolver
	finance   *finance.Service
}

func NewHook(ownership *tokenhubauth.OwnershipResolver, financeService *finance.Service) *Hook {
	return &Hook{ownership: ownership, finance: financeService}
}

func (h *Hook) ApplyBilling(ctx context.Context, tx *sql.Tx, command extension.BillingCommand) (extension.BillingResult, error) {
	organizationID, owned, err := h.ownership.ResolveOrganizationIDTx(ctx, tx, command.APIKeyID)
	if err != nil {
		return extension.BillingResult{}, err
	}
	if !owned {
		if h.finance == nil {
			return extension.BillingResult{}, nil
		}
		return h.finance.ApplyBillingTx(ctx, tx, command)
	}

	result := extension.BillingResult{Handled: true}
	switch command.Operation {
	case extension.BillingOperationUsage, "":
		return applyUsage(ctx, tx, organizationID, command, result)
	case extension.BillingOperationBatchHold:
		return reserveBatchImage(ctx, tx, organizationID, command, result)
	case extension.BillingOperationBatchCapture:
		return captureBatchImage(ctx, tx, organizationID, command, result)
	case extension.BillingOperationBatchRelease:
		return releaseBatchImage(ctx, tx, organizationID, command, result)
	default:
		return result, fmt.Errorf("unsupported tokenhub billing operation %q", command.Operation)
	}
}

func applyUsage(ctx context.Context, tx *sql.Tx, organizationID int64, command extension.BillingCommand, result extension.BillingResult) (extension.BillingResult, error) {
	if command.SubscriptionCost > 0 && command.SubscriptionID != nil {
		res, err := tx.ExecContext(ctx, `
			UPDATE organization_subscriptions
			SET daily_usage_usd = daily_usage_usd + $1,
				weekly_usage_usd = weekly_usage_usd + $1,
				monthly_usage_usd = monthly_usage_usd + $1,
				updated_at = NOW()
			WHERE id = $2 AND organization_id = $3
				AND deleted_at IS NULL AND status = 'active' AND expires_at > NOW()
		`, command.SubscriptionCost, *command.SubscriptionID, organizationID)
		if err != nil {
			return result, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return result, err
		}
		if affected == 0 {
			return result, service.ErrSubscriptionNotFound
		}
	}

	if command.CostUSD > 0 {
		newBalance, sufficient, err := deductBalance(ctx, tx, organizationID, command.UserID, command.APIKeyID, command.RequestID, command.CostUSD)
		if err != nil {
			return result, err
		}
		result.NewBalance = &newBalance
		result.BalanceOverdrafted = !sufficient
	}
	if command.MemberCost > 0 {
		if err := incrementMemberMonthlyUsage(ctx, tx, organizationID, command.UserID, command.MemberCost); err != nil {
			return result, err
		}
	}
	if command.CostUSD > 0 && strings.TrimSpace(command.Platform) != "" {
		if err := incrementPlatformQuota(ctx, tx, organizationID, command.Platform, command.CostUSD); err != nil {
			return result, err
		}
	}
	return result, nil
}

func deductBalance(ctx context.Context, tx *sql.Tx, organizationID, userID, apiKeyID int64, requestID string, amount float64) (float64, bool, error) {
	var balance float64
	err := tx.QueryRowContext(ctx, `
		UPDATE organizations SET balance = balance - $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND status = 'active' AND balance >= $1
		RETURNING balance
	`, amount, organizationID).Scan(&balance)
	sufficient := err == nil
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			UPDATE organizations SET balance = balance - $1, updated_at = NOW()
			WHERE id = $2 AND deleted_at IS NULL AND status = 'active'
			RETURNING balance
		`, amount, organizationID).Scan(&balance)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, service.ErrOrganizationInactive
	}
	if err != nil {
		return 0, false, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO organization_balance_transactions
			(organization_id, actor_user_id, type, reference_type, reference_id, amount, balance_after, notes)
		VALUES ($1, $2, 'usage', 'request', $3 || ':' || $4::text, $5, $6, '')
		ON CONFLICT (reference_type, reference_id)
		WHERE reference_type <> '' AND reference_id <> '' DO NOTHING
	`, organizationID, userID, requestID, apiKeyID, -amount, balance)
	return balance, sufficient, err
}

func incrementMemberMonthlyUsage(ctx context.Context, tx *sql.Tx, organizationID, userID int64, amount float64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO organization_member_monthly_usage
			(organization_id, user_id, month_start, used_usd, created_at, updated_at)
		VALUES ($1, $2,
			(NOW() AT TIME ZONE 'Asia/Shanghai')::date - (EXTRACT(DAY FROM (NOW() AT TIME ZONE 'Asia/Shanghai'))::int - 1),
			$3, NOW(), NOW())
		ON CONFLICT (organization_id, user_id, month_start)
		DO UPDATE SET used_usd = organization_member_monthly_usage.used_usd + EXCLUDED.used_usd,
			updated_at = NOW()
	`, organizationID, userID, amount)
	return err
}

func incrementPlatformQuota(ctx context.Context, tx *sql.Tx, organizationID int64, platform string, amount float64) error {
	now := timezone.Now()
	_, err := tx.ExecContext(ctx, `
		UPDATE organization_platform_quotas
		SET daily_usage_usd = CASE WHEN daily_window_start IS NULL OR daily_window_start < $4 THEN $3 ELSE daily_usage_usd + $3 END,
			daily_window_start = CASE WHEN daily_window_start IS NULL OR daily_window_start < $4 THEN $4 ELSE daily_window_start END,
			weekly_usage_usd = CASE WHEN weekly_window_start IS NULL OR weekly_window_start < $5 THEN $3 ELSE weekly_usage_usd + $3 END,
			weekly_window_start = CASE WHEN weekly_window_start IS NULL OR weekly_window_start < $5 THEN $5 ELSE weekly_window_start END,
			monthly_usage_usd = CASE WHEN monthly_window_start IS NULL OR monthly_window_start < $6 THEN $3 ELSE monthly_usage_usd + $3 END,
			monthly_window_start = CASE WHEN monthly_window_start IS NULL OR monthly_window_start < $6 THEN $6 ELSE monthly_window_start END,
			updated_at = NOW()
		WHERE organization_id = $1 AND platform = $2 AND deleted_at IS NULL
			AND (daily_limit_usd IS NOT NULL OR weekly_limit_usd IS NOT NULL OR monthly_limit_usd IS NOT NULL)
	`, organizationID, strings.TrimSpace(platform), amount, timezone.StartOfDay(now), timezone.StartOfWeek(now), timezone.StartOfMonth(now))
	return err
}

func reserveBatchImage(ctx context.Context, tx *sql.Tx, organizationID int64, command extension.BillingCommand, result extension.BillingResult) (extension.BillingResult, error) {
	if command.HoldAmount <= 0 {
		return result, nil
	}
	var balance, frozen float64
	err := tx.QueryRowContext(ctx, `
		UPDATE organizations
		SET balance = balance - $1, frozen_balance = COALESCE(frozen_balance, 0) + $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND status = 'active' AND balance >= $1
		RETURNING balance, frozen_balance
	`, command.HoldAmount, organizationID).Scan(&balance, &frozen)
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		if scanErr := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1 AND deleted_at IS NULL AND status = 'active')`, organizationID).Scan(&exists); scanErr != nil {
			return result, scanErr
		}
		if !exists {
			return result, service.ErrOrganizationInactive
		}
		return result, service.ErrBatchImageInsufficientBalance
	}
	if err != nil {
		return result, err
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO organization_balance_transactions
			(organization_id, actor_user_id, type, reference_type, reference_id, amount, balance_after, notes)
		VALUES ($1, $2, 'hold', 'batch_image_hold', $3, $4, $5, '')
	`, organizationID, command.UserID, command.ReferenceID, -command.HoldAmount, balance); err != nil {
		return result, err
	}
	result.NewBalance, result.FrozenBalance = &balance, &frozen
	return result, nil
}

func captureBatchImage(ctx context.Context, tx *sql.Tx, organizationID int64, command extension.BillingCommand, result extension.BillingResult) (extension.BillingResult, error) {
	if command.HoldAmount <= 0 && command.ActualAmount <= 0 {
		return result, nil
	}
	if command.ActualAmount-command.HoldAmount > 0.00000001 {
		return result, service.ErrBatchImageSettlementCostExceedsHold
	}
	var balance, frozen float64
	err := tx.QueryRowContext(ctx, `
		UPDATE organizations
		SET balance = balance + ($1 - $2), frozen_balance = COALESCE(frozen_balance, 0) - $1, updated_at = NOW()
		WHERE id = $3 AND deleted_at IS NULL AND COALESCE(frozen_balance, 0) >= $1
		RETURNING balance, frozen_balance
	`, command.HoldAmount, command.ActualAmount, organizationID).Scan(&balance, &frozen)
	if errors.Is(err, sql.ErrNoRows) {
		return result, errors.New("organization batch image frozen balance is insufficient")
	}
	if err != nil {
		return result, err
	}
	adjustment := command.HoldAmount - command.ActualAmount
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO organization_balance_transactions
			(organization_id, actor_user_id, type, reference_type, reference_id, amount, balance_after, notes)
		VALUES ($1, $2, 'usage', 'batch_image_capture', $3, $4, $5, '')
	`, organizationID, command.UserID, command.ReferenceID, adjustment, balance); err != nil {
		return result, err
	}
	if command.ActualAmount > 0 {
		if err = incrementMemberMonthlyUsage(ctx, tx, organizationID, command.UserID, command.ActualAmount); err != nil {
			return result, err
		}
	}
	result.NewBalance, result.FrozenBalance = &balance, &frozen
	return result, nil
}

func releaseBatchImage(ctx context.Context, tx *sql.Tx, organizationID int64, command extension.BillingCommand, result extension.BillingResult) (extension.BillingResult, error) {
	if command.HoldAmount <= 0 {
		return result, nil
	}
	var balance, frozen float64
	err := tx.QueryRowContext(ctx, `
		UPDATE organizations
		SET balance = balance + $1, frozen_balance = COALESCE(frozen_balance, 0) - $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND COALESCE(frozen_balance, 0) >= $1
		RETURNING balance, frozen_balance
	`, command.HoldAmount, organizationID).Scan(&balance, &frozen)
	if errors.Is(err, sql.ErrNoRows) {
		return result, errors.New("organization batch image frozen balance is insufficient")
	}
	if err != nil {
		return result, err
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO organization_balance_transactions
			(organization_id, actor_user_id, type, reference_type, reference_id, amount, balance_after, notes)
		VALUES ($1, $2, 'release', 'batch_image_release', $3, $4, $5, '')
	`, organizationID, command.UserID, command.ReferenceID, command.HoldAmount, balance); err != nil {
		return result, err
	}
	result.NewBalance, result.FrozenBalance = &balance, &frozen
	return result, nil
}

var WireSet = wire.NewSet(NewHook)
