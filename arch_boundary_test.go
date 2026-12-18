package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPackageDependencyBoundaries 静态守卫内部 Go 包的分层依赖边界，防止重构后再次退化。
func TestPackageDependencyBoundaries(t *testing.T) {
	const modulePrefix = "github.com/yuzhiqiang1993/antigravity-studio-core-go/"

	forbiddenEdges := map[string][]string{
		".":                {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/network", "pkg/quota", "pkg/session", "pkg/update", "pkg/usage"},
		"internal/webview": {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/model", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/update", "pkg/usage"},
		"internal/tray":    {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/quota", "pkg/session", "pkg/update", "pkg/usage"},
		"internal/control": {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/session", "pkg/syncvault", "pkg/update", "pkg/usage"},
		"pkg/model":        {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/update", "pkg/usage"},
		"pkg/network":      {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/update", "pkg/usage"},
		"pkg/update":       {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/usage"},
		"pkg/pool":         {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/update", "pkg/usage"},
		"pkg/catalog":      {"pkg/auth", "pkg/auxiliary", "pkg/host", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/update", "pkg/usage"},
		"pkg/session":      {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/store", "pkg/update", "pkg/usage"},
		"pkg/auxiliary":    {"pkg/auth", "pkg/catalog", "pkg/host", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/update", "pkg/usage"},
		"pkg/auth":         {"pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/update", "pkg/usage"},
		"pkg/quota":        {"pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/pool", "pkg/proxy", "pkg/service", "pkg/session", "pkg/update", "pkg/usage"},
		"pkg/store":        {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/update", "pkg/usage"},
		"pkg/usage":        {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/update"},
		"pkg/proxy":        {"pkg/auth", "pkg/auxiliary", "pkg/host", "pkg/quota", "pkg/service", "pkg/session", "pkg/syncvault", "pkg/update", "pkg/usage"},
		"pkg/host":         {"pkg/auxiliary", "pkg/catalog", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/syncvault", "pkg/update", "pkg/usage"},
		"pkg/syncvault":    {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/service", "pkg/session", "pkg/store", "pkg/update", "pkg/usage"},
	}
	forbiddenExternal := map[string][]string{
		"pkg/model":   {"os", "path/filepath", "runtime"},
		"pkg/service": {"database/sql", "modernc.org/sqlite"},
	}

	fset := token.NewFileSet()
	checkGoFile := func(pkgKey, path string) {
		forbidden, ok := forbiddenEdges[pkgKey]
		extForbidden, extOk := forbiddenExternal[pkgKey]
		if !ok && !extOk {
			return
		}
		f, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("parse imports %s: %v", path, parseErr)
		}
		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(importPath, modulePrefix) {
				for _, deny := range extForbidden {
					if importPath == deny || strings.HasPrefix(importPath, deny+"/") {
						t.Errorf("forbidden external dependency: %s (%s) imports %s", pkgKey, path, importPath)
					}
				}
				continue
			}
			target := strings.TrimPrefix(importPath, modulePrefix)
			for _, deny := range forbidden {
				if target == deny || strings.HasPrefix(target, deny+"/") {
					t.Errorf("forbidden dependency: %s (%s) imports %s", pkgKey, path, target)
				}
			}
		}
	}

	rootEntries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read root dir: %v", err)
	}
	for _, entry := range rootEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		checkGoFile(".", entry.Name())
	}

	err = filepath.Walk("internal", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.IsDir() {
			if info.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		pkgDir := filepath.ToSlash(filepath.Dir(path))
		domain, _, _ := strings.Cut(strings.TrimPrefix(pkgDir, "internal/"), "/")
		checkGoFile("internal/"+domain, path)
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal: %v", err)
	}

	err = filepath.Walk("pkg", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		pkgDir := filepath.ToSlash(filepath.Dir(path))
		// 子包沿用所属业务域的规则，拆目录不应改变允许的依赖方向。
		domain, _, _ := strings.Cut(strings.TrimPrefix(pkgDir, "pkg/"), "/")
		checkGoFile("pkg/"+domain, path)
		return nil
	})
	if err != nil {
		t.Fatalf("walk pkg: %v", err)
	}
}
