// Package all is the only composition entry that imports concrete extensions.
package all

import (
	"github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub"

	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(tokenhub.ProviderSet)
