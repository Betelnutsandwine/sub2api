package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestWithdrawalUSDToCNYRateIsIndependentFromSubscriptionPaymentRate(t *testing.T) {
	repo := &panelRateLimitSettingRepo{values: map[string]string{
		SettingSubscriptionUSDToCNYRate: "7.15",
		SettingWithdrawalUSDToCNYRate:   "7.05",
	}}
	settings := NewSettingService(repo, &config.Config{})

	rate, err := settings.GetWithdrawalUSDToCNYRate(context.Background())
	require.NoError(t, err)
	require.Equal(t, 7.05, rate)

	require.NoError(t, settings.SetWithdrawalUSDToCNYRate(context.Background(), 7.2))
	require.Equal(t, "7.2", repo.values[SettingWithdrawalUSDToCNYRate])
	require.Equal(t, "7.15", repo.values[SettingSubscriptionUSDToCNYRate])
}

func TestSetWithdrawalUSDToCNYRateValidatesAndSupportsClear(t *testing.T) {
	repo := &panelRateLimitSettingRepo{values: map[string]string{}}
	settings := NewSettingService(repo, &config.Config{})

	require.Error(t, settings.SetWithdrawalUSDToCNYRate(context.Background(), -1))
	require.NoError(t, settings.SetWithdrawalUSDToCNYRate(context.Background(), 0))
	require.Equal(t, "", repo.values[SettingWithdrawalUSDToCNYRate])
}

func TestWithdrawalSettingsDefaultDisabledAndUpdateTogether(t *testing.T) {
	repo := &panelRateLimitSettingRepo{values: map[string]string{}}
	settings := NewSettingService(repo, &config.Config{})

	require.False(t, settings.IsWithdrawalEnabled(context.Background()))
	require.Error(t, settings.SetWithdrawalSettings(context.Background(), true, 0))
	require.NoError(t, settings.SetWithdrawalSettings(context.Background(), true, 7.15))
	require.True(t, settings.IsWithdrawalEnabled(context.Background()))
	require.Equal(t, "7.15", repo.values[SettingWithdrawalUSDToCNYRate])

	require.NoError(t, settings.SetWithdrawalSettings(context.Background(), false, 7.15))
	require.False(t, settings.IsWithdrawalEnabled(context.Background()))
}
