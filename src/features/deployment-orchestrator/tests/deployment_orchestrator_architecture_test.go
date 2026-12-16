/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR ARCHITECTURE TESTS (H-13, H-22, H-78)

 1. Role:
    - Enforces cross-feature isolation (H-13a), step handler isolation (H-13d, O-99),
    Temporal SDK placement restriction (only internal/orchestration/ may import go.temporal.io/sdk),
    zero testsuite imports in non-test files (G-00), G-11 purity (zero time.Now in domain/,
    zero go statements in domain/ and service/), CFG-01, and CMT-0/LEN-30/PARAM-5.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package tests

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"internal-developer-platform/src/shared/archtest"
)

const (
	featureImportPrefix = "internal-developer-platform/src/features/"
	ownFeaturePrefix    = featureImportPrefix + "deployment-orchestrator"
)

func walkOrchestratorGoFiles(t *testing.T) []string {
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

func TestArchitecture_H13a_NoCrossFeatureImports(t *testing.T) {
	archtest.NoCrossFeatureImports(t, "..", featureImportPrefix, ownFeaturePrefix)
}

func TestArchitecture_IsolationAndTemporalSDKBoundary(t *testing.T) {
	fset := token.NewFileSet()
	for _, path := range walkOrchestratorGoFiles(t) {
		slashed := filepath.ToSlash(path)
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		checkFileImports(t, path, slashed, file)
	}
}

func checkFileImports(t *testing.T, path, slashed string, file *ast.File) {
	t.Helper()
	isTest := strings.HasSuffix(slashed, "_test.go")
	allowTemporal := strings.Contains(slashed, "/internal/orchestration/") || isTest
	isStepHandler := strings.Contains(slashed, "/internal/api/steps/")
	for _, spec := range file.Imports {
		imp, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr != nil {
			t.Fatalf("%s: bad import literal %s: %v", path, spec.Path.Value, unquoteErr)
		}
		if !allowTemporal && strings.HasPrefix(imp, "go.temporal.io/sdk") {
			t.Errorf("H-22: %s outside internal/orchestration/ imports Temporal SDK %s", path, imp)
		}
		if !isTest && imp == "go.temporal.io/sdk/testsuite" {
			t.Errorf("G-00: production file %s imports forbidden testsuite package", path)
		}
		if isStepHandler && (strings.Contains(imp, "infra/orchestration") || strings.Contains(imp, "internal/orchestration") || strings.HasPrefix(imp, "go.temporal.io/sdk")) {
			t.Errorf("H-13d: step handler %s imports forbidden orchestration package %s", path, imp)
		}
	}
}

func TestArchitecture_PurityNoEnvClockOrGoroutines(t *testing.T) {
	fset := token.NewFileSet()
	for _, path := range walkOrchestratorGoFiles(t) {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		inspectPurityAST(t, path, file)
	}
}

func inspectPurityAST(t *testing.T, path string, file *ast.File) {
	t.Helper()
	slashed := filepath.ToSlash(path)
	isDomain := strings.Contains(slashed, "/internal/domain/")
	isService := strings.Contains(slashed, "/internal/service/")
	imports := importBindings(file)
	ast.Inspect(file, func(n ast.Node) bool {
		if _, ok := n.(*ast.GoStmt); ok && (isDomain || isService) {
			t.Errorf("G-11: forbidden go statement in %s", path)
		}
		if sel, ok := n.(*ast.SelectorExpr); ok {
			checkForbiddenSelector(t, path, sel, imports)
		}
		return true
	})
}

func importBindings(file *ast.File) map[string]string {
	out := map[string]string{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := filepath.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		out[name] = importPath
	}
	return out
}

func checkForbiddenSelector(t *testing.T, path string, sel *ast.SelectorExpr, imports map[string]string) {
	t.Helper()
	slashed := filepath.ToSlash(path)
	isDomain := strings.Contains(slashed, "/internal/domain/")
	isTest := strings.HasSuffix(slashed, "_test.go")
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}
	pkgPath := imports[pkg.Name]
	if !isTest && pkgPath == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
		t.Errorf("CFG-01: direct env access in %s", path)
	}
	if isDomain && pkgPath == "time" && (sel.Sel.Name == "Now" || sel.Sel.Name == "NewTicker" || sel.Sel.Name == "AfterFunc") {
		t.Errorf("G-11/O-51: non-deterministic time.%s in domain %s", sel.Sel.Name, path)
	}
}

func TestArchitecture_NoInlineCommentsAndBounds(t *testing.T) {
	fset := token.NewFileSet()
	for _, path := range walkOrchestratorGoFiles(t) {
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, grp := range file.Comments {
			if fset.Position(grp.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("CMT-0: comment below package in %s line %d", path, fset.Position(grp.Pos()).Line)
			}
		}
		checkDeclBounds(t, fset, path, file)
	}
}

func checkDeclBounds(t *testing.T, fset *token.FileSet, path string, file *ast.File) {
	t.Helper()
	raw, _ := os.ReadFile(path)
	lines := strings.Split(string(raw), "\n")
	isTest := strings.HasSuffix(path, "_test.go")
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if !isTest && countFuncNonBlank(fset, lines, fn) > 30 {
			t.Errorf("LEN-30: %s in %s exceeds 30 lines", fn.Name.Name, path)
		}
		if countParams(fn.Type.Params) > 5 {
			t.Errorf("PARAM-5: %s in %s exceeds 5 parameters", fn.Name.Name, path)
		}
	}
}

func countFuncNonBlank(fset *token.FileSet, lines []string, fn *ast.FuncDecl) int {
	start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
	cnt := 0
	for i := start; i <= end && i <= len(lines); i++ {
		if strings.TrimSpace(lines[i-1]) != "" {
			cnt++
		}
	}
	return cnt
}

func countParams(fl *ast.FieldList) int {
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
