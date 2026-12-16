/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STRATEGIES FEATURE ISOLATION TEST (H-13a)

1. Purpose: no non-test file of this feature imports another feature; links go through src/app/bridges only.
2. Invariants: zero inline comments below this header.
*/

package tests

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	featureImportRoot = "internal-developer-platform/src/features/"
	ownFeatureImport  = featureImportRoot + "deployment-strategies"
)

func TestArchitecture_FeatureDoesNotImportOtherFeatures(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		for _, imp := range file.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, featureImportRoot) && !strings.HasPrefix(p, ownFeatureImport) {
				t.Errorf("%s imports another feature: %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
