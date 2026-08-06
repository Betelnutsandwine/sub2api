package migration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration180EnablesOrganizationByDefault(t *testing.T) {
	content, err := FS.ReadFile("180_enable_organization_by_default.sql")
	require.NoError(t, err)

	sql := string(content)
	require.Contains(t, sql, "'organization_enabled', 'true'")
	require.Contains(t, sql, "ON CONFLICT (key) DO UPDATE")
}
