package p2p

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	libp2pprotocol "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

// quiet is how long a vector step waits for a stream that the rule says is not served.
const quiet = 250 * time.Millisecond

// scriptStep is one event of a link_scope script (spec §8.8.10), as protocol/vectors/linkproof.json writes it.
type scriptStep struct {
	Op     string    `json:"op"`
	Conn   string    `json:"conn"`
	End    string    `json:"end"`
	Path   string    `json:"path"`
	Stream string    `json:"stream"`
	Kind   string    `json:"kind"`
	Dir    string    `json:"dir"`
	Bound  string    `json:"bound"`
	Pin    string    `json:"pin"`
	Expect any       `json:"expect"`
	Closed *[]string `json:"expect_closed"`
}

// scriptStream is a stream of a script: where it was opened, and its protocol.
type scriptStream struct {
	conn  string
	proto string
	s     network.Stream // the raw host's end, nil if it could not open one
}

// scriptRun plays one script on real nodes: L against raw hosts of P's identity, the key of an end S or Q being its
// holder's ML-DSA key.
type scriptRun struct {
	t       *testing.T
	r       *scopeRig
	keys    map[string]proofKey
	relay   *rawPeer
	conns   map[string]*sconn
	streams map[string]scriptStream
}

// TestLinkScopeVectorsOnNodes plays every link_scope script of the corpus on real nodes (spec §8.8.10): the verdict of
// each step is what the node does on real loopback connections, each script a subtest named by its id.
func TestLinkScopeVectorsOnNodes(t *testing.T) {
	data, err := vectors.FS.ReadFile("linkproof.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			ID      string       `json:"id"`
			Decoder string       `json:"decoder"`
			Events  []scriptStep `json:"events"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	sem := make(chan struct{}, 4) // four nodes at a time under the race detector
	n := 0
	for _, v := range doc.Vectors {
		if v.Decoder != "link_scope" {
			continue
		}
		n++
		t.Run(v.ID, func(t *testing.T) {
			t.Parallel()
			sem <- struct{}{}
			defer func() { <-sem }()
			run := newScriptRun(t, v.Events)
			for i, e := range v.Events {
				run.step(i+1, e)
			}
		})
	}
	if n != 20 {
		t.Errorf("%d link_scope scripts in the corpus, want 20", n)
	}
}

func newScriptRun(t *testing.T, events []scriptStep) *scriptRun {
	t.Helper()
	run := &scriptRun{
		t: t, conns: map[string]*sconn{}, streams: map[string]scriptStream{},
		keys: map[string]proofKey{"S": newProofKey(edKey(2)), "Q": newProofKey(edKey(2))},
	}
	ro := rigOptions{}
	for _, e := range events {
		if e.Op == "connect" && e.Path == "relay-server" {
			run.relay = newRawPeer(t, 2)
			ro.relayPeer = run.relay
		}
	}
	run.r = newScopeRig(t, ro)
	if run.relay != nil {
		run.r.setP(run.relay)
	} else {
		run.r.setP(newRawPeer(t, 2))
	}
	return run
}

func (run *scriptRun) fatalf(i int, e scriptStep, format string, args ...any) {
	run.t.Helper()
	run.t.Fatalf("step %d (%s %s): "+format, append([]any{i, e.Op, e.Conn}, args...)...)
}

func (run *scriptRun) step(i int, e scriptStep) {
	run.t.Helper()
	r, want := run.r, ""
	if s, ok := e.Expect.(string); ok {
		want = s
	}
	switch e.Op {
	case "connect":
		if e.Path == "relay-server" {
			run.conns[e.Conn] = r.connect(run.relay, true, false)
			return
		}
		raw := newRawPeer(run.t, 2)
		raw.k = run.keys[e.End]
		run.conns[e.Conn] = r.connect(raw, e.Path == "direct", false)
	case "lose":
		c := run.conns[e.Conn]
		_ = c.rc.Close()
		if !closedWithin(c.lc, closeWait) {
			run.fatalf(i, e, "the node did not see the connection lost")
		}
		for deadline := time.Now().Add(closeWait); len(r.L.h.Network().ConnsToPeer(r.p)) > 0 && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
	case "proof_end":
		c := run.conns[e.Conn]
		c.raw.proveQuietly(c.rc)
		r.awaitSettled(c)
		switch want {
		case "proven":
			if c.lc.IsClosed() || !r.L.linkProofVerified(c.lc) {
				run.fatalf(i, e, "the proof did not verify and keep the connection")
			}
		case "closed":
			if !closedWithin(c.lc, closeWait) {
				run.fatalf(i, e, "the connection is open after its proof")
			}
		}
	case "change":
		run.change(i, e)
	case "open":
		run.open(i, e, want)
	case "serve":
		s := run.streams[e.Stream]
		run.expectServed(i, e, want, s)
	case "attempt":
		c := run.conns[e.Conn]
		if want == "open" {
			if !r.awaitSession(c) {
				run.fatalf(i, e, "the session was not opened on the connection")
			}
		} else if !r.noSession(c, quiet) { // refused, or nothing owed
			run.fatalf(i, e, "a session runs on the connection, the script says %s", want)
		}
	case "dials":
		for _, c := range r.L.h.Network().ConnsToPeer(r.p) {
			if c.Stat().Direction == network.DirOutbound {
				run.fatalf(i, e, "the node dialed the peer")
			}
		}
		if f := r.L.figuresOf(r.p); f.dialsAfterPin != 0 {
			run.fatalf(i, e, "dials after the pin: %d", f.dialsAfterPin)
		}
	default:
		run.fatalf(i, e, "unknown operation")
	}
}

func (run *scriptRun) change(i int, e scriptStep) {
	r := run.r
	x := linkproof.Expect{Member: e.Bound != "none" && e.Bound != ""} // a key is bound to a member
	if k, ok := run.keys[e.Bound]; ok {
		x.Key = k.public()
	}
	if k, ok := run.keys[e.Pin]; ok {
		h := sha256.Sum256(k.public())
		x.KeySHA256 = h[:]
	}
	open := map[string]bool{}
	for name, c := range run.conns {
		open[name] = !c.lc.IsClosed()
	}
	r.setMember(x.Key != nil)
	r.L.Expect(r.name, x)
	if e.Closed == nil {
		return
	}
	closed := map[string]bool{}
	for _, name := range *e.Closed {
		closed[name] = true
	}
	for name, c := range run.conns {
		if open[name] && c.lc.IsClosed() != closed[name] {
			run.fatalf(i, e, "connection %s closed %v by the change, the script says %v", name, c.lc.IsClosed(), closed[name])
		}
	}
}

func (run *scriptRun) open(i int, e scriptStep, want string) {
	r, c := run.r, run.conns[e.Conn]
	if e.Kind == "probe" || e.Dir == "out" {
		ctx, cancel := context.WithTimeout(run.t.Context(), wait)
		defer cancel()
		var err error
		if e.Kind == "probe" {
			err = r.L.awaitProbe(ctx, c.lc)
		} else {
			err = r.L.awaitScoped(ctx, c.lc, map[string]scopeKind{"lobby": scopeLobby, "project": scopeProject}[e.Kind])
		}
		if (err == nil) != (want == "open") {
			run.fatalf(i, e, "the stream was judged %v, the script says %s", err, want)
		}
		return
	}
	proto := map[string]string{"lobby": scopeLobbyProtocol, "project": scopeProjectProtocol}[e.Kind]
	run.streams[e.Stream] = scriptStream{conn: e.Conn, proto: proto}
	st, err := newStreamOn(network.WithAllowLimitedConn(run.t.Context(), "test"), c.rc, libp2pprotocol.ID(proto))
	run.streams[e.Stream] = scriptStream{conn: e.Conn, proto: proto, s: st}
	if err != nil { // the connection is closed: nothing is served on it
		if want == "open" {
			run.fatalf(i, e, "the stream could not be opened: %v", err)
		}
		return
	}
	if want == "held" {
		if r.servedWithin(proto, c, quiet) {
			run.fatalf(i, e, "a stream that arrived during the proof was served at once")
		}
		return
	}
	run.expectServed(i, e, want, run.streams[e.Stream])
}

// expectServed checks that the stream s was served within the wait if want is open, and not served otherwise.
func (run *scriptRun) expectServed(i int, e scriptStep, want string, s scriptStream) {
	c := run.conns[s.conn]
	if want == "open" {
		if !run.r.servedWithin(s.proto, c, wait) {
			run.fatalf(i, e, "the stream was not served")
		}
		return
	}
	if s.s != nil { // the node ends a stream it refuses (reset) or serves (closed): once it did, it has decided
		_ = s.s.SetReadDeadline(time.Now().Add(wait))
		_, _ = io.Copy(io.Discard, s.s)
	}
	if run.r.servedWithin(s.proto, c, 0) {
		run.fatalf(i, e, "the stream was served, the script says %s", want)
	}
}
