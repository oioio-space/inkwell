package p2p

import (
	"crypto/rand"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/record"
	ma "github.com/multiformats/go-multiaddr"
)

// connectedness is a network that only answers Connectedness.
type connectedness struct {
	network.Network
	of map[peer.ID]network.Connectedness
}

func (c connectedness) Connectedness(p peer.ID) network.Connectedness { return c.of[p] }

// keyedPeer is a peer that can sign its own record.
type keyedPeer struct {
	id   peer.ID
	priv crypto.PrivKey
}

func newKeyedPeer(t *testing.T) keyedPeer {
	t.Helper()
	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return keyedPeer{id, priv}
}

// writeFunc writes p's address addr with ttl through one of the guard's address-inserting methods.
type writeFunc func(t *testing.T, g *addrGuard, p keyedPeer, addr ma.Multiaddr, ttl time.Duration)

func addAddr(_ *testing.T, g *addrGuard, p keyedPeer, addr ma.Multiaddr, ttl time.Duration) {
	g.AddAddr(p.id, addr, ttl)
}

func addAddrs(_ *testing.T, g *addrGuard, p keyedPeer, addr ma.Multiaddr, ttl time.Duration) {
	g.AddAddrs(p.id, []ma.Multiaddr{addr}, ttl)
}

func setAddr(_ *testing.T, g *addrGuard, p keyedPeer, addr ma.Multiaddr, ttl time.Duration) {
	g.SetAddr(p.id, addr, ttl)
}

func setAddrs(_ *testing.T, g *addrGuard, p keyedPeer, addr ma.Multiaddr, ttl time.Duration) {
	g.SetAddrs(p.id, []ma.Multiaddr{addr}, ttl)
}

// consumePeerRecord writes addr through p's signed peer record; Seq grows with time, so a record
// sealed later is never stale. It may run off the test's goroutine, so it reports with Error.
func consumePeerRecord(t *testing.T, g *addrGuard, p keyedPeer, addr ma.Multiaddr, ttl time.Duration) {
	t.Helper()
	env, err := record.Seal(peer.PeerRecordFromAddrInfo(peer.AddrInfo{ID: p.id, Addrs: []ma.Multiaddr{addr}}), p.priv)
	if err == nil {
		_, err = g.ConsumePeerRecord(env, ttl)
	}
	if err != nil {
		t.Error(err)
	}
}

// checkGuardPolicy proves P2PT2-3 for the write methods ws: the node's peerstore drops a write of a
// peer's addresses only when its TTL is RecentlyConnectedAddrTTL (identify's record after the last
// disconnect; the peerstore cannot tell who wrote it) and the peer is not wanted, not a relay and not
// connected; every write with another TTL, and every write for a wanted, relay or connected peer, is kept.
func checkGuardPolicy(t *testing.T, ws map[string]writeFunc) {
	t.Helper()
	stranger, wanted, relay, conn, limited := newKeyedPeer(t), newKeyedPeer(t), newKeyedPeer(t), newKeyedPeer(t), newKeyedPeer(t)
	g, err := newAddrGuard(map[peer.ID]peer.AddrInfo{relay.id: {ID: relay.id}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	var nw network.Network = connectedness{of: map[peer.ID]network.Connectedness{conn.id: network.Connected, limited.id: network.Limited}}
	g.net.Store(&nw)
	g.setWanted(wanted.id, true)
	addr := ma.StringCast("/ip4/1.2.3.4/udp/4001/quic-v1")
	for _, tc := range []struct {
		name string
		p    keyedPeer
		ttl  time.Duration
		kept bool
	}{
		{"RecentlyConnectedAddrTTL write for an unwanted stranger", stranger, peerstore.RecentlyConnectedAddrTTL, false},
		{"temporary address of a stranger (a dial)", stranger, peerstore.TempAddrTTL, true},
		{"connected address of a stranger", stranger, peerstore.ConnectedAddrTTL, true},
		{"permanent address of a stranger", stranger, peerstore.PermanentAddrTTL, true},
		{"RecentlyConnectedAddrTTL write for a wanted peer", wanted, peerstore.RecentlyConnectedAddrTTL, true},
		{"RecentlyConnectedAddrTTL write for a relay", relay, peerstore.RecentlyConnectedAddrTTL, true},
		{"RecentlyConnectedAddrTTL write for a connected peer", conn, peerstore.RecentlyConnectedAddrTTL, true},
		{"RecentlyConnectedAddrTTL write for a peer on a limited link", limited, peerstore.RecentlyConnectedAddrTTL, true},
	} {
		for method, write := range ws {
			g.ClearAddrs(tc.p.id)
			write(t, g, tc.p, addr, tc.ttl)
			if got := len(g.Addrs(tc.p.id)) == 1; got != tc.kept {
				t.Errorf("%s (%s): kept = %t, want %t", tc.name, method, got, tc.kept)
			}
		}
	}
}

// TestP2PT2_3GuardDropsOnlyRecentlyConnectedWrites proves P2PT2-3 for AddAddr and AddAddrs
// (checkGuardPolicy).
func TestP2PT2_3GuardDropsOnlyRecentlyConnectedWrites(t *testing.T) {
	checkGuardPolicy(t, map[string]writeFunc{"AddAddr": addAddr, "AddAddrs": addAddrs})
}

// TestP2PT2_3GuardPolicySetAddr proves P2PT2-3 for SetAddr (checkGuardPolicy), which pstoremem
// answers by its own SetAddrs, not the guard's.
func TestP2PT2_3GuardPolicySetAddr(t *testing.T) {
	checkGuardPolicy(t, map[string]writeFunc{"SetAddr": setAddr})
}

// TestP2PT2_3GuardPolicySetAddrs proves P2PT2-3 for SetAddrs (checkGuardPolicy), which inserts an
// address it does not hold.
func TestP2PT2_3GuardPolicySetAddrs(t *testing.T) {
	checkGuardPolicy(t, map[string]writeFunc{"SetAddrs": setAddrs})
}

// TestP2PT2_3GuardPolicyConsumePeerRecord proves P2PT2-3 for ConsumePeerRecord (checkGuardPolicy),
// which inserts the addresses of a signed record.
func TestP2PT2_3GuardPolicyConsumePeerRecord(t *testing.T) {
	checkGuardPolicy(t, map[string]writeFunc{"ConsumePeerRecord": consumePeerRecord})
}

// certifiedPeerstore is the inner peerstore the guard embeds.
type certifiedPeerstore interface {
	peerstore.Peerstore
	peerstore.CertifiedAddrBook
}

// heldWrite is the peerstore under the guard: its first address-inserting write is held between the
// guard's decision and the write itself, the window identify's write and the node's cleanup race in.
type heldWrite struct {
	certifiedPeerstore
	at, release chan struct{}
}

func (h *heldWrite) hold() {
	close(h.at)
	<-h.release
}

func (h *heldWrite) AddAddrs(p peer.ID, addrs []ma.Multiaddr, ttl time.Duration) {
	h.hold()
	h.certifiedPeerstore.AddAddrs(p, addrs, ttl)
}

func (h *heldWrite) SetAddrs(p peer.ID, addrs []ma.Multiaddr, ttl time.Duration) {
	h.hold()
	h.certifiedPeerstore.SetAddrs(p, addrs, ttl)
}

func (h *heldWrite) ConsumePeerRecord(env *record.Envelope, ttl time.Duration) (bool, error) {
	h.hold()
	return h.certifiedPeerstore.ConsumePeerRecord(env, ttl)
}

// waitingFor reports whether a goroutine running fn is parked on a sync.Mutex.
func waitingFor(fn string) bool {
	buf := make([]byte, 1<<20)
	for g := range strings.SplitSeq(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
		if strings.Contains(g, "[sync.Mutex.Lock") && strings.Contains(g, fn) {
			return true
		}
	}
	return false
}

// checkWriteAtomicWithClear proves P2PT2-1's atomicity for write: a RecentlyConnectedAddrTTL write
// the guard let through (the peer still connected when it decided) and the node's ClearAddrs are
// one or the other first, never interleaved. The write is held after the guard's decision and
// before the peerstore write; the peer disconnects and the node clears; the clear must wait for
// the write, so the peerstore ends empty. Interleaved, the clear runs first and the write brings
// the address back.
func checkWriteAtomicWithClear(t *testing.T, write writeFunc) {
	t.Helper()
	s := newKeyedPeer(t)
	g, err := newAddrGuard(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	held := &heldWrite{certifiedPeerstore: g.Peerstore.(certifiedPeerstore), at: make(chan struct{}), release: make(chan struct{})}
	g.Peerstore, g.CertifiedAddrBook = held, held
	var up network.Network = connectedness{of: map[peer.ID]network.Connectedness{s.id: network.Connected}}
	g.net.Store(&up)

	written := make(chan struct{})
	go func() {
		defer close(written)
		write(t, g, s, ma.StringCast("/ip4/1.2.3.4/udp/4001/quic-v1"), peerstore.RecentlyConnectedAddrTTL)
	}()
	release := sync.OnceFunc(func() { close(held.release) })
	defer func() { release(); <-written }() // no writer stays parked when the test stops early
	select {
	case <-held.at:
	case <-time.After(10 * time.Second):
		t.Fatal("the guard never let the connected peer's write through: the test's ordering is stale")
	}
	var down network.Network = connectedness{} // the peer is gone, as after ClosePeer
	g.net.Store(&down)
	cleared := make(chan struct{})
	go func() { g.ClearAddrs(s.id); close(cleared) }()
	for deadline := time.Now().Add(10 * time.Second); !waitingFor("(*addrGuard).ClearAddrs"); {
		select {
		case <-cleared:
			release()
			<-written
			t.Fatalf("the node's ClearAddrs ran between the guard's decision and its write; the peerstore then holds %v (P2PT2-1)", g.Addrs(s.id))
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the node's ClearAddrs neither ran nor waited for the guard: the test's ordering is stale")
		}
		runtime.Gosched()
	}
	release()
	<-written
	<-cleared
	if got := g.Addrs(s.id); len(got) != 0 {
		t.Errorf("after the node's ClearAddrs the peerstore holds %v, want nothing (P2PT2-1)", got)
	}
}

// TestP2PT2_1GuardWriteAtomicWithClear proves P2PT2-1's atomicity for AddAddrs (checkWriteAtomicWithClear).
func TestP2PT2_1GuardWriteAtomicWithClear(t *testing.T) {
	checkWriteAtomicWithClear(t, addAddrs)
}

// TestP2PT2_1GuardSetAddrsAtomicWithClear proves P2PT2-1's atomicity for SetAddrs (checkWriteAtomicWithClear).
func TestP2PT2_1GuardSetAddrsAtomicWithClear(t *testing.T) {
	checkWriteAtomicWithClear(t, setAddrs)
}

// TestP2PT2_1GuardConsumePeerRecordAtomicWithClear proves P2PT2-1's atomicity for ConsumePeerRecord
// (checkWriteAtomicWithClear).
func TestP2PT2_1GuardConsumePeerRecordAtomicWithClear(t *testing.T) {
	checkWriteAtomicWithClear(t, consumePeerRecord)
}
