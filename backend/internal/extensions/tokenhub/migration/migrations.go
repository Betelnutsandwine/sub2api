// Package migration owns TokenHub database migrations independently from the
// upstream schema migration sequence.
package migration

import (
	"embed"

	"github.com/Wei-Shaw/sub2api/internal/extension"
)

// FS contains only TokenHub-owned migrations.
//
//go:embed *.sql
var FS embed.FS

func init() {
	extension.RegisterMigrationSource(extension.MigrationSource{
		Name:           "tokenhub",
		FS:             FS,
		Table:          "tokenhub_schema_migrations",
		AdvisoryLockID: 771_104_117_101_110_104,
	})
}
