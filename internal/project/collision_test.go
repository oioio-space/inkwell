package project

import (
	"encoding/json"
	"os"
	"testing"
)

// ED1 (review item 3): the pairs of testdata/collision.json fix where CollisionKey folds two names
// together; the webview's fold is checked against the same file.
func TestCollisionKeyPairs(t *testing.T) {
	raw, err := os.ReadFile("testdata/collision.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Pairs [][3]any `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for _, p := range v.Pairs {
		a, b, same := p[0].(string), p[1].(string), p[2].(bool)
		if got := CollisionKey(a) == CollisionKey(b); got != same {
			t.Errorf("CollisionKey(%q) == CollisionKey(%q) is %v, want %v", a, b, got, same)
		}
	}
}
