// Copyright (c) 2025-2026 Justin Cranford.
//
//

package auth_test

import (
	"context"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"

	cryptoutilIdentityClientAuth "cryptoutil/internal/apps/identity-authz/clientauth"
	cryptoutilIdentityAuth "cryptoutil/internal/apps/identity-idp/auth"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilSharedCryptoHash "cryptoutil/internal/shared/crypto/hash"
	cryptoutilSharedCryptoPbkdf2 "cryptoutil/internal/shared/crypto/pbkdf2"
)

func TestPasswordProfiles_StoredHashCompatibility(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		hash func(string) (string, error)
	}{
		{name: "versioned SHA-256", hash: cryptoutilSharedCryptoHash.HashSecretPBKDF2},
		{name: "legacy SHA3-256", hash: cryptoutilSharedCryptoPbkdf2.HashPassword},
		{name: "legacy SHA-256", hash: cryptoutilIdentityClientAuth.NewPBKDF2Hasher().HashLowEntropyNonDeterministic},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			hash, err := test.hash(testPassword)
			require.NoError(t, err)

			id, err := googleUuid.NewV7()
			require.NoError(t, err)

			repo := newMockUserRepo()
			user := &cryptoutilIdentityDomain.User{
				ID:                id,
				Sub:               id.String(),
				PreferredUsername: id.String(),
				Email:             id.String() + "@example.test",
				PasswordHash:      hash,
				Enabled:           true,
			}
			repo.AddUser(user)

			profiles := []struct {
				name         string
				authenticate func(context.Context, map[string]string) (*cryptoutilIdentityDomain.User, error)
				identity     string
				value        string
			}{
				{name: "username", authenticate: cryptoutilIdentityAuth.NewUsernamePasswordProfile(repo).Authenticate, identity: testUsername, value: user.PreferredUsername},
				{name: "email profile", authenticate: cryptoutilIdentityAuth.NewEmailPasswordProfile(repo).Authenticate, identity: cryptoutilSharedMagic.ClaimEmail, value: user.Email},
			}

			for _, profile := range profiles {
				t.Run(profile.name, func(t *testing.T) {
					t.Parallel()

					credentials := map[string]string{profile.identity: profile.value, testPasswordValue5E884898: testPassword}
					got, authErr := profile.authenticate(context.Background(), credentials)
					require.NoError(t, authErr)
					require.Equal(t, user.ID, got.ID)

					credentials[testPasswordValue5E884898] = "incorrect"
					_, authErr = profile.authenticate(context.Background(), credentials)
					require.Error(t, authErr)
				})
			}
		})
	}
}

func TestEmailPasswordProfile_NewProfile(t *testing.T) {
	t.Parallel()

	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)
	require.NotNil(t, profile, "NewEmailPasswordProfile should return non-nil profile")
}

// TestEmailPasswordProfile_Name tests Name.
func TestEmailPasswordProfile_Name(t *testing.T) {
	t.Parallel()

	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)
	require.Equal(t, "email_password", profile.Name(), "Name should return 'email_password'")
}

// TestEmailPasswordProfile_RequiresMFA tests RequiresMFA.
func TestEmailPasswordProfile_RequiresMFA(t *testing.T) {
	t.Parallel()

	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)
	require.True(t, profile.RequiresMFA(), "RequiresMFA should return true")
}

// TestEmailPasswordProfile_AuthenticateMissingEmail tests missing email.
func TestEmailPasswordProfile_AuthenticateMissingEmail(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)

	credentials := map[string]string{
		testPasswordValue5E884898: testSecurePassword123,
	}

	user, err := profile.Authenticate(ctx, credentials)
	require.Error(t, err, "Authenticate should fail with missing email")
	require.Nil(t, user, "User should be nil on error")
	require.Contains(t, err.Error(), testMissingEmail, "Error should indicate missing email")
}

// TestEmailPasswordProfile_AuthenticateMissingPassword tests missing password.
func TestEmailPasswordProfile_AuthenticateMissingPassword(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)

	credentials := map[string]string{
		cryptoutilSharedMagic.ClaimEmail: testTestExampleCom,
	}

	user, err := profile.Authenticate(ctx, credentials)
	require.Error(t, err, "Authenticate should fail with missing password")
	require.Nil(t, user, "User should be nil on error")
	require.Contains(t, err.Error(), testMissingPassword, "Error should indicate missing password")
}

// TestEmailPasswordProfile_AuthenticateUserNotFound tests user lookup failure.
func TestEmailPasswordProfile_AuthenticateUserNotFound(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)

	credentials := map[string]string{
		cryptoutilSharedMagic.ClaimEmail: "nonexistent@example.com",
		testPasswordValue5E884898:        testSecurePassword123,
	}

	user, err := profile.Authenticate(ctx, credentials)
	require.Error(t, err, "Authenticate should fail with non-existent user")
	require.Nil(t, user, "User should be nil on error")
	require.Contains(t, err.Error(), "user lookup failed", "Error should indicate user lookup failed")
}

// TestEmailPasswordProfile_AuthenticateInvalidPassword tests password hash compare failure.
func TestEmailPasswordProfile_AuthenticateInvalidPassword(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	userRepo := newMockUserRepo()

	// Create user with hashed password.
	hasher := cryptoutilIdentityClientAuth.NewPBKDF2Hasher()
	correctPassword := testPassword
	passwordHash, err := hasher.HashLowEntropyNonDeterministic(correctPassword)
	require.NoError(t, err, "Failed to hash password")

	testUser := &cryptoutilIdentityDomain.User{
		Sub:               googleUuid.NewString(),
		Email:             testTestuserExampleCom,
		PreferredUsername: testTestuser,
		PasswordHash:      passwordHash,
	}
	userRepo.AddUser(testUser)

	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)

	credentials := map[string]string{
		cryptoutilSharedMagic.ClaimEmail: testTestuserExampleCom,
		testPasswordValue5E884898:        "WrongPassword456!",
	}

	user, err := profile.Authenticate(ctx, credentials)
	require.Error(t, err, "Authenticate should fail with wrong password")
	require.Nil(t, user, "User should be nil on error")
	require.Contains(t, err.Error(), "invalid credentials", "Error should indicate invalid credentials")
}

// TestEmailPasswordProfile_AuthenticateSuccess tests successful authentication.
func TestEmailPasswordProfile_AuthenticateSuccess(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	userRepo := newMockUserRepo()

	// Create user with hashed password.
	hasher := cryptoutilIdentityClientAuth.NewPBKDF2Hasher()
	correctPassword := testPassword
	passwordHash, err := hasher.HashLowEntropyNonDeterministic(correctPassword)
	require.NoError(t, err, "Failed to hash password")

	testUser := &cryptoutilIdentityDomain.User{
		Sub:               googleUuid.NewString(),
		Email:             testTestuserExampleCom,
		PreferredUsername: testTestuser,
		PasswordHash:      passwordHash,
	}
	userRepo.AddUser(testUser)

	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)

	credentials := map[string]string{
		cryptoutilSharedMagic.ClaimEmail: testTestuserExampleCom,
		testPasswordValue5E884898:        correctPassword,
	}

	user, err := profile.Authenticate(ctx, credentials)
	require.NoError(t, err, "Authenticate should succeed with correct credentials")
	require.NotNil(t, user, "User should not be nil on success")
	require.Equal(t, testUser.Email, user.Email, "Returned user should match test user")
	require.Equal(t, testUser.Sub, user.Sub, "Returned user sub should match")
}

// TestEmailPasswordProfile_ValidateCredentials tests ValidateCredentials.
func TestEmailPasswordProfile_ValidateCredentials(t *testing.T) {
	t.Parallel()

	userRepo := newMockUserRepo()
	profile := cryptoutilIdentityAuth.NewEmailPasswordProfile(userRepo)

	tests := []struct {
		name      string
		creds     map[string]string
		wantErr   bool
		errSubstr string
	}{
		{
			name:    testValidCredentials,
			creds:   map[string]string{cryptoutilSharedMagic.ClaimEmail: testTestExampleCom, testPasswordValue5E884898: testPwd123},
			wantErr: false,
		},
		{
			name:      testMissingEmail,
			creds:     map[string]string{testPasswordValue5E884898: testPwd123},
			wantErr:   true,
			errSubstr: testMissingEmail,
		},
		{
			name:      testMissingPassword,
			creds:     map[string]string{cryptoutilSharedMagic.ClaimEmail: testTestExampleCom},
			wantErr:   true,
			errSubstr: testMissingPassword,
		},
		{
			name:      "empty email",
			creds:     map[string]string{cryptoutilSharedMagic.ClaimEmail: "", testPasswordValue5E884898: testPwd123},
			wantErr:   true,
			errSubstr: testMissingEmail,
		},
		{
			name:      testEmptyPassword,
			creds:     map[string]string{cryptoutilSharedMagic.ClaimEmail: testTestExampleCom, testPasswordValue5E884898: ""},
			wantErr:   true,
			errSubstr: testMissingPassword,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := profile.ValidateCredentials(tc.creds)
			if tc.wantErr {
				require.Error(t, err, "ValidateCredentials should fail")
				require.Contains(t, err.Error(), tc.errSubstr, "Error should contain expected substring")
			} else {
				require.NoError(t, err, "ValidateCredentials should succeed")
			}
		})
	}
}

// TestTOTPProfile_NewProfile tests NewTOTPProfile.
