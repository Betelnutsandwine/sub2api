package finance

import "github.com/google/wire"

var WireSet = wire.NewSet(NewService, NewHandler)
