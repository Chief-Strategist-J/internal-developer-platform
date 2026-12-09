/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES ARCHITECTURE COMPLIANCE TESTS

 1. Role:
    - Enforces v3.0 / v4.0 static architecture invariants across src/features/service-templates/:
      * G-02: zero cross-feature imports.
      * G-07: zero os.Getenv / os.LookupEnv.
      * G-11 / V.2: zero goroutines, tickers, or time.Now in domain/, service/, contracts/.
      * Domain purity: zero net/http, database/sql, otel/instrument in domain/ and contracts/*.types.go.
      * C-01 / LEN-30 / PARAM-5: zero inline comments after package, <= 30 lines, <= 5 params.
 2. Invariants:
    - Walks the feature directory via go/parser and go/ast; zero comments below package declaration.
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
	ownFeaturePrefix    = featureImportPrefix + "service-templates"
	maxASTFuncLines     = 30
	maxASTFuncParams    = 5
)

func walkFeatureGoFiles(t *testing.T) []string {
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

func parseGoAST(t *testing.T, path string, mode parser.Mode) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, mode)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestArchitecture_NoCrossFeatureImportsAndDomainPurity(t *testing.T) {
	for _, path := range walkFeatureGoFiles(t) {
		slashed := filepath.ToSlash(path)
		_, file := parseGoAST(t, path, parser.ImportsOnly)
		isDomain := strings.Contains(slashed, "/internal/domain/")
		isTypes := strings.HasSuffix(slashed, "/internal/contracts/service-templates.types.go")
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
	for _, path := range walkFeatureGoFiles(t) {
		slashed := filepath.ToSlash(path)
		core := strings.Contains(slashed, "/service/") || strings.Contains(slashed, "/domain/") || strings.Contains(slashed, "/contracts/")
		_, file := parseGoAST(t, path, 0)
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
	for _, path := range walkFeatureGoFiles(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset, file := parseGoAST(t, path, parser.ParseComments)
		for _, grp := range file.Comments {
			if fset.Position(grp.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("C-01: comment below package in %s line %d", path, fset.Position(grp.Pos()).Line)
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
		lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
		if lines > maxASTFuncLines {
			t.Errorf("LEN-30: %s in %s has %d lines", fn.Name.Name, path, lines)
		}
		if countASTParams(fn.Type.Params) > maxASTFuncParams {
			t.Errorf("PARAM-5: %s in %s exceeds %d params", fn.Name.Name, path, maxASTFuncParams)
		}
	}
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
