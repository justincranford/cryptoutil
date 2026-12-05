// Copyright (c) 2025-2026 Justin Cranford.

package builder

import (
	"context"
	"testing"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkServiceServerApplication "cryptoutil/internal/apps-framework/service/server/application"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
)

func newLightweightServerBuilderOperations(t *testing.T) serverBuilderOperations {
	t.Helper()

	db := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDB(t)
	operations := defaultServerBuilderOperations()
	operations.startCore = func(_ context.Context, settings *cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings) (*cryptoutilAppsFrameworkServiceServerApplication.Core, error) {
		return &cryptoutilAppsFrameworkServiceServerApplication.Core{
			Basic:               &cryptoutilAppsFrameworkServiceServerApplication.Basic{Settings: settings},
			DB:                  db,
			ShutdownDBContainer: func() {},
			Settings:            settings,
		}, nil
	}
	operations.initServicesOnCore = func(context.Context, *cryptoutilAppsFrameworkServiceServerApplication.Core, *cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings) (*cryptoutilAppsFrameworkServiceServerApplication.CoreWithServices, error) {
		return nil, nil
	}

	return operations
}
