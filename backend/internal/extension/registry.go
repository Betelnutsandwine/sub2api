// Package extension defines the stable integration points used by optional
// in-process business extensions. Core packages depend on these contracts and
// never on a concrete extension implementation.
package extension

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Module is the minimum contract implemented by an extension.
type Module interface {
	Name() string
}

// HTTPMounts contains pre-configured route groups. Authenticated and Admin
// already carry the core authentication and audit middleware.
type HTTPMounts struct {
	Engine        *gin.Engine
	V1            *gin.RouterGroup
	Authenticated *gin.RouterGroup
	Admin         *gin.RouterGroup
}

// HTTPRegistrar contributes routes without making the core router aware of
// concrete handlers or business types.
type HTTPRegistrar interface {
	RegisterHTTP(HTTPMounts)
}

// APIKeyAuthRequest is the extension-neutral API-key authorization input.
type APIKeyAuthRequest struct {
	APIKeyID int64
	UserID   int64
	GroupID  int64
	Platform string
}

// APIKeyAuthDecision tells the core whether an extension owns a key. A module
// that does not own the key returns Handled=false.
type APIKeyAuthDecision struct {
	Handled      bool
	Authorized   bool
	Subject      SubjectRef
	Metadata     map[string]any
	Billing      *APIKeyBillingSnapshot
	Subscription *SubscriptionSnapshot
}

// APIKeyBillingSnapshot is an immutable extension-owned authorization and
// billing view. Core gateway code may consume it without importing concrete
// TokenHub entities or querying extension tables itself.
type APIKeyBillingSnapshot struct {
	ID                      int64
	Name                    string
	Status                  string
	Balance                 float64
	MemberRole              string
	MemberStatus            string
	DefaultMonthlyBudgetUSD float64
	MemberMonthlyBudgetUSD  *float64
	MonthlyUsedUSD          float64
	DefaultRPMLimit         int
	MemberRPMLimit          *int
	AllowedGroups           []int64
	PlatformQuotas          map[string]PlatformQuotaSnapshot
}

type PlatformQuotaSnapshot struct {
	DailyLimitUSD      *float64
	WeeklyLimitUSD     *float64
	MonthlyLimitUSD    *float64
	DailyUsageUSD      float64
	WeeklyUsageUSD     float64
	MonthlyUsageUSD    float64
	DailyWindowStart   *time.Time
	WeeklyWindowStart  *time.Time
	MonthlyWindowStart *time.Time
}

type SubscriptionSnapshot struct {
	ID                 int64
	SubjectID          int64
	GroupID            int64
	StartsAt           time.Time
	ExpiresAt          time.Time
	Status             string
	DailyWindowStart   *time.Time
	WeeklyWindowStart  *time.Time
	MonthlyWindowStart *time.Time
	DailyUsageUSD      float64
	WeeklyUsageUSD     float64
	MonthlyUsageUSD    float64
	AssignedBy         *int64
	AssignedAt         time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          *time.Time
}

// AuthorizationError lets an extension reject a request without forcing the
// core authentication middleware to know extension-specific error codes.
type AuthorizationError struct {
	Status  int
	Code    string
	Message string
}

func (e *AuthorizationError) Error() string {
	if e == nil {
		return "extension authorization failed"
	}
	return e.Message
}

func (e *AuthorizationError) HTTPStatus() int {
	if e == nil || e.Status == 0 {
		return http.StatusForbidden
	}
	return e.Status
}

// APIKeyAuthPolicy can take over authorization for extension-owned API keys.
type APIKeyAuthPolicy interface {
	AuthorizeAPIKey(context.Context, APIKeyAuthRequest) (APIKeyAuthDecision, error)
}

// SubjectRef identifies a billing/payment subject without leaking a concrete
// business entity into core packages.
type SubjectRef struct {
	Namespace string
	ID        int64
}

// BillingCommand is passed to extension billing hooks inside the core SQL
// transaction so all debits and quota updates remain atomic.
type BillingCommand struct {
	Operation string
	RequestID string
	APIKeyID  int64
	UserID    int64
	GroupID   int64
	Platform  string
	CostUSD   float64

	SubscriptionID   *int64
	SubscriptionCost float64
	MemberCost       float64
	HoldAmount       float64
	ActualAmount     float64
	ReferenceID      string
	Metadata         map[string]any
}

const (
	BillingOperationUsage        = "usage"
	BillingOperationBatchHold    = "batch_image_hold"
	BillingOperationBatchCapture = "batch_image_capture"
	BillingOperationBatchRelease = "batch_image_release"
)

// BillingResult carries extension-owned balance state back to the core
// transaction coordinator without exposing the extension's entity types.
type BillingResult struct {
	Handled            bool
	NewBalance         *float64
	FrozenBalance      *float64
	BalanceOverdrafted bool
}

// BillingHook applies extension-owned charging rules in the caller's tx.
type BillingHook interface {
	ApplyBilling(context.Context, *sql.Tx, BillingCommand) (BillingResult, error)
}

// LoginEvent is emitted after a successful login.
type LoginEvent struct {
	UserID    int64
	IP        string
	UserAgent string
	LoginAt   time.Time
	Metadata  map[string]string
}

// LoginObserver records or reacts to successful authentication.
type LoginObserver interface {
	ObserveLogin(context.Context, LoginEvent) error
}

// SettingsDecorator appends extension-owned public settings.
type SettingsDecorator interface {
	DecorateSettings(context.Context, map[string]any) error
}

type PaymentSubjectRequest struct {
	PaymentOrderID       int64
	UserID               int64
	LegacyOrganizationID *int64
}

// PaymentSubjectResolver resolves sidecar-owned payment targets. A resolver
// returns Handled=false for orders outside its namespace.
type PaymentSubjectResolver interface {
	ResolvePaymentSubject(context.Context, PaymentSubjectRequest) (subject SubjectRef, handled bool, err error)
}

type PaymentSubjectStore interface {
	StorePaymentSubject(context.Context, SQLExecutor, int64, SubjectRef) error
}

// PaymentFundingSnapshot captures the principal/bonus split at order creation.
// It must be persisted in the same transaction as the payment order because
// the credited total alone cannot safely identify withdrawable principal.
type PaymentFundingSnapshot struct {
	OrderID         int64
	UserID          int64
	PrincipalAmount float64
	BonusAmount     float64
	Multiplier      float64
	Currency        string
	Subject         SubjectRef
}

type PaymentFundingSnapshotStore interface {
	StorePaymentFundingSnapshot(context.Context, SQLExecutor, PaymentFundingSnapshot) error
}

const (
	PaymentSubjectValidateOwner        = "validate_owner"
	PaymentSubjectBalance              = "balance"
	PaymentSubjectCashBalance          = "cash_balance"
	PaymentSubjectFulfillBalance       = "fulfill_balance"
	PaymentSubjectFulfillSubscription  = "fulfill_subscription"
	PaymentSubjectPurchaseSubscription = "purchase_subscription"
	PaymentSubjectFindSubscription     = "find_subscription"
	PaymentSubjectAdjustBalance        = "adjust_balance"
	PaymentSubjectAdjustSubscription   = "adjust_subscription"
	PaymentSubjectNotificationOwner    = "notification_owner"
	PaymentSubjectCreateOrder          = "create_order"
	PaymentSubjectFulfillOrder         = "fulfill_order"
	PaymentSubjectOrderTerminal        = "order_terminal"
	PaymentSubjectSweepOrders          = "sweep_orders"
)

// PaymentSubjectCommand is the extension-neutral payment lifecycle input.
// Subject-specific persistence remains owned by the extension implementation.
type PaymentSubjectCommand struct {
	Operation        string
	Subject          SubjectRef
	UserID           int64
	OrderID          int64
	GroupID          int64
	SubscriptionID   int64
	Days             int
	Amount           float64
	GatewayAmount    float64
	OrderType        string
	PaymentType      string
	Currency         string
	TerminalStatus   string
	RecoverableUntil *time.Time
	Reason           string
	Reference        string
	Executor         SQLQueryExecutor
}

type PaymentSubjectResult struct {
	Handled        bool
	Authorized     bool
	Balance        float64
	SubscriptionID int64
	ExpiresAt      *time.Time
	OwnerUserID    int64
}

type PaymentSubjectLifecycle interface {
	HandlePaymentSubject(context.Context, PaymentSubjectCommand) (PaymentSubjectResult, error)
}

// SQLExecutor is the subset shared by database/sql transactions and Ent
// transactional clients. It lets an extension persist sidecar state in the
// caller's transaction without exposing either persistence implementation.
type SQLExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// SQLQueryExecutor is used by extension-owned mutations that must participate
// in a transaction opened by the core service.
type SQLQueryExecutor interface {
	SQLExecutor
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type PlanTargetRequest struct {
	PlanID       int64
	LegacyTarget string
}

// PlanTargetStore owns extension-specific subscription plan visibility. Reads
// are sidecar-first with the legacy core column supplied only as a rollback
// fallback. Writes run in the same transaction as the core plan mutation.
type PlanTargetStore interface {
	ResolvePlanTarget(context.Context, PlanTargetRequest) (target string, handled bool, err error)
	StorePlanTarget(context.Context, SQLExecutor, int64, string) error
	DeletePlanTarget(context.Context, SQLExecutor, int64) error
}

// Registry is an immutable ordered collection of extension modules.
type Registry struct {
	modules []Module
}

func NewRegistry(modules ...Module) *Registry {
	filtered := make([]Module, 0, len(modules))
	for _, module := range modules {
		if module != nil {
			filtered = append(filtered, module)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].Name() < filtered[j].Name() })
	return &Registry{modules: filtered}
}

func (r *Registry) RegisterHTTP(mounts HTTPMounts) {
	if r == nil {
		return
	}
	for _, module := range r.modules {
		if registrar, ok := module.(HTTPRegistrar); ok {
			registrar.RegisterHTTP(mounts)
		}
	}
}

func (r *Registry) AuthorizeAPIKey(ctx context.Context, request APIKeyAuthRequest) (APIKeyAuthDecision, error) {
	if r == nil {
		return APIKeyAuthDecision{}, nil
	}
	for _, module := range r.modules {
		policy, ok := module.(APIKeyAuthPolicy)
		if !ok {
			continue
		}
		decision, err := policy.AuthorizeAPIKey(ctx, request)
		if err != nil || decision.Handled {
			return decision, err
		}
	}
	return APIKeyAuthDecision{}, nil
}

func (r *Registry) ApplyBilling(ctx context.Context, tx *sql.Tx, command BillingCommand) (BillingResult, error) {
	if r == nil {
		return BillingResult{}, nil
	}
	for _, module := range r.modules {
		hook, ok := module.(BillingHook)
		if !ok {
			continue
		}
		result, err := hook.ApplyBilling(ctx, tx, command)
		if err != nil || result.Handled {
			return result, err
		}
	}
	return BillingResult{}, nil
}

func (r *Registry) ObserveLogin(ctx context.Context, event LoginEvent) error {
	if r == nil {
		return nil
	}
	for _, module := range r.modules {
		if observer, ok := module.(LoginObserver); ok {
			if err := observer.ObserveLogin(ctx, event); err != nil {
				return fmt.Errorf("extension %s login observer: %w", module.Name(), err)
			}
		}
	}
	return nil
}

func (r *Registry) DecorateSettings(ctx context.Context, settings map[string]any) error {
	if r == nil {
		return nil
	}
	for _, module := range r.modules {
		if decorator, ok := module.(SettingsDecorator); ok {
			if err := decorator.DecorateSettings(ctx, settings); err != nil {
				return fmt.Errorf("extension %s settings decorator: %w", module.Name(), err)
			}
		}
	}
	return nil
}

func (r *Registry) ResolvePaymentSubject(ctx context.Context, request PaymentSubjectRequest) (SubjectRef, bool, error) {
	if r == nil {
		return SubjectRef{}, false, nil
	}
	for _, module := range r.modules {
		resolver, ok := module.(PaymentSubjectResolver)
		if !ok {
			continue
		}
		subject, handled, err := resolver.ResolvePaymentSubject(ctx, request)
		if err != nil || handled {
			return subject, handled, err
		}
	}
	return SubjectRef{}, false, nil
}

func (r *Registry) StorePaymentSubject(ctx context.Context, exec SQLExecutor, orderID int64, subject SubjectRef) error {
	if r == nil {
		return nil
	}
	for _, module := range r.modules {
		store, ok := module.(PaymentSubjectStore)
		if !ok {
			continue
		}
		if err := store.StorePaymentSubject(ctx, exec, orderID, subject); err != nil {
			return fmt.Errorf("extension %s payment subject store: %w", module.Name(), err)
		}
	}
	return nil
}

func (r *Registry) StorePaymentFundingSnapshot(ctx context.Context, exec SQLExecutor, snapshot PaymentFundingSnapshot) error {
	if r == nil {
		return nil
	}
	for _, module := range r.modules {
		store, ok := module.(PaymentFundingSnapshotStore)
		if !ok {
			continue
		}
		if err := store.StorePaymentFundingSnapshot(ctx, exec, snapshot); err != nil {
			return fmt.Errorf("extension %s store payment funding snapshot: %w", module.Name(), err)
		}
	}
	return nil
}

func (r *Registry) HandlePaymentSubject(ctx context.Context, command PaymentSubjectCommand) (PaymentSubjectResult, error) {
	if r == nil {
		return PaymentSubjectResult{}, nil
	}
	for _, module := range r.modules {
		handler, ok := module.(PaymentSubjectLifecycle)
		if !ok {
			continue
		}
		result, err := handler.HandlePaymentSubject(ctx, command)
		if err != nil || result.Handled {
			return result, err
		}
	}
	return PaymentSubjectResult{}, nil
}

func (r *Registry) ResolvePlanTarget(ctx context.Context, request PlanTargetRequest) (string, bool, error) {
	if r == nil {
		return "", false, nil
	}
	for _, module := range r.modules {
		store, ok := module.(PlanTargetStore)
		if !ok {
			continue
		}
		target, handled, err := store.ResolvePlanTarget(ctx, request)
		if err != nil || handled {
			return target, handled, err
		}
	}
	return "", false, nil
}

func (r *Registry) StorePlanTarget(ctx context.Context, exec SQLExecutor, planID int64, target string) error {
	if r == nil {
		return nil
	}
	for _, module := range r.modules {
		if store, ok := module.(PlanTargetStore); ok {
			if err := store.StorePlanTarget(ctx, exec, planID, target); err != nil {
				return fmt.Errorf("extension %s store plan target: %w", module.Name(), err)
			}
		}
	}
	return nil
}

func (r *Registry) DeletePlanTarget(ctx context.Context, exec SQLExecutor, planID int64) error {
	if r == nil {
		return nil
	}
	for _, module := range r.modules {
		if store, ok := module.(PlanTargetStore); ok {
			if err := store.DeletePlanTarget(ctx, exec, planID); err != nil {
				return fmt.Errorf("extension %s delete plan target: %w", module.Name(), err)
			}
		}
	}
	return nil
}

var migrationSources = struct {
	sync.RWMutex
	items []MigrationSource
}{}
