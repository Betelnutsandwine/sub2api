package payment

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/google/wire"
)

type SubjectResolver struct {
	db *sql.DB
}

func (r *SubjectResolver) ResolvePlanTarget(ctx context.Context, request extension.PlanTargetRequest) (string, bool, error) {
	if r == nil || r.db == nil || request.PlanID <= 0 {
		return "", false, nil
	}
	var target string
	err := r.db.QueryRowContext(ctx, `
		SELECT target_type
		FROM tokenhub_subscription_plan_targets
		WHERE subscription_plan_id = $1
	`, request.PlanID).Scan(&target)
	if err == nil {
		return normalizePlanTarget(target), true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	if strings.TrimSpace(request.LegacyTarget) != "" {
		return normalizePlanTarget(request.LegacyTarget), true, nil
	}
	return "", false, nil
}

func (r *SubjectResolver) StorePlanTarget(ctx context.Context, exec extension.SQLExecutor, planID int64, target string) error {
	if exec == nil || planID <= 0 {
		return nil
	}
	_, err := exec.ExecContext(ctx, `
		INSERT INTO tokenhub_subscription_plan_targets
			(subscription_plan_id, target_type, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
		ON CONFLICT (subscription_plan_id) DO UPDATE SET
			target_type = EXCLUDED.target_type,
			updated_at = NOW()
	`, planID, normalizePlanTarget(target))
	return err
}

func (r *SubjectResolver) DeletePlanTarget(ctx context.Context, exec extension.SQLExecutor, planID int64) error {
	if exec == nil || planID <= 0 {
		return nil
	}
	_, err := exec.ExecContext(ctx, `DELETE FROM tokenhub_subscription_plan_targets WHERE subscription_plan_id = $1`, planID)
	return err
}

func normalizePlanTarget(target string) string {
	if strings.EqualFold(strings.TrimSpace(target), "organization") {
		return "organization"
	}
	return "personal"
}

func NewSubjectResolver(db *sql.DB) *SubjectResolver {
	return &SubjectResolver{db: db}
}

func (r *SubjectResolver) ResolvePaymentSubject(ctx context.Context, request extension.PaymentSubjectRequest) (extension.SubjectRef, bool, error) {
	if r == nil || r.db == nil || request.PaymentOrderID <= 0 {
		return extension.SubjectRef{}, false, nil
	}
	var namespace string
	var subjectID int64
	err := r.db.QueryRowContext(ctx, `
		SELECT subject_namespace, subject_id
		FROM tokenhub_payment_targets
		WHERE payment_order_id = $1
	`, request.PaymentOrderID).Scan(&namespace, &subjectID)
	if err == nil {
		return extension.SubjectRef{Namespace: namespace, ID: subjectID}, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return extension.SubjectRef{}, false, err
	}
	if request.LegacyOrganizationID != nil {
		return extension.SubjectRef{Namespace: "organization", ID: *request.LegacyOrganizationID}, true, nil
	}
	var legacyOrganizationID sql.NullInt64
	if legacyErr := r.db.QueryRowContext(ctx, `SELECT organization_id FROM payment_orders WHERE id = $1`, request.PaymentOrderID).Scan(&legacyOrganizationID); legacyErr != nil && !errors.Is(legacyErr, sql.ErrNoRows) {
		return extension.SubjectRef{}, false, legacyErr
	}
	if legacyOrganizationID.Valid {
		return extension.SubjectRef{Namespace: "organization", ID: legacyOrganizationID.Int64}, true, nil
	}
	return extension.SubjectRef{Namespace: "personal", ID: request.UserID}, true, nil
}

func (r *SubjectResolver) StorePaymentSubject(ctx context.Context, exec extension.SQLExecutor, orderID int64, subject extension.SubjectRef) error {
	if exec == nil || orderID <= 0 {
		return nil
	}
	if subject.Namespace == "organization" && subject.ID > 0 {
		if _, err := exec.ExecContext(ctx, `UPDATE payment_orders SET organization_id = $1 WHERE id = $2`, subject.ID, orderID); err != nil {
			return err
		}
	} else {
		if _, err := exec.ExecContext(ctx, `UPDATE payment_orders SET organization_id = NULL WHERE id = $1`, orderID); err != nil {
			return err
		}
		if subject.Namespace == "" || subject.Namespace == "personal" {
			subject = extension.SubjectRef{Namespace: "personal", ID: subject.ID}
		}
	}
	_, err := exec.ExecContext(ctx, `
		INSERT INTO tokenhub_payment_targets
			(payment_order_id, subject_namespace, subject_id, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
		ON CONFLICT (payment_order_id) DO UPDATE SET
			subject_namespace = EXCLUDED.subject_namespace,
			subject_id = EXCLUDED.subject_id,
			updated_at = NOW()
	`, orderID, subject.Namespace, subject.ID)
	return err
}

var WireSet = wire.NewSet(NewSubjectResolver, NewLifecycle)
