// Copyright (c) 2025-2026 Justin Cranford.
//

package fixtures_test

import (
	"testing"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"

	cryptoutilAppsFrameworkServiceServerRepository "cryptoutil/internal/apps-framework/service/server/repository"
	cryptoutilTestingFixtures "cryptoutil/internal/apps-framework/service/testing/fixtures"
)

func TestCreateTestTenant(t *testing.T) {
	t.Parallel()

	tenant := cryptoutilTestingFixtures.CreateTestTenant(t, testDB)

	require.NotNil(t, tenant)
	require.NotEqual(t, googleUuid.Nil, tenant.ID, "ID should not be zero UUID")
	require.NotEmpty(t, tenant.Name, "Name should not be empty")
	require.Equal(t, 1, tenant.Active, "tenant should be active")

	var found cryptoutilAppsFrameworkServiceServerRepository.Tenant
	require.NoError(t, testDB.First(&found, "id = ?", tenant.ID).Error)
	require.Equal(t, tenant.Name, found.Name)
}

func TestCreateTestTenant_UniquePerCall(t *testing.T) {
	t.Parallel()

	tenant1 := cryptoutilTestingFixtures.CreateTestTenant(t, testDB)
	tenant2 := cryptoutilTestingFixtures.CreateTestTenant(t, testDB)

	require.NotEqual(t, tenant1.ID, tenant2.ID, "each call should produce a unique ID")
	require.NotEqual(t, tenant1.Name, tenant2.Name, "each call should produce a unique name")
}

func TestCreateTestRealm(t *testing.T) {
	t.Parallel()

	tenant := cryptoutilTestingFixtures.CreateTestTenant(t, testDB)
	realm := cryptoutilTestingFixtures.CreateTestRealm(t, testDB, tenant.ID)

	require.NotNil(t, realm)
	require.NotEqual(t, googleUuid.Nil, realm.ID, "realm ID should not be zero UUID")
	require.Equal(t, tenant.ID, realm.TenantID)
	require.NotEqual(t, googleUuid.Nil, realm.RealmID, "realm RealmID should not be zero UUID")
	require.True(t, bool(realm.Active), "realm should be active")

	var found cryptoutilAppsFrameworkServiceServerRepository.TenantRealm
	require.NoError(t, testDB.First(&found, "id = ?", realm.ID).Error)
	require.Equal(t, realm.TenantID, found.TenantID)
}

func TestCreateTestUser(t *testing.T) {
	t.Parallel()

	tenant := cryptoutilTestingFixtures.CreateTestTenant(t, testDB)
	user := cryptoutilTestingFixtures.CreateTestUser(t, testDB, tenant.ID)

	require.NotNil(t, user)
	require.NotEqual(t, googleUuid.Nil, user.ID, "user ID should not be zero UUID")
	require.Equal(t, tenant.ID, user.TenantID)
	require.NotEmpty(t, user.Username, "username should not be empty")
	require.Equal(t, 1, user.Active, "user should be active")

	var found cryptoutilAppsFrameworkServiceServerRepository.User
	require.NoError(t, testDB.First(&found, "id = ?", user.ID).Error)
	require.Equal(t, user.Username, found.Username)
}

func TestCreateTestUser_UniqueUsernames(t *testing.T) {
	t.Parallel()

	tenant := cryptoutilTestingFixtures.CreateTestTenant(t, testDB)
	user1 := cryptoutilTestingFixtures.CreateTestUser(t, testDB, tenant.ID)
	user2 := cryptoutilTestingFixtures.CreateTestUser(t, testDB, tenant.ID)

	require.NotEqual(t, user1.ID, user2.ID, "each call should produce a unique ID")
	require.NotEqual(t, user1.Username, user2.Username, "each call should produce a unique username")
}
