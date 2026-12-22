package fetch

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/sidecar"
)

// The retry tests never read the clock (rule TB1): the fixture's waits are
// recorded, never slept; the timing tests (the production wait of SF1-7, and
// SF1-9) are in stall_test.go, inside testing/synctest bubbles. Plan: docs/plans/2026-12-22-sf1-sidecar-fetch-transient.md § 4.

// retrying records the waits and the backoff bounds download asks for. Its
// jitter returns the bound itself, so a wait equals its bound unless a
// Retry-After replaced it. cancel, when set, cancels the run on the at-th wait.
type retrying struct {
	mu     sync.Mutex
	waits  []time.Duration
	bounds []time.Duration
	cancel context.CancelFunc
	at     int
}

func retry(cfg *Config) *retrying {
	r := &retrying{}
	cfg.wait, cfg.jitter = r.wait, r.jitter
	return r
}

func (r *retrying) wait(ctx context.Context, d time.Duration) error {
	r.mu.Lock()
	r.waits = append(r.waits, d)
	n := len(r.waits)
	r.mu.Unlock()
	if r.cancel != nil && n == r.at {
		r.cancel()
	}
	return ctx.Err()
}

func (r *retrying) jitter(bound time.Duration) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bounds = append(r.bounds, bound)
	return bound
}

func (r *retrying) got() (waits, bounds []time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.waits), slices.Clone(r.bounds)
}

func seconds(n ...int) []time.Duration {
	d := make([]time.Duration, len(n))
	for i, s := range n {
		d[i] = time.Duration(s) * time.Second
	}
	return d
}

type step func(w http.ResponseWriter, r *http.Request)

// serve replaces the fixture's handler: the i-th request (from 1) gets
// plan[i-1]; past the plan, the archive. Each request's HTTP major version is
// recorded in protos.
func serve(f *fixture, protos *[]int, plan ...step) {
	var mu sync.Mutex
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if protos != nil {
			mu.Lock()
			*protos = append(*protos, r.ProtoMajor)
			mu.Unlock()
		}
		i := int(f.hits.Add(1))
		if i <= len(plan) {
			plan[i-1](w, r)
			return
		}
		_, _ = w.Write(f.archive)
	})
}

// tcpConn is the TCP connection under the request's TLS connection.
func tcpConn(r *http.Request) *net.TCPConn {
	c, _ := r.Context().Value(connKey{}).(net.Conn)
	if tc, ok := c.(*tls.Conn); ok {
		c = tc.NetConn()
	}
	tcp, _ := c.(*net.TCPConn)
	return tcp
}

func halfBody(f *fixture, w http.ResponseWriter) {
	w.Header().Set("Content-Length", strconv.Itoa(len(f.archive)))
	_, _ = w.Write(f.archive[:len(f.archive)/2])
	_ = http.NewResponseController(w).Flush()
}

// The transport faults of SF1-1 (Opus review, finding 2): each is what a
// client meets on a CDN that drops it, over HTTP/1.1 and HTTP/2.
var faults = []struct {
	name string
	step func(f *fixture) step
}{
	// A reset before any response: the CI's « connection reset by peer »
	// (main run 51129591782), a TCP RST from SO_LINGER 0.
	{"reset before headers", func(*fixture) step {
		return func(_ http.ResponseWriter, r *http.Request) {
			c := tcpConn(r)
			_ = c.SetLinger(0)
			_ = c.Close()
		}
	}},
	{"close before headers", func(*fixture) step {
		return func(_ http.ResponseWriter, r *http.Request) { _ = tcpConn(r).Close() }
	}},
	{"cut body", func(f *fixture) step {
		return func(w http.ResponseWriter, r *http.Request) {
			halfBody(f, w)
			_ = tcpConn(r).Close()
		}
	}},
	// An aborted handler: an HTTP/2 RST_STREAM (INTERNAL_ERROR), a closed
	// connection over HTTP/1.1.
	{"stream abort before headers", func(*fixture) step {
		return func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
	}},
	{"stream abort mid-body", func(f *fixture) step {
		return func(w http.ResponseWriter, _ *http.Request) {
			halfBody(f, w)
			panic(http.ErrAbortHandler)
		}
	}},
}

func cutBody(f *fixture) step { return faults[2].step(f) }

func status(code int, header ...string) step {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], header[i+1])
		}
		w.WriteHeader(code)
	}
}

// assertOnlyArchive checks that the download cache holds the verified
// archive and nothing else: no temporary file of a failed attempt.
func assertOnlyArchive(t *testing.T, f *fixture) {
	t.Helper()
	entries, err := os.ReadDir(f.cfg.CacheDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	if want := []string{sum(f.archive) + ".archive"}; !slices.Equal(names, want) {
		t.Errorf("download cache holds %v, want %v", names, want)
	}
}

// SF1-1: a transient fault (a body cut mid-way, then a 503) is retried with
// the backoff of SF1-7, the verified result is the pinned one, and the failed
// attempt left nothing in the download cache.
func TestFetchRetriesTransient(t *testing.T) {
	requireTar(t)
	f := newFixture(t, goodArchive(t), nil)
	serve(f, nil, cutBody(f), status(http.StatusServiceUnavailable))
	r := retry(&f.cfg)
	if err := Fetch(t.Context(), f.cfg); err != nil {
		t.Fatalf("SF1-1: Fetch after two transient faults: %v", err)
	}
	if got := f.hits.Load(); got != 3 {
		t.Fatalf("SF1-1: %d requests, want 3 (two faults, one success)", got)
	}
	if waits, bounds := r.got(); !slices.Equal(bounds, seconds(1, 2)) || !slices.Equal(waits, bounds) {
		t.Errorf("SF1-1: waits %v under bounds %v, want both 1s, 2s", waits, bounds)
	}
	if got := readGz(t, outFile(f)); !bytes.Equal(got, binary) {
		t.Fatal("SF1-1: the binary written is not the pinned one")
	}
	assertOnlyArchive(t, f)
}

// SF1-1: every transport fault of the table is retried, over HTTP/1.1 and
// HTTP/2 (production speaks h2 to GitHub's CDN).
func TestFetchRetriesEveryTransportFault(t *testing.T) {
	requireTar(t)
	for _, h2 := range []bool{false, true} {
		proto := map[bool]int{false: 1, true: 2}[h2]
		for _, k := range faults {
			t.Run(fmt.Sprintf("h%d/%s", proto, k.name), func(t *testing.T) {
				f := startFixture(t, goodArchive(t), nil, h2)
				var protos []int
				serve(f, &protos, k.step(f))
				r := retry(&f.cfg)
				if err := Fetch(t.Context(), f.cfg); err != nil {
					t.Fatalf("SF1-1: Fetch after one %s: %v", k.name, err)
				}
				if got := f.hits.Load(); got != 2 {
					t.Errorf("SF1-1: %d requests, want 2 (the fault, then the archive)", got)
				}
				if waits, _ := r.got(); !slices.Equal(waits, seconds(1)) {
					t.Errorf("SF1-1: waits %v, want 1s", waits)
				}
				for _, p := range protos {
					if p != proto {
						t.Fatalf("SF1-1: a request spoke HTTP/%d, want HTTP/%d", p, proto)
					}
				}
				assertOnlyArchive(t, f)
			})
		}
	}
}

// SF1-2: retries are bounded: a server that cuts every body gets 4 requests
// and 3 waits (bounds 1 s, 2 s, 4 s), then the last error is returned, and
// neither the download cache nor the output holds anything.
func TestFetchRetryBounded(t *testing.T) {
	requireTar(t)
	f := newFixture(t, goodArchive(t), nil)
	plan := make([]step, 9)
	for i := range plan {
		plan[i] = cutBody(f)
	}
	serve(f, nil, plan...)
	r := retry(&f.cfg)
	err := Fetch(t.Context(), f.cfg)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("SF1-2: Fetch = %v, want the last cut body (unexpected EOF)", err)
	}
	if got := f.hits.Load(); got != 4 {
		t.Fatalf("SF1-2: %d requests, want 4", got)
	}
	if waits, bounds := r.got(); !slices.Equal(bounds, seconds(1, 2, 4)) || !slices.Equal(waits, bounds) {
		t.Errorf("SF1-2: waits %v under bounds %v, want 1s, 2s, 4s", waits, bounds)
	}
	assertEmpty(t, f.cfg.CacheDir)
	assertEmpty(t, f.cfg.OutDir)
}

// attempts counts the requests a client makes, including those that never
// reach a handler (a refused connection, a failed handshake).
type attempts struct {
	n    atomic.Int32
	base http.RoundTripper
}

func (a *attempts) RoundTrip(req *http.Request) (*http.Response, error) {
	a.n.Add(1)
	return a.base.RoundTrip(req)
}

// SF1-3: a final fault is never retried (one request, no wait): a 404, bytes
// that do not match their pin, a refused redirect, too many redirects, a
// certificate that does not verify, a refused connection.
func TestFetchNoRetryPermanent(t *testing.T) {
	requireTar(t)
	once := func(t *testing.T, f *fixture, requests int32, want func(error) bool) {
		t.Helper()
		r := retry(&f.cfg)
		err := Fetch(t.Context(), f.cfg)
		if !want(err) {
			t.Fatalf("SF1-3: Fetch = %v", err)
		}
		if got := f.hits.Load(); got != requests {
			t.Errorf("SF1-3: %d requests, want %d", got, requests)
		}
		if waits, _ := r.got(); len(waits) != 0 {
			t.Errorf("SF1-3: waits %v, want none", waits)
		}
		assertEmpty(t, f.cfg.CacheDir)
		assertEmpty(t, f.cfg.OutDir)
	}
	t.Run("not found", func(t *testing.T) {
		f := newFixture(t, goodArchive(t), nil)
		serve(f, nil, status(http.StatusNotFound))
		once(t, f, 1, func(err error) bool {
			se, ok := errors.AsType[*statusError](err)
			return ok && se.code == http.StatusNotFound
		})
	})
	t.Run("mismatch", func(t *testing.T) {
		f := newFixture(t, goodArchive(t), func(a *sidecar.Artifact) { a.ArchiveSHA256 = sum([]byte("other")) })
		once(t, f, 1, func(err error) bool { return errors.Is(err, ErrMismatch) })
	})
	t.Run("refused redirect", func(t *testing.T) {
		f := newFixture(t, goodArchive(t), nil)
		serve(f, nil, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example/x", http.StatusFound)
		})
		once(t, f, 1, func(err error) bool { return errors.Is(err, errRefusedHost) })
	})
	t.Run("too many redirects", func(t *testing.T) {
		f := newFixture(t, goodArchive(t), nil)
		f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			f.hits.Add(1)
			http.Redirect(w, r, f.srv.URL+"/again", http.StatusFound)
		})
		once(t, f, maxRedirects, func(err error) bool { return errors.Is(err, errTooManyRedirects) })
	})
	t.Run("certificate", func(t *testing.T) {
		f := newFixture(t, goodArchive(t), nil)
		tr := &http.Transport{} // trusts the system roots, not the test server's certificate
		t.Cleanup(tr.CloseIdleConnections)
		a := &attempts{base: tr}
		f.cfg.Client = &http.Client{Transport: a}
		once(t, f, 0, func(err error) bool {
			_, ok := errors.AsType[*tls.CertificateVerificationError](err)
			return ok
		})
		if got := a.n.Load(); got != 1 {
			t.Errorf("SF1-3: %d attempts, want 1", got)
		}
	})
	t.Run("refused connection", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		_ = l.Close()
		f := newFixture(t, goodArchive(t), func(a *sidecar.Artifact) { a.URL = "https://" + addr + "/tool.tar.gz" })
		f.cfg.AllowHost = func(h string) bool { return h == addr }
		a := &attempts{base: f.srv.Client().Transport}
		f.cfg.Client = &http.Client{Transport: a}
		once(t, f, 0, func(err error) bool { return errors.Is(err, syscall.ECONNREFUSED) })
		if got := a.n.Load(); got != 1 {
			t.Errorf("SF1-3: %d attempts, want 1", got)
		}
	})
}

// SF1-4: a cancelled context ends the retries at once: no request after the
// wait it interrupted, and the context's error is returned.
func TestFetchRetryHonoursContext(t *testing.T) {
	requireTar(t)
	f := newFixture(t, goodArchive(t), nil)
	serve(f, nil, status(http.StatusServiceUnavailable), status(http.StatusServiceUnavailable))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := retry(&f.cfg)
	r.cancel, r.at = cancel, 1
	err := Fetch(ctx, f.cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("SF1-4: Fetch gave %v, want context.Canceled", err)
	}
	if got := f.hits.Load(); got != 1 {
		t.Fatalf("SF1-4: %d requests, want 1 (none after the cancelled wait)", got)
	}
}

// SF1-6: the transient/final split, as Go's net/http reports each fault
// (wrapped in *url.Error by the client) and as downloadOnce marks it.
func TestTransientClasses(t *testing.T) {
	wrap := func(err error) error { return &url.Error{Op: "Get", URL: "https://example.test/a", Err: err} }
	sys := func(op string, errno syscall.Errno) error {
		return wrap(&net.OpError{Op: op, Net: "tcp", Err: os.NewSyscallError(op, errno)})
	}
	slow, stop := context.WithCancelCause(t.Context())
	stop(errTooSlow)
	transport := func(err error) error { return transportFault(t.Context(), err) }
	status := func(code int) error { return &statusError{url: "https://example.test/a", code: code, retryAfter: -1} }
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"reset", transport(sys("read", syscall.ECONNRESET)), true},
		{"aborted", transport(sys("read", syscall.ECONNABORTED)), true},
		{"broken pipe", transport(sys("write", syscall.EPIPE)), true},
		{"Windows reset (WSAECONNRESET)", transport(sys("read", syscall.Errno(10054))), true},
		{"EOF before headers", transport(wrap(io.EOF)), true},
		{"cut body", transport(io.ErrUnexpectedEOF), true},
		{"HTTP/2 stream error", transport(errors.New("stream error: stream ID 1; INTERNAL_ERROR; received from peer")), true},
		{"timeout", transport(wrap(&net.DNSError{Err: "i/o timeout", Name: "example.test", IsTimeout: true})), true},
		{"dns temporary", transport(wrap(&net.DNSError{Err: "server misbehaving", Name: "example.test", IsTemporary: true})), true},
		{"low speed or stall", transportFault(slow, wrap(context.Canceled)), true},
		{"http 408", status(http.StatusRequestTimeout), true},
		{"http 429", status(http.StatusTooManyRequests), true},
		{"http 500", status(http.StatusInternalServerError), true},
		{"http 502", status(http.StatusBadGateway), true},
		{"http 503", status(http.StatusServiceUnavailable), true},
		{"http 504", status(http.StatusGatewayTimeout), true},
		{"dns not found", transport(wrap(&net.DNSError{Err: "no such host", Name: "example.test", IsNotFound: true})), false},
		{"refused", transport(sys("dial", syscall.ECONNREFUSED)), false},
		{"refused redirect", transport(wrap(fmt.Errorf("%w: http://x", errRefusedHost))), false},
		{"too many redirects", transport(wrap(errTooManyRedirects)), false},
		{"certificate", transport(wrap(&tls.CertificateVerificationError{Err: errors.New("x509: certificate has expired")})), false},
		{"unknown authority", transport(wrap(x509.UnknownAuthorityError{})), false},
		{"hostname", transport(wrap(x509.HostnameError{Host: "example.test"})), false},
		{"invalid certificate", transport(wrap(x509.CertificateInvalidError{Reason: x509.Expired})), false},
		{"http 304", status(http.StatusNotModified), false},
		{"http 400", status(http.StatusBadRequest), false},
		{"http 403", status(http.StatusForbidden), false},
		{"http 404", status(http.StatusNotFound), false},
		{"http 501", status(http.StatusNotImplemented), false},
		{"http 505", status(http.StatusHTTPVersionNotSupported), false},
		{"mismatch (this machine)", fmt.Errorf("store: write: %w: archive sha256", ErrMismatch), false},
		{"full disk (this machine)", fmt.Errorf("store: write: %w", &fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}), false},
	}
	for _, c := range cases {
		if got := transient(t.Context(), c.err); got != c.want {
			t.Errorf("SF1-6: transient(%s) = %v, want %v (%v)", c.name, got, c.want, c.err)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if transient(ended, transport(sys("read", syscall.ECONNRESET))) {
		t.Error("SF1-6: a reset after the context ended is retried")
	}
}

// SF1-7: the backoff, literally: bounds of 1 s, 2 s, 4 s, then the 8 s cap
// for every later retry, with no overflow however large i is.
func TestBackoffBound(t *testing.T) {
	for i, want := range seconds(1, 2, 4, 8) {
		if got := backoffBound(i); got != want {
			t.Errorf("SF1-7: backoffBound(%d) = %v, want %v", i, got, want)
		}
	}
	for _, i := range []int{4, 5, 33, 34, 40, 63, 64, 100, math.MaxInt} {
		if got := backoffBound(i); got != 8*time.Second {
			t.Errorf("SF1-7: backoffBound(%d) = %v, want the 8s cap", i, got)
		}
	}
}

// SF1-7: full jitter draws uniformly in [0, bound]: every draw is in range,
// and both halves are reached (each miss has probability 2^-2000).
func TestFullJitter(t *testing.T) {
	const bound = 8 * time.Second
	var low, high bool
	for range 2000 {
		d := fullJitter(bound)
		if d < 0 || d > bound {
			t.Fatalf("SF1-7: fullJitter(%v) = %v, out of [0, %v]", bound, d, bound)
		}
		low, high = low || d < bound/2, high || d > bound/2
	}
	if !low || !high {
		t.Errorf("SF1-7: 2000 draws reached the low half %v, the high half %v; want both", low, high)
	}
	if got := fullJitter(0); got != 0 {
		t.Errorf("SF1-7: fullJitter(0) = %v, want 0", got)
	}
}

// SF1-8: Retry-After (RFC 9110 § 10.2.3), delay-seconds or an HTTP-date,
// bounded by the 8 s cap; anything else is unreadable (negative).
func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	date := func(d time.Duration) string { return now.Add(d).Format(http.TimeFormat) }
	for h, want := range map[string]time.Duration{
		"3":                    3 * time.Second,
		"0":                    0,
		"120":                  8 * time.Second,
		"18446744073709551615": 8 * time.Second,
		date(5 * time.Second):  5 * time.Second,
		date(time.Hour):        8 * time.Second,
		date(-time.Hour):       0,
		"soon":                 -1,
		"":                     -1,
		"-3":                   -1,
	} {
		if got := retryAfter(h, now); got != want {
			t.Errorf("SF1-8: retryAfter(%q) = %v, want %v", h, got, want)
		}
	}
}

// SF1-8: a 429 or 503 with Retry-After waits what the server asked, bounded by
// the cap; on another status, or unreadable, the backoff's bound applies.
func TestFetchHonoursRetryAfter(t *testing.T) {
	requireTar(t)
	for _, c := range []struct {
		code  int
		after string
		want  time.Duration
	}{
		{http.StatusServiceUnavailable, "3", 3 * time.Second},
		{http.StatusServiceUnavailable, "0", 0},
		{http.StatusTooManyRequests, "2", 2 * time.Second},
		{http.StatusTooManyRequests, "120", 8 * time.Second},
		{http.StatusBadGateway, "3", time.Second},
		{http.StatusServiceUnavailable, "soon", time.Second},
	} {
		t.Run(fmt.Sprintf("%d %s", c.code, c.after), func(t *testing.T) {
			f := newFixture(t, goodArchive(t), nil)
			serve(f, nil, status(c.code, "Retry-After", c.after))
			r := retry(&f.cfg)
			if err := Fetch(t.Context(), f.cfg); err != nil {
				t.Fatalf("SF1-8: Fetch = %v", err)
			}
			if waits, _ := r.got(); !slices.Equal(waits, []time.Duration{c.want}) {
				t.Errorf("SF1-8: waits %v, want %v", waits, c.want)
			}
		})
	}
}

// SF1-9: the deadline, literally: the archive at 32 KiB/s plus 3 min; no size
// overflows it.
func TestDownloadDeadline(t *testing.T) {
	for size, want := range map[int64]time.Duration{
		0:               3 * time.Minute,
		32 << 10:        time.Second + 3*time.Minute,
		32 << 20:        1024*time.Second + 3*time.Minute,
		16<<10 + 32<<20: 1024*time.Second + 500*time.Millisecond + 3*time.Minute,
		-1:              3 * time.Minute,
		math.MaxInt64:   (1<<40/(32<<10))*time.Second + 3*time.Minute,
	} {
		if got := downloadDeadline(size); got != want {
			t.Errorf("SF1-9: downloadDeadline(%d) = %v, want %v", size, got, want)
		}
	}
}
