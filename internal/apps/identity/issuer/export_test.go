// Copyright (c) 2025-2026 Justin Cranford.
//

package issuer

import rsa "crypto/rsa"

func ExportedTestRSA2048PrivateKey() *rsa.PrivateKey {
	return testRSA2048PrivateKey
}
