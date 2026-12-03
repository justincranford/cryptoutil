// Copyright (c) 2025-2026 Justin Cranford.
//
//nolint:wrapcheck // Fiber HTTP handlers return framework errors directly
package server

import (
	cryptoutilApiIdentityAuthz "cryptoutil/api/identity-authz"
	cryptoutilAppsFrameworkServiceServerBuilder "cryptoutil/internal/apps-framework/service/server/builder"

	fiber "github.com/gofiber/fiber/v2"
)

var cachedOpenAPISpec = cryptoutilAppsFrameworkServiceServerBuilder.CacheOpenAPISpec(cryptoutilApiIdentityAuthz.GetSwagger)

// ServeOpenAPISpec serves the embedded OpenAPI specification for the identity-authz service.
func ServeOpenAPISpec() (func(c *fiber.Ctx) error, error) {
	return cryptoutilAppsFrameworkServiceServerBuilder.FiberHandlerOpenAPISpec(cachedOpenAPISpec)
}
