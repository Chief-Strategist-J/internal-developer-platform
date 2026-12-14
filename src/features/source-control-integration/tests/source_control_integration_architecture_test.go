/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL ARCHITECTURE TESTS (G-02, G-11, F-04, CMT-0, LEN-30, PARAM-5, SQL-0, OB-50)

 1. Role:
    - Enforces hexagonal feature isolation, pure domain/service boundaries, SQL placement, function/comment limits, and context.yml invariants.
 2. Invariants:
    - Every function <= 30 non-blank lines, <= 5 parameters, zero mid-function comments below this header.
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
	sciFeaturePrefix = "internal-developer-platform/src/features/"
	sciOwnPrefix     = sciFeaturePrefix + "source-control-integration"
	sciMaxFuncLines  = 30
	sciMaxParams     = 5
)

var sciSQLLiteral = regexp.MustCompile(`(?i)\b(select\s.+\sfrom|insert\s+into|update\s+\S+\s+set|delete\s+from)\b`)

func sciWalkGoFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		slashed := filepath.ToSlash(path)
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(slashed, ".go") && !strings.HasSuffix(slashed, "_test.go") {
			out = append(out, slashed)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

func sciFeatureFiles(t *testing.T) []string {
	t.Helper()
	return sciWalkGoFiles(t, "..")
}

func sciProductionFiles(t *testing.T) []string {
	t.Helper()
	out := sciWalkGoFiles(t, "..")
	out = append(out, sciWalkGoFiles(t, "../../../infra/clients/github")...)
	out = append(out, sciWalkGoFiles(t, "../../../infra/clients/gitexec")...)
	out = append(out, sciWalkGoFiles(t, "../../../cmd/local-git-worker")...)
	out = append(out, "../../../app/bridges/source_control__secrets.bridge.go")
	return out
}

func sciParse(t *testing.T, path string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, file
}

func TestG02_NoCrossFeatureImports(t *testing.T) {
	for _, path := range sciFeatureFiles(t) {
		_, file := sciParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if strings.HasPrefix(imp, sciFeaturePrefix) && !strings.HasPrefix(imp, sciOwnPrefix) {
				t.Errorf("G-02: %s imports other feature %s", path, imp)
			}
		}
	}
}

func sciForbiddenPureImport(path, imp string) bool {
	pure := strings.Contains(path, "/domain/") || strings.Contains(path, "/service/")
	return pure && (imp == "os" || imp == "time" || strings.HasSuffix(imp, "/infra/config"))
}

func TestG11_DomainAndServicePureAndOB50(t *testing.T) {
	for _, path := range sciProductionFiles(t) {
		_, file := sciParse(t, path)
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if sciForbiddenPureImport(path, imp) {
				t.Errorf("G-11: %s imports %s", path, imp)
			}
			if imp == "os" && !strings.Contains(path, "/infra/clients/gitexec/") && !strings.Contains(path, "/cmd/local-git-worker/") {
				t.Errorf("CFG-01: %s imports os", path)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if _, isGo := n.(*ast.GoStmt); isGo {
				t.Errorf("OB-50: %s contains a raw go statement", path)
			}
			if sel, isSel := n.(*ast.SelectorExpr); isSel {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
					t.Errorf("CFG-01: %s calls os.%s", path, sel.Sel.Name)
				}
			}
			return true
		})
	}
}

func sciFuncLines(fset *token.FileSet, fn *ast.FuncDecl, src []string) int {
	count := 0
	for line := fset.Position(fn.Pos()).Line; line <= fset.Position(fn.End()).Line; line++ {
		if strings.TrimSpace(src[line-1]) != "" {
			count++
		}
	}
	return count
}

func sciParamCount(fn *ast.FuncDecl) int {
	n := 0
	for _, f := range fn.Type.Params.List {
		n += max(len(f.Names), 1)
	}
	return n
}

func sciCommentInBody(file *ast.File, fn *ast.FuncDecl) bool {
	for _, group := range file.Comments {
		if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace {
			return true
		}
	}
	return false
}

func TestLint_Len30Param5Cmt0(t *testing.T) {
	for _, path := range sciProductionFiles(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		fset, file := sciParse(t, path)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if sciFuncLines(fset, fn, lines) > sciMaxFuncLines || sciParamCount(fn) > sciMaxParams || sciCommentInBody(file, fn) {
				t.Errorf("lint: %s %s violates LEN-30/PARAM-5/CMT-0", path, fn.Name.Name)
			}
		}
	}
}

func TestSQL0_SQLOnlyInQueries(t *testing.T) {
	for _, path := range sciProductionFiles(t) {
		if strings.Contains(path, "/queries/") {
			continue
		}
		_, file := sciParse(t, path)
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && sciSQLLiteral.MatchString(lit.Value) {
				t.Errorf("SQL-0: %s contains inline SQL", path)
			}
			return true
		})
	}
}

func sciIsUntypedContainerOrDiscardedErr(file *ast.File, fn *ast.FuncDecl) string {
	var violation string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.InterfaceType:
			if node.Methods == nil || len(node.Methods.List) == 0 {
				violation = "interface{}"
			}
		case *ast.MapType:
			if ident, ok := node.Value.(*ast.Ident); ok && ident.Name == "any" {
				violation = "map[...]any"
			}
		case *ast.ArrayType:
			if ident, ok := node.Elt.(*ast.Ident); ok && ident.Name == "any" {
				violation = "[]any"
			}
		case *ast.AssignStmt:
			if len(node.Lhs) > 0 && len(node.Rhs) == 1 {
				if _, isCall := node.Rhs[0].(*ast.CallExpr); isCall {
					last := node.Lhs[len(node.Lhs)-1]
					if ident, ok := last.(*ast.Ident); ok && ident.Name == "_" {
						violation = "_ = discarded error assignment"
					}
				}
			}
		}
		return violation == ""
	})
	return violation
}

func TestNoUntypedAnyOrDiscardedErrors(t *testing.T) {
	for _, path := range sciProductionFiles(t) {
		_, file := sciParse(t, path)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if v := sciIsUntypedContainerOrDiscardedErr(file, fn); v != "" {
				t.Errorf("%s %s contains %s", path, fn.Name.Name, v)
			}
		}
	}
}

func TestF04_ContextYMLDeclaresEntitiesAndInvariants(t *testing.T) {
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatal(err)
	}
	required := []string{
		"feature: source-control-integration",
		"status: active",
		"schema: source_control_integration",
		"- entity: connections",
		"- entity: repositories",
		"- entity: ci_bindings",
		"- entity: ci_runs",
		"- entity: operation_ledger",
		"- entity: external_id_map",
		"- entity: webhook_inbox",
		"- entity: source_control_outbox",
		"max_diff_bytes:",
		"max_log_bytes:",
		"max_log_archive_bytes:",
		"max_log_archive_entries:",
		"max_log_uncompressed_bytes:",
		"workflow_dispatched",
		"workflow_run_cancelled",
		"enforced_by: connections_guard_update",
		"enforced_by: webhook_inbox_delivery_uk",
		"enforced_by: source_control_outbox_guard_update",
	}
	for _, want := range required {
		if !strings.Contains(string(raw), want) {
			t.Errorf("context.yml missing %q", want)
		}
	}
}
