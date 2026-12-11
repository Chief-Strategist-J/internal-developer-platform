/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL ARCHITECTURE TESTS (G-02, G-11, F-04, CMT-0, LEN-30, PARAM-5, SQL-0, OB-50)

 1. Role:
    - Enforces feature isolation, purity of domain/service, SQL placement, lint limits and context.yml consistency.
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
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	patFeaturePrefix = "internal-developer-platform/src/features/"
	patOwnPrefix     = patFeaturePrefix + "platform-audit-trail"
	patMaxFuncLines  = 30
	patMaxParams     = 5
)

var patSQLLiteral = regexp.MustCompile(`(?i)\b(select\s.+\sfrom|insert\s+into|update\s+\S+\s+set|delete\s+from)\b`)

func patProductionFiles(t *testing.T) []string {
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

func patParse(t *testing.T, path string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestG02_NoOtherFeatureImportsAndRootOnlyForApp(t *testing.T) {
	for _, path := range patProductionFiles(t) {
		_, file := patParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if strings.HasPrefix(imp, patFeaturePrefix) && !strings.HasPrefix(imp, patOwnPrefix) {
				t.Errorf("G-02: %s imports other feature %s", path, imp)
			}
		}
	}
}

func patForbiddenImport(path, imp string) bool {
	pure := strings.Contains(path, "/domain/") || strings.Contains(path, "/service/")
	return pure && (imp == "os" || imp == "time" || strings.HasSuffix(imp, "/infra/config"))
}

func TestG11_DomainAndServiceArePureAndGoroutineFree(t *testing.T) {
	for _, path := range patProductionFiles(t) {
		_, file := patParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if patForbiddenImport(path, imp) {
				t.Errorf("G-11: %s imports %s", path, imp)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if _, isGo := n.(*ast.GoStmt); isGo {
				t.Errorf("OB-50: %s contains a raw go statement", path)
			}
			return true
		})
	}
}

func patFuncLines(fset *token.FileSet, fn *ast.FuncDecl, src []string) int {
	count := 0
	for line := fset.Position(fn.Pos()).Line; line <= fset.Position(fn.End()).Line; line++ {
		if strings.TrimSpace(src[line-1]) != "" {
			count++
		}
	}
	return count
}

func patParamCount(fn *ast.FuncDecl) int {
	n := 0
	for _, f := range fn.Type.Params.List {
		n += max(len(f.Names), 1)
	}
	return n
}

func patCommentInBody(file *ast.File, fn *ast.FuncDecl) bool {
	for _, group := range file.Comments {
		if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace {
			return true
		}
	}
	return false
}

func TestLint_Len30Param5Cmt0(t *testing.T) {
	for _, path := range patProductionFiles(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		fset, file := patParse(t, path)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if patFuncLines(fset, fn, lines) > patMaxFuncLines || patParamCount(fn) > patMaxParams || patCommentInBody(file, fn) {
				t.Errorf("lint: %s %s violates LEN-30/PARAM-5/CMT-0", path, fn.Name.Name)
			}
		}
	}
}

func TestSQL0_SQLOnlyInQueriesPackage(t *testing.T) {
	for _, path := range patProductionFiles(t) {
		if strings.Contains(path, "/queries/") {
			continue
		}
		_, file := patParse(t, path)
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && patSQLLiteral.MatchString(lit.Value) {
				t.Errorf("SQL-0: %s contains inline SQL", path)
			}
			return true
		})
	}
}

func TestF04_ContextYMLDeclaresEntitiesAndInvariants(t *testing.T) {
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"feature: platform-audit-trail", "- entity: audit_events", "- entity: audit_outbox", "enforced_by: audit_events_no_update", "schema: platform_audit_trail"} {
		if !strings.Contains(text, want) {
			t.Errorf("context.yml missing %q", want)
		}
	}
	if strings.Contains(text, "history: current-only") {
		t.Error("DC-18: critical ledger entities must not be current-only")
	}
}
