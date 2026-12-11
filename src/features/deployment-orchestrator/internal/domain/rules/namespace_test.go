package rules

import "testing"

func TestIsProtectedNamespace(t *testing.T) {
	for ns, protected := range map[string]bool{"kube-system": true, "argocd": true, "staging": false, "team-a": false} {
		if isProtectedNamespace(ns) != protected {
			t.Errorf("%s: want protected=%v", ns, protected)
		}
	}
}
