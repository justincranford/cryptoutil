// Copyright (c) 2025-2026 Justin Cranford.
package crypto

import (
	"crypto"
	"crypto/ed25519"
	"crypto/elliptic"
	crand "crypto/rand"
	rsa "crypto/rsa"
	sha256 "crypto/sha256"
	"errors"
	"io"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	cryptoutilSharedCryptoKeygen "cryptoutil/internal/shared/crypto/keygen"
	cryptoutilSharedUtilRandom "cryptoutil/internal/shared/util/random"
)

// TestEdDSACurves tests Ed25519 and Ed448 curve generation.
func TestEdDSACurves(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	tests := []struct {
		name        string
		curve       string
		wantErr     bool
		errContains string
	}{
		{
			name:    cryptoutilSharedMagic.EdCurveEd25519,
			curve:   cryptoutilSharedMagic.EdCurveEd25519,
			wantErr: false,
		},
		{
			name:    cryptoutilSharedMagic.EdCurveEd448,
			curve:   cryptoutilSharedMagic.EdCurveEd448,
			wantErr: false,
		},
		{
			name:        "Invalid-curve",
			curve:       "InvalidCurve",
			wantErr:     true,
			errContains: "unsupported Ed curve",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kp, err := provider.generateEdDSAKeyPair(tt.curve)

			if tt.wantErr {
				require.Error(t, err)

				if tt.errContains != "" {
					require.Contains(t, err.Error(), tt.errContains)
				}

				return
			}

			require.NoError(t, err)
			require.NotNil(t, kp)
			require.Equal(t, KeyTypeEdDSA, kp.Type)

			if tt.curve == cryptoutilSharedMagic.EdCurveEd25519 {
				_, ok := kp.PrivateKey.(ed25519.PrivateKey)
				require.True(t, ok, "expected Ed25519 private key")
			}
		})
	}
}

// TestVerifyEdDSAFailures tests EdDSA verification failure paths.
func TestVerifyEdDSAFailures(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	// Generate Ed25519 key pair
	kp, err := provider.generateEdDSAKeyPair(cryptoutilSharedMagic.EdCurveEd25519)
	require.NoError(t, err)

	pub, ok := kp.PublicKey.(ed25519.PublicKey)
	require.True(t, ok)

	// Test verification with invalid signature
	digest := sha256.Sum256([]byte("test message"))
	invalidSignature := make([]byte, ed25519.SignatureSize)

	_, err = crand.Read(invalidSignature)
	require.NoError(t, err)

	err = provider.verifyEdDSA(pub, digest[:], invalidSignature)
	require.Error(t, err)
	require.Contains(t, err.Error(), "EdDSA signature verification failed")
}

// TestVerifyRSAFailures tests RSA verification failure paths.
func TestVerifyRSAFailures(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	// Generate RSA key pair
	kp, err := provider.generateRSAKeyPair(cryptoutilSharedMagic.RSAKeySize2048)
	require.NoError(t, err)

	priv, ok := kp.PrivateKey.(*rsa.PrivateKey)
	require.True(t, ok)

	// Test verification with invalid signature
	digest := sha256.Sum256([]byte("test message"))
	invalidSignature := make([]byte, cryptoutilSharedMagic.MaxUnsealSharedSecrets)

	_, err = crand.Read(invalidSignature)
	require.NoError(t, err)

	err = provider.verifyRSA(&priv.PublicKey, digest[:], invalidSignature, crypto.SHA256)
	require.Error(t, err)
	require.Contains(t, err.Error(), "RSA signature verification failed")

	// Test verification with zero hash function
	validSignature, err := rsa.SignPKCS1v15(crand.Reader, priv, crypto.SHA256, digest[:])
	require.NoError(t, err)

	err = provider.verifyRSA(&priv.PublicKey, digest[:], validSignature, crypto.Hash(0))
	require.Error(t, err)
	require.Contains(t, err.Error(), "hash function required")
}

// TestSignFailures tests Sign function failure paths.
func TestSignFailures(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	// Test with non-Signer private key (raw []byte)
	fakeKey := []byte("not a real key")
	digest := sha256.Sum256([]byte("test message"))

	_, err := provider.Sign(fakeKey, digest[:], crypto.SHA256)
	require.Error(t, err)
	require.Contains(t, err.Error(), "does not implement crypto.Signer")
}

// TestGenerateRSAKeyPairSizes tests different RSA key sizes for coverage.
func TestGenerateRSAKeyPairSizes(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	tests := []struct {
		name    string
		bits    int
		prob    float32
		wantErr bool
	}{
		{
			name:    testLiteralRSA2048,
			bits:    cryptoutilSharedMagic.RSAKeySize2048,
			prob:    cryptoutilSharedMagic.TestProbAlways,
			wantErr: false,
		},
		{
			name:    testLiteralRSA3072,
			bits:    cryptoutilSharedMagic.RSA3072KeySize,
			prob:    cryptoutilSharedMagic.TestProbQuarter,
			wantErr: false,
		},
		{
			name:    testLiteralRSA4096,
			bits:    cryptoutilSharedMagic.RSA4096KeySize,
			prob:    cryptoutilSharedMagic.TestProbTenth,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cryptoutilSharedUtilRandom.SkipByProbability(t, tt.prob)
			kp, err := provider.generateRSAKeyPair(tt.bits)

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, kp)

			priv, ok := kp.PrivateKey.(*rsa.PrivateKey)
			require.True(t, ok)
			require.Equal(t, tt.bits, priv.N.BitLen())
		})
	}
}

// TestGenerateECDSAKeyPairCurves tests different ECDSA curves for coverage.
func TestGenerateECDSAKeyPairCurves(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	tests := []struct {
		name    string
		curve   string
		wantErr bool
	}{
		{
			name:    cryptoutilSharedMagic.P256,
			curve:   cryptoutilSharedMagic.P256,
			wantErr: false,
		},
		{
			name:    cryptoutilSharedMagic.P384,
			curve:   cryptoutilSharedMagic.P384,
			wantErr: false,
		},
		{
			name:    cryptoutilSharedMagic.P521,
			curve:   cryptoutilSharedMagic.P521,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kp, err := provider.generateECDSAKeyPair(tt.curve)

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, kp)
			require.Equal(t, KeyTypeECDSA, kp.Type)
		})
	}
}

// TestGetSignatureAlgorithm tests GetSignatureAlgorithm for different key types.
func TestGetSignatureAlgorithm(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	tests := []struct {
		name    string
		keySize int
		keyType string
		prob    float32
		wantErr bool
	}{
		{
			name:    testLiteralRSA2048,
			keySize: cryptoutilSharedMagic.RSAKeySize2048,
			keyType: cryptoutilSharedMagic.KeyTypeRSA,
			prob:    cryptoutilSharedMagic.TestProbAlways,
			wantErr: false,
		},
		{
			name:    testLiteralRSA3072,
			keySize: cryptoutilSharedMagic.RSA3072KeySize,
			keyType: cryptoutilSharedMagic.KeyTypeRSA,
			prob:    cryptoutilSharedMagic.TestProbQuarter,
			wantErr: false,
		},
		{
			name:    testLiteralRSA4096,
			keySize: cryptoutilSharedMagic.RSA4096KeySize,
			keyType: cryptoutilSharedMagic.KeyTypeRSA,
			prob:    cryptoutilSharedMagic.TestProbTenth,
			wantErr: false,
		},
		{
			name:    testLiteralECDSAP256,
			keySize: cryptoutilSharedMagic.MaxUnsealSharedSecrets,
			keyType: testLiteralECDSAP256,
			wantErr: false,
		},
		{
			name:    testLiteralECDSAP384,
			keySize: cryptoutilSharedMagic.SymmetricKeySize384,
			keyType: testLiteralECDSAP384,
			wantErr: false,
		},
		{
			name:    testLiteralECDSAP521,
			keySize: 521,
			keyType: testLiteralECDSAP521,
			wantErr: false,
		},
		{
			name:    cryptoutilSharedMagic.EdCurveEd25519,
			keySize: 0,
			keyType: cryptoutilSharedMagic.EdCurveEd25519,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var publicKey crypto.PublicKey

			var err error

			switch tt.keyType {
			case cryptoutilSharedMagic.KeyTypeRSA:
				cryptoutilSharedUtilRandom.SkipByProbability(t, tt.prob)
				kp, genErr := provider.generateRSAKeyPair(tt.keySize)
				require.NoError(t, genErr)

				priv, ok := kp.PrivateKey.(*rsa.PrivateKey)
				require.True(t, ok)

				publicKey = &priv.PublicKey
			case testLiteralECDSAP256:
				kp, genErr := provider.generateECDSAKeyPair(cryptoutilSharedMagic.P256)
				require.NoError(t, genErr)

				publicKey = kp.PublicKey
			case testLiteralECDSAP384:
				kp, genErr := provider.generateECDSAKeyPair(cryptoutilSharedMagic.P384)
				require.NoError(t, genErr)

				publicKey = kp.PublicKey
			case testLiteralECDSAP521:
				kp, genErr := provider.generateECDSAKeyPair(cryptoutilSharedMagic.P521)
				require.NoError(t, genErr)

				publicKey = kp.PublicKey
			case cryptoutilSharedMagic.EdCurveEd25519:
				kp, genErr := provider.generateEdDSAKeyPair(cryptoutilSharedMagic.EdCurveEd25519)
				require.NoError(t, genErr)

				publicKey = kp.PublicKey
			}

			alg, err := provider.GetSignatureAlgorithm(publicKey)

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.NotZero(t, alg, "algorithm should not be zero")
		})
	}
}

// TestGetSignatureAlgorithmUnsupportedKey tests GetSignatureAlgorithm with unsupported key type.
func TestGetSignatureAlgorithmUnsupportedKey(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	// Test with unsupported key type (raw byte slice)
	invalidKey := []byte("not a real public key")

	_, err := provider.GetSignatureAlgorithm(invalidKey)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported public key type")
}

// errSignFailed is the sentinel error returned by failingSignerImpl and keygen error injections.
var errSignFailed = errors.New("test: sign operation failed")

// failingSignerImpl is a crypto.Signer that always returns an error from Sign().
// Used to cover the error path in SoftwareProvider.Sign().
type failingSignerImpl struct{}

func (f failingSignerImpl) Public() crypto.PublicKey { return []byte("pub") }

func (f failingSignerImpl) Sign(_ io.Reader, _ []byte, _ crypto.SignerOpts) ([]byte, error) {
	return nil, errSignFailed
}

// TestVerifyEdDSA_SuccessPath tests the success return path of verifyEdDSA.
// Covers the "return nil" statement on the happy path (line 204).
func TestVerifyEdDSA_SuccessPath(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	// Generate Ed25519 key pair.
	kp, err := provider.generateEdDSAKeyPair(cryptoutilSharedMagic.EdCurveEd25519)
	require.NoError(t, err)

	pub, ok := kp.PublicKey.(ed25519.PublicKey)
	require.True(t, ok)

	priv, ok := kp.PrivateKey.(ed25519.PrivateKey)
	require.True(t, ok)

	// Sign the digest using the private key directly.
	digest := sha256.Sum256([]byte("message for success path"))
	signature := ed25519.Sign(priv, digest[:])

	// Verify the signature - must succeed (covers success "return nil" path).
	err = provider.verifyEdDSA(pub, digest[:], signature)
	require.NoError(t, err)
}

// TestSign_WithFailingSignerSign tests Sign when signer.Sign returns an error.
// Covers the error return in Sign after signer.Sign fails.
func TestSign_WithFailingSignerSign(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()

	digest := sha256.Sum256([]byte("test sign error path"))

	_, err := provider.Sign(failingSignerImpl{}, digest[:], crypto.SHA256)
	require.Error(t, err)
	require.Contains(t, err.Error(), "signing failed")
}

// TestGenerateRSAKeyPair_KeygenError tests generateRSAKeyPair when keygen fails.
func TestGenerateRSAKeyPair_KeygenError(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()
	provider.generateRSAKeyPairFn = func(_ int) (*cryptoutilSharedCryptoKeygen.KeyPair, error) {
		return nil, errSignFailed
	}

	_, err := provider.generateRSAKeyPair(MinRSAKeyBits)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to generate RSA key pair")
}

// TestGenerateECDSAKeyPair_KeygenError tests generateECDSAKeyPair when keygen fails.
func TestGenerateECDSAKeyPair_KeygenError(t *testing.T) {
	t.Parallel()

	provider := NewSoftwareProvider()
	provider.generateECDSAKeyPairFn = func(_ elliptic.Curve) (*cryptoutilSharedCryptoKeygen.KeyPair, error) {
		return nil, errSignFailed
	}

	_, err := provider.generateECDSAKeyPair(cryptoutilSharedMagic.P256)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to generate ECDSA key pair")
}
