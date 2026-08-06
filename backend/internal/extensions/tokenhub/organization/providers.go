package organization

import "github.com/google/wire"

var WireSet = wire.NewSet(NewOrganizationService, NewOrganizationHandler, NewAdminHandler)
