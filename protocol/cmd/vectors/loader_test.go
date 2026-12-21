// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// failRecorder stands for the *testing.T of a loader call: Fatal and Fatalf record the message and end the calling
// goroutine, as a real one does, so a failure of the loader can be observed instead of failing this test. It embeds a
// nil testing.TB: the loader may call Helper, Fatal and Fatalf only; any other method would panic the test binary.
type failRecorder struct {
	testing.TB
	failed bool
	msg    string
}

func (r *failRecorder) Helper() {}

func (r *failRecorder) Fatal(args ...any) {
	r.failed, r.msg = true, fmt.Sprint(args...)
	runtime.Goexit()
}

func (r *failRecorder) Fatalf(format string, args ...any) {
	r.failed, r.msg = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// TestLoadVectorsFailures (block CV1): a vectors file that is missing, malformed, of the wrong shape or without any
// vector fails the loader, and the message names the file; a good file returns its vectors.
func TestLoadVectorsFailures(t *testing.T) {
	fsys := fstest.MapFS{
		"malformed.json": {Data: []byte(`{"vectors": [`)},
		"shape.json":     {Data: []byte(`{"vectors": "x"}`)},
		"empty.json":     {Data: []byte(`{"vectors": []}`)},
		"nokey.json":     {Data: []byte(`{}`)},
		"good.json":      {Data: []byte(`{"vectors": [{"id": "a"}, {"id": "b"}]}`)},
	}
	for _, name := range []string{"missing.json", "malformed.json", "shape.json", "empty.json", "nokey.json"} {
		t.Run(name, func(t *testing.T) {
			r := &failRecorder{}
			var wg sync.WaitGroup
			wg.Go(func() { readVectors[map[string]json.RawMessage](r, fsys, name) })
			wg.Wait()
			if !r.failed {
				t.Fatalf("%s: the loader did not fail", name)
			}
			if !strings.Contains(r.msg, name) {
				t.Fatalf("message %q does not name %s", r.msg, name)
			}
		})
	}
	t.Run("good.json", func(t *testing.T) {
		if got := readVectors[map[string]json.RawMessage](t, fsys, "good.json"); len(got) != 2 {
			t.Fatalf("%d vectors, want 2", len(got))
		}
	})
}

// TestVectorsReadOnlyThroughLoader (block CV1) keeps the rule after the merge, in every `go test ./...` of the module and
// of CI: the vectors corpus is read only by loadVectors, and each runner uses it (testdata/loadercheck, on the syntax
// tree). A new test that reads a vectors file by hand fails here.
func TestVectorsReadOnlyThroughLoader(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "run", "./testdata/loadercheck", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("loadercheck: %v\n%s", err, out)
	}
}
