package migration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration181AddsOrganizationInvitationDeclinedState(t *testing.T) {
	content, err := FS.ReadFile("181_add_organization_invitation_declined.sql")
	require.NoError(t, err)

	sql := string(content)
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS declined_at TIMESTAMPTZ")
	require.Contains(t, sql, "DROP CONSTRAINT IF EXISTS organization_invitations_status_check")
	require.Contains(t, sql, "'declined'")
}
