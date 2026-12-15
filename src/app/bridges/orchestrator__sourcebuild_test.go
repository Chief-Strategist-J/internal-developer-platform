/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR SOURCE BUILD BRIDGE TESTS (SV-12, SV-76)

 1. Role:
    - Verifies the untrusted idp-image.json descriptor parser: closed schema, single document, size bound.
 2. Invariants:
    - Written but not run in the authoring session; zero inline comments below this header.
*/
package bridges

import (
	"strings"
	"testing"
)

func TestParseCIImageDocumentSV_12(t *testing.T) {
	ok := `{"repository":"registry.example/app","digest":"sha256:` + strings.Repeat("a", 64) + `"}`
	img, err := ParseCIImageDocument(ok)
	if err != nil || img.Repository != "registry.example/app" {
		t.Fatalf("img = %+v err = %v", img, err)
	}
	bad := []string{`{"repository":"r","digest":"d","extra":1}`, `{"repository":"r"} {"x":1}`, `not json`, strings.Repeat("x", maxImageDocBytes+1)}
	for _, doc := range bad {
		if _, err := ParseCIImageDocument(doc); err == nil {
			t.Fatalf("accepted %q", doc)
		}
	}
}
