package invite_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	ptrust "github.com/oioio-space/inkwell/protocol/trust"
)

func testDevice(tb testing.TB) *identity.Device {
	tb.Helper()
	root, err := os.OpenRoot(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = root.Close() })
	dev, err := identity.LoadOrCreate(root)
	if err != nil {
		tb.Fatal(err)
	}
	return dev
}

// peerOf is the test identity of a device: its key in hexadecimal.
func peerOf(dev *identity.Device) transport.PeerID {
	return transport.PeerID(hex.EncodeToString(dev.Public()))
}

func keyOf(id transport.PeerID) (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(string(id))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("not a test peer")
	}
	return b, nil
}

// withTimeout returns a context that ends with the test or after 30 s.
func withTimeout(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(t.Context(), 30*time.Second)
}

// clock is a controllable time source.
type clock struct {
	now time.Time
	mu  sync.Mutex
}

func newClock() *clock { return &clock{now: time.Unix(1_800_000_000, 0)} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// project is a project administered by its creator, with its host.
type project struct {
	admin *identity.Device
	list  *trust.List
	host  *invite.Host
	clock *clock
	// beforeIssue, if set, runs before each signature; an error fails it.
	beforeIssue func(trust.Op) error
	// issued counts the signatures.
	issued atomic.Int32
	// opened records the last window the host announced.
	opened struct {
		until time.Time
		mu    sync.Mutex
	}
}

func (p *project) openUntil() time.Time {
	p.opened.mu.Lock()
	defer p.opened.mu.Unlock()
	return p.opened.until
}

// newProject creates a project, administered by a new device, and its host.
func newProject(t testing.TB) *project {
	t.Helper()
	admin := testDevice(t)
	return projectOf(t, admin, nil)
}

// projectOf makes the host of list for dev; with a nil list, dev creates one.
func projectOf(t testing.TB, dev *identity.Device, list *trust.List) *project {
	t.Helper()
	if list == nil {
		g, id, err := ptrust.GenesisV3(dev, "Mon livre", "automerge:root")
		if err != nil {
			t.Fatal(err)
		}
		list = trust.NewV3(id)
		if err := list.Apply(g); err != nil {
			t.Fatal(err)
		}
	}
	p := &project{admin: dev, list: list, clock: newClock()}
	p.host = invite.NewHost(p.config())
	return p
}

// config is the host configuration of p, on its clock. Its Issue honours the deadline as the application's does,
// after p.beforeIssue, if set, ran.
func (p *project) config() invite.HostConfig {
	dev, list := p.admin, p.list
	return invite.HostConfig{
		List: list,
		Issue: func(tmpl trust.Op, ok func() error) (trust.Op, error) {
			if f := p.beforeIssue; f != nil {
				if err := f(tmpl); err != nil {
					return trust.Op{}, err
				}
			}
			if err := ok(); err != nil {
				return trust.Op{}, err
			}
			p.issued.Add(1)
			return list.IssueWith(dev, tmpl)
		},
		KeyOf:        keyOf,
		Addrs:        func() []string { return []string{"/ip4/127.0.0.1/udp/1/quic-v1/p2p/" + string(peerOf(dev))} },
		OnOpen:       func(until time.Time) { p.opened.mu.Lock(); p.opened.until = until; p.opened.mu.Unlock() },
		Now:          p.clock.Now,
		Self:         peerOf(dev),
		SelfKey:      dev.Public(),
		SelfBoundKey: dev.MLDSAPublicKey(),
		Machine:      "portable",
	}
}

// direct is a LobbyCaller that calls a host's ServeV2 in-process, as the network would: its streams run over a pipe
// whose deadlines count on clock, and the key proven on the link is proven. serve, if set, answers the requests
// instead of the host.
type direct struct {
	host   *invite.Host
	clock  *clock
	serve  func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool
	from   transport.PeerID
	proven []byte
	// hostKey is the key the host proves on the link of every stream (the joiner's view of it): what a call's gate is
	// given, as a transport gives it the key of the connection it is about to open the stream on.
	hostKey []byte
}

// joiner returns the side of dev that talks to p's host, proving dev's own ML-DSA key on the link.
func (p *project) joiner(dev *identity.Device, name string) invite.Joiner {
	d := &direct{host: p.host, from: peerOf(dev), proven: dev.MLDSAPublicKey(), hostKey: p.admin.MLDSAPublicKey(), clock: p.clock}
	return invite.Joiner{Caller: d, KeyOf: keyOf, Name: name, Self: dev.Public(), Key: dev.MLDSAPublicKey(), Now: p.clock.Now}
}

// hostWords is what a person types from the screen of p's host: the four words of its identity and key.
func (p *project) hostWords() string { return wordsOfHost(p, p.admin.MLDSAPublicKey()) }

// serveRaw answers one request of dev to p's host on 2.0.0, as dev's link proves its own key, and returns the bytes
// written and whether the stream was answered (not reset).
func serveRaw(ctx context.Context, p *project, dev *identity.Device, req invite.Request) ([]byte, bool) {
	key := dev.MLDSAPublicKey()
	ok, w := p.serveV2(ctx, dev, key, invite.RequestV2{Request: req, Key: key}.Encode())
	return w.bytes(), ok
}

// serve is [serveRaw] for the one-object answers (Hello, Refused) and the kind of a Welcome.
func serve(t *testing.T, p *project, dev *identity.Device, req invite.Request) (invite.Reply, bool) {
	t.Helper()
	b, ok := serveRaw(t.Context(), p, dev, req)
	if !ok {
		return invite.Reply{}, false
	}
	if len(b) > 0 && b[0] == byte(invite.ReplyWelcome) {
		return invite.Reply{Kind: invite.ReplyWelcome}, true
	}
	rep, err := invite.DecodeReply(b)
	if err != nil {
		t.Fatal(err)
	}
	return rep, true
}
