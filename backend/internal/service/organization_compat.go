package service

import infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"

// Transitional compatibility constants used by core billing/payment hooks.
// Concrete organization CRUD and console behavior lives in the TokenHub
// extension; these values remain here until those hooks consume extension
// decisions exclusively.
const (
	OrganizationRoleOwner  = "owner"
	OrganizationRoleAdmin  = "admin"
	OrganizationRoleMember = "member"

	OrganizationStatusActive    = "active"
	OrganizationStatusSuspended = "suspended"
	OrganizationStatusClosed    = "closed"
	OrganizationMemberActive    = "active"
	OrganizationMemberRemoved   = "removed"
)

var (
	ErrOrganizationForbidden      = infraerrors.Forbidden("ORGANIZATION_FORBIDDEN", "you do not have permission to access this organization")
	ErrOrganizationInactive       = infraerrors.Forbidden("ORGANIZATION_INACTIVE", "organization is not active")
	ErrOrganizationBudgetExceeded = infraerrors.Forbidden("ORGANIZATION_MEMBER_BUDGET_EXCEEDED", "organization member monthly budget exceeded")
)
