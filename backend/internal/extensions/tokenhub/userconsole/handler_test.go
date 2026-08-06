package userconsole

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPersonalRedemptionsRequiresAuthenticatedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/user-console/redemptions", nil)

	NewUserConsoleHandler(&UserConsoleService{}).PersonalRedemptions(ctx)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestPersonalRedemptionsUsesAuthenticatedUserAndNormalizesLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectQuery(`(?s)FROM redeem_codes rc.*WHERE rc.used_by = \$1.*LIMIT \$2`).
		WithArgs(int64(42), 25).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "type", "value", "used_at", "code", "notes", "group_id", "group_name", "validity_days",
		}))
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/user-console/redemptions?limit=99", nil)
	ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})

	NewUserConsoleHandler(&UserConsoleService{db: db}).PersonalRedemptions(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}
