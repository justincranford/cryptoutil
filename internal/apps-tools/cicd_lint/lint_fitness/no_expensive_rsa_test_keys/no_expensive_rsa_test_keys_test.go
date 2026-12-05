// Copyright (c) 2025-2026 Justin Cranford.
package no_expensive_rsa_test_keys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCheckInDir(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		source    string
		wantError bool
	}{
		{name: "2048-bit RSA", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize2048) }\n"},
		{name: "high-bit RSA without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize3072) }\n", wantError: true},
		{name: "dot-imported RSA without gate", source: "package sample\nimport . \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = GenerateKey(nil, 3072) }\n", wantError: true},
		{name: "shadowed RSA receiver", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { rsa := fake; _, _ = rsa.GenerateKey(nil, 3072) }\n"},
		{name: "high-bit RSA with probability gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cryptoutilSharedUtilRandom.SkipByProbability(t, cryptoutilSharedMagic.TestProbTenth); _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize4096) }\n"},
		{name: "dot-imported probability gate", source: "package sample\nimport rsa \"crypto/rsa\"\nimport . \"cryptoutil/internal/shared/util/random\"\nimport . \"cryptoutil/internal/shared/magic\"\nfunc TestKey(t *testing.T) { SkipByProbability(t, TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n"},
		{name: "unrelated receiver is not a gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { fake.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n", wantError: true},
		{name: "shadowed package is not a gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random := fake; random.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n", wantError: true},
		{name: "unrelated function is not a gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc SkipByProbability(t *testing.T, p float64) {}\nfunc TestKey(t *testing.T) { SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n", wantError: true},
		{name: "unrelated probability is not a gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, fake.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n", wantError: true},
		{name: "shadowed probability package is not a gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { magic := fake; random.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n", wantError: true},
		{name: "wrong test parameter is not a gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random.SkipByProbability(nil, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\n", wantError: true},
		{name: "parent test does not gate subtest", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { t.Run(\"sub\", func(child *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }) }\n", wantError: true},
		{name: "subtest gate uses subtest parameter", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { t.Run(\"sub\", func(child *testing.T) { random.SkipByProbability(child, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }) }\n"},
		{name: "parent gate covers subtest", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); t.Run(\"sub\", func(child *testing.T) { _, _ = rsa.GenerateKey(nil, 4096) }) }\n"},
		{name: "4096-bit RSA requires tenth", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbQuarter); _, _ = rsa.GenerateKey(nil, magic.RSAKeySize4096) }\n", wantError: true},
		{name: "dynamic high-bit RSA without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { keySize := cryptoutilSharedMagic.RSAKeySize4096; _, _ = rsa.GenerateKey(nil, keySize) }\n", wantError: true},
		{name: "numeric dynamic RSA without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { keySize := 4096; _, _ = rsa.GenerateKey(nil, keySize) }\n", wantError: true},
		{name: "numeric dynamic RSA requires tenth", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { keySize := 4096; random.SkipByProbability(t, magic.TestProbQuarter); _, _ = rsa.GenerateKey(nil, keySize) }\n", wantError: true},
		{name: "later key size does not affect earlier generation", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { keySize := 2048; _, _ = rsa.GenerateKey(nil, keySize); keySize = 4096 }\n"},
		{name: "shadowed key size does not affect generation", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { keySize := 2048; { keySize := 4096; _ = keySize }; _, _ = rsa.GenerateKey(nil, keySize) }\n"},
		{name: "8192-bit RSA requires tenth", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbQuarter); _, _ = rsa.GenerateKey(nil, magic.RSAKeySize8192) }\n", wantError: true},
		{name: "provider high-bit RSA without gate", source: "package sample\nfunc TestKey(t *testing.T) { _, _ = provider.generateRSAKeyPair(cryptoutilSharedMagic.RSAKeySize3072) }\n", wantError: true},
		{name: "ungated local RSA helper", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper() { _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { helper() }\n", wantError: true},
		{name: "local RSA helper gated by caller", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper() { _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); helper() }\n"},
		{name: "local RSA helper requires tenth", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper() { _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbQuarter); helper() }\n", wantError: true},
		{name: "parameterized RSA helper without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(bits int) { _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { helper(4096) }\n", wantError: true},
		{name: "parameterized RSA helper gated", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(bits int) { _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); helper(4096) }\n"},
		{name: "parameterized RSA helper low size", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(bits int) { _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { helper(2048) }\n"},
		{name: "parameterized RSA helper internal quarter too permissive", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(t *testing.T, bits int) { random.SkipByProbability(t, magic.TestProbQuarter); _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { helper(t, 4096) }\n", wantError: true},
		{name: "table parameterized RSA helper without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(bits int) { _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { cases := []struct{bits int}{{2048}, {4096}}; for _, tc := range cases { helper(tc.bits) } }\n", wantError: true},
		{name: "table parameterized RSA helper with per-row gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(bits int) { _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { cases := []struct{bits int; prob float32}{{2048, magic.TestProbAlways}, {4096, magic.TestProbTenth}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); helper(tc.bits) } }\n"},
		{name: "table parameterized helper internal quarter too permissive", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(t *testing.T, bits int) { random.SkipByProbability(t, magic.TestProbQuarter); _, _ = rsa.GenerateKey(nil, bits) }\nfunc TestKey(t *testing.T) { cases := []struct{bits int}{{3072}, {4096}}; for _, tc := range cases { helper(t, tc.bits) } }\n", wantError: true},
		{name: "RSA helper gates internally", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { helper(t) }\n"},
		{name: "RSA helper uses wrong test", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { helper(nil) }\n", wantError: true},
		{name: "RSA helper uses parent test in subtest", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth); _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { t.Run(\"sub\", func(child *testing.T) { helper(t) }) }\n", wantError: true},
		{name: "uninvoked closure in helper", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper() { _ = func() { _, _ = rsa.GenerateKey(nil, 4096) } }\nfunc TestKey(t *testing.T) { helper() }\n"},
		{name: "shadowed local helper", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc helper() { _, _ = rsa.GenerateKey(nil, 4096) }\nfunc TestKey(t *testing.T) { helper := func() {}; helper() }\n"},
		{name: "gate after generation", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize4096); random.SkipByProbability(t, magic.TestProbTenth) }\n", wantError: true},
		{name: "gate in unrelated subtest", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { t.Run(\"gated\", func(t *testing.T) { random.SkipByProbability(t, magic.TestProbTenth) }); _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize4096) }\n", wantError: true},
		{name: "always gate with unrelated reduced probability", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { random.SkipByProbability(t, magic.TestProbAlways); _ = magic.TestProbTenth; _, _ = rsa.GenerateKey(nil, magic.RSAKeySize4096) }\n", wantError: true},
		{name: "high table row not sampled", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{bits int; prob float32}{{magic.RSAKeySize3072, magic.TestProbQuarter}, {magic.RSAKeySize4096, magic.TestProbAlways}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); _, _ = rsa.GenerateKey(nil, tc.bits) } }\n", wantError: true},
		{name: "high table rows sampled", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{bits int; prob float32}{{magic.RSAKeySize3072, magic.TestProbQuarter}, {magic.RSAKeySize4096, magic.TestProbTenth}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); _, _ = rsa.GenerateKey(nil, tc.bits) } }\n"},
		{name: "4096-bit table row requires tenth", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{bits int; prob float32}{{4096, magic.TestProbQuarter}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); _, _ = rsa.GenerateKey(nil, tc.bits) } }\n", wantError: true},
		{name: "fixed quarter gate does not cover 4096-bit table row", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{bits int}{{3072}, {4096}}; for _, tc := range cases { random.SkipByProbability(t, magic.TestProbQuarter); _, _ = rsa.GenerateKey(nil, tc.bits) } }\n", wantError: true},
		{name: "numeric high table row without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{bits int}{{4096}}; for _, tc := range cases { _, _ = rsa.GenerateKey(nil, tc.bits) } }\n", wantError: true},
		{name: "unrelated high constant does not affect low table", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _ = magic.RSAKeySize4096; cases := []struct{bits int}{{magic.RSAKeySize2048}}; for _, tc := range cases { _, _ = rsa.GenerateKey(nil, tc.bits) } }\n"},
		{name: "shadowed row is not a high table row", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{bits int}{{4096}}; for _, tc := range cases { _ = tc; tc := struct{bits int}{2048}; _, _ = rsa.GenerateKey(nil, tc.bits) } }\n"},
		{name: "table closure ungated row", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{generate func(); prob float32}{{func(){ _, _ = rsa.GenerateKey(nil, magic.RSAKeySize4096) }, magic.TestProbAlways}, {func(){}, magic.TestProbTenth}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); tc.generate() } }\n", wantError: true},
		{name: "table closure gated row", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{generate func(); prob float32}{{func(){ _, _ = rsa.GenerateKey(nil, magic.RSAKeySize4096) }, magic.TestProbTenth}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); tc.generate() } }\n"},
		{name: "table closure has ungated invocation", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cases := []struct{generate func(); prob float32}{{func(){ _, _ = rsa.GenerateKey(nil, magic.RSAKeySize4096) }, magic.TestProbTenth}}; for _, tc := range cases { random.SkipByProbability(t, tc.prob); tc.generate() }; for _, tc := range cases { tc.generate() } }\n", wantError: true},
		{name: "comments and strings are ignored", source: "package sample\n// rsa.GenerateKey(nil, 4096)\nvar _ = \"rsa.GenerateKey(nil, 4096)\"\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			filePath := filepath.Join(rootDir, requiredDirectory, "sample_test.go")
			require.NoError(t, os.MkdirAll(filepath.Dir(filePath), cryptoutilSharedMagic.DirPermissions))

			importDeclaration := ""
			if strings.Contains(tc.source, "cryptoutilSharedUtilRandom.") {
				importDeclaration = "import cryptoutilSharedUtilRandom \"cryptoutil/internal/shared/util/random\"\n"
			} else if strings.Contains(tc.source, "random.SkipByProbability") {
				importDeclaration = "import random \"cryptoutil/internal/shared/util/random\"\n"
			}

			if strings.Contains(tc.source, "cryptoutilSharedMagic.") {
				importDeclaration += "import cryptoutilSharedMagic \"cryptoutil/internal/shared/magic\"\n"
			} else if strings.Contains(tc.source, "magic.") {
				importDeclaration += "import magic \"cryptoutil/internal/shared/magic\"\n"
			}

			source := strings.Replace(tc.source, "package sample\n", "package sample\n"+importDeclaration, 1)
			require.NoError(t, os.WriteFile(filePath, []byte(source), cryptoutilSharedMagic.FilePermissionsDefault))

			err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir)
			if tc.wantError {
				require.ErrorContains(t, err, "found 1 violation")

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestCheckInDir_RequiresInternalDirectory(t *testing.T) {
	t.Parallel()

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), t.TempDir())

	require.ErrorContains(t, err, "required directory")
}

func TestCheck_RealWorkspace_Passes(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check(cryptoutilCmdCicdCommon.NewLogger(t.Name())))
}
