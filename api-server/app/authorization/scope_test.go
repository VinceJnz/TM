package authorization

import (
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	seen := map[[3]string]bool{}
	initial, required := Defaults()
	grants := map[Grant]bool{}
	for _, p := range Policies() {
		if p.Resource == "" || (p.Scope != "own" && p.Scope != "any") {
			t.Fatal(p)
		}
		for _, method := range strings.Fields(p.Methods) {
			k := [3]string{strings.ToLower(p.Resource), method, p.Scope}
			if seen[k] {
				t.Fatal("duplicate policy", k)
			}
			seen[k] = true
		}
	}
	for _, g := range initial {
		if grants[g] || !SupportsScope(g.Resource, g.Method, g.Scope) {
			t.Fatal("invalid default", g)
		}
		grants[g] = true
	}
	for _, g := range required {
		if !grants[g] || g.Group != "sysadmin" || g.Scope != "any" {
			t.Fatal("invalid mandatory grant", g)
		}
	}
	for _, p := range Policies() {
		for _, method := range strings.Fields(p.Methods) {
			if !grants[Grant{"sysadmin", p.Resource, method, "own"}] && !grants[Grant{"sysadmin", p.Resource, method, "any"}] {
				t.Fatalf("no SysAdmin policy for %s %s", p.Resource, method)
			}
		}
	}
}
