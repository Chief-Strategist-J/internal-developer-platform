/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED ARCHITECTURE TEST HELPERS

 1. Role:
    - One implementation of the G-02 rule that a feature never imports another feature, called by each feature architecture test instead of a copied walker.
 2. Invariants:
    - Test-only helper: parses non-test Go files under the given root and fails the calling test for every import of a different feature. Zero inline comments below this header.
*/
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const importQuoteChars = "\"`"

func goFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		slashed := filepath.ToSlash(path)
		if walkErr == nil && !entry.IsDir() && strings.HasSuffix(slashed, ".go") && !strings.HasSuffix(slashed, "_test.go") {
			out = append(out, slashed)
		}
		return walkErr
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

func NoCrossFeatureImports(t *testing.T, root, featurePrefix, ownPrefix string) {
	t.Helper()
	for _, path := range goFiles(t, root) {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, spec := range file.Imports {
			imp := strings.Trim(spec.Path.Value, importQuoteChars)
			if strings.HasPrefix(imp, featurePrefix) && !strings.HasPrefix(imp, ownPrefix) {
				t.Errorf("G-02: %s imports other feature %s", path, imp)
			}
		}
	}
}
