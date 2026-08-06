package auth

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestOwnershipResolverPrefersSidecar(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`SELECT organization_id\s+FROM tokenhub_api_key_owners`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(int64(42)))

	organizationID, owned, err := NewOwnershipResolver(db).ResolveOrganizationID(context.Background(), 7)
	require.NoError(t, err)
	require.True(t, owned)
	require.Equal(t, int64(42), organizationID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOwnershipResolverFallsBackToLegacyColumn(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`SELECT organization_id\s+FROM tokenhub_api_key_owners`).
		WithArgs(int64(7)).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT organization_id FROM api_keys`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(int64(51)))

	organizationID, owned, err := NewOwnershipResolver(db).ResolveOrganizationID(context.Background(), 7)
	require.NoError(t, err)
	require.True(t, owned)
	require.Equal(t, int64(51), organizationID)
	require.NoError(t, mock.ExpectationsWereMet())
}
