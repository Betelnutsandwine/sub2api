// Package tokenhub composes all TokenHub-owned business capabilities behind
// the generic extension contracts.
package tokenhub

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	tokenhubauth "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/auth"
	tokenhubbilling "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/billing"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/finance"
	_ "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/migration"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/organization"
	tokenhubpayment "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/payment"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/profile"
	tokenhubschema "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/schema"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/trading"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/userconsole"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/google/wire"
)

const moduleName = "tokenhub"

type Module struct {
	userConsole       *userconsole.UserConsoleHandler
	organization      *organization.OrganizationHandler
	adminOrganization *organization.AdminHandler
	profile           *profile.Handler
	finance           *finance.Handler
	trading           *trading.Handler
}

func NewModule(
	userConsole *userconsole.UserConsoleHandler,
	organization *organization.OrganizationHandler,
	adminOrganization *organization.AdminHandler,
	profileHandler *profile.Handler,
	financeHandler *finance.Handler,
	tradingHandler *trading.Handler,
) *Module {
	return &Module{
		userConsole:       userConsole,
		organization:      organization,
		adminOrganization: adminOrganization,
		profile:           profileHandler,
		finance:           financeHandler,
		trading:           tradingHandler,
	}
}

func (*Module) Name() string { return moduleName }

// RuntimeModule contains only hooks that can be constructed without HTTP
// handlers. Transaction repositories can depend on this registry without
// creating a cycle through gateway and user-console services.
type RuntimeModule struct {
	authPolicy       *tokenhubauth.Policy
	billingHook      *tokenhubbilling.Hook
	loginObserver    *tokenhubauth.LoginObserver
	settings         *coreservice.SettingService
	paymentSubjects  *tokenhubpayment.SubjectResolver
	paymentLifecycle *tokenhubpayment.Lifecycle
	financeLifecycle *finance.Service
	tradingLifecycle *trading.Service
}

func NewRuntimeModule(authPolicy *tokenhubauth.Policy, billingHook *tokenhubbilling.Hook, loginObserver *tokenhubauth.LoginObserver, settings *coreservice.SettingService, paymentSubjects *tokenhubpayment.SubjectResolver, paymentLifecycle *tokenhubpayment.Lifecycle, financeLifecycle *finance.Service, tradingLifecycle *trading.Service) *RuntimeModule {
	return &RuntimeModule{authPolicy: authPolicy, billingHook: billingHook, loginObserver: loginObserver, settings: settings, paymentSubjects: paymentSubjects, paymentLifecycle: paymentLifecycle, financeLifecycle: financeLifecycle, tradingLifecycle: tradingLifecycle}
}

func (*RuntimeModule) Name() string { return moduleName }

func (m *RuntimeModule) AuthorizeAPIKey(ctx context.Context, request extension.APIKeyAuthRequest) (extension.APIKeyAuthDecision, error) {
	if m == nil || m.authPolicy == nil {
		return extension.APIKeyAuthDecision{}, nil
	}
	return m.authPolicy.AuthorizeAPIKey(ctx, request)
}

func (m *RuntimeModule) ApplyBilling(ctx context.Context, tx *sql.Tx, command extension.BillingCommand) (extension.BillingResult, error) {
	if m == nil || m.billingHook == nil {
		return extension.BillingResult{}, nil
	}
	return m.billingHook.ApplyBilling(ctx, tx, command)
}

func (m *RuntimeModule) ObserveLogin(ctx context.Context, event extension.LoginEvent) error {
	if m == nil || m.loginObserver == nil {
		return nil
	}
	return m.loginObserver.ObserveLogin(ctx, event)
}

func (m *RuntimeModule) DecorateSettings(ctx context.Context, settings map[string]any) error {
	if m == nil || m.settings == nil || settings == nil {
		return nil
	}
	settings["organization_enabled"] = m.settings.IsOrganizationEnabled(ctx)
	return nil
}

func (m *RuntimeModule) ResolvePaymentSubject(ctx context.Context, request extension.PaymentSubjectRequest) (extension.SubjectRef, bool, error) {
	if m == nil || m.paymentSubjects == nil {
		return extension.SubjectRef{}, false, nil
	}
	return m.paymentSubjects.ResolvePaymentSubject(ctx, request)
}

func (m *RuntimeModule) StorePaymentSubject(ctx context.Context, exec extension.SQLExecutor, orderID int64, subject extension.SubjectRef) error {
	if m == nil || m.paymentSubjects == nil {
		return nil
	}
	return m.paymentSubjects.StorePaymentSubject(ctx, exec, orderID, subject)
}

func (m *RuntimeModule) HandlePaymentSubject(ctx context.Context, command extension.PaymentSubjectCommand) (extension.PaymentSubjectResult, error) {
	if m == nil {
		return extension.PaymentSubjectResult{}, nil
	}
	if m.paymentLifecycle != nil {
		result, err := m.paymentLifecycle.HandlePaymentSubject(ctx, command)
		if err != nil || result.Handled {
			return result, err
		}
	}
	if m.tradingLifecycle != nil {
		result, err := m.tradingLifecycle.HandlePaymentSubject(ctx, command)
		if err != nil || result.Handled {
			return result, err
		}
	}
	if m.financeLifecycle != nil {
		return m.financeLifecycle.HandlePaymentSubject(ctx, command)
	}
	return extension.PaymentSubjectResult{}, nil
}

func (m *RuntimeModule) StorePaymentFundingSnapshot(ctx context.Context, exec extension.SQLExecutor, snapshot extension.PaymentFundingSnapshot) error {
	if m == nil || m.financeLifecycle == nil {
		return nil
	}
	return m.financeLifecycle.StorePaymentFundingSnapshot(ctx, exec, snapshot)
}

func (m *RuntimeModule) ResolvePlanTarget(ctx context.Context, request extension.PlanTargetRequest) (string, bool, error) {
	if m == nil || m.paymentSubjects == nil {
		return "", false, nil
	}
	return m.paymentSubjects.ResolvePlanTarget(ctx, request)
}

func (m *RuntimeModule) StorePlanTarget(ctx context.Context, exec extension.SQLExecutor, planID int64, target string) error {
	if m == nil || m.paymentSubjects == nil {
		return nil
	}
	return m.paymentSubjects.StorePlanTarget(ctx, exec, planID, target)
}

func (m *RuntimeModule) DeletePlanTarget(ctx context.Context, exec extension.SQLExecutor, planID int64) error {
	if m == nil || m.paymentSubjects == nil {
		return nil
	}
	return m.paymentSubjects.DeletePlanTarget(ctx, exec, planID)
}

// RegisterHTTP preserves the public API contract while keeping all concrete
// TokenHub route knowledge out of the upstream route files.
func (m *Module) RegisterHTTP(mounts extension.HTTPMounts) {
	tradingRoutes := mounts.Authenticated.Group("/trading")
	tradingRoutes.GET("/config", m.trading.Config)
	tradingRoutes.GET("/listings", m.trading.Market)
	tradingRoutes.GET("/listings/mine", m.trading.MyListings)
	tradingRoutes.POST("/listings", m.trading.CreateListing)
	tradingRoutes.POST("/listings/:id/cancel", m.trading.CancelListing)
	tradingRoutes.POST("/listings/:id/purchase", m.trading.Purchase)
	tradingRoutes.GET("/orders", m.trading.MyOrders)
	tradingRoutes.GET("/orders/:id", m.trading.OrderDetail)
	tradingRoutes.POST("/orders/:id/cancel", m.trading.CancelOrder)

	adminTrading := mounts.Admin.Group("/trading")
	adminTrading.GET("/settings", m.trading.AdminSettings)
	adminTrading.PUT("/settings", m.trading.StepUp(), m.trading.AdminUpdateSettings)
	adminTrading.GET("/stats", m.trading.AdminStats)
	adminTrading.GET("/listings", m.trading.AdminListings)
	adminTrading.POST("/listings/:id/remove", m.trading.StepUp(), m.trading.AdminRemoveListing)
	adminTrading.GET("/orders", m.trading.AdminOrders)
	adminTrading.GET("/orders/:id", m.trading.AdminOrderDetail)

	paymentPassword := mounts.Authenticated.Group("/payment-password")
	paymentPassword.GET("/status", m.finance.PaymentPasswordStatus)
	paymentPassword.POST("/email-code", m.finance.SendPaymentPasswordCode)
	paymentPassword.POST("/set", m.finance.SetPaymentPassword)
	paymentPassword.POST("/change", m.finance.ChangePaymentPassword)
	paymentPassword.POST("/reset", m.finance.ResetPaymentPassword)

	wallets := mounts.Authenticated.Group("/wallets")
	wallets.GET("/summary", m.finance.WalletSummary)
	wallets.GET("/transactions", m.finance.WalletTransactions)
	wallets.POST("/allocations", m.finance.Allocate)

	withdrawals := mounts.Authenticated.Group("/withdrawals")
	withdrawals.POST("", m.finance.ApplyWithdrawal)
	withdrawals.GET("", m.finance.ListWithdrawals)
	withdrawals.GET("/:id", m.finance.GetWithdrawal)
	withdrawals.POST("/:id/cancel", m.finance.CancelWithdrawal)

	adminFinance := mounts.Admin.Group("/finance")
	adminFinance.GET("/withdrawal-settings", m.finance.AdminGetWithdrawalSettings)
	adminFinance.PUT("/withdrawal-settings", m.finance.StepUp(), m.finance.AdminUpdateWithdrawalSettings)
	adminFinance.GET("/withdrawals", m.finance.AdminListWithdrawals)
	adminFinance.GET("/withdrawals/:id", m.finance.AdminGetWithdrawal)
	adminFinance.POST("/withdrawals/:id/review", m.finance.StepUp(), m.finance.AdminReview)
	adminFinance.GET("/withdrawals/:id/recipient", m.finance.StepUp(), m.finance.AdminRevealRecipient)
	adminFinance.POST("/withdrawals/:id/payout-attempts", m.finance.StepUp(), m.finance.AdminStartPayout)
	adminFinance.GET("/withdrawals/:id/payout-attempts/:attempt_id/evidence", m.finance.AdminListEvidence)
	adminFinance.POST("/withdrawals/:id/payout-attempts/:attempt_id/evidence", m.finance.StepUp(), m.finance.AdminUploadEvidence)
	adminFinance.POST("/withdrawals/:id/payout-attempts/:attempt_id/complete", m.finance.StepUp(), m.finance.AdminCompletePayout)
	adminFinance.GET("/withdrawal-evidence/:evidence_id/download", m.finance.StepUp(), m.finance.AdminDownloadEvidence)

	user := mounts.Authenticated.Group("/user")
	user.GET("/profile", m.profile.Get)
	user.PUT("", m.profile.Update)
	user.POST("/agreements/:document/confirm", m.profile.ConfirmAgreement)

	userConsole := mounts.Authenticated.Group("/user-console")
	userConsole.GET("/overview", m.userConsole.Overview)
	userConsole.GET("/redemptions", m.userConsole.PersonalRedemptions)

	organizations := mounts.Authenticated.Group("/organizations")
	organizations.GET("", m.organization.List)
	organizations.POST("", m.organization.Create)
	organizations.POST("/invitations/:token/accept", m.organization.AcceptInvitation)
	organizations.GET("/:organization_id", m.organization.Get)
	organizations.GET("/:organization_id/dashboard", m.organization.Dashboard)
	organizations.PATCH("/:organization_id", m.organization.Update)
	organizations.POST("/:organization_id/transfer-ownership", m.organization.TransferOwnership)
	organizations.POST("/:organization_id/leave", m.organization.Leave)
	organizations.GET("/:organization_id/members", m.organization.ListMembers)
	organizations.GET("/:organization_id/members/options", m.organization.MemberOptions)
	organizations.PATCH("/:organization_id/members/:user_id", m.organization.UpdateMember)
	organizations.DELETE("/:organization_id/members/:user_id", m.organization.RemoveMember)
	organizations.GET("/:organization_id/invitations", m.organization.ListInvitations)
	organizations.POST("/:organization_id/invitations", m.organization.Invite)
	organizations.DELETE("/:organization_id/invitations/:invitation_id", m.organization.RevokeInvitation)
	organizations.GET("/:organization_id/groups/available", m.organization.AvailableGroups)
	organizations.GET("/:organization_id/keys", m.organization.ListAPIKeys)
	organizations.GET("/:organization_id/keys/options", m.organization.APIKeyOptions)
	organizations.POST("/:organization_id/keys", m.organization.CreateAPIKey)
	organizations.PUT("/:organization_id/keys/:key_id", m.organization.UpdateAPIKey)
	organizations.DELETE("/:organization_id/keys/:key_id", m.organization.DeleteAPIKey)
	organizations.POST("/:organization_id/keys/:key_id/transfer", m.organization.TransferAPIKey)
	organizations.GET("/:organization_id/usage", m.organization.Usage)
	organizations.GET("/:organization_id/usage/analytics", m.organization.UsageAnalytics)
	organizations.GET("/:organization_id/usage/records", m.organization.UsageRecords)
	organizations.GET("/:organization_id/usage/records/:kind/:record_id", m.organization.UsageRecordDetail)
	organizations.GET("/:organization_id/usage/export.csv", m.organization.ExportUsageCSV)
	organizations.GET("/:organization_id/platform-quotas", m.organization.PlatformQuotas)
	organizations.GET("/:organization_id/audit-logs", m.organization.AuditLogs)
	organizations.GET("/:organization_id/billing/overview", m.organization.Billing)
	organizations.GET("/:organization_id/billing/transactions", m.organization.ListBalanceTransactions)
	organizations.GET("/:organization_id/billing/transactions/export.csv", m.organization.ExportBalanceTransactionsCSV)
	organizations.POST("/:organization_id/billing/redeem", m.organization.Redeem)

	mounts.Authenticated.GET("/organization-invitations", m.organization.ListMyInvitations)
	mounts.Authenticated.GET("/organization-invitations/:token", m.organization.GetMyInvitation)
	mounts.Authenticated.POST("/organization-invitations/respond", m.organization.RespondToInvitation)
	mounts.Authenticated.POST("/organization-invitations/:token/accept", m.organization.AcceptInvitation)

	adminOrganizations := mounts.Admin.Group("/organizations")
	adminOrganizations.GET("", m.adminOrganization.List)
	adminOrganizations.PATCH("/:id", m.adminOrganization.Update)
	adminOrganizations.POST("/:id/balance", m.adminOrganization.Recharge)
	adminOrganizations.POST("/:id/refund", m.adminOrganization.Refund)
	adminOrganizations.GET("/:id/balance-history", m.adminOrganization.BalanceHistory)
	adminOrganizations.GET("/:id/platform-quotas", m.adminOrganization.PlatformQuotas)
	adminOrganizations.PUT("/:id/platform-quotas", m.adminOrganization.UpdatePlatformQuotas)
	adminOrganizations.POST("/:id/platform-quotas/reset", m.adminOrganization.ResetPlatformQuota)
}

func ProvideRegistry(module *RuntimeModule) *extension.Registry {
	return extension.NewRegistry(module)
}

var ProviderSet = wire.NewSet(
	tokenhubschema.WireSet,
	tokenhubauth.WireSet,
	tokenhubbilling.WireSet,
	finance.WireSet,
	userconsole.WireSet,
	organization.WireSet,
	tokenhubpayment.WireSet,
	profile.WireSet,
	trading.WireSet,
	NewRuntimeModule,
	NewModule,
	ProvideRegistry,
	wire.Bind(new(extension.HTTPRegistrar), new(*Module)),
)
