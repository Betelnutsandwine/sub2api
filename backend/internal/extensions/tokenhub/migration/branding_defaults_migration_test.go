package migration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration191ReplacesOnlyLegacyBrandingDefaults(t *testing.T) {
	content, err := FS.ReadFile("191_tokenrong_branding_defaults.sql")
	require.NoError(t, err)

	sql := string(content)
	require.Contains(t, sql, "VALUES ('site_name', '童木', NOW())")
	require.Contains(t, sql, "VALUES ('site_subtitle', 'TokenRong', NOW())")
	require.Contains(t, sql, "settings.value IN ('TokenHub', 'Sub2API')")
	require.Contains(t, sql, "WHERE BTRIM(settings.value) = ''")
}

func TestMigration195ReplacesOnlyPreviousTongRongDefaults(t *testing.T) {
	content, err := FS.ReadFile("195_tongmu_branding_defaults.sql")
	require.NoError(t, err)

	sql := string(content)
	require.Contains(t, sql, "SET value = '童木'")
	require.Contains(t, sql, "'site_name', 'smtp_from_name', 'PRODUCT_NAME_PREFIX'")
	require.Contains(t, sql, "BTRIM(value) = '融元'")
}
