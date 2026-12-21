// RDV1 freeze guard: these tests are the block's executable specification, red on main until the fix; the gate runs
// them with -tags rdv1spec, and the implementation commit removes this line so that every suite runs them (gate
// criterion « structure »). The default suite and lint stay green meanwhile (plan, « Freeze »).

//go:build rdv1spec

package invite_test

// RDV1: the rendezvous client never follows a redirect of its WebSocket handshake (spec §8.4.1, « transport vers le
// serveur »; plan docs/plans/2026-12-21-rdv1-rendezvous-redirects.md). coder/websocket's Dial, given no HTTP client,
// uses http.DefaultClient and replaces its CheckRedirect by a wrapper that rewrites ws/wss to http/https and returns
// nil (dial.go, cloneWithDefaults), so net/http follows every redirect and its own ten-hop limit, kept for a nil
// CheckRedirect only (client.go, checkRedirect), never applies; checkURL checks only the URL inkwell was configured
// with. A rendezvous server
// (untrusted, spec §8.4.6) could then move the exchange to cleartext or to a server nobody configured. Each test pins
// the contract against our own API: the dial fails with ErrRendezvous and ErrRedirected, no request reaches the
// redirect's target, and the error carries no byte of the Location the server sent.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	p "github.com/oioio-space/inkwell/protocol/invite"

	"github.com/oioio-space/inkwell/internal/invite"
)

// redirectStatuses are the answers net/http follows (client.go, redirectBehavior): RFC 9110 §15.4.2-§15.4.4,
// §15.4.8, §15.4.9.
var redirectStatuses = []int{
	http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
	http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
}

// locMarker is in every Location the rig sends: an error that carries it carries what the server chose to say.
const locMarker = "rdv1-location-marker-5c1e"

// redirectRig is a rendezvous server whose handshake path /v1 answers status with a Location, beside a mailbox
// server at another origin (another port of the loopback). Each counts what it receives: first counts the requests
// for /v1, followed every request that reached anything else, on either server — each one a redirect followed.
type redirectRig struct {
	origin   string // ws:// URL of the handshake path, the URL inkwell is configured with
	target   string // host:port of the other origin
	first    atomic.Int32
	followed atomic.Int32
}

// newRedirectRig starts both servers; loc maps the rig to the Location the handshake path answers.
func newRedirectRig(t *testing.T, status int, loc func(r *redirectRig) string) *redirectRig {
	t.Helper()
	r := &redirectRig{}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.followed.Add(1)
		acceptThenClose(w, req)
	}))
	t.Cleanup(target.Close)
	r.target = strings.TrimPrefix(target.URL, "http://")
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1" {
			r.followed.Add(1)
			acceptThenClose(w, req)
			return
		}
		r.first.Add(1)
		w.Header().Set("Location", loc(r))
		w.WriteHeader(status)
	}))
	t.Cleanup(origin.Close)
	r.origin = "ws" + strings.TrimPrefix(origin.URL, "http") + "/v1"
	return r
}

// acceptThenClose plays a mailbox server that a followed redirect reaches: it completes the handshake, reads the bind
// and closes, so a client that followed fails fast instead of waiting for replies.
func acceptThenClose(w http.ResponseWriter, req *http.Request) {
	c, err := websocket.Accept(w, req, nil)
	if err != nil {
		return
	}
	defer func() { _ = c.CloseNow() }()
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	_, _, _ = c.Read(ctx) // the bind
	_ = c.Close(websocket.StatusNormalClosure, "")
}

// locations are the redirects a hostile rendezvous could answer, each refused alike: another origin in the scheme
// checkURL accepts on the loopback (so re-checking each hop would follow it), the same origin spelled http://
// (cleartext), a path of the same server (same origin, so neither scheme nor host tells it apart), and no Location at
// all (net/http then returns the 3xx without following: still a redirect answer, refused alike).
var locations = map[string]func(r *redirectRig) string{
	"other-origin-ws":   func(r *redirectRig) string { return "ws://" + r.target + "/" + locMarker },
	"other-origin-http": func(r *redirectRig) string { return "http://" + r.target + "/" + locMarker },
	"same-origin-path":  func(*redirectRig) string { return "/" + locMarker },
	"no-location":       func(*redirectRig) string { return "" },
}

// refused fails t unless err is a refused redirect (ErrRendezvous and ErrRedirected), the handshake path saw exactly
// one request and no request was followed.
func (r *redirectRig) refused(t *testing.T, err error) {
	t.Helper()
	switch {
	case err == nil:
		t.Error("the exchange went on, want the redirect refused")
	case !errors.Is(err, invite.ErrRendezvous) || !errors.Is(err, invite.ErrRedirected):
		t.Errorf("err = %v, want ErrRendezvous and ErrRedirected", err)
	}
	if n := r.first.Load(); n != 1 {
		t.Errorf("the handshake path saw %d requests, want 1", n)
	}
	if n := r.followed.Load(); n != 0 {
		t.Errorf("%d requests followed the redirect, want 0", n)
	}
}

// dialRig dials the rig's origin as dialMailbox does for an exchange, and closes a mailbox it got.
func dialRig(t *testing.T, r *redirectRig) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	m, err := invite.DialMailbox(ctx, r.origin, invite.AppID, "0123456789")
	if err == nil {
		invite.CloseMailbox(m)
	}
	return err
}

// RDV1-1 (spec §8.4.1): a rendezvous server that answers the handshake with any redirect net/http follows (301, 302,
// 303, 307, 308), to another origin over ws:// or http://, or to a path of its own, fails dialMailbox with
// ErrRendezvous and ErrRedirected, and no request reaches the redirect's target.
func TestRDV1_1RedirectRefused(t *testing.T) {
	for _, status := range redirectStatuses {
		for name, loc := range locations {
			t.Run(strconv.Itoa(status)+"/"+name, func(t *testing.T) {
				r := newRedirectRig(t, status, loc)
				r.refused(t, dialRig(t, r))
			})
		}
	}
}

// RDV1-2 (spec §8.4.1, §8.4.5): a redirect loop (the handshake path redirects to itself) is refused at its first
// answer, one request. Measured on coder/websocket 1.8.15 before the fix: not net/http's ten either, since Dial's own
// CheckRedirect replaces net/http's default and returns nil, the loop runs until the context ends (about 38 000
// requests a second on the loopback).
func TestRDV1_2RedirectLoopRefused(t *testing.T) {
	for _, status := range redirectStatuses {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			r := newRedirectRig(t, status, func(*redirectRig) string { return "/v1" })
			r.refused(t, dialRig(t, r))
		})
	}
}

// RDV1-3 (spec §8.4.4, the server's bytes do not cross the API, as DEP5-1 for a body): the refusal names the status
// but carries no byte of the Location the server sent.
func TestRDV1_3RefusalCarriesNoLocation(t *testing.T) {
	r := newRedirectRig(t, http.StatusFound, locations["other-origin-ws"])
	err := dialRig(t, r)
	r.refused(t, err)
	if err == nil {
		return
	}
	if msg := err.Error(); strings.Contains(msg, locMarker) || strings.Contains(msg, r.target) ||
		!strings.Contains(msg, strconv.Itoa(http.StatusFound)) {
		t.Errorf("err = %q, want the status %d and nothing of the Location", msg, http.StatusFound)
	}
}

// RDV1-5 (spec §8.4.1, guard): a Location that does not parse is not followed either and ends with ErrRendezvous.
// net/http parses the Location before it asks CheckRedirect (client.go, (*Client).do), so this answer never reaches
// the refusal: it fails the dial on its own, before and after the fix; ErrRedirected is not required of it (plan,
// « Residuals », RDV2).
func TestRDV1_5UnparsableLocationNotFollowed(t *testing.T) {
	for _, status := range redirectStatuses {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			r := newRedirectRig(t, status, func(r *redirectRig) string { return "http://[" + r.target + "/" + locMarker })
			err := dialRig(t, r)
			if !errors.Is(err, invite.ErrRendezvous) {
				t.Errorf("err = %v, want ErrRendezvous", err)
			}
			if n, m := r.first.Load(), r.followed.Load(); n != 1 || m != 0 {
				t.Errorf("handshake path %d requests, followed %d, want 1 and 0", n, m)
			}
		})
	}
}

// RDV1-4 (spec §8.4.1, the real path): an invitation by code, offered or fetched through a Wormhole configured with a
// redirecting rendezvous, ends with ErrRendezvous and ErrRedirected, and nothing reaches the redirect's target.
func TestRDV1_4WormholeRefusesRedirect(t *testing.T) {
	code := p.NewCode("7", [3]byte{1, 2, 3})
	for name, run := range map[string]func(ctx context.Context, w invite.Wormhole) error{
		"offer": func(ctx context.Context, w invite.Wormhole) error {
			_, done, err := w.Offer(ctx, sampleTicket())
			if err == nil {
				err = <-done
			}
			return err
		},
		"fetch": func(ctx context.Context, w invite.Wormhole) error {
			_, err := w.Fetch(ctx, code)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRedirectRig(t, http.StatusTemporaryRedirect, locations["other-origin-ws"])
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			r.refused(t, run(ctx, invite.Wormhole{RendezvousURL: r.origin}))
		})
	}
}
