package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type usageRouteAPIKeyRepo struct {
	service.APIKeyRepository
	apiKey *service.APIKey
}

func (r *usageRouteAPIKeyRepo) GetByKeyForAuth(_ context.Context, key string) (*service.APIKey, error) {
	if r.apiKey == nil || key != r.apiKey.Key {
		return nil, service.ErrAPIKeyNotFound
	}
	clone := *r.apiKey
	return &clone, nil
}

func (r *usageRouteAPIKeyRepo) UpdateLastUsed(context.Context, int64, time.Time) error {
	return nil
}

func TestGatewayRoutesUsageAllowsUngroupedOrganizationKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := &service.User{ID: 7, Role: service.RoleUser, Status: service.StatusActive, Balance: 975}
	organizationID := int64(9)
	apiKey := &service.APIKey{
		ID:             100,
		UserID:         user.ID,
		OrganizationID: &organizationID,
		Key:            "ungrouped-organization-key",
		Status:         service.StatusActive,
		User:           user,
		Organization: &service.OrganizationBillingContext{
			ID:           organizationID,
			Name:         "Example Organization",
			Status:       service.OrganizationStatusActive,
			MemberStatus: service.OrganizationMemberActive,
			Balance:      12.5,
		},
	}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	apiKeyService := service.NewAPIKeyService(
		&usageRouteAPIKeyRepo{apiKey: apiKey}, nil, nil, nil, nil, nil, cfg,
	)
	gatewayHandler := handler.NewGatewayHandler(
		nil, nil, nil, nil, nil, nil, nil, nil, apiKeyService, nil, nil, nil, nil, cfg, nil,
	)
	router := gin.New()
	RegisterGatewayRoutes(
		router,
		&handler.Handlers{Gateway: gatewayHandler, OpenAIGateway: &handler.OpenAIGatewayHandler{}},
		servermiddleware.NewAPIKeyAuthMiddleware(apiKeyService, nil, cfg),
		apiKeyService,
		nil,
		nil,
		nil,
		nil,
		cfg,
	)

	req := httptest.NewRequest(http.MethodGet, "/v1/usage", nil)
	req.Header.Set("Authorization", "Bearer "+apiKey.Key)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Mode      string  `json:"mode"`
		IsValid   bool    `json:"isValid"`
		PlanName  string  `json:"planName"`
		Remaining float64 `json:"remaining"`
		Balance   float64 `json:"balance"`
		Unit      string  `json:"unit"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, "unrestricted", body.Mode)
	require.True(t, body.IsValid)
	require.Equal(t, "企业钱包余额", body.PlanName)
	require.Equal(t, 12.5, body.Remaining)
	require.Equal(t, 12.5, body.Balance)
	require.Equal(t, "USD", body.Unit)
}
