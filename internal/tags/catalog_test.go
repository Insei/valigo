package tags_test

import (
	"slices"
	"testing"

	"github.com/insei/valigo/internal/tags"
)

func TestSupportedRules(t *testing.T) {
	rules := tags.SupportedRules()
	if len(rules) == 0 {
		t.Fatal("the catalog is empty")
	}
	if !slices.IsSorted(rules) {
		t.Fatalf("the catalog isn't sorted: %v", rules)
	}
	for _, name := range []string{"required", "email", "dive", "keys", "endkeys"} {
		if !slices.Contains(rules, name) {
			t.Errorf("%q is missing", name)
		}
	}
	rules[0] = "changed"
	if tags.SupportedRules()[0] == "changed" {
		t.Fatal("the caller can change the catalog")
	}
}
