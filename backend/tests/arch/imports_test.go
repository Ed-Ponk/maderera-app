package arch_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var allowedDependencies = map[string]map[string]bool{
	"identity":      {"platform": true, "audit": true},
	"warehouses":    {"platform": true, "identity": true, "audit": true},
	"catalog":       {"platform": true, "identity": true, "warehouses": true, "audit": true},
	"inventory":     {"platform": true, "identity": true, "warehouses": true, "catalog": true, "notifications": true, "audit": true},
	"transfers":     {"platform": true, "identity": true, "warehouses": true, "catalog": true, "inventory": true, "audit": true},
	"imports":       {"platform": true, "identity": true, "warehouses": true, "catalog": true, "inventory": true, "audit": true},
	"notifications": {"platform": true, "identity": true, "warehouses": true, "audit": true},
	"audit":         {"platform": true},
	"health":        {"platform": true},
}

func TestModuleDependencies(t *testing.T) {
	root := "../../internal"
	if _, err := os.Stat(root); os.IsNotExist(err) {
		root = "../../backend/internal"
	}

	fset := token.NewFileSet()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}

		node, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("error parseando archivo %s: %v", path, parseErr)
		}

		rel, _ := filepath.Rel(root, path)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 2 {
			return nil
		}
		currentModule := parts[0]

		for _, imp := range node.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(importPath, "maderera/backend/internal/") {
				continue
			}

			subPath := strings.TrimPrefix(importPath, "maderera/backend/internal/")
			targetParts := strings.Split(subPath, "/")
			targetModule := targetParts[0]

			if targetModule == currentModule {
				continue
			}

			allowed := allowedDependencies[currentModule]
			if !allowed[targetModule] {
				t.Errorf("VIOLACION DE ARQUITECTURA: modulo '%s' no puede importar '%s' (archivo: %s)",
					currentModule, targetModule, rel)
			}
		}

		return nil
	})

	if err != nil {
		t.Fatalf("error recorriendo modulos: %v", err)
	}
}

func TestPlatformDoesNotImportInternal(t *testing.T) {
	root := "../../platform"
	if _, err := os.Stat(root); os.IsNotExist(err) {
		root = "../../backend/platform"
	}

	fset := token.NewFileSet()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}

		node, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("error parseando archivo %s: %v", path, parseErr)
		}

		for _, imp := range node.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(importPath, "maderera/backend/internal") {
				t.Errorf("VIOLACION DE ARQUITECTURA: paquete en platform (%s) importa internal (%s)",
					path, importPath)
			}
		}

		return nil
	})

	if err != nil {
		t.Fatalf("error recorriendo platform: %v", err)
	}
}
