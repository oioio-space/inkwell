package fetch

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/sidecar"
)

// The timing tests of SF1 (SF1-7's production wait, SF1-9) run in a
// testing/synctest bubble: every clock read of this file is virtual (rule
// TB1). Plan: docs/plans/2026-12-22-sf1-sidecar-fetch-transient.md § 4.

// SF1-7: the production wait elapses exactly d in virtual time, and returns
// the context's error when it ends first.
func TestSleepCtxVirtualTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const d = 5 * time.Second
		result := make(chan error, 1)
		go func() { result <- sleepCtx(t.Context(), d) }()
		time.Sleep(d - time.Nanosecond)
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("SF1-7: sleepCtx returned %v before %v", err, d)
		default:
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		select {
		case err := <-result:
			if err != nil {
				t.Fatalf("SF1-7: sleepCtx = %v, want nil", err)
			}
		default:
			t.Fatalf("SF1-7: sleepCtx did not return after %v", d)
		}

		ctx, cancel := context.WithCancel(t.Context())
		go func() { result <- sleepCtx(ctx, time.Hour) }()
		time.Sleep(time.Minute)
		cancel()
		synctest.Wait()
		select {
		case err := <-result:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("SF1-7: sleepCtx cancelled = %v, want context.Canceled", err)
			}
		default:
			t.Fatal("SF1-7: sleepCtx did not return when its context ended")
		}
	})
}

// scripted is a transport for the bubble of SF1-9: the i-th request (from 1)
// gets plan[i-1], past the plan the archive. It honours the request's
// context, as net/http's transport does.
type scripted struct {
	n       atomic.Int32
	archive []byte
	plan    []func(*http.Request) (*http.Response, error)
}

func (s *scripted) RoundTrip(req *http.Request) (*http.Response, error) {
	i := int(s.n.Add(1))
	if i <= len(s.plan) {
		return s.plan[i-1](req)
	}
	return answer(req, bytes.NewReader(s.archive)), nil
}

func answer(req *http.Request, body io.Reader) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{}, Body: io.NopCloser(body),
		Request: req,
	}
}

// stallHeaders never answers; stallBody answers, then sends nothing.
func stallHeaders(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func stallBody(req *http.Request) (*http.Response, error) {
	return answer(req, readerFunc(func([]byte) (int, error) {
		<-req.Context().Done()
		return 0, req.Context().Err()
	})), nil
}

// paced sends data in chunks of chunk bytes, one each second, up to upTo
// bytes: then the end of the body when upTo is all of data, else a cut.
func paced(data []byte, chunk, upTo int) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		sent, pending := 0, 0
		return answer(req, readerFunc(func(b []byte) (int, error) {
			if sent == upTo {
				if upTo == len(data) {
					return 0, io.EOF
				}
				return 0, io.ErrUnexpectedEOF
			}
			if pending == 0 {
				select {
				case <-req.Context().Done():
					return 0, req.Context().Err()
				case <-time.After(time.Second):
				}
				pending = min(chunk, upTo-sent)
			}
			n := copy(b, data[sent:sent+pending])
			sent, pending = sent+n, pending-n
			return n, nil
		})), nil
	}
}

// burstThenStall sends the first n bytes of data at once, then nothing.
func burstThenStall(data []byte, n int) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		return answer(req, io.MultiReader(bytes.NewReader(data[:n]), readerFunc(func([]byte) (int, error) {
			<-req.Context().Done()
			return 0, req.Context().Err()
		}))), nil
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(b []byte) (int, error) { return f(b) }

// bigArchive pins a 4 MiB member of incompressible bytes (a seeded stream):
// at the 32 KiB/s floor it takes 128 s, so the pacing of SF1-9 is visible.
func bigArchive(t *testing.T) (archive, content []byte) {
	t.Helper()
	content = make([]byte, 4<<20)
	_, _ = rand.NewChaCha8([32]byte{'S', 'F', '1'}).Read(content)
	return tarGz(t, map[string][]byte{member: content}, nil), content
}

type stallCase struct {
	big      bool // the 4 MiB archive, else the small one
	plan     func(archive []byte) []func(*http.Request) (*http.Response, error)
	requests int32
	elapsed  func(archive []byte) time.Duration
	want     error // nil: the pinned binary is written
}

func after(d time.Duration) func([]byte) time.Duration {
	return func([]byte) time.Duration { return d }
}

type plan = []func(*http.Request) (*http.Response, error)

// stallCases are the cases of SF1-9, built inside the bubble that runs them:
// with the jitter at its bound, the waits are 1 s, 2 s and 4 s.
func stallCases() map[string]stallCase {
	return map[string]stallCase{
		// Nothing at all for 30 s: the extreme low speed.
		"stall before headers": {false, func([]byte) plan { return plan{stallHeaders} }, 2, after(31 * time.Second), nil},
		"stall mid-body":       {false, func([]byte) plan { return plan{stallBody} }, 2, after(31 * time.Second), nil},
		// 16 KiB/s, under the 32 KiB/s floor: abandoned after the first window, then served at once.
		"under the floor": {true, func(a []byte) plan { return plan{paced(a, 16<<10, len(a))} }, 2, after(31 * time.Second), nil},
		// 40 KiB/s, above the floor: one request, as long as the archive takes.
		"above the floor": {
			true, func(a []byte) plan { return plan{paced(a, 40<<10, len(a))} }, 1,
			func(a []byte) time.Duration { return time.Duration((len(a)+40<<10-1)/(40<<10)) * time.Second }, nil,
		},
		// The window slides: 1 MiB at once, then nothing; second 1 leaves the window at second 31.
		"a burst, then a stall": {true, func(a []byte) plan { return plan{burstThenStall(a, 1<<20)} }, 2, after(32 * time.Second), nil},
		// 4 × 30 s and the waits 1 s + 2 s + 4 s, inside the small archive's deadline (3 min).
		"stall on every attempt": {
			false, func([]byte) plan { return plan{stallHeaders, stallBody, stallHeaders, stallBody} }, 4,
			after(127 * time.Second), errTooSlow,
		},
		// 34 KiB/s, cut one byte short each time (≈ 121 s an attempt): the deadline, 4 MiB at 32 KiB/s plus 3 min
		// (≈ 308 s), ends the third attempt.
		"cut again and again": {true, func(a []byte) plan {
			cut := paced(a, 34<<10, len(a)-1)
			return plan{cut, cut, cut, cut}
		}, 3, func(a []byte) time.Duration { return downloadDeadline(int64(len(a))) }, errDeadlinePassed},
	}
}

// SF1-9: an attempt that receives under 32 KiB/s over a sliding 30 s window
// (nothing at all, a stall, included) is abandoned and retried; all the
// attempts at one archive end at its deadline, in virtual time with the
// production wait.
func TestFetchLowSpeedAndDeadline(t *testing.T) {
	requireTar(t)
	small := goodArchive(t)
	big, bigMember := bigArchive(t)
	for _, name := range []string{
		"stall before headers", "stall mid-body", "under the floor", "above the floor",
		"a burst, then a stall", "stall on every attempt", "cut again and again",
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := stallCases()[name]
				archive, content := small, binary
				if c.big {
					archive, content = big, bigMember
				}
				rt := &scripted{archive: archive, plan: c.plan(archive)}
				cfg := Config{
					Manifest: &sidecar.Manifest{Schema: 1, Sidecars: map[string]sidecar.Sidecar{"tool": {
						Version: "1.0", License: "MIT", Targets: map[string]sidecar.Artifact{target: {
							URL: "https://example.test/tool.tar.gz", ArchiveSHA256: sum(archive),
							ArchiveSize: int64(len(archive)), Member: member, SHA256: sum(content), Size: int64(len(content)),
						}},
					}}},
					Targets: []string{target}, OutDir: t.TempDir(), CacheDir: t.TempDir(),
					Client:    &http.Client{Transport: rt},
					AllowHost: func(h string) bool { return h == "example.test" },
					jitter:    func(bound time.Duration) time.Duration { return bound },
				}
				start := time.Now()
				err := Fetch(t.Context(), cfg)
				elapsed := time.Since(start)
				if !errors.Is(err, c.want) {
					t.Fatalf("SF1-9: Fetch = %v, want %v", err, c.want)
				}
				if got := rt.n.Load(); got != c.requests {
					t.Errorf("SF1-9: %d requests, want %d", got, c.requests)
				}
				if want := c.elapsed(archive); elapsed != want {
					t.Errorf("SF1-9: took %v of virtual time, want %v", elapsed, want)
				}
				if c.want != nil {
					assertEmpty(t, cfg.CacheDir)
				}
			})
		})
	}
}
