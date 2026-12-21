/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING ARCHITECTURE TESTS (G-02, G-11, F-04, CMT-0, LEN-30, PARAM-5, SQL-0, S-01)

 1. Role:
    - Enforces cross-feature isolation via shared archtest.NoCrossFeatureImports,
    pure domain/service boundaries, SQL placement in queries/, CMT-0/LEN-30/PARAM-5,
    and context.yml entity/invariant parity.
 2. Invariants:
    - Zero inline comments below this header.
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
	sspFeaturePrefix = "internal-developer-platform/src/features/"
	sspOwnPrefix     = sspFeaturePrefix + "self-service-provisioning"
)

var sspSQLLiteral = regexp.MustCompile(`(?i)\b(select\s.+\sfrom|insert\s+into|update\s+\S+\s+set|delete\s+from)\b`)

func sspGoFiles(t *testing.T, includeTests bool) []string {
	t.Helper()
	var out []string
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		slashed := filepath.ToSlash(path)
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(slashed, ".go") && (includeTests || !strings.HasSuffix(slashed, "_test.go")) {
			out = append(out, slashed)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk feature: %v", err)
	}
	return out
}

func TestSSPArchitecture_NoCrossFeatureImports(t *testing.T) {
	archtest.NoCrossFeatureImports(t, "..", sspFeaturePrefix, sspOwnPrefix)
}

func TestSSPArchitecture_PurityAndSQLPlacement(t *testing.T) {
	fset := token.NewFileSet()
	for _, path := range sspGoFiles(t, false) {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		inspectSSPPurity(t, path, file)
	}
}

func inspectSSPPurity(t *testing.T, path string, file *ast.File) {
	t.Helper()
	isDomain := strings.Contains(path, "/internal/domain/")
	isService := strings.Contains(path, "/internal/service/")
	isQuery := strings.Contains(path, "/queries/")
	imports := map[string]string{}
	for _, spec := range file.Imports {
		imp, _ := strconv.Unquote(spec.Path.Value)
		name := filepath.Base(imp)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = imp
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if _, isGo := n.(*ast.GoStmt); isGo && (isDomain || isService) {
			t.Errorf("G-11: forbidden go statement in %s", path)
		}
		if lit, isLit := n.(*ast.BasicLit); isLit && lit.Kind == token.STRING && !isQuery && sspSQLLiteral.MatchString(lit.Value) {
			t.Errorf("SQL-0: inline SQL outside queries/ in %s", path)
		}
		if sel, isSel := n.(*ast.SelectorExpr); isSel {
			checkSSPSelector(t, path, isDomain, sel, imports)
		}
		return true
	})
}

func checkSSPSelector(t *testing.T, path string, isDomain bool, sel *ast.SelectorExpr, imports map[string]string) {
	t.Helper()
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}
	imp := imports[pkg.Name]
	if imp == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
		t.Errorf("CFG-01: direct env access in %s", path)
	}
	if isDomain && imp == "time" && (sel.Sel.Name == "Now" || sel.Sel.Name == "NewTicker" || sel.Sel.Name == "AfterFunc") {
		t.Errorf("G-11/DM-01: non-deterministic time.%s in domain %s", sel.Sel.Name, path)
	}
}

func TestSSPArchitecture_NoInlineCommentsAndBounds(t *testing.T) {
	fset := token.NewFileSet()
	for _, path := range sspGoFiles(t, false) {
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, grp := range file.Comments {
			if fset.Position(grp.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("CMT-0: comment below package in %s line %d", path, fset.Position(grp.Pos()).Line)
			}
		}
		checkSSPDeclBounds(t, fset, path, file)
	}
}

func checkSSPDeclBounds(t *testing.T, fset *token.FileSet, path string, file *ast.File) {
	t.Helper()
	raw, _ := os.ReadFile(path)
	lines := strings.Split(string(raw), "\n")
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
		cnt := 0
		for i := start; i <= end && i <= len(lines); i++ {
			if strings.TrimSpace(lines[i-1]) != "" {
				cnt++
			}
		}
		if cnt > 30 {
			t.Errorf("LEN-30: %s in %s exceeds 30 lines (%d)", fn.Name.Name, path, cnt)
		}
		if fn.Type.Params != nil {
			params := 0
			for _, f := range fn.Type.Params.List {
				params += max(len(f.Names), 1)
			}
			if params > 5 {
				t.Errorf("PARAM-5: %s in %s exceeds 5 parameters (%d)", fn.Name.Name, path, params)
			}
		}
	}
}

func TestSSPArchitecture_ContextYMLParity(t *testing.T) {
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatal(err)
	}
	required := []string{
		"feature: self-service-provisioning",
		"status: active",
		"schema: self_service_provisioning",
		"- entity: provisioning_intents",
		"- entity: provisioning_reservations",
		"- entity: provisioning_approvals",
		"- entity: gcp_connections",
		"- entity: registered_clusters",
		"- entity: outbox",
		"- entity: retention_decisions",
		"- entity: dns_cooldowns",
		"- entity: saga_locks",
	}
	for _, want := range required {
		if !strings.Contains(string(raw), want) {
			t.Errorf("S-01: context.yml missing %q", want)
		}
	}
}
