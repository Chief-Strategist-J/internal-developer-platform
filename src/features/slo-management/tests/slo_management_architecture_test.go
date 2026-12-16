/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT ARCHITECTURE COMPLIANCE TESTS

 1. Role:
    - Enforces v3.0 / v4.0 static architecture invariants across src/features/slo-management/:
      * G-02: zero cross-feature imports.
      * G-07: zero os.Getenv / os.LookupEnv in production files.
      * G-11 / V.2: zero goroutines, tickers, or time.Now in domain/, service/, contracts/.
      * DM-01: zero net/http, database/sql, os, or infra imports in domain/ and contracts/*.types.go.
      * CMT-0 / LEN-30 / PARAM-5: zero inline comments below package, <= 30 lines, <= 5 params across all Go files.
 2. Invariants:
    - Walks src/features/slo-management/ via go/parser and go/ast; zero inline comments below package.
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

const (
	featureImportPrefix = "internal-developer-platform/src/features/"
	ownFeaturePrefix    = featureImportPrefix + "slo-management"
	maxASTFuncLines     = 30
	maxASTFuncParams    = 5
)

func walkSLOFeatureGoFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(path, ".go") {
			out = append(out, path)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk feature: %v", err)
	}
	return out
}

func parseSLOGoAST(t *testing.T, path string, mode parser.Mode) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, mode)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestArchitecture_NoCrossFeatureImportsAndDomainPurity(t *testing.T) {
	for _, path := range walkSLOFeatureGoFiles(t) {
		slashed := filepath.ToSlash(path)
		_, file := parseSLOGoAST(t, path, parser.ImportsOnly)
		isDomain := strings.Contains(slashed, "/internal/domain/")
		isTypes := strings.HasSuffix(slashed, "/internal/contracts/slo-management.types.go")
		for _, spec := range file.Imports {
			imp := strings.Trim(spec.Path.Value, `"`)
			if strings.HasPrefix(imp, featureImportPrefix) && !strings.HasPrefix(imp, ownFeaturePrefix) {
				t.Errorf("G-02: %s imports forbidden feature %s", path, imp)
			}
			if (isDomain || isTypes) && isForbiddenDomainImport(imp) {
				t.Errorf("DM-01: pure %s imports forbidden infra package %s", path, imp)
			}
		}
	}
}

func isForbiddenDomainImport(imp string) bool {
	return imp == "net/http" || imp == "database/sql" || imp == "os" ||
		strings.Contains(imp, "opentelemetry") || strings.Contains(imp, "src/infra/")
}

func TestArchitecture_NoEnvOrClockOrConcurrencyInCore(t *testing.T) {
	for _, path := range walkSLOFeatureGoFiles(t) {
		slashed := filepath.ToSlash(path)
		core := strings.Contains(slashed, "/service/") || strings.Contains(slashed, "/domain/") || strings.Contains(slashed, "/contracts/")
		_, file := parseSLOGoAST(t, path, 0)
		ast.Inspect(file, func(n ast.Node) bool {
			if _, ok := n.(*ast.GoStmt); ok && core {
				t.Errorf("G-11: go statement in %s", path)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				checkASTSelector(t, path, sel, core)
			}
			return true
		})
	}
}

func checkASTSelector(t *testing.T, path string, sel *ast.SelectorExpr, core bool) {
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

func TestArchitecture_NoInlineCommentsAndFunctionLimits(t *testing.T) {
	for _, path := range walkSLOFeatureGoFiles(t) {
		fset, file := parseSLOGoAST(t, path, parser.ParseComments)
		for _, grp := range file.Comments {
			if fset.Position(grp.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("CMT-0: comment below package in %s line %d", path, fset.Position(grp.Pos()).Line)
			}
		}
		checkFunctionBounds(t, path, fset, file)
	}
}

func checkFunctionBounds(t *testing.T, path string, fset *token.FileSet, file *ast.File) {
	t.Helper()
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		lines := countNonBlankFuncLines(fset, path, fn)
		if lines > maxASTFuncLines {
			t.Errorf("LEN-30: %s in %s has %d lines", fn.Name.Name, path, lines)
		}
		if countASTParams(fn.Type.Params) > maxASTFuncParams {
			t.Errorf("PARAM-5: %s in %s exceeds %d params", fn.Name.Name, path, maxASTFuncParams)
		}
	}
}

func countNonBlankFuncLines(fset *token.FileSet, path string, fn *ast.FuncDecl) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
	}
	lines := strings.Split(string(raw), "\n")
	start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
	nonBlank := 0
	for i := start; i <= end && i <= len(lines); i++ {
		if strings.TrimSpace(lines[i-1]) != "" {
			nonBlank++
		}
	}
	return nonBlank
}

func countASTParams(fl *ast.FieldList) int {
	if fl == nil {
		return 0
	}
	total := 0
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			total++
		} else {
			total += len(f.Names)
		}
	}
	return total
}
