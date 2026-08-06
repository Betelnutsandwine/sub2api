package userconsole

import "github.com/google/wire"

var WireSet = wire.NewSet(NewUserConsoleService, NewUserConsoleHandler)
