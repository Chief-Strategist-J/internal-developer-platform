/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY ARCHITECTURE TESTS (G-02, G-11, CMT-0, LEN-30, PARAM-5)

 1. Role:
    - Enforces feature isolation, purity of domain/service and the lint limits.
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
)

const (
	cobFeaturePrefix = "internal-developer-platform/src/features/"
	cobOwnPrefix     = cobFeaturePrefix + "centralized-observability"
	cobMaxFuncLines  = 30
	cobMaxParams     = 5
)

func cobProductionFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		slashed := filepath.ToSlash(path)
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(slashed, ".go") && !strings.HasSuffix(slashed, "_test.go") {
			out = append(out, slashed)
		}
		return walkErr
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("walk: %v", err)
	}
	return out
}

func cobForbidden(path, imp string) bool {
	if strings.HasPrefix(imp, cobFeaturePrefix) && !strings.HasPrefix(imp, cobOwnPrefix) {
		return true
	}
	pure := strings.Contains(path, "/domain/") || strings.Contains(path, "/service/")
	return pure && (imp == "os" || imp == "net/http" || strings.HasSuffix(imp, "/infra/config"))
}

func cobTooBig(fset *token.FileSet, file *ast.File, fn *ast.FuncDecl) bool {
	params := 0
	for _, f := range fn.Type.Params.List {
		params += max(len(f.Names), 1)
	}
	for _, group := range file.Comments {
		if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace {
			return true
		}
	}
	lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
	return lines > cobMaxFuncLines || params > cobMaxParams
}

func TestArchitecture_IsolationAndLintLimits(t *testing.T) {
	for _, path := range cobProductionFiles(t) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, spec := range file.Imports {
			if imp, _ := strconv.Unquote(spec.Path.Value); cobForbidden(path, imp) {
				t.Errorf("G-02/G-11: %s imports %s", path, imp)
			}
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && cobTooBig(fset, file, fn) {
				t.Errorf("lint: %s %s violates LEN-30/PARAM-5/CMT-0", path, fn.Name.Name)
			}
		}
	}
}
