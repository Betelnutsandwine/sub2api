package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestGroupRepositoryLoadAPIKeyCounts(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	mock.ExpectQuery(`SELECT group_id, COUNT\(\*\).*FROM api_keys`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"group_id", "count"}).
			AddRow(int64(11), int64(2)).
			AddRow(int64(13), int64(1)))
	mock.ExpectClose()

	repo := &groupRepository{sql: db}
	counts, err := repo.loadAPIKeyCounts(context.Background(), []int64{11, 12, 13})

	require.NoError(t, err)
	require.Equal(t, int64(2), counts[11])
	require.Zero(t, counts[12])
	require.Equal(t, int64(1), counts[13])
}
