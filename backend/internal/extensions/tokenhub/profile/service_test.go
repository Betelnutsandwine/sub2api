package profile

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type profileUserRepository struct {
	coreservice.UserRepository
	user *coreservice.User
}

func (r *profileUserRepository) GetByID(context.Context, int64) (*coreservice.User, error) {
	clone := *r.user
	return &clone, nil
}

func (*profileUserRepository) GetUserAvatar(context.Context, int64) (*coreservice.UserAvatar, error) {
	return nil, nil
}

func newProfileCoreService(user *coreservice.User) *coreservice.UserService {
	return coreservice.NewUserService(&profileUserRepository{user: user}, nil, nil, nil)
}

func TestGetPrefersSidecarProfile(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`FROM tokenhub_user_profiles WHERE user_id`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{
			"phone", "company", "preferred_language", "ui_theme",
			"call_anomaly_notify_enabled", "recharge_notify_enabled", "model_price_notify_enabled",
			"system_maintenance_notify_enabled", "api_security_notify_enabled",
			"terms_confirmed_at", "privacy_confirmed_at", "platform_spec_confirmed_at",
		}).AddRow("13800000000", "Sidecar Inc", "en-US", "dark", false, true, false, true, false, nil, nil, nil))

	service := NewService(db, newProfileCoreService(&coreservice.User{
		ID: 3, Phone: "legacy", Company: "Legacy Inc", PreferredLanguage: "zh-CN", UITheme: "system",
		CallAnomalyNotifyEnabled: true, RechargeNotifyEnabled: true, ModelPriceNotifyEnabled: true,
		SystemMaintenanceNotifyEnabled: true, APISecurityNotifyEnabled: true,
	}))
	user, err := service.Get(context.Background(), 3)
	require.NoError(t, err)
	require.Equal(t, "13800000000", user.Phone)
	require.Equal(t, "Sidecar Inc", user.Company)
	require.Equal(t, "en-US", user.PreferredLanguage)
	require.Equal(t, "dark", user.UITheme)
	require.False(t, user.APISecurityNotifyEnabled)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetFallsBackToLegacyProfileWhenSidecarMissing(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`FROM tokenhub_user_profiles WHERE user_id`).WithArgs(int64(3)).WillReturnError(sql.ErrNoRows)
	service := NewService(db, newProfileCoreService(&coreservice.User{ID: 3, Phone: "legacy", PreferredLanguage: "zh-CN"}))

	user, err := service.Get(context.Background(), 3)
	require.NoError(t, err)
	require.Equal(t, "legacy", user.Phone)
	require.Equal(t, "zh-CN", user.PreferredLanguage)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPersistDualWritesSidecarAndLegacyColumnsAtomically(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO tokenhub_user_profiles`).
		WithArgs(int64(3), "138", "Acme", "en-US", "dark", true, false, true, false, true, nil, nil, nil).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE users SET phone`).
		WithArgs(int64(3), "138", "Acme", "en-US", "dark", true, false, true, false, true, nil, nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = (&Service{db: db}).persist(context.Background(), 3, userProfile{
		phone: "138", company: "Acme", preferredLanguage: "en-US", uiTheme: "dark",
		callAnomalyNotifyEnabled: true, rechargeNotifyEnabled: false, modelPriceNotifyEnabled: true,
		systemMaintenanceNotifyEnabled: false, apiSecurityNotifyEnabled: true,
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestProfileNormalization(t *testing.T) {
	require.Equal(t, "en-US", normalizeLanguage("EN"))
	require.Equal(t, "zh-CN", normalizeLanguage("unsupported"))
	theme, err := normalizeTheme("dark")
	require.NoError(t, err)
	require.Equal(t, "dark", theme)
	_, err = normalizeTheme("neon")
	require.Error(t, err)
	require.Equal(t, "all", normalizeAgreement("all"))
}
