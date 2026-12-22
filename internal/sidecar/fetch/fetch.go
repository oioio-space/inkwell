// Package fetch downloads the pinned sidecar archives at BUILD time and turns
// them into the files the executable embeds: bin/<os>_<arch>/<name>.gz.
//
// It is used by cmd/sidecar-fetch only (mise run sidecar:fetch); the
// application never imports it, so the shipped executable holds no download
// code (checked by scripts/arch-check.sh).
//
// Every step is pinned and verified: the archive against its SHA-256 and exact
// size, then the binary inside it against its own SHA-256 and size. Anything
// that does not match is refused and leaves nothing behind. A second run with
// everything in place makes no request.
package fetch

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/bits"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/oioio-space/inkwell/internal/sidecar"
	"github.com/oioio-space/inkwell/internal/store"
	"github.com/ulikunitz/xz"
)

// ErrMismatch is returned when downloaded or extracted bytes do not match
// their pinned SHA-256 or size.
var ErrMismatch = errors.New("sidecar fetch: does not match the pinned checksum")

var (
	errRefusedHost      = errors.New("sidecar fetch: refused host or redirect")
	errTooManyRedirects = errors.New("sidecar fetch: too many redirects")
	// errTransport marks a fault of the transport: client.Do, or a read of
	// the response body. Only such a fault, or a retryable status, is
	// retried; a fault of this machine (the file system) is final.
	errTransport = errors.New("transport")
	// errTooSlow is the cause of an attempt abandoned by watchSpeed.
	errTooSlow = fmt.Errorf("sidecar fetch: under %d KiB/s for %v", lowSpeedLimit>>10, lowSpeedTime)
	// errDeadlinePassed is the cause of a download stopped at its
	// downloadDeadline.
	errDeadlinePassed = errors.New("sidecar fetch: download deadline passed")
)

const (
	maxRedirects = 5
	stderrKept   = 4 << 10

	// A transient fault is retried with a full-jitter exponential backoff:
	// at most retryAttempts requests, a uniform wait in
	// [0, min(retryCap, retryBase·2^i)] before retry i, or the server's
	// Retry-After bounded by retryCap (plan SF1 § 3).
	retryAttempts = 4
	retryBase     = time.Second
	retryCap      = 8 * time.Second
	// An attempt that receives fewer than lowSpeedLimit bytes per second over
	// the last lowSpeedTime is abandoned, as curl's --speed-limit and
	// --speed-time (nothing at all, a stall, is the extreme case); all the
	// attempts at one archive, waits included, end at its downloadDeadline
	// (plan SF1 § 3).
	lowSpeedLimit = 32 << 10
	lowSpeedTime  = 30 * time.Second
	deadlineSlack = 3 * time.Minute
)

// downloadDeadline is the time all the attempts at an archive of size bytes
// may take: the whole archive at lowSpeedLimit, plus deadlineSlack, which
// holds retryAttempts windows of lowSpeedTime and the waits between them. A
// transfer that keeps above the floor ends before it; one that is cut again
// and again does not go on forever. The size is bounded (1 TiB) so that no
// pin overflows the duration.
func downloadDeadline(size int64) time.Duration {
	size = min(max(size, 0), 1<<40)
	whole := time.Duration(size/lowSpeedLimit) * time.Second
	part := time.Duration(size%lowSpeedLimit) * time.Second / lowSpeedLimit
	return whole + part + deadlineSlack
}

// watchSpeed cancels the attempt, cause errTooSlow, when fewer than
// lowSpeedLimit·lowSpeedTime bytes were received over the last lowSpeedTime,
// sampled each second (a sliding window). It returns when ctx ends.
func watchSpeed(ctx context.Context, received *atomic.Int64, cancel context.CancelCauseFunc) {
	const window = int(lowSpeedTime / time.Second)
	var seen [window]int64 // seen[k%window]: bytes received at second k; second 0 is the start, 0 bytes
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for k := 1; ; k++ {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := received.Load()
		if k >= window && now-seen[k%window] < lowSpeedLimit*int64(window) {
			cancel(errTooSlow)
			return
		}
		seen[k%window] = now
	}
}

// Config says what to fetch and where to put it.
type Config struct {
	// Manifest pins the sidecars.
	Manifest *sidecar.Manifest
	// Client downloads the archives. The default has no timeout of its own:
	// an attempt that receives under 32 KiB/s over 30 s is abandoned, and all
	// the attempts at one archive end at its downloadDeadline.
	Client *http.Client
	// AllowHost reports whether a "host[:port]" may be contacted, including by
	// a redirect. The default is [DefaultAllowHost].
	AllowHost func(host string) bool
	// Log receives one line per sidecar and target; the default discards.
	Log io.Writer
	// OutDir is internal/sidecar/bin: the files go to OutDir/<target>/<name>.gz.
	OutDir string
	// CacheDir keeps the downloaded archives so that other checkouts and later
	// runs need no network.
	CacheDir string
	// Targets lists the "<goos>_<goarch>" to fetch.
	Targets []string
	// Names lists the sidecars to fetch; the default is all of them.
	Names []string

	// wait sleeps d unless ctx ends first, and jitter draws a wait in
	// [0, bound]; tests replace them to run in virtual time and to read the
	// bounds asked for.
	wait   func(ctx context.Context, d time.Duration) error
	jitter func(bound time.Duration) time.Duration
}

// statusError is an HTTP answer other than 200 OK.
type statusError struct {
	url    string
	status string
	code   int
	// retryAfter is the server's Retry-After on a 429 or 503, bounded by
	// retryCap; negative when absent or unreadable.
	retryAfter time.Duration
}

func (e *statusError) Error() string { return fmt.Sprintf("download %s: %s", e.url, e.status) }

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// fullJitter draws a wait uniformly in [0, bound].
func fullJitter(bound time.Duration) time.Duration {
	return rand.N(bound + 1) // #nosec G404 -- backoff jitter, not a secret
}

// backoffBound is the largest wait before retry i (from 0):
// min(retryCap, retryBase·2^i), saturated at the cap before the shift could
// overflow.
func backoffBound(i int) time.Duration {
	if i >= bits.Len64(uint64(retryCap/retryBase)) {
		return retryCap
	}
	return min(retryCap, retryBase<<i)
}

// retryAfter reads a Retry-After header (RFC 9110 § 10.2.3), delay-seconds or
// an HTTP-date, bounded by retryCap; it is negative when absent or unreadable.
func retryAfter(h string, now time.Time) time.Duration {
	if s, err := strconv.ParseUint(h, 10, 64); err == nil {
		return time.Duration(min(s, uint64(retryCap/time.Second))) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		return min(max(t.Sub(now), 0), retryCap)
	}
	return -1
}

// transient reports whether a failed attempt may pass if the request is made
// again (plan SF1 § 3). The final faults are named; every other fault of the
// transport is transient: a reset, a close or a cut, an HTTP/2 stream error,
// a timeout, a stall or a low speed, whatever the platform calls it.
//
// Final: the context ended (cancelled, or the download deadline passed); an HTTP
// status that the same request gets again (retryableStatus); a fault of this
// machine, not of the transport, such as bytes that do not match their pin
// (ErrMismatch) or a full disk; and the final transport faults
// (finalTransport).
func transient(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if se, ok := errors.AsType[*statusError](err); ok {
		return retryableStatus(se.code)
	}
	return errors.Is(err, errTransport) && !finalTransport(err)
}

// retryableStatus reports the HTTP statuses worth another request: 408, 429
// and the 5xx except 501 Not Implemented and 505 HTTP Version Not Supported,
// which the same request gets again (go-retryablehttp's DefaultRetryPolicy,
// plus 408, which RFC 9110 § 15.5.9 lets a client repeat, and minus 505).
func retryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	case http.StatusNotImplemented, http.StatusHTTPVersionNotSupported:
		return false
	}
	return code >= 500 && code <= 599
}

// finalTransport reports the transport faults that the same request meets
// again: a refused host or redirect, too many redirects, a refused
// connection, a name that does not exist, and a TLS or certificate failure.
func finalTransport(err error) bool {
	var dns *net.DNSError
	switch {
	case errors.Is(err, errRefusedHost), errors.Is(err, errTooManyRedirects):
		return true
	case errors.Is(err, syscall.ECONNREFUSED):
		return true
	case errors.As(err, &dns) && dns.IsNotFound:
		return true
	}
	return tlsFailure(err)
}

// tlsFailure reports a certificate that does not verify. A TLS alert from the
// server or a server that does not speak TLS reach net/http as other errors
// (a « remote error » *net.OpError, an HTTP response to an HTTPS client): they
// are retried, within retryAttempts (plan SF1 § 3).
func tlsFailure(err error) bool {
	_, verify := errors.AsType[*tls.CertificateVerificationError](err)
	_, authority := errors.AsType[x509.UnknownAuthorityError](err)
	_, hostname := errors.AsType[x509.HostnameError](err)
	_, invalid := errors.AsType[x509.CertificateInvalidError](err)
	return verify || authority || hostname || invalid
}

// DefaultAllowHost accepts GitHub and the hosts GitHub serves release assets
// from, and nothing else.
func DefaultAllowHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

// Fetch makes OutDir/<target>/<name>.gz hold the pinned binary of each
// requested sidecar and target.
func Fetch(ctx context.Context, cfg Config) error {
	if cfg.Manifest == nil {
		return errors.New("sidecar fetch: no manifest")
	}
	names := cfg.Names
	if len(names) == 0 {
		names = slices.Sorted(maps.Keys(cfg.Manifest.Sidecars))
	}
	for _, name := range names {
		for _, target := range cfg.Targets {
			if err := cfg.fetchOne(ctx, name, target); err != nil {
				return fmt.Errorf("%s %s: %w", name, target, err)
			}
		}
	}
	return nil
}

func (c *Config) logf(format string, args ...any) {
	if c.Log != nil {
		_, _ = fmt.Fprintf(c.Log, format+"\n", args...)
	}
}

func (c *Config) fetchOne(ctx context.Context, name, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, art, err := c.Manifest.Artifact(name, target)
	if err != nil {
		return err
	}
	out := filepath.Join(c.OutDir, target, name+".gz")
	if upToDate(out, art) {
		c.logf("%s %s: up to date", name, target)
		return nil
	}
	archive, downloaded, err := c.archive(ctx, art)
	if err != nil {
		return err
	}
	if err := extract(ctx, archive, out, art); err != nil {
		return err
	}
	if downloaded {
		c.logf("%s %s: downloaded and verified", name, target)
	} else {
		c.logf("%s %s: rebuilt from the download cache", name, target)
	}
	return nil
}

// upToDate reports whether out is a gzip of exactly the pinned binary.
func upToDate(out string, art sidecar.Artifact) bool {
	f, err := os.Open(out) // #nosec G304 -- OutDir is the build's own directory
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	return sha256Exact(zr, art.Size) == art.SHA256
}

// archive returns the path of the verified archive in the download cache,
// downloading it when absent or damaged.
func (c *Config) archive(ctx context.Context, art sidecar.Artifact) (path string, downloaded bool, err error) {
	if err := os.MkdirAll(c.CacheDir, 0o750); err != nil {
		return "", false, err
	}
	path = filepath.Join(c.CacheDir, art.ArchiveSHA256+".archive")
	if hashOf(path, art.ArchiveSize) == art.ArchiveSHA256 {
		return path, false, nil
	}
	if err := c.download(ctx, art, path); err != nil {
		return "", false, err
	}
	return path, true, nil
}

// hashOf returns the SHA-256 of the file when it is exactly size bytes, else "".
func hashOf(path string, size int64) string {
	f, err := os.Open(path) // #nosec G304 -- CacheDir is the build's own directory
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	return sha256Exact(f, size)
}

// sha256Exact returns the SHA-256 of r when it holds exactly size bytes, else
// "". It reads one byte more than size at most.
func sha256Exact(r io.Reader, size int64) string {
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, size+1))
	if err != nil || n != size {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (c *Config) allow(host string) bool {
	if c.AllowHost != nil {
		return c.AllowHost(host)
	}
	return DefaultAllowHost(host)
}

// download fetches art into dest, retrying a transient fault (plan SF1 § 3).
// Every attempt verifies the pinned size and SHA-256 and writes through a
// temporary file, so a failed attempt leaves nothing and a retry can never
// let unverified bytes through.
func (c *Config) download(ctx context.Context, art sidecar.Artifact, dest string) error {
	u, err := url.Parse(art.URL)
	if err != nil {
		return err
	}
	if u.Scheme != "https" || !c.allow(u.Host) {
		return fmt.Errorf("%w: refusing to download %s: want https on an allowed host", errRefusedHost, art.URL)
	}
	ctx, cancel := context.WithTimeoutCause(ctx, downloadDeadline(art.ArchiveSize), errDeadlinePassed)
	defer cancel()
	wait, jitter := c.wait, c.jitter
	if wait == nil {
		wait = sleepCtx
	}
	if jitter == nil {
		jitter = fullJitter
	}
	client := c.client()
	for i := 0; ; i++ {
		err = c.downloadOnce(ctx, client, art, dest)
		if err == nil || i+1 >= retryAttempts || !transient(ctx, err) {
			return spent(ctx, err)
		}
		d := jitter(backoffBound(i))
		if se, ok := errors.AsType[*statusError](err); ok && se.retryAfter >= 0 {
			d = se.retryAfter
		}
		c.logf("%s: %v; retry %d of %d in %v", art.URL, err, i+1, retryAttempts-1, d.Round(time.Millisecond))
		if werr := wait(ctx, d); werr != nil {
			return spent(ctx, werr)
		}
	}
}

// client is c.Client with a redirect policy that keeps every hop on https and
// an allowed host, for at most maxRedirects hops.
func (c *Config) client() *http.Client {
	var client http.Client
	if c.Client != nil {
		client = *c.Client
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errTooManyRedirects
		}
		if req.URL.Scheme != "https" || !c.allow(req.URL.Host) {
			return fmt.Errorf("%w: %s", errRefusedHost, req.URL.Redacted())
		}
		return nil
	}
	return &client
}

// spent names the download deadline in err when it is what ended ctx.
func spent(ctx context.Context, err error) error {
	if err != nil && errors.Is(context.Cause(ctx), errDeadlinePassed) {
		return fmt.Errorf("%w: %w", errDeadlinePassed, err)
	}
	return err
}

// transportFault marks err as a fault of the transport, naming the low speed
// when it is what ended the attempt.
func transportFault(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), errTooSlow) {
		return fmt.Errorf("%w: %w: %w", errTransport, errTooSlow, err)
	}
	return fmt.Errorf("%w: %w", errTransport, err)
}

// progress reads the response body: it counts the bytes received for
// watchSpeed, and marks a read fault as the transport's.
type progress struct {
	ctx      context.Context
	body     io.Reader
	received *atomic.Int64
}

func (p *progress) Read(b []byte) (int, error) {
	n, err := p.body.Read(b)
	p.received.Add(int64(n))
	if err != nil && !errors.Is(err, io.EOF) {
		err = transportFault(p.ctx, err)
	}
	return n, err
}

func (c *Config) downloadOnce(ctx context.Context, client *http.Client, art sidecar.Artifact, dest string) error {
	ctx, cancel := context.WithCancelCause(ctx)
	var received atomic.Int64
	var watch sync.WaitGroup
	watch.Go(func() { watchSpeed(ctx, &received, cancel) })
	defer func() { cancel(nil); watch.Wait() }()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, art.URL, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := client.Do(req) // #nosec G107 G704 -- scheme and host are checked on every redirect and by download
	if err != nil {
		return transportFault(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		se := &statusError{url: art.URL, status: resp.Status, code: resp.StatusCode, retryAfter: -1}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			se.retryAfter = retryAfter(resp.Header.Get("Retry-After"), time.Now())
		}
		return se
	}

	root, err := os.OpenRoot(filepath.Dir(dest))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	h := sha256.New()
	// One byte more than pinned: a server that sends too much is caught
	// without filling the disk.
	body := io.TeeReader(io.LimitReader(&progress{ctx: ctx, body: resp.Body, received: &received}, art.ArchiveSize+1), h)
	return store.Write(root, filepath.Base(dest), body, store.WriteOptions{
		Perm: 0o600,
		Check: func(n int64) error {
			if n != art.ArchiveSize {
				return fmt.Errorf("%w: archive is %d bytes, pinned %d", ErrMismatch, n, art.ArchiveSize)
			}
			if got := hex.EncodeToString(h.Sum(nil)); got != art.ArchiveSHA256 {
				return fmt.Errorf("%w: archive sha256 %s, pinned %s", ErrMismatch, got, art.ArchiveSHA256)
			}
			return nil
		},
	})
}

// extract streams the archive member out of tar (which reads xz and gzip),
// verifies it against the pins and writes it gzip-compressed to out. tar only
// writes to its standard output: no path from the archive ever touches the
// file system.
func extract(ctx context.Context, archive, out string, art sidecar.Artifact) (err error) {
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	input, err := os.Open(archive) // #nosec G304 -- checksum-verified archive in the private build cache.
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	buffered := bufio.NewReader(input)
	magic, err := buffered.Peek(6)
	if err != nil {
		return err
	}
	var reader io.Reader
	if string(magic) == "\xfd7zXZ\x00" {
		reader, err = xz.NewReader(buffered)
	} else {
		reader, err = gzip.NewReader(buffered)
	}
	if err != nil {
		return fmt.Errorf("extract %s: %w", art.Member, err)
	}
	tr := tar.NewReader(reader)
	for {
		header, nextErr := tr.Next()
		if nextErr != nil {
			return fmt.Errorf("extract member %s: %w", art.Member, nextErr)
		}
		if header.Name == art.Member {
			if header.Typeflag != tar.TypeReg {
				return errors.New("archive member is not a regular file")
			}
			break
		}
	}
	// Level and header are fixed so the same input gives the same bytes. The
	// compressed bytes flow through a pipe into store.Write; the pinned size
	// and SHA-256 of the member are checked as it is drained, and a mismatch
	// ends the pipe with its error, so nothing is published.
	root, err := os.OpenRoot(filepath.Dir(out))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	pr, pw := io.Pipe()
	var wg sync.WaitGroup
	wg.Go(func() { pw.CloseWithError(compressMember(pw, tr, art)) })
	err = store.Write(root, filepath.Base(out), pr, store.WriteOptions{Perm: 0o600})
	_ = pr.Close() // frees the producer if Write stopped early
	wg.Wait()
	return err
}

// compressMember gzips the archive member read from member into w, verifying
// it against the pins. It does not close w.
func compressMember(w io.Writer, member io.Reader, art sidecar.Artifact) error {
	zw, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(zw, h), io.LimitReader(member, art.Size+1))
	switch {
	case copyErr != nil:
		return copyErr
	case n > art.Size:
		return fmt.Errorf("%w: %s is larger than the pinned %d bytes", ErrMismatch, art.Member, art.Size)
	case n != art.Size:
		return fmt.Errorf("%w: %s is %d bytes, pinned %d (not a regular file?)", ErrMismatch, art.Member, n, art.Size)
	case hex.EncodeToString(h.Sum(nil)) != art.SHA256:
		return fmt.Errorf("%w: %s does not match its pinned SHA-256", ErrMismatch, art.Member)
	}
	return zw.Close()
}
