// Copyright (c) 2025-2026 Justin Cranford.
//

//nolint:wrapcheck // Fiber HTTP handlers return framework errors directly
package server

import (
	cryptoutilApiSkeletonTemplateServer "cryptoutil/api/skeleton-template/server"
	cryptoutilAppsFrameworkServiceServerBuilder "cryptoutil/internal/apps-framework/service/server/builder"

	fiber "github.com/gofiber/fiber/v2"
)

var cachedOpenAPISpec = cryptoutilAppsFrameworkServiceServerBuilder.CacheOpenAPISpec(cryptoutilApiSkeletonTemplateServer.GetSwagger)

// ServeOpenAPISpec serves the embedded OpenAPI specification for the Skeleton Template service.
func ServeOpenAPISpec() (func(c *fiber.Ctx) error, error) {
	return cryptoutilAppsFrameworkServiceServerBuilder.FiberHandlerOpenAPISpec(cachedOpenAPISpec)
}
