package profile

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	profiles *Service
	users    *coreservice.UserService
}

func NewHandler(profiles *Service, users *coreservice.UserService) *Handler {
	return &Handler{profiles: profiles, users: users}
}

type updateRequest struct {
	Username                       *string  `json:"username"`
	AvatarURL                      *string  `json:"avatar_url"`
	BalanceNotifyEnabled           *bool    `json:"balance_notify_enabled"`
	BalanceNotifyThreshold         *float64 `json:"balance_notify_threshold"`
	Phone                          *string  `json:"phone"`
	Company                        *string  `json:"company"`
	PreferredLanguage              *string  `json:"preferred_language"`
	UITheme                        *string  `json:"ui_theme"`
	CallAnomalyNotifyEnabled       *bool    `json:"call_anomaly_notify_enabled"`
	RechargeNotifyEnabled          *bool    `json:"recharge_notify_enabled"`
	ModelPriceNotifyEnabled        *bool    `json:"model_price_notify_enabled"`
	SystemMaintenanceNotifyEnabled *bool    `json:"system_maintenance_notify_enabled"`
	APISecurityNotifyEnabled       *bool    `json:"api_security_notify_enabled"`
}

func (h *Handler) Get(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	user, err := h.profiles.Get(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.respond(c, userID, user)
}

func (h *Handler) Update(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	var request updateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	user, err := h.profiles.Update(c.Request.Context(), userID, UpdateRequest{
		Username: request.Username, AvatarURL: request.AvatarURL,
		BalanceNotifyEnabled: request.BalanceNotifyEnabled, BalanceNotifyThreshold: request.BalanceNotifyThreshold,
		Phone: request.Phone, Company: request.Company, PreferredLanguage: request.PreferredLanguage, UITheme: request.UITheme,
		CallAnomalyNotifyEnabled: request.CallAnomalyNotifyEnabled, RechargeNotifyEnabled: request.RechargeNotifyEnabled,
		ModelPriceNotifyEnabled:        request.ModelPriceNotifyEnabled,
		SystemMaintenanceNotifyEnabled: request.SystemMaintenanceNotifyEnabled,
		APISecurityNotifyEnabled:       request.APISecurityNotifyEnabled,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.respond(c, userID, user)
}

func (h *Handler) ConfirmAgreement(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	user, err := h.profiles.ConfirmAgreement(c.Request.Context(), userID, c.Param("document"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.respond(c, userID, user)
}

func authenticatedUserID(c *gin.Context) (int64, bool) {
	subject, ok := servermiddleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

func (h *Handler) respond(c *gin.Context, userID int64, user *coreservice.User) {
	payload, err := h.buildResponse(c.Request.Context(), userID, user)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, payload)
}

type responsePayload struct {
	dto.User
	AvatarURL         string                                     `json:"avatar_url,omitempty"`
	AvatarSource      *sourceContext                             `json:"avatar_source,omitempty"`
	UsernameSource    *sourceContext                             `json:"username_source,omitempty"`
	DisplayNameSource *sourceContext                             `json:"display_name_source,omitempty"`
	NicknameSource    *sourceContext                             `json:"nickname_source,omitempty"`
	ProfileSources    map[string]*sourceContext                  `json:"profile_sources,omitempty"`
	Identities        coreservice.UserIdentitySummarySet         `json:"identities"`
	AuthBindings      map[string]coreservice.UserIdentitySummary `json:"auth_bindings"`
	IdentityBindings  map[string]coreservice.UserIdentitySummary `json:"identity_bindings"`
	EmailBound        bool                                       `json:"email_bound"`
	LinuxDoBound      bool                                       `json:"linuxdo_bound"`
	OIDCBound         bool                                       `json:"oidc_bound"`
	WeChatBound       bool                                       `json:"wechat_bound"`
	DingTalkBound     bool                                       `json:"dingtalk_bound"`
}

type sourceContext struct {
	Provider string `json:"provider,omitempty"`
	Source   string `json:"source,omitempty"`
}

func (h *Handler) buildResponse(ctx context.Context, userID int64, user *coreservice.User) (responsePayload, error) {
	identities, err := h.users.GetProfileIdentitySummaries(ctx, userID, user)
	if err != nil {
		return responsePayload{}, err
	}
	base := dto.UserFromService(user)
	if base == nil {
		return responsePayload{}, nil
	}
	bindings := map[string]coreservice.UserIdentitySummary{
		"email": identities.Email, "linuxdo": identities.LinuxDo, "oidc": identities.OIDC,
		"wechat": identities.WeChat, "dingtalk": identities.DingTalk,
	}
	sources, avatarSource, usernameSource := inferSources(user, identities)
	return responsePayload{
		User: *base, AvatarURL: user.AvatarURL, AvatarSource: avatarSource,
		UsernameSource: usernameSource, DisplayNameSource: usernameSource, NicknameSource: usernameSource,
		ProfileSources: sources, Identities: identities, AuthBindings: bindings, IdentityBindings: bindings,
		EmailBound: identities.Email.Bound, LinuxDoBound: identities.LinuxDo.Bound,
		OIDCBound: identities.OIDC.Bound, WeChatBound: identities.WeChat.Bound, DingTalkBound: identities.DingTalk.Bound,
	}, nil
}

func inferSources(user *coreservice.User, identities coreservice.UserIdentitySummarySet) (map[string]*sourceContext, *sourceContext, *sourceContext) {
	if user == nil {
		return nil, nil, nil
	}
	providers := []coreservice.UserIdentitySummary{identities.LinuxDo, identities.OIDC, identities.WeChat, identities.DingTalk}
	var avatarSource, usernameSource *sourceContext
	for _, identity := range providers {
		if !identity.Bound {
			continue
		}
		if avatarSource == nil && strings.TrimSpace(user.AvatarURL) != "" && strings.TrimSpace(user.AvatarURL) == strings.TrimSpace(identity.AvatarURL) {
			avatarSource = newSource(identity.Provider)
		}
		if usernameSource == nil && strings.TrimSpace(user.Username) != "" && strings.TrimSpace(user.Username) == strings.TrimSpace(identity.DisplayName) {
			usernameSource = newSource(identity.Provider)
		}
	}
	sources := map[string]*sourceContext{}
	if avatarSource != nil {
		sources["avatar"] = avatarSource
	}
	if usernameSource != nil {
		sources["username"], sources["display_name"], sources["nickname"] = usernameSource, usernameSource, usernameSource
	}
	if len(sources) == 0 {
		sources = nil
	}
	return sources, avatarSource, usernameSource
}

func newSource(provider string) *sourceContext {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return nil
	}
	return &sourceContext{Provider: provider, Source: provider}
}
