// Copyright (c) 2025-2026 Justin Cranford.
// Licensed under the MIT License. See LICENSE file in the project root for license information.

package businesslogic

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	_ "modernc.org/sqlite" // CGO-free SQLite driver

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkServiceServerDomain "cryptoutil/internal/apps-framework/service/server/domain"
	cryptoutilAppsFrameworkServiceServerRepository "cryptoutil/internal/apps-framework/service/server/repository"
	cryptoutilSharedCryptoKeygen "cryptoutil/internal/shared/crypto/keygen"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

var (
	testRSA2048KeyPair *cryptoutilSharedCryptoKeygen.KeyPair
	testDB             *gorm.DB
	testSessionManager *SessionManager
	testTenantID       googleUuid.UUID
	testRealmID        googleUuid.UUID
	testUserID         googleUuid.UUID
	testClientID       googleUuid.UUID
)

// testPasswordHash is a placeholder password hash for tests.
// In production, this would be PBKDF2-HMAC-SHA256 hashed.
const testPasswordHash = "hashed_password_placeholder"

func TestMain(m *testing.M) {
	ctx := context.Background()

	var err error

	testRSA2048KeyPair, err = cryptoutilSharedCryptoKeygen.GenerateRSAKeyPair(cryptoutilSharedMagic.RSAKeySize2048)
	if err != nil {
		panic(fmt.Sprintf("failed to generate shared RSA test key: %v", err))
	}

	// Per the 3-tier test strategy, integration tests MUST use SQLite in-memory only.
	// PostgreSQL is reserved exclusively for E2E tests via Docker Compose.
	sqlDB, err := sql.Open(cryptoutilSharedMagic.TestDatabaseSQLite, cryptoutilSharedMagic.SQLiteInMemoryDSN)
	if err != nil {
		panic(fmt.Sprintf("failed to open sqlite: %v", err))
	}

	// Configure SQLite for concurrent operations.
	if _, err := sqlDB.ExecContext(ctx, "PRAGMA journal_mode=WAL;"); err != nil {
		panic(fmt.Sprintf("failed to enable WAL mode: %v", err))
	}

	if _, err := sqlDB.ExecContext(ctx, "PRAGMA busy_timeout = 30000;"); err != nil {
		panic(fmt.Sprintf("failed to set busy timeout: %v", err))
	}

	sqlDB.SetMaxOpenConns(cryptoutilSharedMagic.SQLiteMaxOpenConnections)
	sqlDB.SetMaxIdleConns(cryptoutilSharedMagic.SQLiteMaxOpenConnections)
	sqlDB.SetConnMaxLifetime(0)

	// Wrap with GORM using Dialector pattern.
	db, err := gorm.Open(sqlite.Dialector{Conn: sqlDB}, &gorm.Config{
		SkipDefaultTransaction: true,
	})
	if err != nil {
		panic(fmt.Sprintf("failed to wrap with GORM: %v", err))
	}

	testDB = db

	// Auto-migrate template tables.
	if err := testDB.AutoMigrate(
		&cryptoutilAppsFrameworkServiceServerRepository.Tenant{},
		&cryptoutilAppsFrameworkServiceServerRepository.TenantRealm{},
		&cryptoutilAppsFrameworkServiceServerRepository.User{},
		&cryptoutilAppsFrameworkServiceServerDomain.TenantJoinRequest{},
	); err != nil {
		panic(fmt.Sprintf("failed to run migrations: %v", err))
	}

	// Auto-migrate session tables for SessionManager tests.
	if err := testDB.AutoMigrate(
		&cryptoutilAppsFrameworkServiceServerRepository.BrowserSession{},
		&cryptoutilAppsFrameworkServiceServerRepository.ServiceSession{},
		&cryptoutilAppsFrameworkServiceServerRepository.BrowserSessionJWK{},
		&cryptoutilAppsFrameworkServiceServerRepository.ServiceSessionJWK{},
	); err != nil {
		panic(fmt.Sprintf("failed to migrate session tables: %v", err))
	}

	// Create shared SessionManager for session tests.
	config := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		BrowserSessionAlgorithm:    string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
		ServiceSessionAlgorithm:    string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
		BrowserSessionExpiration:   cryptoutilSharedMagic.HoursPerDay * time.Hour,
		ServiceSessionExpiration:   cryptoutilSharedMagic.GitRecentActivityDays * cryptoutilSharedMagic.HoursPerDay * time.Hour,
		SessionIdleTimeout:         2 * time.Hour,
		SessionCleanupInterval:     time.Hour,
		BrowserSessionJWSAlgorithm: cryptoutilSharedMagic.DefaultBrowserSessionJWSAlgorithm,
		BrowserSessionJWEAlgorithm: cryptoutilSharedMagic.DefaultBrowserSessionJWEAlgorithm,
		ServiceSessionJWSAlgorithm: cryptoutilSharedMagic.DefaultBrowserSessionJWSAlgorithm,
		ServiceSessionJWEAlgorithm: cryptoutilSharedMagic.DefaultBrowserSessionJWEAlgorithm,
	}

	testSessionManager = newSessionManagerForTest(testDB, nil, config)
	if err := testSessionManager.Initialize(ctx); err != nil {
		panic(fmt.Sprintf("failed to initialize session manager: %v", err))
	}

	// Create test tenant and realm for all tests.
	testTenantID = googleUuid.New()
	testRealmID = googleUuid.New()
	testUserID = googleUuid.New()
	testClientID = googleUuid.New()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	tenant := &cryptoutilAppsFrameworkServiceServerRepository.Tenant{
		ID:   testTenantID,
		Name: cryptoutilSharedMagic.NAME_TEST_TENANT,
	}

	if err := tenantRepo.Create(ctx, tenant); err != nil {
		panic(fmt.Sprintf("failed to create test tenant: %v", err))
	}

	realmRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRealmRepository(testDB)
	realm := &cryptoutilAppsFrameworkServiceServerRepository.TenantRealm{
		ID:       testRealmID,
		TenantID: testTenantID,
		RealmID:  googleUuid.New(),
		Type:     cryptoutilSharedMagic.AuthMethodUsernamePassword,
		Active:   true,
		Source:   "db",
	}

	if err := realmRepo.Create(ctx, realm); err != nil {
		panic(fmt.Sprintf("failed to create test realm: %v", err))
	}

	// Run all tests.
	exitCode := m.Run()

	os.Exit(exitCode)
}

func TestNewTenantRegistrationService(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	require.NotNil(t, service)
	require.Equal(t, testDB, service.db)
	require.Equal(t, tenantRepo, service.tenantRepo)
	require.Equal(t, userRepo, service.userRepo)
	require.Equal(t, joinRequestRepo, service.joinRequestRepo)
}

func TestRegisterUserWithTenant_CreateTenant(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	ctx := context.Background()
	userID := googleUuid.Must(googleUuid.NewV7())
	username := fmt.Sprintf("testuser_%s", userID.String())
	email := fmt.Sprintf("test_%s@example.com", userID.String())
	tenantName := fmt.Sprintf("New Test Tenant %s", userID.String())

	// Create new tenant.
	tenant, err := service.RegisterUserWithTenant(ctx, userID, username, email, testPasswordHash, tenantName, true)
	require.NoError(t, err)
	require.NotNil(t, tenant)
	require.Equal(t, tenantName, tenant.Name)
	require.NotEqual(t, googleUuid.Nil, tenant.ID)

	// Verify tenant exists in database.
	retrieved, err := tenantRepo.GetByID(ctx, tenant.ID)
	require.NoError(t, err)
	require.Equal(t, tenant.ID, retrieved.ID)
	require.Equal(t, tenantName, retrieved.Name)

	// Verify user was created with correct data.
	user, err := userRepo.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, userID, user.ID)
	require.Equal(t, tenant.ID, user.TenantID)
	require.Equal(t, username, user.Username)
	require.Equal(t, email, user.Email)
	require.Equal(t, testPasswordHash, user.PasswordHash)
	require.Equal(t, 1, user.Active)
}

func TestRegisterClientWithTenant(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	ctx := context.Background()
	clientID := googleUuid.New()

	// Register client with test tenant.
	err := service.RegisterClientWithTenant(ctx, clientID, testTenantID)
	require.NoError(t, err)

	// Verify join request created.
	requests, err := joinRequestRepo.ListByTenant(ctx, testTenantID)
	require.NoError(t, err)
	require.NotEmpty(t, requests)

	// Find our request.
	var found bool

	for _, req := range requests {
		if req.ClientID != nil && *req.ClientID == clientID {
			found = true

			require.Equal(t, testTenantID, req.TenantID)
			require.Equal(t, "pending", req.Status)

			break
		}
	}

	require.True(t, found, "join request not found for client")
}

// TestRegisterClientWithTenant_TenantNotFound tests that RegisterClientWithTenant returns error when tenant doesn't exist.
func TestRegisterClientWithTenant_TenantNotFound(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	ctx := context.Background()
	clientID := googleUuid.New()
	nonExistentTenantID := googleUuid.New()

	// Try to register client with non-existent tenant.
	err := service.RegisterClientWithTenant(ctx, clientID, nonExistentTenantID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "tenant not found")
}

func TestAuthorizeJoinRequest_Approve(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	ctx := context.Background()
	clientID := googleUuid.New()
	adminUserID := googleUuid.New()

	// Create join request.
	err := service.RegisterClientWithTenant(ctx, clientID, testTenantID)
	require.NoError(t, err)

	// Find created request.
	requests, err := joinRequestRepo.ListByTenant(ctx, testTenantID)
	require.NoError(t, err)

	var requestID googleUuid.UUID

	for _, req := range requests {
		if req.ClientID != nil && *req.ClientID == clientID {
			requestID = req.ID

			break
		}
	}

	require.NotEqual(t, googleUuid.Nil, requestID)

	// Approve join request.
	err = service.AuthorizeJoinRequest(ctx, requestID, adminUserID, true)
	require.NoError(t, err)

	// Verify status updated.
	updated, err := joinRequestRepo.GetByID(ctx, requestID)
	require.NoError(t, err)
	require.Equal(t, "approved", updated.Status)
	require.NotNil(t, updated.ProcessedAt)
	require.Equal(t, adminUserID, *updated.ProcessedBy)
}

func TestAuthorizeJoinRequest_Reject(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	ctx := context.Background()
	clientID := googleUuid.New()
	adminUserID := googleUuid.New()

	// Create join request.
	err := service.RegisterClientWithTenant(ctx, clientID, testTenantID)
	require.NoError(t, err)

	// Find created request.
	requests, err := joinRequestRepo.ListByTenant(ctx, testTenantID)
	require.NoError(t, err)

	var requestID googleUuid.UUID

	for _, req := range requests {
		if req.ClientID != nil && *req.ClientID == clientID {
			requestID = req.ID

			break
		}
	}

	require.NotEqual(t, googleUuid.Nil, requestID)

	// Reject join request.
	err = service.AuthorizeJoinRequest(ctx, requestID, adminUserID, false)
	require.NoError(t, err)

	// Verify status updated.
	updated, err := joinRequestRepo.GetByID(ctx, requestID)
	require.NoError(t, err)
	require.Equal(t, "rejected", updated.Status)
	require.NotNil(t, updated.ProcessedAt)
	require.Equal(t, adminUserID, *updated.ProcessedBy)
}

func TestAuthorizeJoinRequest_AlreadyProcessed(t *testing.T) {
	t.Parallel()

	tenantRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantRepository(testDB)
	userRepo := cryptoutilAppsFrameworkServiceServerRepository.NewUserRepository(testDB)
	joinRequestRepo := cryptoutilAppsFrameworkServiceServerRepository.NewTenantJoinRequestRepository(testDB)

	service := NewTenantRegistrationService(testDB, tenantRepo, userRepo, joinRequestRepo)

	ctx := context.Background()
	clientID := googleUuid.New()
	adminUserID := googleUuid.New()

	// Create and approve join request.
	err := service.RegisterClientWithTenant(ctx, clientID, testTenantID)
	require.NoError(t, err)

	// Find created request.
	requests, err := joinRequestRepo.ListByTenant(ctx, testTenantID)
	require.NoError(t, err)

	var requestID googleUuid.UUID

	for _, req := range requests {
		if req.ClientID != nil && *req.ClientID == clientID {
			requestID = req.ID

			break
		}
	}

	require.NotEqual(t, googleUuid.Nil, requestID)

	err = service.AuthorizeJoinRequest(ctx, requestID, adminUserID, true)
	require.NoError(t, err)

	// Try to process again - should return error.
	err = service.AuthorizeJoinRequest(ctx, requestID, adminUserID, false)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not pending")
}
