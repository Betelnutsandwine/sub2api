package payment

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	tokenhubent "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organization"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationbalancetransaction"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationmember"
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent/organizationsubscription"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	organizationActive       = "active"
	organizationOwner        = "owner"
	organizationMemberActive = "active"
	subscriptionActive       = "active"
	subscriptionExpired      = "expired"
)

// Lifecycle owns all organization-specific payment mutations. Core payment
// code passes only a SubjectRef and neutral command data.
type Lifecycle struct {
	client *tokenhubent.Client
}

func NewLifecycle(client *tokenhubent.Client) *Lifecycle {
	return &Lifecycle{client: client}
}

func (l *Lifecycle) HandlePaymentSubject(ctx context.Context, command extension.PaymentSubjectCommand) (extension.PaymentSubjectResult, error) {
	if l == nil || l.client == nil || command.Subject.Namespace != "organization" || command.Subject.ID <= 0 {
		return extension.PaymentSubjectResult{}, nil
	}
	result := extension.PaymentSubjectResult{Handled: true}
	var err error
	switch command.Operation {
	case extension.PaymentSubjectValidateOwner:
		result.Authorized, err = l.validateOwner(ctx, command.Subject.ID, command.UserID)
	case extension.PaymentSubjectBalance:
		result.Balance, err = l.balance(ctx, command.Subject.ID)
	case extension.PaymentSubjectFulfillBalance:
		err = l.fulfillBalance(ctx, command)
	case extension.PaymentSubjectFulfillSubscription:
		result.SubscriptionID, err = l.fulfillSubscription(ctx, command)
	case extension.PaymentSubjectFindSubscription:
		result.SubscriptionID, result.ExpiresAt, err = l.findSubscription(ctx, command.Subject.ID, command.GroupID)
	case extension.PaymentSubjectAdjustBalance:
		result.Balance, err = l.adjustBalance(ctx, command)
	case extension.PaymentSubjectAdjustSubscription:
		result.ExpiresAt, err = l.adjustSubscription(ctx, command)
	case extension.PaymentSubjectNotificationOwner:
		result.OwnerUserID, err = l.notificationOwner(ctx, command.Subject.ID)
	default:
		return extension.PaymentSubjectResult{}, nil
	}
	return result, err
}

func (l *Lifecycle) validateOwner(ctx context.Context, organizationID, userID int64) (bool, error) {
	exists, err := l.client.Organization.Query().Where(
		organization.IDEQ(organizationID),
		organization.StatusEQ(organizationActive),
		organization.DeletedAtIsNil(),
	).Exist(ctx)
	if err != nil || !exists {
		return false, err
	}
	return l.client.OrganizationMember.Query().Where(
		organizationmember.OrganizationIDEQ(organizationID),
		organizationmember.UserIDEQ(userID),
		organizationmember.RoleEQ(organizationOwner),
		organizationmember.StatusEQ(organizationMemberActive),
	).Exist(ctx)
}

func (l *Lifecycle) balance(ctx context.Context, organizationID int64) (float64, error) {
	org, err := l.client.Organization.Query().Where(organization.IDEQ(organizationID), organization.DeletedAtIsNil()).Only(ctx)
	if err != nil {
		return 0, err
	}
	return org.Balance, nil
}

func (l *Lifecycle) fulfillBalance(ctx context.Context, command extension.PaymentSubjectCommand) error {
	tx, err := l.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	referenceID := fmt.Sprintf("%d", command.OrderID)
	exists, err := tx.OrganizationBalanceTransaction.Query().Where(
		organizationbalancetransaction.ReferenceTypeEQ("payment_order"),
		organizationbalancetransaction.ReferenceIDEQ(referenceID),
	).Exist(ctx)
	if err != nil {
		return err
	}
	if !exists {
		org, updateErr := tx.Organization.UpdateOneID(command.Subject.ID).AddBalance(command.Amount).Save(ctx)
		if updateErr != nil {
			return updateErr
		}
		if _, updateErr = tx.OrganizationBalanceTransaction.Create().
			SetOrganizationID(command.Subject.ID).
			SetActorUserID(command.UserID).
			SetType("recharge").
			SetReferenceType("payment_order").
			SetReferenceID(referenceID).
			SetAmount(command.Amount).
			SetBalanceAfter(org.Balance).
			Save(ctx); updateErr != nil {
			return updateErr
		}
	}
	return tx.Commit()
}

func (l *Lifecycle) fulfillSubscription(ctx context.Context, command extension.PaymentSubjectCommand) (int64, error) {
	tx, err := l.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now()
	var subscriptionID int64
	var previousExpiresAt *time.Time
	existing, lookupErr := tx.OrganizationSubscription.Query().Where(
		organizationsubscription.OrganizationIDEQ(command.Subject.ID),
		organizationsubscription.GroupIDEQ(command.GroupID),
		organizationsubscription.DeletedAtIsNil(),
	).Only(ctx)
	if lookupErr == nil {
		subscriptionID = existing.ID
		previous := existing.ExpiresAt
		previousExpiresAt = &previous
		base := existing.ExpiresAt
		if base.Before(now) {
			base = now
		}
		if _, err = tx.OrganizationSubscription.UpdateOneID(existing.ID).
			SetStatus(subscriptionActive).
			SetStartsAt(now).
			SetExpiresAt(base.AddDate(0, 0, command.Days)).
			Save(ctx); err != nil {
			return 0, err
		}
	} else if tokenhubent.IsNotFound(lookupErr) {
		created, createErr := tx.OrganizationSubscription.Create().
			SetOrganizationID(command.Subject.ID).
			SetGroupID(command.GroupID).
			SetStartsAt(now).
			SetExpiresAt(now.AddDate(0, 0, command.Days)).
			SetStatus(subscriptionActive).
			SetAssignedBy(command.UserID).
			Save(ctx)
		if createErr != nil {
			return 0, createErr
		}
		subscriptionID = created.ID
	} else {
		return 0, lookupErr
	}
	changes := map[string]any{"group_id": command.GroupID, "days": command.Days, "order_id": command.OrderID}
	if previousExpiresAt != nil {
		changes["previous_expires_at"] = previousExpiresAt
	}
	if err = writePaymentAudit(ctx, tx.Client(), command.Subject.ID, command.UserID, "subscription.assigned", "subscription", fmt.Sprintf("%d", subscriptionID), changes, "支付订单变更企业订阅"); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return subscriptionID, nil
}

func (l *Lifecycle) findSubscription(ctx context.Context, organizationID, groupID int64) (int64, *time.Time, error) {
	sub, err := l.client.OrganizationSubscription.Query().Where(
		organizationsubscription.OrganizationIDEQ(organizationID),
		organizationsubscription.GroupIDEQ(groupID),
		organizationsubscription.DeletedAtIsNil(),
		organizationsubscription.StatusEQ(subscriptionActive),
	).Only(ctx)
	if err != nil {
		return 0, nil, err
	}
	expiresAt := sub.ExpiresAt
	return sub.ID, &expiresAt, nil
}

func (l *Lifecycle) adjustBalance(ctx context.Context, command extension.PaymentSubjectCommand) (float64, error) {
	if command.Amount == 0 {
		return l.balance(ctx, command.Subject.ID)
	}
	tx, err := l.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	org, err := tx.Organization.Query().Where(organization.IDEQ(command.Subject.ID), organization.DeletedAtIsNil()).ForUpdate().Only(ctx)
	if err != nil {
		return 0, err
	}
	newBalance := org.Balance + command.Amount
	if newBalance < -0.00000001 {
		return 0, infraerrors.BadRequest("BALANCE_NOT_ENOUGH", "refund amount exceeds organization balance")
	}
	if newBalance < 0 {
		newBalance = 0
	}
	if _, err = tx.Organization.UpdateOneID(command.Subject.ID).SetBalance(newBalance).Save(ctx); err != nil {
		return 0, err
	}
	reference := strings.TrimSpace(command.Reference)
	if reference == "" {
		reference = fmt.Sprintf("%d:refund:%d", command.OrderID, time.Now().UnixNano())
	}
	transactionType := "refund_deduct"
	action := "balance.refund_adjusted"
	summary := "退款调整企业余额"
	if command.Amount > 0 {
		transactionType = "refund_rollback"
		action = "balance.refund_rolled_back"
		summary = "回滚退款恢复企业余额"
	}
	if _, err = tx.OrganizationBalanceTransaction.Create().
		SetOrganizationID(command.Subject.ID).
		SetActorUserID(command.UserID).
		SetType(transactionType).
		SetReferenceType("payment_refund").
		SetReferenceID(reference).
		SetAmount(command.Amount).
		SetBalanceAfter(newBalance).
		SetNotes(command.Reason).
		Save(ctx); err != nil {
		return 0, err
	}
	changes := map[string]any{"amount": command.Amount, "balance_after": newBalance, "order_id": command.OrderID, "type": transactionType}
	if err = writePaymentAudit(ctx, tx.Client(), command.Subject.ID, command.UserID, action, "organization", fmt.Sprintf("%d", command.Subject.ID), changes, summary); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return newBalance, nil
}

func (l *Lifecycle) adjustSubscription(ctx context.Context, command extension.PaymentSubjectCommand) (*time.Time, error) {
	if command.SubscriptionID <= 0 || command.Days == 0 {
		return nil, nil
	}
	tx, err := l.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sub, err := tx.OrganizationSubscription.Query().Where(
		organizationsubscription.IDEQ(command.SubscriptionID),
		organizationsubscription.OrganizationIDEQ(command.Subject.ID),
		organizationsubscription.DeletedAtIsNil(),
	).ForUpdate().Only(ctx)
	if err != nil {
		return nil, err
	}
	expiresAt := sub.ExpiresAt.AddDate(0, 0, command.Days)
	status := subscriptionActive
	if !expiresAt.After(time.Now()) {
		status = subscriptionExpired
	}
	if _, err = tx.OrganizationSubscription.UpdateOneID(sub.ID).SetExpiresAt(expiresAt).SetStatus(status).Save(ctx); err != nil {
		return nil, err
	}
	action := "subscription.refunded"
	summary := "退款调整企业订阅"
	if command.Days > 0 {
		action = "subscription.refund_rolled_back"
		summary = "回滚退款恢复企业订阅"
	}
	changes := map[string]any{"days": command.Days, "order_id": command.OrderID, "expires_at": expiresAt, "status": status}
	if err = writePaymentAudit(ctx, tx.Client(), command.Subject.ID, command.UserID, action, "subscription", fmt.Sprintf("%d", sub.ID), changes, summary); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &expiresAt, nil
}

func (l *Lifecycle) notificationOwner(ctx context.Context, organizationID int64) (int64, error) {
	owner, err := l.client.OrganizationMember.Query().Where(
		organizationmember.OrganizationIDEQ(organizationID),
		organizationmember.RoleEQ(organizationOwner),
		organizationmember.StatusEQ(organizationMemberActive),
	).Only(ctx)
	if err != nil {
		return 0, err
	}
	return owner.UserID, nil
}

func writePaymentAudit(ctx context.Context, client *tokenhubent.Client, organizationID, actorUserID int64, action, targetType, targetID string, changes map[string]any, summary string) error {
	_, err := client.OrganizationAuditLog.Create().
		SetOrganizationID(organizationID).
		SetActorUserID(actorUserID).
		SetActorType("payment").
		SetCategory("billing").
		SetAction(action).
		SetTargetType(targetType).
		SetTargetID(targetID).
		SetChanges(changes).
		SetSummary(summary).
		Save(ctx)
	return err
}
