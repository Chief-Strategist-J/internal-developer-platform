/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing ARCHITECTURE TESTS

  - G-02 isolation, LEN-30, PARAM-5, CMT-0 and context.yml consistency.
*/
package tests

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"internal-developer-platform/src/shared/archtest"
)

const (
	featurePrefix = "internal-developer-platform/src/features/"
	maxFuncLines  = 30
	maxParams     = 5
)

func TestG02_NoOtherFeatureImports(t *testing.T) {
	archtest.NoCrossFeatureImports(t, "..", featurePrefix, featurePrefix+"routing")
}

func TestLint_Len30Param5Cmt0(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		lintFile(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func lintFile(t *testing.T, path string) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
		if lines > maxFuncLines || fn.Type.Params.NumFields() > maxParams || hasBodyComment(file, fn) {
			t.Errorf("lint: %s %s violates LEN-30/PARAM-5/CMT-0", path, fn.Name.Name)
		}
	}
}

func hasBodyComment(file *ast.File, fn *ast.FuncDecl) bool {
	for _, group := range file.Comments {
		if group.Pos() > fn.Body.Lbrace && group.End() < fn.Body.Rbrace {
			return true
		}
	}
	return false
}

func TestF04_ContextDeclaresFeature(t *testing.T) {
	raw, err := os.ReadFile("../context.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "feature: routing\n") {
		t.Error("context.yml does not declare the feature")
	}
}
