//go:build unit

package organization

import (
	"context"
	"math"
	"testing"

	"github.com/Wei-Shaw/sub2api/ent/organizationbalancetransaction"
	"github.com/stretchr/testify/require"
)

func TestOrganizationFinanceVisibilityByRole(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationAPIKeyFixture(t)

	_, err := fx.client.Organization.UpdateOneID(fx.organization.ID).
		SetBalance(42.5).
		SetFrozenBalance(3.25).
		Save(ctx)
	require.NoError(t, err)
	_, err = fx.client.OrganizationBalanceTransaction.Create().
		SetOrganizationID(fx.organization.ID).
		SetActorUserID(fx.owner.ID).
		SetType("recharge").
		SetAmount(42.5).
		SetBalanceAfter(42.5).
		Save(ctx)
	require.NoError(t, err)

	adminOrganization, err := fx.service.Get(ctx, fx.organization.ID, fx.admin.ID)
	require.NoError(t, err)
	require.Equal(t, 42.5, adminOrganization.Balance)
	require.Equal(t, 3.25, adminOrganization.FrozenBalance)

	adminOrganizations, _, err := fx.service.List(ctx, fx.admin.ID, OrganizationListParams{})
	require.NoError(t, err)
	require.Len(t, adminOrganizations, 1)
	require.Equal(t, 42.5, adminOrganizations[0].Balance)

	memberOrganization, err := fx.service.Get(ctx, fx.organization.ID, fx.member.ID)
	require.NoError(t, err)
	require.Zero(t, memberOrganization.Balance)
	require.Zero(t, memberOrganization.FrozenBalance)

	adminBilling, err := fx.service.BillingOverview(ctx, fx.organization.ID, fx.admin.ID)
	require.NoError(t, err)
	require.Equal(t, 42.5, adminBilling.Balance)
	require.Equal(t, 3.25, adminBilling.FrozenBalance)
	require.Empty(t, adminBilling.Transactions)

	ownerBilling, err := fx.service.BillingOverview(ctx, fx.organization.ID, fx.owner.ID)
	require.NoError(t, err)
	require.Len(t, ownerBilling.Transactions, 1)

	_, err = fx.service.BillingOverview(ctx, fx.organization.ID, fx.member.ID)
	require.ErrorIs(t, err, ErrOrganizationForbidden)
	_, _, err = fx.service.ListBalanceTransactions(ctx, fx.organization.ID, fx.admin.ID, OrganizationTransactionListParams{})
	require.ErrorIs(t, err, ErrOrganizationForbidden)
}

func TestOrganizationAdminListAndRecharge(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationAPIKeyFixture(t)

	items, err := fx.service.AdminList(ctx)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, 3, items[0].MemberCount)
	require.Equal(t, fx.owner.Email, items[0].OwnerEmail)

	updatedName := "Acme Enterprise"
	updatedSeats := 8
	updatedOrganization, err := fx.service.AdminUpdate(ctx, fx.organization.ID, AdminUpdateOrganizationInput{
		Name: &updatedName, MaxMembers: &updatedSeats,
	})
	require.NoError(t, err)
	require.Equal(t, updatedName, updatedOrganization.Name)
	require.Equal(t, updatedSeats, updatedOrganization.MaxMembers)

	updated, err := fx.service.AdminRecharge(ctx, fx.organization.ID, fx.admin.ID, 25.5, " manual credit ")
	require.NoError(t, err)
	require.Equal(t, 25.5, updated.Balance)

	tx, err := fx.client.OrganizationBalanceTransaction.Query().
		Where(organizationbalancetransaction.OrganizationIDEQ(fx.organization.ID)).
		Only(ctx)
	require.NoError(t, err)
	require.Equal(t, "admin_recharge", tx.Type)
	require.Equal(t, 25.5, tx.Amount)
	require.Equal(t, 25.5, tx.BalanceAfter)
	require.Equal(t, "manual credit", tx.Notes)
	require.NotNil(t, tx.ActorUserID)
	require.Equal(t, fx.admin.ID, *tx.ActorUserID)

	refunded, err := fx.service.AdminRefund(ctx, fx.organization.ID, fx.admin.ID, 5.5, "partial refund")
	require.NoError(t, err)
	require.Equal(t, 20.0, refunded.Balance)
	history, total, err := fx.service.AdminListBalanceTransactions(ctx, fx.organization.ID, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, history, 2)
	require.Equal(t, "admin_refund", history[0].Type)
	require.Equal(t, -5.5, history[0].Amount)

	dailyLimit := 10.0
	quotas, err := fx.service.AdminUpdatePlatformQuotas(ctx, fx.organization.ID, []AdminOrganizationPlatformQuotaInput{{
		Platform: "openai", DailyLimitUSD: &dailyLimit,
	}})
	require.NoError(t, err)
	require.Len(t, quotas, len(AllowedQuotaPlatforms))
	var openAIQuota AdminOrganizationPlatformQuota
	for _, quota := range quotas {
		if quota.Platform == "openai" {
			openAIQuota = quota
		}
	}
	require.NotNil(t, openAIQuota.DailyLimitUSD)
	require.Equal(t, dailyLimit, *openAIQuota.DailyLimitUSD)

	_, err = fx.service.AdminRefund(ctx, fx.organization.ID, fx.admin.ID, 100, "too much")
	require.Error(t, err)

	_, err = fx.service.AdminRecharge(ctx, fx.organization.ID, fx.admin.ID, math.Inf(1), "")
	require.Error(t, err)
	_, err = fx.service.AdminRecharge(ctx, fx.organization.ID, fx.admin.ID, 0, "")
	require.Error(t, err)
}
