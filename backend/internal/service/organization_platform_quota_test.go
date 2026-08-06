package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

func TestOrganizationPlatformQuotaEligibility(t *testing.T) {
	dailyLimit := 5.0
	service := &BillingCacheService{cfg: &config.Config{}}
	apiKey := &APIKey{Organization: &OrganizationBillingContext{
		ID: 1, Status: OrganizationStatusActive, Balance: 20,
		MemberStatus: OrganizationMemberActive,
		PlatformQuotas: map[string]OrganizationPlatformQuotaContext{
			"openai": {
				DailyLimitUSD: &dailyLimit, DailyUsageUSD: dailyLimit,
				DailyWindowStart: timePointer(timezone.StartOfDay(timezone.Now())),
			},
		},
	}}

	err := service.checkOrganizationBillingEligibility(context.Background(), &User{ID: 9}, apiKey, nil, nil, "openai")
	if !errors.Is(err, ErrOrganizationPlatformDailyQuotaExhausted) {
		t.Fatalf("expected organization daily quota exhaustion, got %v", err)
	}

	if err = service.checkOrganizationBillingEligibility(context.Background(), &User{ID: 9}, apiKey, nil, nil, "anthropic"); err != nil {
		t.Fatalf("unconfigured platform should be unlimited, got %v", err)
	}
}

func timePointer(value time.Time) *time.Time { return &value }
