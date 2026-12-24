// Package provisioning is part of the provider marketplace (wifi-2).
//
// Module is registered in internal/server/api/providers.go before the domain
// lands so composition lives in one place; the domain ticket adds its
// repository, service, and handler providers to this file.
package provisioning

import "go.uber.org/fx"

// Module provides the provisioning domain's dependencies.
var Module = fx.Options()
