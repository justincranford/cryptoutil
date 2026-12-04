package testfixture

import "gorm.io/gorm"

// DB is initialized by the package TestMain and shared with internal-package tests.
var DB *gorm.DB
