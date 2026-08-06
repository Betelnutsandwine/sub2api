package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeSubscriptionPlanTargetTypeDefaultsToPersonal(t *testing.T) {
	targetType, err := normalizeSubscriptionPlanTargetType("")
	require.NoError(t, err)
	require.Equal(t, SubscriptionPlanTargetPersonal, targetType)
}

func TestNormalizeSubscriptionPlanTargetTypeNormalizesOrganization(t *testing.T) {
	targetType, err := normalizeSubscriptionPlanTargetType(" Organization ")
	require.NoError(t, err)
	require.Equal(t, SubscriptionPlanTargetOrganization, targetType)
}

func TestValidatePlanPatchRejectsInvalidTargetType(t *testing.T) {
	invalidTarget := "both"
	err := validatePlanPatch(UpdatePlanRequest{TargetType: &invalidTarget})
	require.Error(t, err)
	require.Contains(t, err.Error(), "target type")
}

func TestValidateSubscriptionPlanTarget(t *testing.T) {
	organizationID := int64(7)
	require.NoError(t, validateSubscriptionPlanTarget(SubscriptionPlanTargetPersonal, nil))
	require.NoError(t, validateSubscriptionPlanTarget(SubscriptionPlanTargetOrganization, &organizationID))
	require.Error(t, validateSubscriptionPlanTarget(SubscriptionPlanTargetOrganization, nil))
	require.Error(t, validateSubscriptionPlanTarget(SubscriptionPlanTargetPersonal, &organizationID))
}
