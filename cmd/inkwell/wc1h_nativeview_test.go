//go:build linux && !server && !gtk3 && wc1native && wc1hspec

// WC1h's freeze guard: the implementation removes wc1hspec from the constraint above (criterion guards), and the
// walk's one -run pattern then runs this test in CI's desktop-walk on every push (criterion walk-reads).

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nativeView is what a native-view event carries: the attempt the GTK view rendered and what it shows for it.
type nativeView struct {
	Attempt uint32 `json:"attempt"`
	Kind    string `json:"kind"` // "none", "progress" or "notice"
}

// TestWC1NativeViewEvidence proves the native view's evidence (plan WC1h § 5, step 1): each render the GTK main loop
// applies records native-view {attempt, kind}, from inside the render itself, so that a transcript tells a notice the
// main loop presented from one it never ran (H3). A crashed renderer is the walk's one fault with no timed step: the
// close fails at once and its notice is shown natively.
func TestWC1NativeViewEvidence(t *testing.T) {
	keys := newWMKeys(t)
	root := nativeFixture(t)
	makeNativeProject(t, root, nativeProjection)
	p := nativeProcessStart(t, root, "crash", "", "", proofFile(t))
	p.ready(t)
	p.seed(t, nativeProjection)
	if err := os.WriteFile(filepath.Join(root, "fault-armed"), []byte("crash"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.inputCut(t, keys)
	p.send(t, "terminate-renderer")
	p.until(t, "renderer-crashed")
	keys.close(t, p, false)
	p.closeFailed(t, 0)
	p.awaitNative(t, 4|8) // the notice is mapped

	b, err := os.ReadFile(filepath.Join(p.root, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var failed uint32
	var views []nativeView
	for line := range strings.Lines(string(b)) {
		var e walkEvent
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		switch e.Event {
		case "close-failed":
			failed = eventValue[struct {
				Attempt uint32 `json:"attempt"`
			}](t, e.Value).Attempt
		case "native-view":
			v := eventValue[nativeView](t, e.Value)
			if failed != 0 && v.Attempt == failed && v.Kind == "notice" {
				return
			}
			views = append(views, v)
		}
	}
	if failed == 0 {
		t.Fatal("the transcript holds no close-failed with an attempt")
	}
	t.Fatalf("no native-view {attempt %d, notice} after its close-failed; native-view events: %+v", failed, views)
}
