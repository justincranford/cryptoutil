// Copyright (c) 2025-2026 Justin Cranford.
//

//nolint:wrapcheck // Fiber HTTP handlers return framework errors directly
package server

import (
	cryptoutilApiIdentityRs "cryptoutil/api/identity-rs"
	cryptoutilAppsFrameworkServiceServerBuilder "cryptoutil/internal/apps-framework/service/server/builder"

	fiber "github.com/gofiber/fiber/v2"
)

var cachedOpenAPISpec = cryptoutilAppsFrameworkServiceServerBuilder.CacheOpenAPISpec(cryptoutilApiIdentityRs.GetSwagger)

// ServeOpenAPISpec serves the embedded OpenAPI specification for the Resource Server.
func ServeOpenAPISpec() (func(c *fiber.Ctx) error, error) {
	return cryptoutilAppsFrameworkServiceServerBuilder.FiberHandlerOpenAPISpec(cachedOpenAPISpec)
}
