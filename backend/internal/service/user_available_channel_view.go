package service

import (
	"context"
	"sort"
)

// UserAvailableGroup is the user-facing group summary shown under an available channel.
type UserAvailableGroup struct {
	ID                 int64   `json:"id"`
	Name               string  `json:"name"`
	Platform           string  `json:"platform"`
	SubscriptionType   string  `json:"subscription_type"`
	RateMultiplier     float64 `json:"rate_multiplier"`
	PeakRateEnabled    bool    `json:"peak_rate_enabled"`
	PeakStart          string  `json:"peak_start"`
	PeakEnd            string  `json:"peak_end"`
	PeakRateMultiplier float64 `json:"peak_rate_multiplier"`
	IsExclusive        bool    `json:"is_exclusive"`
}

// UserPricingInterval is a whitelisted pricing interval for user-facing channel views.
type UserPricingInterval struct {
	MinTokens       int      `json:"min_tokens"`
	MaxTokens       *int     `json:"max_tokens"`
	TierLabel       string   `json:"tier_label,omitempty"`
	InputPrice      *float64 `json:"input_price"`
	OutputPrice     *float64 `json:"output_price"`
	CacheWritePrice *float64 `json:"cache_write_price"`
	CacheReadPrice  *float64 `json:"cache_read_price"`
	PerRequestPrice *float64 `json:"per_request_price"`
}

// UserSupportedModelPricing is a whitelisted pricing summary for a supported model.
type UserSupportedModelPricing struct {
	BillingMode      string                `json:"billing_mode"`
	InputPrice       *float64              `json:"input_price"`
	OutputPrice      *float64              `json:"output_price"`
	CacheWritePrice  *float64              `json:"cache_write_price"`
	CacheReadPrice   *float64              `json:"cache_read_price"`
	ImageInputPrice  *float64              `json:"image_input_price"`
	ImageOutputPrice *float64              `json:"image_output_price"`
	PerRequestPrice  *float64              `json:"per_request_price"`
	Intervals        []UserPricingInterval `json:"intervals"`
}

// UserSupportedModel is a user-facing supported model entry.
type UserSupportedModel struct {
	Name     string                     `json:"name"`
	Platform string                     `json:"platform"`
	Pricing  *UserSupportedModelPricing `json:"pricing"`
}

// UserChannelPlatformSection groups one channel's user-visible groups and models by platform.
type UserChannelPlatformSection struct {
	Platform        string               `json:"platform"`
	Groups          []UserAvailableGroup `json:"groups"`
	SupportedModels []UserSupportedModel `json:"supported_models"`
}

// UserAvailableChannel is the user-facing channel DTO. It intentionally omits internal fields.
type UserAvailableChannel struct {
	Name        string                       `json:"name"`
	Description string                       `json:"description"`
	Platforms   []UserChannelPlatformSection `json:"platforms"`
}

// ListUserAvailableChannels returns active channels visible to the current user's allowed groups.
func (s *ChannelService) ListUserAvailableChannels(ctx context.Context, userGroups []Group) ([]UserAvailableChannel, error) {
	allowedGroupIDs := make(map[int64]struct{}, len(userGroups))
	for i := range userGroups {
		allowedGroupIDs[userGroups[i].ID] = struct{}{}
	}

	channels, err := s.ListAvailable(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]UserAvailableChannel, 0, len(channels))
	for _, ch := range channels {
		if ch.Status != StatusActive {
			continue
		}
		visibleGroups := filterUserVisibleChannelGroups(ch.Groups, allowedGroupIDs)
		if len(visibleGroups) == 0 {
			continue
		}
		sections := buildUserChannelPlatformSections(ch, visibleGroups)
		if len(sections) == 0 {
			continue
		}
		out = append(out, UserAvailableChannel{
			Name:        ch.Name,
			Description: ch.Description,
			Platforms:   sections,
		})
	}

	return out, nil
}

func buildUserChannelPlatformSections(
	ch AvailableChannel,
	visibleGroups []UserAvailableGroup,
) []UserChannelPlatformSection {
	groupsByPlatform := make(map[string][]UserAvailableGroup, 4)
	for _, g := range visibleGroups {
		if g.Platform == "" {
			continue
		}
		groupsByPlatform[g.Platform] = append(groupsByPlatform[g.Platform], g)
	}
	if len(groupsByPlatform) == 0 {
		return nil
	}

	platforms := make([]string, 0, len(groupsByPlatform))
	for p := range groupsByPlatform {
		platforms = append(platforms, p)
	}
	sort.Strings(platforms)

	sections := make([]UserChannelPlatformSection, 0, len(platforms))
	for _, platform := range platforms {
		platformSet := map[string]struct{}{platform: {}}
		sections = append(sections, UserChannelPlatformSection{
			Platform:        platform,
			Groups:          groupsByPlatform[platform],
			SupportedModels: toUserSupportedChannelModels(ch.SupportedModels, platformSet),
		})
	}
	return sections
}

func filterUserVisibleChannelGroups(
	groups []AvailableGroupRef,
	allowed map[int64]struct{},
) []UserAvailableGroup {
	visible := make([]UserAvailableGroup, 0, len(groups))
	for _, g := range groups {
		if _, ok := allowed[g.ID]; !ok {
			continue
		}
		visible = append(visible, UserAvailableGroup{
			ID:                 g.ID,
			Name:               g.Name,
			Platform:           g.Platform,
			SubscriptionType:   g.SubscriptionType,
			RateMultiplier:     g.RateMultiplier,
			PeakRateEnabled:    g.PeakRateEnabled,
			PeakStart:          g.PeakStart,
			PeakEnd:            g.PeakEnd,
			PeakRateMultiplier: g.PeakRateMultiplier,
			IsExclusive:        g.IsExclusive,
		})
	}
	return visible
}

func toUserSupportedChannelModels(
	src []SupportedModel,
	allowedPlatforms map[string]struct{},
) []UserSupportedModel {
	out := make([]UserSupportedModel, 0, len(src))
	for i := range src {
		m := src[i]
		if allowedPlatforms != nil {
			if _, ok := allowedPlatforms[m.Platform]; !ok {
				continue
			}
		}
		out = append(out, UserSupportedModel{
			Name:     m.Name,
			Platform: m.Platform,
			Pricing:  ToUserSupportedModelPricing(m.Pricing),
		})
	}
	return out
}

// ToUserSupportedModelPricing converts internal channel pricing to the user-facing whitelist.
func ToUserSupportedModelPricing(p *ChannelModelPricing) *UserSupportedModelPricing {
	if p == nil {
		return nil
	}
	intervals := make([]UserPricingInterval, 0, len(p.Intervals))
	for _, iv := range p.Intervals {
		intervals = append(intervals, UserPricingInterval{
			MinTokens:       iv.MinTokens,
			MaxTokens:       iv.MaxTokens,
			TierLabel:       iv.TierLabel,
			InputPrice:      iv.InputPrice,
			OutputPrice:     iv.OutputPrice,
			CacheWritePrice: iv.CacheWritePrice,
			CacheReadPrice:  iv.CacheReadPrice,
			PerRequestPrice: iv.PerRequestPrice,
		})
	}
	billingMode := string(p.BillingMode)
	if billingMode == "" {
		billingMode = string(BillingModeToken)
	}
	return &UserSupportedModelPricing{
		BillingMode:      billingMode,
		InputPrice:       p.InputPrice,
		OutputPrice:      p.OutputPrice,
		CacheWritePrice:  p.CacheWritePrice,
		CacheReadPrice:   p.CacheReadPrice,
		ImageInputPrice:  p.ImageInputPrice,
		ImageOutputPrice: p.ImageOutputPrice,
		PerRequestPrice:  p.PerRequestPrice,
		Intervals:        intervals,
	}
}
