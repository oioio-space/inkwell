package invite_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/internal/trust"
	ptrust "github.com/oioio-space/inkwell/protocol/trust"
)

// errStreamReset is what the ends of a pipe see once it is reset.
var errStreamReset = errors.New("stream reset")

// pipe is the host-to-joiner direction of a 2.0.0 stream: at most capacity bytes in flight, as a transport's flow
// control allows, each end's deadline counted on clock. Blocked calls poll, so that an Advance of the clock wakes them.
type pipe struct {
	clock    *clock
	buf      []byte
	rdl, wdl time.Time
	capacity int
	closed   bool // the host ended its side
	reset    bool
	mu       sync.Mutex
}

func (p *pipe) wait() { time.Sleep(time.Millisecond) }

// Write is the host's: it blocks while the pipe is full, until its deadline.
func (p *pipe) Write(b []byte) (int, error) {
	n := 0
	for n < len(b) {
		p.mu.Lock()
		switch {
		case p.reset:
			p.mu.Unlock()
			return n, errStreamReset
		case !p.wdl.IsZero() && !p.clock.Now().Before(p.wdl):
			p.mu.Unlock()
			return n, os.ErrDeadlineExceeded
		}
		if room := p.capacity - len(p.buf); room > 0 {
			k := min(room, len(b)-n)
			p.buf = append(p.buf, b[n:n+k]...)
			n += k
			p.mu.Unlock()
			continue
		}
		p.mu.Unlock()
		p.wait()
	}
	return n, nil
}

// Read is the joiner's: it blocks while the pipe is empty and open, until its deadline.
func (p *pipe) Read(b []byte) (int, error) {
	for {
		p.mu.Lock()
		switch {
		case len(p.buf) > 0:
			n := copy(b, p.buf)
			p.buf = p.buf[n:]
			p.mu.Unlock()
			return n, nil
		case p.reset:
			p.mu.Unlock()
			return 0, errStreamReset
		case p.closed:
			p.mu.Unlock()
			return 0, io.EOF
		case !p.rdl.IsZero() && !p.clock.Now().Before(p.rdl):
			p.mu.Unlock()
			return 0, os.ErrDeadlineExceeded
		}
		p.mu.Unlock()
		p.wait()
	}
}

func (p *pipe) inFlight() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.buf)
}

func (p *pipe) end(reset bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if reset {
		p.reset = true
	} else {
		p.closed = true
	}
}

// hostEnd is the host's side of a pipe.
type hostEnd struct{ *pipe }

func (h hostEnd) SetWriteDeadline(t time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.wdl = t
	return nil
}

// joinerEnd is the joiner's side of a 2.0.0 stream: its writes go to req, its reads come from the pipe, and its
// first read starts the host on the request written so far.
type joinerEnd struct {
	*pipe
	start func(req []byte)
	req   bytes.Buffer
	once  sync.Once
}

func (j *joinerEnd) Write(b []byte) (int, error) { return j.req.Write(b) }

func (j *joinerEnd) Read(b []byte) (int, error) {
	j.once.Do(func() { j.start(j.req.Bytes()) })
	return j.pipe.Read(b)
}

func (j *joinerEnd) SetReadDeadline(t time.Time) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.rdl = t
	return nil
}

func (*joinerEnd) SetWriteDeadline(time.Time) error { return nil }

// v1End is a joiner's stream on 1.0.0: its request goes to the host's Serve when it first reads.
type v1End struct {
	ctx  context.Context
	d    *direct
	in   bytes.Buffer
	out  *bytes.Reader
	once sync.Once
}

func (s *v1End) Write(b []byte) (int, error) { return s.in.Write(b) }

func (s *v1End) Read(b []byte) (int, error) {
	s.once.Do(func() {
		var resp bytes.Buffer
		req, err := frame.Read(&s.in, invite.MaxRequest)
		if body, ok := s.d.host.Serve(s.ctx, s.d.from, req); err == nil && ok {
			_ = frame.Write(&resp, body)
		}
		s.out = bytes.NewReader(resp.Bytes())
	})
	return s.out.Read(b)
}

func (*v1End) SetReadDeadline(time.Time) error  { return nil }
func (*v1End) SetWriteDeadline(time.Time) error { return nil }

// CallLobby serves the version d's host serves, if offered, as p2p.Node.CallLobby does.
func (d *direct) CallLobby(ctx context.Context, _ transport.PeerID, versions []transport.LobbyVersion, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error {
	served := transport.LobbyV1
	if d.host.Hybrid() || d.serve != nil {
		served = transport.LobbyV2
	}
	if !slices.Contains(versions, served) {
		return transport.ErrLobbyVersion
	}
	if served == transport.LobbyV1 {
		return exchange(served, &v1End{ctx: ctx, d: d})
	}
	serve := d.serve
	if serve == nil {
		serve = d.host.ServeV2
	}
	p := &pipe{clock: d.clock, capacity: 8 << 10}
	hctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	j := &joinerEnd{pipe: p, start: func(raw []byte) {
		go func() {
			defer close(done)
			req, err := frame.Read(bytes.NewReader(raw), invite.MaxRequest)
			p.end(err != nil || !serve(hctx, d.from, d.proven, req, hostEnd{p}))
		}()
	}}
	stop := context.AfterFunc(ctx, func() { p.end(true) })
	err := exchange(served, j)
	stop()
	cancel()
	p.end(true) // the stream ends with the exchange: a host still writing sees it reset
	j.once.Do(func() { close(done) })
	<-done
	return err
}

// answerLog is a 2.0.0 answer written to memory: each write is kept; failAt, if positive, makes the write of that
// index (from 0) fail without writing anything, as a cut stream would.
type answerLog struct {
	writes [][]byte
	failAt int
}

var errCut = errors.New("stream cut")

func (r *answerLog) Write(b []byte) (int, error) {
	if r.failAt > 0 && len(r.writes) == r.failAt {
		return 0, errCut
	}
	r.writes = append(r.writes, bytes.Clone(b))
	return len(b), nil
}

func (*answerLog) SetWriteDeadline(time.Time) error { return nil }

func (r *answerLog) bytes() []byte { return bytes.Join(r.writes, nil) }

// hybridProject is a project whose member list is hybrid, made by a new device through GenesisV3, and its host.
func hybridProject(t testing.TB) *project {
	t.Helper()
	dev := testDevice(t)
	g, id, err := ptrust.GenesisV3(dev, "Mon livre", "automerge:root")
	if err != nil {
		t.Fatal(err)
	}
	list := trust.NewV3(id)
	if err := list.Apply(g); err != nil {
		t.Fatal(err)
	}
	return projectOf(t, dev, list)
}

// member admits dev to p's hybrid list as a writer, under its own ML-DSA key.
func (p *project) member(t testing.TB, dev *identity.Device) {
	t.Helper()
	if _, err := p.list.IssueWith(p.admin, trust.Op{Kind: trust.OpAdd, Subject: dev.Public(), Role: trust.RoleWriter, Name: "m", Key: dev.MLDSAPublicKey()}); err != nil {
		t.Fatal(err)
	}
}

// requestV2 is the 2.0.0 request of kind for ticket tk (Redeem) or none (Ask), naming key.
func requestV2(kind invite.RequestKind, tk invite.AnyTicket, key []byte) []byte {
	r := invite.Request{Kind: kind, Name: "Bob"}
	if kind == invite.KindRedeem {
		r.Project, r.Secret = tk.Project, tk.Secret
	}
	return invite.RequestV2{Request: r, Key: key}.Encode()
}

func pinOf(key []byte) [32]byte { return sha256.Sum256(key) }
