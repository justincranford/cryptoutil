// Copyright (c) 2025-2026 Justin Cranford.
// Package circular_deps checks for circular package dependencies.
package circular_deps

import (
	"context"
	json "encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
	cryptoutilSharedUtilFiles "cryptoutil/internal/shared/util/files"
)

// PackageInfo represents Go package metadata from 'go list -json'.
type PackageInfo struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
}

// Check checks for circular dependencies in Go packages.
// It analyzes the dependency graph of all packages in the project and returns an error if circular dependencies are found.
// Uses caching to avoid expensive go list calls when nothing has changed.
func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	return CheckInDir(logger, ".")
}

// CheckInDir checks for circular dependencies in the given directory.
func CheckInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	cacheFile := filepath.Join(rootDir, cryptoutilSharedMagic.CircularDepCacheFileName)

	return checkInDir(logger, rootDir, cacheFile, listGoPackages)
}

func checkInDir(
	logger *cryptoutilCmdCicdCommon.Logger,
	rootDir string,
	cacheFile string,
	goListFn func(context.Context, string) ([]byte, error),
) error {
	logger.Log("Checking for circular package dependencies...")

	// Check if we can use cached results.
	goModStat, err := os.Stat(filepath.Join(rootDir, "go.mod"))
	if err != nil {
		logger.Log(fmt.Sprintf("Error reading go.mod: %v", err))

		return fmt.Errorf("failed to read go.mod: %w", err)
	}

	// Try to load cache.
	if cache, err := LoadCircularDepCache(cacheFile); err == nil {
		// Check if cache is still valid.
		cacheAge := time.Since(cache.LastCheck)
		isExpired := cacheAge > cryptoutilSharedMagic.CircularDepCacheValidDuration
		goModChanged := cache.GoModModTime.Before(goModStat.ModTime())

		if !isExpired && !goModChanged {
			logger.Log(fmt.Sprintf("Using cached circular dependency check results (age: %.1fs)", cacheAge.Seconds()))

			if cache.HasCircularDeps {
				errMsg := fmt.Sprintf("circular dependencies detected (cached): %s", strings.Join(cache.CircularDeps, ", "))
				logger.Log(fmt.Sprintf("❌ RESULT: %s", errMsg))

				return fmt.Errorf("%s", errMsg)
			}

			logger.LogWithPrefix("circular-deps", "✅ RESULT: No circular dependencies found (cached)")
			logger.LogWithPrefix("circular-deps", "All internal package dependencies are acyclic.")
			logger.Log("Circular dependency check completed (cached, no circular dependencies)")

			return nil
		}

		if isExpired {
			logger.Log(fmt.Sprintf("Cache expired (age: %.1fs > %.0fs)", cacheAge.Seconds(), cryptoutilSharedMagic.CircularDepCacheValidDuration.Seconds()))
		}

		if goModChanged {
			logger.Log("Cache invalidated: go.mod was modified")
		}
	} else {
		logger.Log(fmt.Sprintf("Cache miss: %v", err))
	}

	// Cache miss or expired, perform actual check.
	logger.Log("Running: go list -json ./...")

	output, err := goListFn(context.Background(), rootDir)
	if err != nil {
		logger.Log(fmt.Sprintf("Error running go list: %v", err))

		return fmt.Errorf("failed to run go list: %w", err)
	}

	// Use the extracted function for the core logic.
	circularDepsError := CheckDependencies(string(output))

	// Save results to cache.
	cache := cryptoutilSharedMagic.CircularDepCache{
		LastCheck:       time.Now().UTC(),
		GoModModTime:    goModStat.ModTime(),
		HasCircularDeps: circularDepsError != nil,
		CircularDeps:    []string{},
	}

	if circularDepsError != nil {
		// Store simplified error message in cache.
		cache.CircularDeps = []string{circularDepsError.Error()}
	}

	if err := SaveCircularDepCache(cacheFile, cache); err != nil {
		logger.Log(fmt.Sprintf("Warning: Failed to save circular dependency cache: %v", err))
	}

	if circularDepsError != nil {
		logger.Log(fmt.Sprintf("❌ RESULT: %v", circularDepsError))
		logger.Log("Circular dependency check completed (circular dependencies found)")

		return circularDepsError
	}

	logger.LogWithPrefix("circular-deps", "✅ RESULT: No circular dependencies found")
	logger.LogWithPrefix("circular-deps", "All internal package dependencies are acyclic.")

	logger.Log("Circular dependency check completed (no circular dependencies)")

	return nil
}

func listGoPackages(ctx context.Context, dir string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-json", "./...")
	cmd.Dir = dir

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list Go packages: %w", err)
	}

	return output, nil
}

// LoadCircularDepCache loads circular dependency cache from the specified file.
func LoadCircularDepCache(cacheFile string) (*cryptoutilSharedMagic.CircularDepCache, error) {
	content, err := os.ReadFile(cacheFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read cache file: %w", err)
	}

	var cache cryptoutilSharedMagic.CircularDepCache
	if err := json.Unmarshal(content, &cache); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cache JSON: %w", err)
	}

	return &cache, nil
}

// SaveCircularDepCache saves circular dependency cache to the specified file.
func SaveCircularDepCache(cacheFile string, cache cryptoutilSharedMagic.CircularDepCache) error {
	content, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal cache JSON: %w", err)
	}

	// Ensure output directory exists.
	cacheDir := filepath.Dir(cacheFile)
	if err := os.MkdirAll(cacheDir, cryptoutilSharedMagic.CICDOutputDirPermissions); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	if err := cryptoutilSharedUtilFiles.WriteFile(cacheFile, string(content), cryptoutilSharedMagic.CacheFilePermissions); err != nil {
		return fmt.Errorf("failed to write cache file: %w", err)
	}

	return nil
}

// CheckDependencies analyzes go list JSON output for circular dependencies.
// This function is exported for testing purposes.
func CheckDependencies(goListOutput string) error {
	// Parse JSON stream.
	packages := make(map[string][]string)

	decoder := json.NewDecoder(strings.NewReader(goListOutput))

	for decoder.More() {
		var pkg PackageInfo
		if err := decoder.Decode(&pkg); err != nil {
			return fmt.Errorf("failed to decode package info: %w", err)
		}

		packages[pkg.ImportPath] = pkg.Imports
	}

	// Build adjacency list for internal packages only.
	internalPrefix := GetModulePath(packages)

	graph := make(map[string][]string)

	for pkgPath, imports := range packages {
		if !strings.HasPrefix(pkgPath, internalPrefix) {
			continue
		}

		var internalImports []string

		for _, imp := range imports {
			if strings.HasPrefix(imp, internalPrefix) {
				internalImports = append(internalImports, imp)
			}
		}

		graph[pkgPath] = internalImports
	}

	// Detect cycles using DFS.
	visited := make(map[string]int) // 0=unvisited, 1=visiting, 2=visited

	var cycle []string

	var dfs func(node string) bool

	dfs = func(node string) bool {
		if visited[node] == 2 {
			return false
		}

		if visited[node] == 1 {
			// Found cycle.
			cycle = append(cycle, node)

			return true
		}

		visited[node] = 1

		for _, neighbor := range graph[node] {
			if dfs(neighbor) {
				cycle = append(cycle, node)

				return true
			}
		}

		visited[node] = 2

		return false
	}

	for node := range graph {
		if visited[node] == 0 {
			if dfs(node) {
				return fmt.Errorf("circular dependency detected: %s", strings.Join(cycle, " -> "))
			}
		}
	}

	return nil
}

// GetModulePath extracts the module path from the packages.
func GetModulePath(packages map[string][]string) string {
	for pkgPath := range packages {
		parts := strings.Split(pkgPath, "/")
		if len(parts) > 0 {
			// Return the root module path.
			return parts[0]
		}
	}

	return ""
}
