/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOSCALING ARCHITECTURE TEST (V.3 role 14, Part XII.3)

1. Purpose:
   - Mandatory architecture tier: G-02 no cross-feature imports, G-07 no env access, G-11 no concurrency
     or timers in service/ and domain/, F-04 closed file set, C-01 zero inline comments, function
     size limit (30 lines), context.yml declarations match the code.
2. Invariants:
   - Walks the feature tree with go/parser; zero inline comments below this header.
*/

package tests

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const featureImportPrefix = "internal-developer-platform/src/features/"
const ownFeatureImport = featureImportPrefix + "cost-allocation"
const maxFunctionLines = 30

func listFeatureGoFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk feature: %v", err)
	}
	return files
}

func parseFile(t *testing.T, path string, mode parser.Mode) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, mode)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestCostAllocationArchitecture_NoCrossFeatureImports(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		_, file := parseFile(t, path, parser.ImportsOnly)
		for _, spec := range file.Imports {
			imported := strings.Trim(spec.Path.Value, `"`)
			if strings.HasPrefix(imported, featureImportPrefix) && !strings.HasPrefix(imported, ownFeatureImport) {
				t.Errorf("G-02: %s imports another feature: %s", path, imported)
			}
		}
	}
}

func TestCostAllocationArchitecture_NoEnvAccessOrConcurrencyInCore(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		slashed := filepath.ToSlash(path)
		core := strings.Contains(slashed, "/service/") || strings.Contains(slashed, "/domain/") || strings.Contains(slashed, "/contracts/")
		_, file := parseFile(t, path, 0)
		ast.Inspect(file, func(n ast.Node) bool {
			if _, isGo := n.(*ast.GoStmt); isGo && core {
				t.Errorf("G-11: go statement in %s", path)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				checkForbiddenSelector(t, path, sel, core)
			}
			return true
		})
	}
}

func checkForbiddenSelector(t *testing.T, path string, sel *ast.SelectorExpr, core bool) {
	t.Helper()
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}
	if pkg.Name == "os" && !strings.HasSuffix(path, "_test.go") && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
		t.Errorf("G-07: env access in %s", path)
	}
	if core && pkg.Name == "time" && (sel.Sel.Name == "NewTicker" || sel.Sel.Name == "AfterFunc" || sel.Sel.Name == "Now") {
		t.Errorf("G-11/V.2: time.%s in %s", sel.Sel.Name, path)
	}
}

func TestCostAllocationArchitecture_NoInlineComments(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset, file := parseFile(t, path, parser.ParseComments)
		for _, group := range file.Comments {
			if fset.Position(group.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("C-01: inline comment in %s at line %d", path, fset.Position(group.Pos()).Line)
			}
		}
	}
}

func TestCostAllocationArchitecture_FunctionSizeLimit(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		fset, file := parseFile(t, path, 0)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
			if lines > maxFunctionLines {
				t.Errorf("function %s in %s has %d lines (max %d)", fn.Name.Name, path, lines, maxFunctionLines)
			}
		}
	}
}

var allowedCostAllocationFiles = map[string]bool{
	"context.yml":                                    true,
	"index.go":                                       true,
	"cost-allocation.module.go":                      true,
	"cost-allocation.rest.handler.go":                true,
	"cost-allocation.cloud.handler.go":               true,
	"cost-allocation.router.go":                      true,
	"cost-allocation.types.go":                       true,
	"cost-allocation.cloud.types.go":                 true,
	"cost-allocation.schema.go":                      true,
	"cost-allocation.rules.go":                       true,
	"cost-allocation.allocation.rules.go":            true,
	"cost-allocation.cloud.rules.go":                 true,
	"cost-allocation.statement.machine.go":           true,
	"cost-allocation.service.go":                     true,
	"cost-allocation.cloud.service.go":               true,
	"cost-allocation.repository.port.go":             true,
	"cost-allocation.billing-export.port.go":         true,
	"cost-allocation.cloud.port.go":                  true,
	"cost-allocation.memory.repository.adapter.go":   true,
	"cost-allocation.fake.billing-export.adapter.go": true,
	"cost-allocation.postgres.repository.adapter.go": true,
	"cost-allocation.cloud.postgres.adapter.go":      true,
	"cost-allocation.cloud.billing.http.adapter.go":  true,
	"cost-allocation.sql.queries.go":                 true,
	"cost-allocation.cloud.queries.go":               true,
}

func TestCostAllocationArchitecture_ClosedFileSet(t *testing.T) {
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		isTest := strings.HasSuffix(path, "_test.go")
		isMigration := strings.Contains(filepath.ToSlash(path), "/database/migrations/") && (strings.HasSuffix(path, ".up.sql") || strings.HasSuffix(path, ".down.sql") || strings.HasSuffix(path, ".check.sql") || strings.HasSuffix(path, ".meta.yaml"))
		if walkErr == nil && !info.IsDir() && !isTest && !isMigration && !allowedCostAllocationFiles[info.Name()] {
			t.Errorf("F-04: file outside the closed set: %s", path)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk feature: %v", err)
	}
}

func TestCostAllocationArchitecture_ContextDeclaresIngressAndPorts(t *testing.T) {
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatalf("read context.yml: %v", err)
	}
	for _, want := range []string{"feature: cost-allocation", "type: backend", "CostAllocationServicePort"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("S-01: context.yml missing %q", want)
		}
	}
}
