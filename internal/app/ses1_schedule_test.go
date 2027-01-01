//go:build ses1rule

package app

// SES1 (a), rule AP-3 of the design spec §4.18: when the preview compiles again after a change that is not a text
// Inkwell writes. In a bubble: every delay below is exact, none is a bound on the machine.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/typst"
)

// ses1Run is one compilation: when it started and ended, and whether it was cancelled.
type ses1Run struct {
	from, to  time.Duration
	cancelled bool
}

// ses1Clocked is a compiler that runs compile.
type ses1Clocked struct {
	Compiler
	compile func(context.Context) error
}

func (c ses1Clocked) Compile(ctx context.Context, _ typst.Project, _ string, _ ...typst.Option) (*typst.Result, error) {
	return &typst.Result{}, c.compile(ctx)
}

// ses1Page is a webview that tells shown each result it gets.
type ses1Page struct {
	ctx   context.Context
	shown func()
}

func (p ses1Page) Send(b []byte) error {
	if bytes.Contains(b, []byte(`"type":"result"`)) {
		p.shown()
	}
	return nil
}
func (p ses1Page) Receive() ([]byte, error) { <-p.ctx.Done(); return nil, io.EOF }
func (p ses1Page) Context() context.Context { return p.ctx }

// ses1Scene plays script, in the caller's bubble, on a preview whose compilations last a second and end with outcome,
// once its first result is shown; it returns the compilations and the results from then on, timed from the start of
// script.
func ses1Scene(t *testing.T, outcome error, script func(*Preview)) (runs []ses1Run, results []time.Duration) {
	t.Helper()
	var mu sync.Mutex
	zero := time.Now()
	compile := func(ctx context.Context) error {
		r := ses1Run{from: time.Since(zero)}
		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			r.cancelled = true
		}
		r.to = time.Since(zero)
		mu.Lock()
		defer mu.Unlock()
		runs = append(runs, r)
		return errors.Join(ctx.Err(), outcome)
	}
	shown := func() {
		mu.Lock()
		defer mu.Unlock()
		results = append(results, time.Since(zero))
	}
	pv := NewPreview(PreviewOptions{
		Engine: ses1Clocked{compile: compile}, Root: t.TempDir(),
		Text: func(rel string) bool { return rel == "main.typ" },
	})
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	wg.Go(func() { pv.Serve(ses1Page{ctx, shown}) })
	time.Sleep(10 * time.Second) // the first compilation, started by the page
	synctest.Wait()
	runs, results = nil, nil
	start := time.Since(zero)
	script(pv)
	time.Sleep(10 * time.Second)
	pv.Close()
	stop()
	wg.Wait()
	for i := range runs {
		runs[i].from -= start
		runs[i].to -= start
	}
	for i := range results {
		results[i] -= start
	}
	t.Logf("compilations %v, results %v", runs, results)
	return runs, results
}

const ms = time.Millisecond

func ses1Want(t *testing.T, what string, runs, want []ses1Run) {
	t.Helper()
	if len(runs) != len(want) {
		t.Errorf("SES1-a %s: %d compilations %v, want %d %v", what, len(runs), runs, len(want), want)
		return
	}
	for i := range want {
		if runs[i] != want[i] {
			t.Errorf("SES1-a %s: compilation %d is %v, want %v", what, i+1, runs[i], want[i])
		}
	}
}

// Twenty images land 200 ms apart, 3.8 s in all: the preview shows a result every 1.15 s meanwhile, and the last
// compilation starts after the last image.
func TestSES1SteadyArrivalIsShown(t *testing.T) { synctest.Test(t, ses1SteadyArrivalIsShown) }

func ses1SteadyArrivalIsShown(t *testing.T) {
	runs, results := ses1Scene(t, nil, func(pv *Preview) {
		for i := range 20 {
			if i > 0 {
				time.Sleep(200 * ms)
			}
			pv.Changed("pic.png")
		}
	})
	ses1Want(t, "steady arrival", runs, []ses1Run{
		{150 * ms, 1150 * ms, false},
		{1300 * ms, 2300 * ms, false},
		{2450 * ms, 3450 * ms, false},
		{3600 * ms, 4600 * ms, false},
		{4750 * ms, 5750 * ms, false},
	})
	if len(results) != len(runs) {
		t.Errorf("SES1-a steady arrival: %d results shown of %d compilations", len(results), len(runs))
	}
}

// However many images land during one compilation, one more follows it.
func TestSES1OneMoreIsPending(t *testing.T) { synctest.Test(t, ses1OneMoreIsPending) }

func ses1OneMoreIsPending(t *testing.T) {
	runs, _ := ses1Scene(t, nil, func(pv *Preview) {
		pv.Changed("pic.png")
		time.Sleep(200 * ms)
		for range 50 {
			pv.Changed("pic.png")
		}
	})
	want := []ses1Run{{150 * ms, 1150 * ms, false}, {1300 * ms, 2300 * ms, false}}
	ses1Want(t, "a burst during a compilation", runs, want)
}

// A text written cancels the compilation in flight, as before, and its own compilation stands for the image that
// waited.
func TestSES1TextStillCancels(t *testing.T) { synctest.Test(t, ses1TextStillCancels) }

func ses1TextStillCancels(t *testing.T) {
	runs, results := ses1Scene(t, nil, func(pv *Preview) {
		pv.Changed("pic.png")
		time.Sleep(300 * ms)
		pv.Changed("pic.png")
		time.Sleep(100 * ms)
		pv.Changed("main.typ")
	})
	ses1Want(t, "a text after an image", runs, []ses1Run{{150 * ms, 400 * ms, true}, {550 * ms, 1550 * ms, false}})
	if len(results) != 1 {
		t.Errorf("SES1-a a text after an image: %d results shown, want the last compilation's alone", len(results))
	}
}

// Images closer than the debounce never postpone a compilation that waits to start, a text's included.
func TestSES1ImagesNeverPostpone(t *testing.T) { synctest.Test(t, ses1ImagesNeverPostpone) }

func ses1ImagesNeverPostpone(t *testing.T) {
	runs, _ := ses1Scene(t, nil, func(pv *Preview) {
		pv.Changed("main.typ")
		for range 10 {
			time.Sleep(100 * ms)
			pv.Changed("pic.png")
		}
	})
	ses1Want(t, "images 100 ms apart", runs, []ses1Run{{150 * ms, 1150 * ms, false}, {1300 * ms, 2300 * ms, false}})
}

// A text names pictures that have not arrived: its compilation fails, and the picture that lands meanwhile is compiled
// after it all the same.
func TestSES1OneMoreFollowsAFailure(t *testing.T) { synctest.Test(t, ses1OneMoreFollowsAFailure) }

func ses1OneMoreFollowsAFailure(t *testing.T) {
	runs, _ := ses1Scene(t, errors.New("file not found (searched at pic.png)"), func(pv *Preview) {
		pv.Changed("main.typ")
		time.Sleep(300 * ms)
		pv.Changed("pic.png")
	})
	ses1Want(t, "an image during a compilation that fails", runs,
		[]ses1Run{{150 * ms, 1150 * ms, false}, {1300 * ms, 2300 * ms, false}})
}

// An image that lands before anything was compiled starts the first compilation.
func TestSES1FirstChangeCompiles(t *testing.T) { synctest.Test(t, ses1FirstChangeCompiles) }

func ses1FirstChangeCompiles(t *testing.T) {
	n := 0
	pv := NewPreview(PreviewOptions{
		Engine: ses1Clocked{compile: func(context.Context) error { n++; return nil }}, Root: t.TempDir(),
		Text: func(string) bool { return false },
	})
	pv.Changed("pic.png")
	time.Sleep(time.Second)
	pv.Close()
	if n != 1 {
		t.Errorf("SES1-a an image before the first compilation: %d compilations, want 1", n)
	}
}
