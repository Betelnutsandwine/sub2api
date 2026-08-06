// Package schema owns the TokenHub Ent client bound to the shared core SQL
// connection pool. Cross-boundary relations are represented by scalar IDs.
package schema

import (
	"database/sql"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	tokenhubent "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent"
	"github.com/google/wire"
)

func ProvideClient(db *sql.DB) *tokenhubent.Client {
	driver := entsql.OpenDB(dialect.Postgres, db)
	return tokenhubent.NewClient(tokenhubent.Driver(driver))
}

var WireSet = wire.NewSet(ProvideClient)
