/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISASTER RECOVERY ARCHITECTURE TESTS (G-02, G-11, F-04, CMT-0, LEN-30, PARAM-5, SQL-0, OB-50)

 1. Role:
    - Enforces feature isolation, domain/service purity, SQL placement, lint limits, and context.yml consistency.
 2. Invariants:
    - Every function <= 30 non-blank lines, <= 5 params; zero inline comments below this header.
*/
package tests

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"internal-developer-platform/src/shared/archtest"
)

const (
	drFeaturePrefix = "internal-developer-platform/src/features/"
	drOwnPrefix     = drFeaturePrefix + "disaster-recovery"
	drMaxFuncLines  = 30
	drMaxParams     = 5
)

var drSQLLiteral = regexp.MustCompile(`(?i)\b(select\s.+\sfrom|insert\s+into|update\s+\S+\s+set|delete\s+from)\b`)

func drProductionFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		slashed := filepath.ToSlash(path)
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(slashed, ".go") && !strings.HasSuffix(slashed, "_test.go") {
			out = append(out, slashed)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return out
}

func drParse(t *testing.T, path string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestG02_NoOtherFeatureImports(t *testing.T) {
	archtest.NoCrossFeatureImports(t, "..", drFeaturePrefix, drOwnPrefix)
}

func drForbiddenImport(path, imp string) bool {
	pure := strings.Contains(path, "/domain/") || strings.Contains(path, "/service/")
	return pure && (imp == "os" || imp == "os/exec" || imp == "net/http" || imp == "database/sql" || strings.HasSuffix(imp, "/infra/config"))
}

func drCheckSelector(t *testing.T, path string, sel *ast.SelectorExpr, pure bool) {
	t.Helper()
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}
	if pkg.Name == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
		t.Errorf("G-07: env access in %s", path)
	}
	if pure && pkg.Name == "time" && (sel.Sel.Name == "Now" || sel.Sel.Name == "Since" || sel.Sel.Name == "Until" || sel.Sel.Name == "NewTicker" || sel.Sel.Name == "AfterFunc") {
		t.Errorf("G-11/V.2: time.%s in %s", sel.Sel.Name, path)
	}
}

func TestG11_DomainAndServiceArePureAndGoroutineFree(t *testing.T) {
	for _, path := range drProductionFiles(t) {
		pure := strings.Contains(path, "/domain/") || strings.Contains(path, "/service/")
		_, file := drParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if drForbiddenImport(path, imp) {
				t.Errorf("G-11: %s imports %s", path, imp)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if _, isGo := n.(*ast.GoStmt); isGo {
				t.Errorf("OB-50: %s contains a raw go statement", path)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				drCheckSelector(t, path, sel, pure)
			}
			return true
		})
	}
}

func drFuncLines(fset *token.FileSet, fn *ast.FuncDecl, src []string) int {
	count := 0
	for line := fset.Position(fn.Pos()).Line; line <= fset.Position(fn.End()).Line; line++ {
		if strings.TrimSpace(src[line-1]) != "" {
			count++
		}
	}
	return count
}

func drParamCount(fn *ast.FuncDecl) int {
	n := 0
	for _, f := range fn.Type.Params.List {
		n += max(len(f.Names), 1)
	}
	return n
}

func drCommentInBody(file *ast.File, fn *ast.FuncDecl) bool {
	for _, group := range file.Comments {
		if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace {
			return true
		}
	}
	return false
}

func TestLint_Len30Param5Cmt0(t *testing.T) {
	for _, path := range drProductionFiles(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		fset, file := drParse(t, path)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if drFuncLines(fset, fn, lines) > drMaxFuncLines || drParamCount(fn) > drMaxParams || drCommentInBody(file, fn) {
				t.Errorf("lint: %s %s violates LEN-30/PARAM-5/CMT-0", path, fn.Name.Name)
			}
		}
	}
}

func TestSQL0_SQLOnlyInQueriesPackage(t *testing.T) {
	for _, path := range drProductionFiles(t) {
		if strings.Contains(path, "/queries/") {
			continue
		}
		_, file := drParse(t, path)
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && drSQLLiteral.MatchString(lit.Value) {
				t.Errorf("SQL-0: %s contains inline SQL", path)
			}
			return true
		})
	}
}

func TestF04_RootFilesAndContextYML(t *testing.T) {
	entries, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && e.Name() != "index.go" && e.Name() != "disaster-recovery.module.go" {
			t.Errorf("F-04: unexpected root Go file %s", e.Name())
		}
	}
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"feature: disaster-recovery", "- entity: dr_plans", "- entity: dr_fencing_epochs", "- entity: dr_failover_operations", "- entity: dr_breakglass_grants", "schema: disaster_recovery"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("context.yml missing %q", want)
		}
	}
}
