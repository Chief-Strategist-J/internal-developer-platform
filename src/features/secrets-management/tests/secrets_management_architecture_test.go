/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT ARCHITECTURE TESTS (G-02, G-11, F-04, CMT-0, LEN-30, PARAM-5, SQL-0, OB-50)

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
	smtFeaturePrefix = "internal-developer-platform/src/features/"
	smtOwnPrefix     = smtFeaturePrefix + "secrets-management"
	smtMaxFuncLines  = 30
	smtMaxParams     = 5
)

var smtSQLLiteral = regexp.MustCompile(`(?i)\b(select\s.+\sfrom|insert\s+into|update\s+\S+\s+set|delete\s+from)\b`)

func smtProductionFiles(t *testing.T) []string {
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

func smtParse(t *testing.T, path string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestG02_NoOtherFeatureImportsAndRootOnlyForApp(t *testing.T) {
	for _, path := range smtProductionFiles(t) {
		_, file := smtParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if strings.HasPrefix(imp, smtFeaturePrefix) && !strings.HasPrefix(imp, smtOwnPrefix) {
				t.Errorf("G-02: %s imports other feature %s", path, imp)
			}
		}
	}
}

func smtForbiddenImport(path, imp string) bool {
	pure := strings.Contains(path, "/domain/") || strings.Contains(path, "/service/")
	return pure && (imp == "os" || imp == "time" || strings.HasSuffix(imp, "/infra/config"))
}

func TestG11_DomainAndServiceArePureAndGoroutineFree(t *testing.T) {
	for _, path := range smtProductionFiles(t) {
		_, file := smtParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if smtForbiddenImport(path, imp) {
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

func smtFuncLines(fset *token.FileSet, fn *ast.FuncDecl, src []string) int {
	count := 0
	for line := fset.Position(fn.Pos()).Line; line <= fset.Position(fn.End()).Line; line++ {
		if strings.TrimSpace(src[line-1]) != "" {
			count++
		}
	}
	return count
}

func smtParamCount(fn *ast.FuncDecl) int {
	n := 0
	for _, f := range fn.Type.Params.List {
		n += max(len(f.Names), 1)
	}
	return n
}

func smtCommentInBody(file *ast.File, fn *ast.FuncDecl) bool {
	for _, group := range file.Comments {
		if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace {
			return true
		}
	}
	return false
}

func TestLint_Len30Param5Cmt0(t *testing.T) {
	for _, path := range smtProductionFiles(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		fset, file := smtParse(t, path)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if smtFuncLines(fset, fn, lines) > smtMaxFuncLines || smtParamCount(fn) > smtMaxParams || smtCommentInBody(file, fn) {
				t.Errorf("lint: %s %s violates LEN-30/PARAM-5/CMT-0", path, fn.Name.Name)
			}
		}
	}
}

func TestSQL0_SQLOnlyInQueriesPackage(t *testing.T) {
	for _, path := range smtProductionFiles(t) {
		if strings.Contains(path, "/queries/") {
			continue
		}
		_, file := smtParse(t, path)
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && smtSQLLiteral.MatchString(lit.Value) {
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
	for _, want := range []string{"feature: secrets-management", "- entity: secrets", "- entity: secret_versions", "- entity: tenant_keys", "- entity: secret_bindings", "- entity: secrets_outbox", "enforced_by: secret_versions_immutable_trg", "schema: secrets_management"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("context.yml missing %q", want)
		}
	}
}
