package payment

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/extension"
	"github.com/stretchr/testify/require"
)

func TestResolvePaymentSubjectPrefersSidecar(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`SELECT subject_namespace, subject_id\s+FROM tokenhub_payment_targets`).WithArgs(int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"subject_namespace", "subject_id"}).AddRow("organization", int64(42)))
	legacy := int64(7)
	subject, handled, err := NewSubjectResolver(db).ResolvePaymentSubject(context.Background(), extension.PaymentSubjectRequest{
		PaymentOrderID: 8, UserID: 3, LegacyOrganizationID: &legacy,
	})
	require.NoError(t, err)
	require.True(t, handled)
	require.Equal(t, extension.SubjectRef{Namespace: "organization", ID: 42}, subject)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResolvePaymentSubjectFallsBackToLegacyColumn(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`FROM tokenhub_payment_targets`).WithArgs(int64(8)).WillReturnError(sql.ErrNoRows)
	legacy := int64(7)
	subject, handled, err := NewSubjectResolver(db).ResolvePaymentSubject(context.Background(), extension.PaymentSubjectRequest{
		PaymentOrderID: 8, UserID: 3, LegacyOrganizationID: &legacy,
	})
	require.NoError(t, err)
	require.True(t, handled)
	require.Equal(t, extension.SubjectRef{Namespace: "organization", ID: 7}, subject)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestStorePaymentSubjectPreservesExtensionNamespace(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectExec(`UPDATE payment_orders SET organization_id = NULL`).WithArgs(int64(81)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tokenhub_payment_targets`).WithArgs(int64(81), "token_trade", int64(19)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	err = NewSubjectResolver(db).StorePaymentSubject(context.Background(), db, 81, extension.SubjectRef{Namespace: "token_trade", ID: 19})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPlanTargetSidecarLifecycle(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	resolver := NewSubjectResolver(db)
	mock.ExpectQuery(`SELECT target_type\s+FROM tokenhub_subscription_plan_targets`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"target_type"}).AddRow("organization"))
	target, handled, err := resolver.ResolvePlanTarget(context.Background(), extension.PlanTargetRequest{PlanID: 11, LegacyTarget: "personal"})
	require.NoError(t, err)
	require.True(t, handled)
	require.Equal(t, "organization", target)

	mock.ExpectExec(`INSERT INTO tokenhub_subscription_plan_targets`).WithArgs(int64(11), "personal").
		WillReturnResult(sqlmock.NewResult(1, 1))
	require.NoError(t, resolver.StorePlanTarget(context.Background(), db, 11, "PERSONAL"))
	mock.ExpectExec(`DELETE FROM tokenhub_subscription_plan_targets`).WithArgs(int64(11)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, resolver.DeletePlanTarget(context.Background(), db, 11))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResolvePlanTargetFallsBackToLegacyColumn(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`FROM tokenhub_subscription_plan_targets`).WithArgs(int64(11)).WillReturnError(sql.ErrNoRows)
	target, handled, err := NewSubjectResolver(db).ResolvePlanTarget(context.Background(), extension.PlanTargetRequest{
		PlanID: 11, LegacyTarget: "organization",
	})
	require.NoError(t, err)
	require.True(t, handled)
	require.Equal(t, "organization", target)
	require.NoError(t, mock.ExpectationsWereMet())
}
