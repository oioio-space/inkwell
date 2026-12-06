package p2p_test

import (
	"bytes"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
)

// bubbleGoroutines returns how many goroutines the calling synctest bubble holds once every other one is durably
// blocked. It counts the headers of the stacks of all goroutines, taken with the world stopped, that name the
// caller's bubble (`goroutine N [status, synctest bubble B]:`), the way goleak reads them. runtime.NumGoroutine is
// no count to compare: it subtracts free lists that change under it, and while the GC frees the stacks of dead
// goroutines it leaves them out of every list, so it over-reports by up to their number; it also counts the
// goroutines of other tests.
func bubbleGoroutines(t *testing.T) int {
	t.Helper()
	synctest.Wait()
	buf := make([]byte, 256<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	// The caller's own stack comes first.
	head, _, _ := bytes.Cut(buf, []byte("\n"))
	_, id, ok := bytes.Cut(head, []byte(", synctest bubble "))
	if !ok {
		t.Fatalf("bubbleGoroutines called outside a synctest bubble: %q", head)
	}
	id, _, _ = bytes.Cut(id, []byte("]"))
	tag := []byte(", synctest bubble " + string(id) + "]")
	count := 0
	for line := range bytes.Lines(buf) {
		if bytes.HasPrefix(line, []byte("goroutine ")) && bytes.Contains(line, tag) {
			count++
		}
	}
	return count
}

// TestBubbleGoroutines: the count of the lifecycle tests is exact and scoped to the caller's bubble. It sees each
// goroutine the bubble starts and each one that ends, and none of those outside the bubble, however many.
func TestBubbleGoroutines(t *testing.T) {
	outside := make(chan struct{})
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() { <-outside })
	}
	defer wg.Wait()
	defer close(outside)
	synctest.Test(t, func(t *testing.T) {
		// synctest.Test's caller, the bubble's root it starts, and the goroutine running this function.
		const empty = 3
		if got := bubbleGoroutines(t); got != empty {
			t.Fatalf("an empty bubble holds %d goroutines, want %d: the 40 outside it are counted", got, empty)
		}
		release := make(chan struct{})
		for range 3 {
			go func() { <-release }()
		}
		if got := bubbleGoroutines(t); got != empty+3 {
			t.Errorf("after starting 3 goroutines: %d, want %d", got, empty+3)
		}
		close(release)
		if got := bubbleGoroutines(t); got != empty {
			t.Errorf("after the 3 ended: %d, want %d", got, empty)
		}
	})
}
