package app

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// AP-3: only a text cancels. A cancelled compilation that ends while the next one runs does not say that none runs:
// a picture that lands then still lets it finish.
func TestPreviewImageSparesTheCompilationAfterASlowCancel(t *testing.T) {
	synctest.Test(t, imageAfterSlowCancel)
}

// Its compilations last a second, and take 400 ms more to end once cancelled.
func imageAfterSlowCancel(t *testing.T) {
	var mu sync.Mutex
	started, cancelled := 0, []int(nil) // cancelled by rank of start
	compile := func(ctx context.Context) error {
		mu.Lock()
		started++
		rank := started
		mu.Unlock()
		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			mu.Lock()
			cancelled = append(cancelled, rank)
			mu.Unlock()
			time.Sleep(400 * time.Millisecond)
		}
		return ctx.Err()
	}
	pv := NewPreview(PreviewOptions{
		Engine: ses1Clocked{compile: compile}, Root: t.TempDir(),
		Text: func(rel string) bool { return rel == "main.typ" },
	})
	defer pv.Close()
	pv.Changed("main.typ")
	time.Sleep(300 * time.Millisecond) // the first compilation runs
	pv.Changed("main.typ")
	time.Sleep(600 * time.Millisecond) // cancelled, it ended while the second runs
	pv.Changed("pic.png")
	time.Sleep(5 * time.Second)
	mu.Lock()
	defer mu.Unlock()
	if started != 3 || !slices.Equal(cancelled, []int{1}) {
		t.Errorf("compilations started = %d, cancelled = %v, want 3 and [1]", started, cancelled)
	}
}
