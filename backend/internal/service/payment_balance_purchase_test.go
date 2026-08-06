package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBalancePurchaseOutTradeNoIsStableAndUserScoped(t *testing.T) {
	first := balancePurchaseOutTradeNo(7, "purchase-12345678")
	require.Equal(t, first, balancePurchaseOutTradeNo(7, "purchase-12345678"))
	require.NotEqual(t, first, balancePurchaseOutTradeNo(8, "purchase-12345678"))
	require.NotEqual(t, first, balancePurchaseOutTradeNo(7, "purchase-87654321"))
	require.LessOrEqual(t, len(first), 64)
}

func TestBalancePurchaseIdempotencyKeyValidation(t *testing.T) {
	require.True(t, balancePurchaseIdempotencyKeyPattern.MatchString("purchase-12345678"))
	require.False(t, balancePurchaseIdempotencyKeyPattern.MatchString("short"))
	require.False(t, balancePurchaseIdempotencyKeyPattern.MatchString("purchase key with spaces"))
}
