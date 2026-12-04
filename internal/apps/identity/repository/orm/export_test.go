// Copyright (c) 2025-2026 Justin Cranford.
//

package orm

import "gorm.io/gorm"

func ExportedTestDB() *gorm.DB {
	return sharedTestDB
}
