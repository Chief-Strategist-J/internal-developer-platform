/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT ARCHITECTURE TEST (V.3 role 14, Part XII.3)

 1. Purpose:
    - Mandatory architecture tier: G-02 no cross-feature imports, G-07 no env access, G-11 no concurrency
    or timers or time.Now in service/ and domain/, F-04 closed file set, C-01 zero inline comments,
    function size limit (30 lines), and S-01 context.yml consistency.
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
const ownFeatureImport = featureImportPrefix + "environment-management"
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

func parseASTFile(t *testing.T, path string, mode parser.Mode) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, mode)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestEnvironmentManagementArchitecture_NoCrossFeatureImports(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		_, file := parseASTFile(t, path, parser.ImportsOnly)
		for _, spec := range file.Imports {
			imported := strings.Trim(spec.Path.Value, `"`)
			if strings.HasPrefix(imported, featureImportPrefix) && !strings.HasPrefix(imported, ownFeatureImport) {
				t.Errorf("G-02: %s imports another feature: %s", path, imported)
			}
		}
	}
}

func TestEnvironmentManagementArchitecture_NoEnvAccessOrConcurrencyInCore(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		slashed := filepath.ToSlash(path)
		core := strings.Contains(slashed, "/service/") || strings.Contains(slashed, "/domain/") || strings.Contains(slashed, "/contracts/")
		_, file := parseASTFile(t, path, 0)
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

func TestEnvironmentManagementArchitecture_NoInlineComments(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset, file := parseASTFile(t, path, parser.ParseComments)
		for _, group := range file.Comments {
			if fset.Position(group.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("C-01: inline comment in %s at line %d", path, fset.Position(group.Pos()).Line)
			}
		}
	}
}

func TestEnvironmentManagementArchitecture_FunctionSizeLimit(t *testing.T) {
	for _, path := range listFeatureGoFiles(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset, file := parseASTFile(t, path, 0)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
			if lines > maxFunctionLines {
				t.Errorf("function %s in %s has %d lines (max %d)", fn.Name.Name, path, lines, maxFunctionLines)
			}
			paramCount := 0
			if fn.Type.Params != nil {
				for _, field := range fn.Type.Params.List {
					if len(field.Names) == 0 {
						paramCount++
					} else {
						paramCount += len(field.Names)
					}
				}
			}
			if paramCount > 5 {
				t.Errorf("function %s in %s has %d parameters (max 5)", fn.Name.Name, path, paramCount)
			}
		}
	}
}

var allowedEnvMgmtFiles = map[string]bool{
	"context.yml":                                           true,
	"index.go":                                              true,
	"environment-management.module.go":                      true,
	"environment-management.rest.handler.go":                true,
	"environment-management.registry.handler.go":            true,
	"environment-management.router.go":                      true,
	"environment-management.types.go":                       true,
	"environment-management.registry.types.go":              true,
	"environment-management.schema.go":                      true,
	"environment-management.rules.go":                       true,
	"environment-management.terraform.go":                   true,
	"environment-management.machine.go":                     true,
	"environment-management.lifecycle.workflow.go":          true,
	"environment-management.service.go":                     true,
	"environment-management.registry.service.go":            true,
	"environment-management.ports.go":                       true,
	"environment-management.registry.ports.go":              true,
	"environment-management.postgres.repository.adapter.go": true,
	"environment-management.postgres.registry.adapter.go":   true,
	"environment-management.gcp.http.adapter.go":            true,
	"environment-management.githost.http.adapter.go":        true,
	"environment-management.dnsiap.http.adapter.go":         true,
	"environment-management.bootstrap.http.adapter.go":      true,
	"environment-management.controlplane.http.adapter.go":   true,
	"environment-management.flow_check.queries.go":          true,
	"environment-management.registry.queries.go":            true,
	"environment-management.reaper.lifecycle.go":            true,
	"environment-management.app_env.types.go":               true,
	"environment-management.app_env.rules.go":               true,
	"environment-management.app_env.ports.go":               true,
	"environment-management.app_env.queries.go":             true,
	"environment-management.postgres.app_env.adapter.go":    true,
	"environment-management.app_env.service.go":             true,
	"environment-management.app_env.handler.go":             true,
}

func TestEnvironmentManagementArchitecture_ClosedFileSet(t *testing.T) {
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		isTest := strings.HasSuffix(path, "_test.go")
		isMigration := strings.Contains(filepath.ToSlash(path), "/database/migrations/") && (strings.HasSuffix(path, ".up.sql") || strings.HasSuffix(path, ".down.sql") || strings.HasSuffix(path, ".check.sql") || strings.HasSuffix(path, ".meta.yaml"))
		if walkErr == nil && !info.IsDir() && !isTest && !isMigration && !allowedEnvMgmtFiles[info.Name()] {
			t.Errorf("F-04: file outside the closed set: %s", path)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk feature: %v", err)
	}
}

func TestEnvironmentManagementArchitecture_ContextConsistency(t *testing.T) {
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatalf("read context.yml: %v", err)
	}
	for _, want := range []string{
		"feature: environment-management",
		"type: backend",
		"EnvironmentBridgeProvider",
		"capability: authz",
		"preview-reaper",
		"environment-management-gcp-iam-sts",
		"environment-management-git-host",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("S-01: context.yml missing %q", want)
		}
	}
}

func TestEnvironmentManagementArchitecture_BusinessLogicCoreInvariants(t *testing.T) {
	fset := token.NewFileSet()
	for _, dir := range []string{"../internal/domain", "../internal/service"} {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
				return walkErr
			}
			file, parseErr := parser.ParseFile(fset, path, nil, 0)
			if parseErr != nil {
				return parseErr
			}
			for _, imp := range file.Imports {
				val := strings.Trim(imp.Path.Value, `"`)
				if val == "net/http" || val == "database/sql" {
					t.Errorf("BL-03: %s must not import transport/storage package %q", path, val)
				}
			}
			if dir == "../internal/service" {
				raw, _ := os.ReadFile(path)
				if strings.Contains(string(raw), "errors.New(") {
					t.Errorf("BL-04: %s must return typed ApplicationError or domain sentinel errors", path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}

func TestEnvironmentManagementArchitecture_NoProdMemoryAndNoHardcodedEndpoints(t *testing.T) {
	markers := []string{"https://", "http://", "/v1/", "/v2/", "/v3/", "/compute/v1/", "/repos/", "/api/v4/"}
	for _, path := range listFeatureGoFiles(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(raw), "NewMemory") {
			t.Errorf("P0: production file %s references NewMemory", path)
		}
		fset, file := parseASTFile(t, path, 0)
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			for _, m := range markers {
				if strings.Contains(lit.Value, m) {
					t.Errorf("G-09/S-03: hardcoded endpoint literal %s in %s:%d", lit.Value, path, fset.Position(lit.Pos()).Line)
				}
			}
			return true
		})
	}
}
