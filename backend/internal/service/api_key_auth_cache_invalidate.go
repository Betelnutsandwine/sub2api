package service

import "context"

type apiKeyOrganizationLister interface {
	ListKeysByOrganizationID(ctx context.Context, organizationID int64) ([]string, error)
}

type organizationAuthCacheInvalidator interface {
	InvalidateAuthCacheByOrganizationID(ctx context.Context, organizationID int64)
}

// InvalidateAuthCacheByKey 清除指定 API Key 的认证缓存
func (s *APIKeyService) InvalidateAuthCacheByKey(ctx context.Context, key string) {
	if key == "" {
		return
	}
	cacheKey := s.authCacheKey(key)
	s.deleteAuthCache(ctx, cacheKey)
}

// InvalidateAuthCacheByUserID 清除用户相关的 API Key 认证缓存
func (s *APIKeyService) InvalidateAuthCacheByUserID(ctx context.Context, userID int64) {
	if userID <= 0 {
		return
	}
	keys, err := s.apiKeyRepo.ListKeysByUserID(ctx, userID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

// InvalidateAuthCacheByGroupID 清除分组相关的 API Key 认证缓存
func (s *APIKeyService) InvalidateAuthCacheByGroupID(ctx context.Context, groupID int64) {
	if groupID <= 0 {
		return
	}
	keys, err := s.apiKeyRepo.ListKeysByGroupID(ctx, groupID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

// InvalidateAuthCacheByOrganizationID clears every key snapshot sharing the
// same enterprise balance, subscription, group grants and member policies.
func (s *APIKeyService) InvalidateAuthCacheByOrganizationID(ctx context.Context, organizationID int64) {
	if organizationID <= 0 {
		return
	}
	lister, ok := s.apiKeyRepo.(apiKeyOrganizationLister)
	if !ok {
		return
	}
	keys, err := lister.ListKeysByOrganizationID(ctx, organizationID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

func (s *APIKeyService) deleteAuthCacheByKeys(ctx context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		s.deleteAuthCache(ctx, s.authCacheKey(key))
	}
}
