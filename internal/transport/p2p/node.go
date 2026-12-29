// Package p2p is a [transport.Transport] over libp2p.
//
// A [Node] listens on QUIC-v1 (TLS 1.3 built in) and on TCP with Noise, as a
// fallback; WebTransport, WebRTC and WebSocket are left out because they
// serve browsers and only add attack surface. Identity is an Ed25519 key, and
// the [transport.PeerID] of a peer is its libp2p peer ID, so a connection is
// authenticated end to end: a peer cannot claim another's ID.
//
// Each side writes on one stream it opened itself and never reads from it
// (a one-way use of libp2p's two-way streams), and reads the streams the
// other side opened (the model of go-libp2p-pubsub). There is
// thus no arbitration when both peers open at once, messages keep their
// order per sender, and QUIC/yamux flow control backpressures a sender whose
// receiver is slow. Payloads travel as length-prefixed frames (see [frame.Write]).
//
// A peer is announced with a PeerUp once the outbound stream is open and
// [Options.Admit] accepts it, and with a single PeerDown once the last
// outbound stream is gone and the peer is no longer connected. When a
// connection is replaced by another one to the same peer, the stream is
// reopened without any event.
//
// # Bulk lane
//
// [Node.Bulk] is a second [transport.Transport] on its own protocol,
// [ProtocolBulk]: the same peers, announced at the same time, but separate
// streams and queues, so that large transfers (package blob) never hold back
// a message of the sync protocol.
//
// # Reachability
//
// With [Options.Relays], a node reserves a slot on a relay (see [RunRelay]),
// which makes it reachable from any network. [Node.Want] keeps chosen peers
// connected: it dials their last known addresses, then the address through the
// relay, which does not depend on the peer's current network, retrying with a
// backoff and at once when the node's own addresses change. A relayed link is
// upgraded to a direct one by hole punching, and the sync stream follows it
// without any event or lost frame ([Node.Links] tells which link a peer is on).
// With [Options.RelayOnly], a node never exposes its address: it accepts and
// dials circuits only.
//
//	n, err := p2p.New(ctx, key, p2p.Options{Relays: []string{relayAddr}})
//	if err != nil { /* … */ }
//	defer n.Close()
//	n.Want(map[transport.PeerID][]string{peer: lastKnownAddrs})
//	err = n.Connect(ctx, peer, addrs) // or dial by hand; addrs come from the peer's Addrs
package p2p

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/event"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/protocol"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/libp2p/go-libp2p/p2p/net/conngater"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	circuitproto "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	relayv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	"github.com/libp2p/go-libp2p/p2p/protocol/holepunch"
	"github.com/libp2p/go-libp2p/p2p/protocol/ping"
	libp2pquic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/quicreuse"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	"github.com/libp2p/go-libp2p/x/rate"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/quic-go/quic-go"
	"go.uber.org/fx"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	wire "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/directup"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

// ProtocolSync is the libp2p protocol of the unidirectional sync streams: the
// opener writes frames, the responder writes only its acceptance ACK (spec §8.7,
// protocol/syncack).
const ProtocolSync = "/inkwell/sync/2.0.0"

const (
	// memberTag protects the connections of admitted peers from the
	// connection manager.
	memberTag = "member"

	// Resource limits (see newNodeAdmission); the connection limits are spec §16.1's (protocol/limits.go).
	// syncStreamsPerDirection and bulkStreamsPerDirection bound the streams of one lane per peer and per direction
	// (spec §16.1, row « flux par pair et par sens »): one per connection of a passage (protocol.MaxConnectionsPerPeer),
	// whose session or move stream may each be in flight at once. Inbound, the order then admits only its places
	// (P-8, P-14) and refuses the others for capacity; the budget only bounds what is held before that, a stream
	// waiting for its connection's link proof included (§8.8.2). The two directions never share it: a stream the peer
	// holds open toward the node never takes the place of the node's own (crash and restart, held move).
	syncStreamsPerDirection = wire.MaxConnectionsPerPeer
	bulkStreamsPerDirection = wire.MaxConnectionsPerPeer
	memoryLimit             = 256 << 20
	fdLimit                 = 1024
	// maxPeerConns is libp2p's limit of connections per peer, which bounds the liveness proofs of P-15.
	maxPeerConns = 8
	// pingStreams are the /ipfs/ping/1.0.0 streams per peer and direction the rules need at once: a proof on
	// each connection but the newest (P-15), and one RTT ping (links.go).
	pingStreams = (maxPeerConns - 1) + 1

	// Connection manager watermarks: above high, connections of
	// unprotected peers are trimmed down to low.
	connLow  = 32
	connHigh = 64

	// writeTimeout is how long a write may go without progress before it
	// fails; it is re-armed each time a chunk of the frame is written, so the
	// time a frame takes is not bounded, only its stalls are.
	writeTimeout = frame.WriteIdle
	// openTimeout bounds opening an outbound stream and, for a sync stream,
	// reading its ACK (spec §8.7.4), and the responder's write of the ACK.
	openTimeout = syncack.Budget
	// upTimeout bounds how long an inbound stream waits for its peer to be
	// announced, counted from its ACK, before it is reset (rule P-10).
	upTimeout = syncack.UpWait
	// reorderWait bounds how long a new inbound stream waits for the one it
	// replaces to be read to its end, before it is read anyway (for sync
	// streams, syncack.ReorderWait, spec §8.7.3). It is long
	// because a slow consumer holds the old stream up, and only a stalled
	// sender should make it give up.
	reorderWait = time.Minute
	// msgOverhead is charged to the byte budget on top of each payload, so
	// floods of tiny frames are bounded too.
	msgOverhead = 64
	// maxBuffered bounds the received bytes waiting for Recv, across peers.
	maxBuffered = 256 << 20
)

// pace is the cadence of the resyncs asked of one peer (rule OB-6, spec §7.3 rules I and R).
type pace struct {
	// until is the earliest the next resync may run and last is when the previous one ran;
	// gap is the cadence the previous one set.
	until, last time.Time
	gap         time.Duration
	// timer is the resync that waits for until, at most one.
	timer *time.Timer
}

const (
	// minResyncGap is the cadence of the resyncs of a peer: once per 2 s, doubling at each
	// resync within resyncMemory of the last, up to maxBackoff (spec §7.3).
	minResyncGap = 2 * time.Second
	resyncMemory = 10 * time.Minute
	// maxResyncGap is the longest cadence (spec §7.3).
	maxResyncGap = time.Minute
)

// Options tunes a [Node]. The zero value listens on random ports and admits
// every peer.
type Options struct {
	// Admit, if not nil, says whether a peer may connect and be announced.
	// It is called when a connection is authenticated, when a peer connects
	// and for every inbound stream, from several goroutines, so it must be
	// fast, safe for concurrent use and must not call back into the Node.
	// Nil admits everyone, which is for tests only.
	Admit func(transport.PeerID) bool
	// ExpectMembers says the application tells the node who is a member, in the record of each expectation
	// ([Node.Expect], linkproof.Expect.Member), and keeps it as it changes: a project stream then runs only to a
	// peer whose record says so, read in the same step as its key (spec §8.8.10). Without it, Admit says who is a
	// member, which is for a node that is told no keys (tests).
	ExpectMembers bool
	// OnLinkStep, if not nil, receives what the link sampler saw of each link at
	// every step (once a second), from the sampler's goroutine, and every new
	// figure of a connection's probe (a figure step), from that probe's
	// goroutines: it must be safe for concurrent use and must not block. The
	// network-simulation build logs them. It never influences the node.
	OnLinkStep func(LinkStep)
	// wrapPeerstore, when set, wraps the node's peerstore before libp2p gets it: tests use it
	// to see and order the calls libp2p makes.
	wrapPeerstore func(peerstore.Peerstore) peerstore.Peerstore
	// extra is applied after the node's own libp2p options; tests use it to
	// run on a simulated network.
	extra []libp2p.Option
	// rewrite, if not nil, rewrites the advertised addresses; tests use it to
	// give a simulated node its public address.
	rewrite func([]ma.Multiaddr) []ma.Multiaddr
	// onDial, if not nil, is told of each dial attempt of a wanted peer, before
	// it starts; tests use it to check the order of the attempts.
	onDial func(peer.ID, []ma.Multiaddr)
	// skipAck, for TestPeerUpLatency only, announces a peer when its stream opens instead of after
	// its ACK (spec §8.7): the measurement's « without » half.
	skipAck bool
	// beforeAck, if not nil, is called by the responder of a sync stream once its checks accept it,
	// before it writes the ACK; false resets the stream instead. Tests use it to delay or refuse an
	// acceptance.
	beforeAck func(network.Conn) bool
	// afterAck, if not nil, is called by the responder of a sync stream right after it wrote the
	// ACK; tests use it to hold a handler there.
	afterAck func(network.Conn)
	// ackHold, if not nil, is called by the responder of an inbound stream of either ordered lane
	// (sync or bulk) once its checks accept it, right before it writes the ACK; tests use it to hold
	// a stream in its acceptance.
	ackHold func(lane string, s network.Stream)
	// afterAckLane, if not nil, is called by the responder of an inbound stream of either ordered lane
	// right after it wrote the ACK; tests use it to hold a handler there.
	afterAckLane func(lane string, c network.Conn)
	// quicReuse are extra options of the QUIC connection manager, after the node's own; tests use
	// them to put QUIC on a simulated network.
	quicReuse []quicreuse.Option
	// quicWindows, if not nil, replaces the QUIC initial stream and connection receive windows
	// (rule P-13); only the witness arm of the default windows uses it.
	quicWindows *[2]uint64
	// punch, if not nil, replaces the host's hole-punch call of the direct
	// upgrade; directDial, if not nil, replaces its direct dial; localReady,
	// if not nil, replaces the check of our /libp2p/dcutr handler;
	// failUpgrade, if not nil and true, makes a move of the session to a
	// direct connection fail at once, and failCircuitMove one to the circuit
	// H-15 keeps; onCall is told of each call the
	// upgrader starts. Tests use them (blocks HP1, P2PT1).
	punch           func(context.Context, peer.ID) error
	directDial      func(context.Context, peer.ID) error
	onCall          func(peer.ID, directup.Action)
	localReady      func() bool
	failUpgrade     func() bool
	failCircuitMove func() bool
	// onRound, if not nil, is told of the connection each DCUtR round the node initiates opens on (rule
	// H-20), and onProof of each liveness proof of rule P-15 that ends, with whether the peer answered.
	// Tests use them (block HP1c).
	onRound func(network.Conn)
	onProof func(c network.Conn, heard bool)
	// noAutoPunch, for tests that isolate the upgrader, turns libp2p's one-shot off (autoPunch); onAnswerDial is
	// told when the answerer of a DCUtR round starts its punch dial (tests of H-19, block HP1r2).
	noAutoPunch  bool
	onAnswerDial func(peer.ID)
	// admitObserve, if not nil, is told of each opening and handshake the admission layer decides on
	// (tests of block RF1).
	admitObserve func(admitEvent)
	// onRefused, if not nil, is told of each connection refused after its handshake (by the gater for QUIC, by the
	// stream security for TCP and circuits), with the reason (tests of blocks PQ1a and PQ1b).
	onRefused func(peer.ID, error)
	// onSecured, if not nil, is told of each TCP link and relay circuit the stream security accepted, with its TLS
	// state (tests of block PQ1b).
	onSecured func(peer.ID, tls.ConnectionState)
	// Relays are the relays to use, as multiaddrs ending in /p2p/<id>. With
	// at least one, the node reserves a slot on them so that peers can reach
	// it from any network, dials peers through them when it has no better
	// address, and tries to upgrade relayed links to direct ones (hole
	// punching) unless RelayOnly is set.
	Relays []string
	// Port is the UDP port of QUIC and the TCP port of the fallback. Zero
	// picks free ports.
	Port int
	// LAN starts the local network discovery (mDNS, service _inkwell._udp):
	// the node announces its identity and addresses on the local network and
	// lists the other nodes it sees (see [Node.Nearby]). If it cannot start,
	// the node works without it ([Node.LANError]).
	LAN bool
	// LANService is the mDNS service name used instead of [MDNSService], to
	// keep a group of nodes (tests) apart from the real network. Empty means
	// [MDNSService].
	LANService string
	// RelayOnly hides the node's address from the other people: it refuses
	// every connection that does not go through a relay (except to the
	// relays themselves), never dials a direct address and does not hole
	// punch. It needs at least one relay.
	RelayOnly bool
	// Book, if not nil, keeps the address book between runs: the addresses
	// the members announced, which [Node.Want] dials when it has none for a
	// peer (after a restart). It is loaded by New and saved as the book changes,
	// at most every 10 s, and by Close. Nil keeps the book in memory only. The
	// book records only peers that Admit accepts, and nothing in RelayOnly mode.
	Book BookStore
	// Scope, if not nil, names the project whose membership Admit checks now
	// (1 to 64 ASCII letters, digits, '-' or '_'; it may change, as the open
	// project does). The book belongs to the device: each entry lists the
	// projects its peer was seen a member of, and Drop removes only the current
	// one. Nil is a single unnamed project.
	Scope func() string
	// Log, if not nil, receives the diagnostics of the address book (counts
	// and categories) and the reason of each link refused after its handshake,
	// never an address or a peer ID. Nil discards them.
	Log *slog.Logger
	// LinkProof signs the node's link proof on each connection to another
	// node (spec §8.8): identity.Device.LinkProof. It is required.
	LinkProof LinkProver
	// afterExpectStore, if not nil, runs in Node.Expect once the expectation is stored and before the connections it
	// refuses are closed, under the lock the gates take: a test holds the step there (rule R-E3).
	afterExpectStore func()
	// afterRead, if not nil, runs once a lobby request or a frame of a lane is read, before it is delivered: a test
	// holds the read there while the expectation changes (rule R-E3).
	afterRead func(network.Conn)
	// beforeSettle, if not nil, runs once a proof verified, before its connection is settled as proven: a test holds
	// the end of a proof there while the expectation changes (rule R-E2).
	beforeSettle func(network.Conn)
	// linkProofTimeout, if positive, replaces D_proof (protocol.LinkProofTimeout); tests use it.
	linkProofTimeout time.Duration
}

// queued is an event with the byte budget to release once Recv returns it.
type queued struct {
	ev   transport.Event
	cost int
	// conn is the connection a message was read on, nil for the other events: the frames of a connection the node
	// closes by its rule are dropped (Node.dropQueued).
	conn network.Conn
}

// peerState is what a node knows about one libp2p peer. All fields are
// protected by Node.mu, except wsem.
type peerState struct {
	out  network.Stream // the stream we write on; nil while none is open
	wsem chan struct{}  // capacity 1: held while writing to out
	// The bulk lane's counterparts of out and wsem; see Bulk.
	bulkOut network.Stream
	bulkSem chan struct{}
	name    transport.PeerID
	id      peer.ID
	// connected: libp2p has at least one connection to the peer.
	connected bool
	// admitted: Options.Admit accepted the peer when it connected.
	admitted bool
	// opening: the outbound stream is being opened or its predecessor is releasing its slot.
	opening bool
	// up: PeerUp was announced and PeerDown has not been yet.
	up bool
	// parked is set when the peer refused the opening for membership (spec §8.7.4): no opening starts until
	// rearmLocked, and the park ends with the peer's last connection.
	parked bool
	// rearmGen counts the wake-ups of the peer (wakeLocked); an opening that began before the last one does not park.
	rearmGen uint64
	// upgrading: a goroutine is moving the outbound stream to a direct
	// connection (or off a duplicate circuit, rule H-15).
	upgrading bool
	// moveFails counts the moves abandoned since the schedule of rule H-21 last started over, and
	// moveTimer brings the next one (spec §8.6, H-21).
	moveFails int
	moveTimer *time.Timer
	// retiring holds the outbound streams that were replaced and are being drained: the one a move
	// replaced (the next move waits for its reset or the end of the sync ordering window, P-9, so
	// the peer holds at most two of our sync streams) and those a resync closed. A stream in it is
	// closed by its watcher, never reset: what was written to it must reach the peer.
	retiring map[network.Stream]struct{}
	// downs counts the PeerDowns announced for the peer.
	downs int
	// resyncOwed: a resync was asked while no stream was open; the next opening announces the
	// peer down, then up.
	resyncOwed bool
}

// retire adds s to the streams being drained.
func (ps *peerState) retire(s network.Stream) {
	if ps.retiring == nil {
		ps.retiring = make(map[network.Stream]struct{})
	}
	ps.retiring[s] = struct{}{}
}

// Node is a libp2p peer; it implements [transport.Transport].
type Node struct {
	h        host.Host
	adm      *admission      // the resource manager's admission layer (block RF1)
	ctx      context.Context // canceled by Close
	sub      event.Subscription
	addrSub  event.Subscription
	closeErr error
	cancel   context.CancelFunc
	done     chan struct{}
	wake     chan struct{} // capacity 1: "the queue may be non-empty"
	// chg is closed and replaced whenever a peerState changes, to wake the
	// goroutines that wait for one.
	chg    chan struct{}
	budget *frame.Budget
	peers  map[peer.ID]*peerState
	// syncLane is the ordered lane of the inbound sync streams (spec §8.7.3);
	// the bulk lane is the Bulk's. nextIn names the inbound streams of both.
	syncLane *lane
	nextIn   uint64
	// connWaits are the cancels of the contexts tied to a connection's life
	// (connContext), under mu.
	connWaits map[network.Conn]map[*context.CancelFunc]struct{}
	// identified are closed once the node has handled a connection's identify (see identifiedOn), under mu.
	identified map[network.Conn]*idWait
	// born is when the node started: the clock of the inbound orders.
	born time.Time
	// busyRefusals counts the inbound sync streams refused for capacity,
	// busyRetries the refusals for capacity read as an opener (P-8).
	busyRefusals, busyRetries atomic.Uint64
	// openings counts the session openings started (startOpenLocked), for the tests of the refusal for membership.
	openings atomic.Uint64
	// lmu guards stats, the link metrics. Order: mu, then lmu. lmu is a leaf:
	// nothing under it takes mu or calls into libp2p or QUIC.
	lmu   sync.Mutex
	stats map[peer.ID]*peerLink
	// probes runs the link probe on every QUIC connection.
	probes *probeSet
	stop   func() bool // stops the close-on-context-cancel hook; under mu
	// relays are the configured relays, never peers; circuit has the address
	// prefix that leads through each of them. Both are read-only.
	relays    map[peer.ID]peer.AddrInfo
	relayDown map[peer.ID]chan struct{}
	// reserved are the relays that currently hold a slot for this node, under mu.
	reserved map[peer.ID]bool
	notifee  *network.NotifyBundle
	// found are the nodes seen by mDNS; under mu.
	found map[peer.ID]nearbyEntry
	// openTimer closes the stranger window, see SetOpen; under mu.
	openTimer *time.Timer
	// bulk is the bulk lane, once Bulk was called; under mu.
	bulk *Bulk
	// lobbyV2 is the handler of lobby requests.
	lobbyV2 atomic.Pointer[LobbyV2Handler]
	// lan is the mDNS service, if started.
	lan io.Closer
	// book holds the addresses the members announced, see Options.Book;
	// heard has what each connected peer announced through identify, under mu.
	book  *addrBook
	heard map[peer.ID][]ma.Multiaddr
	// want is the set of peers to keep connected, and kick is closed and
	// replaced to make their dial loops retry at once. Both under mu.
	want map[peer.ID]*wanted
	// ps is the node's peerstore, which mirrors the keys of want (see addrGuard).
	ps *addrGuard
	// ups are the direct upgraders of the members the node holds a circuit with, wanted or not, and mup
	// the member loops of those it does not want (upgrade.go); under mu.
	ups   map[peer.ID]*upgrader
	mup   map[peer.ID]*memberDrive
	paced map[peer.ID]*pace // the cadence of the resyncs of each peer, see Resync; under mu
	// connecting counts, per peer, the calls of Connect in flight: a reason to keep an outbound direct
	// connection (H-19, see lateLink). Under mu.
	connecting map[peer.ID]int
	// lobbying counts, per peer, the lobby exchanges in progress, either way (rule IV-6). Under mu.
	lobbying map[peer.ID]int
	// allowed holds, per peer, until when [Node.Allow] lets it in, and the timer of that end. Under mu.
	allowed map[peer.ID]allowance
	kick    chan struct{}

	lanErr    error
	openUntil time.Time // under mu
	// wakeTokens and wakeAt are the bucket of mDNS wakes, see wakeTokenLocked;
	// under mu.
	wakeTokens float64
	wakeAt     time.Time

	local   transport.PeerID
	queue   []queued
	circuit []ma.Multiaddr
	opts    Options
	wg      sync.WaitGroup
	// dialWG counts the goroutines that dial, which Close waits for before it
	// closes the host: libp2p does not like to be closed under a dial.
	dialWG sync.WaitGroup
	// pgate is the punch gate of the direct upgrade, nil if the node may not
	// hole punch (no relay, or RelayOnly). hps runs the scoped exchanges.
	pgate *punchGate
	hps   atomic.Pointer[punchService]
	// proofs are the inputs of rule P-15, the superseded connections (supersede.go).
	proofs *proofSet
	// pub is the node's Ed25519 identity; prover signs its link proofs and refused tells of each link closed after
	// its handshake. All three are read-only.
	pub     ed25519.PublicKey
	prover  LinkProver
	refused func(peer.ID, error)
	log     *slog.Logger // never nil once New returns
	// lproofs are the link proofs of the node's connections (spec §8.8, linkproof.go), under lpMu, a leaf lock.
	// expects are the keys the node expects its peers to prove (Node.Expect, spec §8.8.10), and scoped the per-peer
	// figures of the rule, under the same lock (scope.go).
	lpMu    sync.Mutex
	lproofs map[network.Conn]*linkState
	lpSeq   uint64 // under lpMu: the age of the newest link state
	expects map[peer.ID]linkproof.Expect
	scoped  map[peer.ID]*scopeStat
	// lastActivity is the monotonic time since born plus one nanosecond. Zero
	// means the app counts as active until the first input.
	lastActivity atomic.Int64
	// direct are the node's own non-circuit addresses, as last announced (E8);
	// read and written by the address subscription's goroutine only.
	direct []ma.Multiaddr

	closeOnce sync.Once
	mu        sync.Mutex
	// closed is set by Close, under mu.
	closed bool
}

var _ transport.Transport = (*Node)(nil)

// New starts a node identified by key. Canceling ctx closes the node.
//
// The node listens on QUIC (IPv4 and IPv6) and TCP at o.Port. Its resources
// are bounded: 64 peers' worth of connections, 4 sync streams per peer, 256
// MiB of memory. It fails if o.Relays has an invalid address, or if
// o.RelayOnly is set without a relay.
func New(ctx context.Context, key ed25519.PrivateKey, o Options) (*Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	processBufferReporter.report(cmp.Or(o.Log, slog.New(slog.DiscardHandler)))
	if o.Port < 0 || o.Port > 65535 {
		return nil, fmt.Errorf("p2p: invalid port %d", o.Port)
	}
	if o.Port != 0 {
		if err := portFree(o.Port); err != nil {
			return nil, err
		}
	}
	relays, err := parseRelays(o.Relays)
	if err != nil {
		return nil, err
	}
	if o.RelayOnly && len(relays) == 0 {
		return nil, errors.New("p2p: RelayOnly needs at least one relay")
	}
	priv, err := privateKey(key)
	if err != nil {
		return nil, err
	}
	prover := o.LinkProof
	if prover == nil && testLinkProver != nil {
		prover = testLinkProver(key)
	}
	if prover == nil {
		return nil, errors.New("p2p: Options.LinkProof is required")
	}
	local, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("p2p: peer id: %w", err)
	}
	localName, ok := peerName(local)
	if !ok {
		return nil, fmt.Errorf("p2p: peer id %q is not valid", local)
	}
	rm, err := newNodeAdmission()
	if err != nil {
		return nil, err
	}
	rm.observe = o.admitObserve
	cm, err := connmgr.NewConnManager(connLow, connHigh)
	if err != nil {
		_ = rm.Close()
		return nil, fmt.Errorf("p2p: connection manager: %w", err)
	}
	base, err := conngater.NewBasicConnectionGater(nil)
	if err != nil {
		_ = rm.Close()
		_ = cm.Close()
		return nil, fmt.Errorf("p2p: connection gater: %w", err)
	}

	n := &Node{
		local:      localName,
		opts:       o,
		done:       make(chan struct{}),
		wake:       make(chan struct{}, 1),
		chg:        make(chan struct{}),
		budget:     frame.NewBudget(maxBuffered),
		peers:      make(map[peer.ID]*peerState),
		connWaits:  make(map[network.Conn]map[*context.CancelFunc]struct{}),
		identified: make(map[network.Conn]*idWait),
		born:       time.Now(),
		stats:      make(map[peer.ID]*peerLink),
		want:       make(map[peer.ID]*wanted),
		ups:        make(map[peer.ID]*upgrader),
		mup:        make(map[peer.ID]*memberDrive),
		connecting: make(map[peer.ID]int),
		lobbying:   make(map[peer.ID]int),
		allowed:    make(map[peer.ID]allowance),
		proofs:     newProofSet(),
		pub:        key.Public().(ed25519.PublicKey),
		prover:     prover,
		lproofs:    make(map[network.Conn]*linkState),
		expects:    make(map[peer.ID]linkproof.Expect),
		scoped:     make(map[peer.ID]*scopeStat),
		paced:      make(map[peer.ID]*pace),
		found:      make(map[peer.ID]nearbyEntry),
		heard:      make(map[peer.ID][]ma.Multiaddr),
		kick:       make(chan struct{}),
		relays:     relays,
		relayDown:  make(map[peer.ID]chan struct{}, len(relays)),
		reserved:   make(map[peer.ID]bool, len(relays)),
	}
	n.syncLane = &lane{
		name: "sync", orders: make(map[peer.ID]*inbound), budget: n.budget, maxCost: maxBuffered,
		pushLocked: func(ps *peerState, c network.Conn, payload []byte, cost int) {
			n.pushLocked(transport.Event{Kind: transport.Message, Peer: ps.name, Payload: payload}, cost, c)
		},
	}
	n.circuit = circuitPrefixes(relays)
	n.adm, rm.classify = rm, n.classOf
	if len(relays) > 0 && !o.RelayOnly {
		n.pgate = newPunchGate(n.member, time.Now())
		n.pgate.announced = n.announced
	}
	logger := cmp.Or(o.Log, slog.New(slog.DiscardHandler))
	n.book = newAddrBook(o.Book, local, time.Now(), logger)
	for id := range relays {
		n.relayDown[id] = make(chan struct{}, 1)
	}
	n.ctx, n.cancel = context.WithCancel(ctx)
	refused := logRefused(logger, o.onRefused)
	n.refused, n.log = refused, logger

	if n.ps, err = newAddrGuard(relays); err != nil {
		n.cancel()
		_ = rm.Close()
		_ = cm.Close()
		return nil, fmt.Errorf("p2p: peerstore: %w", err)
	}
	var ps peerstore.Peerstore = n.ps
	if o.wrapPeerstore != nil {
		ps = o.wrapPeerstore(ps)
	}
	opts := []libp2p.Option{
		libp2p.Identity(priv),
		libp2p.Peerstore(ps),
		libp2p.NoTransports,
		libp2p.Transport(libp2pquic.NewTransport),
		quicReuse(o),
		// No SO_REUSEPORT: with it, a second Inkwell on the machine binds the same TCP port and
		// the kernel spreads incoming connections between the two, so handshakes reach the
		// wrong process. A busy port must fail the bind, so the caller falls back to a free one.
		libp2p.Transport(tcp.NewTCPTransport, tcp.DisableReuseport()),
		security(refused, o.onSecured),
		muxer(),
		libp2p.ListenAddrStrings(
			fmt.Sprintf("/ip4/0.0.0.0/udp/%d/quic-v1", o.Port),
			fmt.Sprintf("/ip6/::/udp/%d/quic-v1", o.Port),
			fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", o.Port),
		),
		libp2p.ResourceManager(rm),
		libp2p.ConnectionManager(cm),
		libp2p.ConnectionGater(gate{BasicConnectionGater: base, admit: n.admitted, relays: relays, relayOnly: o.RelayOnly, wanted: n.member, punch: n.pgate, refused: refused}),
		libp2p.DisableMetrics(),
		// No black hole detector (rule H-18, ADR 0045): it refuses every new UDP (or IPv6) dial once fewer than
		// 5 of the last 100 succeeded, with no time expiry and whoever chose the addresses, so a member that
		// points the node at unreachable addresses would shut the honest direct upgrades of every peer. The
		// per-member and node-wide budgets of the punch gate bound the attempts it would have saved.
		libp2p.UDPBlackHoleSuccessCounter(nil),
		libp2p.IPv6BlackHoleSuccessCounter(nil),
	}
	opts = append(opts, reachabilityOptions(relays, o)...)
	opts = append(opts, o.extra...)
	if n.pgate != nil {
		opts = append(opts, n.punchServiceOption())
	}
	h, err := libp2p.New(opts...)
	if err != nil {
		n.cancel()
		_ = rm.Close()
		_ = cm.Close()
		_ = ps.Close() // libp2p closes it on some failures only; closing twice is harmless
		return nil, fmt.Errorf("p2p: start libp2p: %w", err)
	}
	n.h = h
	nw := h.Network()
	n.ps.net.Store(&nw)
	if err := n.startTransport(); err != nil {
		return nil, err
	}
	for _, ai := range relayList(relays) {
		n.dialWG.Go(func() { n.keepRelay(ai, n.relayDown[ai.ID]) })
	}
	n.wg.Go(n.sampleLinks)
	n.wg.Go(func() { n.book.run(n.ctx) })
	if o.LAN {
		n.lanErr = n.startLAN(o.LANService)
	}
	stop := context.AfterFunc(ctx, func() { _ = n.Close() })
	n.mu.Lock()
	n.stop = stop
	n.mu.Unlock()
	return n, nil
}

// startTransport subscribes to connection and address events and serves the host's streams.
func (n *Node) startTransport() error {
	h := n.h
	if n.pgate != nil {
		n.pgate.net.Store(networkPeers(h.Network()))
	}

	sub, err := h.EventBus().Subscribe([]any{
		new(event.EvtPeerConnectednessChanged), new(event.EvtPeerIdentificationCompleted), new(event.EvtPeerIdentificationFailed),
		new(event.EvtPeerProtocolsUpdated), new(event.EvtLocalProtocolsUpdated),
	})
	if err != nil {
		n.cancel()
		_ = h.Close()
		return fmt.Errorf("p2p: subscribe: %w", err)
	}
	n.sub = sub
	addrSub, err := h.EventBus().Subscribe(new(event.EvtLocalAddressesUpdated))
	if err != nil {
		n.cancel()
		_ = sub.Close()
		_ = h.Close()
		return fmt.Errorf("p2p: subscribe: %w", err)
	}
	n.addrSub = addrSub
	n.probes = newProbeSet(n.ctx, h, n.probeRoles, n.awaitProbe)
	n.probes.onFigure = n.opts.OnLinkStep
	n.fillRegister()
	n.notifee = &network.NotifyBundle{
		ConnectedF: func(_ network.Network, c network.Conn) {
			if n.lateLink(c) {
				_ = c.Close() // before the swarm accepts a stream on it (H-19)
				return
			}
			n.noteDial(c)
			n.linkProof(c)         // its proof starts before any stream of c is accepted (spec §8.8.2)
			n.supersedeRegister(c) // the older connections to its peer prove they live (P-15)
			n.probes.attach(c)
			n.fillAttach(c)
			n.onConn(c)
			if isCircuit(c.RemoteMultiaddr()) {
				n.memberUp(c.RemotePeer()) // a member the node does not want has an upgrader too (H-1)
				n.upEpoch(c)               // the peer restarted or moved: a new epoch, on c (H-20)
				n.autoPunch(c)
			}
		},
		DisconnectedF: func(_ network.Network, c network.Conn) {
			n.forgetLink(c)
			n.supersedeForget(c)
			n.identifyForget(c)
			n.connLost(c)
			n.probes.detach(c)
			n.onDisconn(c)
			if isCircuit(c.RemoteMultiaddr()) {
				n.upWake(c.RemotePeer()) // the roles may have changed (H-3, H-15)
			}
		},
	}
	h.Network().Notify(n.notifee)
	n.attachExisting()
	h.SetStreamHandler(ProtocolLinkProof, n.handleLinkProof)
	h.SetStreamHandler(ProtocolSync, n.held(scopeProject, n.handleStream))
	h.SetStreamHandler(ProtocolBulk, n.held(scopeProject, n.handleBulkStream))
	n.wg.Go(n.watchPeerEvents)
	n.wg.Go(n.watchAddressEvents)
	if s := n.hps.Load(); s != nil {
		n.wg.Go(s.serve)
	}
	return nil
}

func (n *Node) watchPeerEvents() {
	for _, p := range n.h.Network().Peers() { // connected before the subscription
		n.onConnected(p)
	}
	for ev := range n.sub.Out() {
		switch e := ev.(type) {
		case event.EvtPeerConnectednessChanged:
			n.onConnectedness(e)
		case event.EvtPeerIdentificationCompleted:
			n.onIdentified(e)
			n.identifyDone(e.Peer, e.Conn)
			n.upEvent(e.Peer, directup.E2)
		case event.EvtPeerIdentificationFailed:
			n.identifyDone(e.Peer, nil)
		case event.EvtPeerProtocolsUpdated:
			if slices.Contains(e.Added, holepunch.Protocol) {
				n.upEvent(e.Peer, directup.E3)
			}
		case event.EvtLocalProtocolsUpdated:
			if slices.Contains(e.Added, holepunch.Protocol) {
				n.upEventAll(directup.E4)
			}
		}
	}
}

func (n *Node) watchAddressEvents() {
	for ev := range n.addrSub.Out() { // the network changed: retry now
		n.kickAll()
		if e, ok := ev.(event.EvtLocalAddressesUpdated); ok && n.directChanged(e) {
			n.upEventAll(directup.E8)
		}
	}
}

// quicReuse is the node's QUIC connection manager (rule P-13, spec §16.1): the
// initial receive windows of every QUIC connection are QUICInitialStreamWindow
// per stream and QUICInitialConnectionWindow per connection, so that the
// streams of both ordered lanes it leaves unread never take the credit of the
// stream it reads, and the connection window is reserved with the resource
// manager when the connection opens. Otherwise it is libp2p's default manager.
func quicReuse(o Options) libp2p.Option {
	windows := [2]uint64{wire.QUICInitialStreamWindow, wire.QUICInitialConnectionWindow}
	if o.quicWindows != nil {
		windows = *o.quicWindows
	}
	return libp2p.QUICReuse(func(key quic.StatelessResetKey, token quic.TokenGeneratorKey, rm network.ResourceManager, life fx.Lifecycle, extra ...quicreuse.Option) (*quicreuse.ConnManager, error) {
		opts := []quicreuse.Option{
			quicreuse.VerifySourceAddress(rm.VerifySourceAddress),
			quicreuse.InitialReceiveWindows(windows[0], windows[1]),
			quicreuse.AccountInitialConnectionWindow(rm),
		}
		cm, err := quicreuse.NewConnManager(key, token, append(opts, extra...)...)
		if err != nil {
			return nil, err
		}
		life.Append(fx.StopHook(cm.Close))
		return cm, nil
	}, o.quicReuse...)
}

// newNodeAdmission returns the node's resource manager: the admission layer of spec §16.1 (block RF1,
// admission.go) over libp2p's, whose system and per-direction connection limits are the sum of what the
// layer admits (protocol.MaxNodeConnections: member connections, the relays' and the pending ones), so they
// never bind first. The other limits: the sync and bulk streams per peer and per direction, and 256 MiB of memory; libp2p's, scaled to that
// memory, and the bundled services (identify, ping, relay) keep their own, except the ping streams per peer,
// which the liveness proofs of rule P-15 need.
func newNodeAdmission() (*admission, error) {
	scaling := rcmgr.DefaultLimits
	libp2p.SetDefaultServiceLimits(&scaling)
	conns := rcmgr.ResourceLimits{
		Conns:         wire.MaxNodeConnections,
		ConnsInbound:  wire.MaxNodeConnections,
		ConnsOutbound: wire.MaxNodeConnections,
	}
	system := conns
	system.Memory = memoryLimit
	limits := rcmgr.PartialLimitConfig{
		System: system,
		// A connection is transient until its peer is set: the layer's pending ones, and an outbound one
		// briefly.
		Transient: conns,
		ProtocolPeer: map[protocol.ID]rcmgr.ResourceLimits{
			ProtocolSync: {
				Streams:         2 * syncStreamsPerDirection, // never binds first: the directions do not share it
				StreamsInbound:  syncStreamsPerDirection,
				StreamsOutbound: syncStreamsPerDirection,
			},
			ProtocolBulk: {
				Streams:         2 * bulkStreamsPerDirection,
				StreamsInbound:  bulkStreamsPerDirection,
				StreamsOutbound: bulkStreamsPerDirection,
			},
			ProtocolLobbyV2: { // spec §16.1, « salon 4 »: the bound the protocol publishes
				Streams:         2 * wire.LobbyStreams,
				StreamsInbound:  wire.LobbyStreams,
				StreamsOutbound: wire.LobbyStreams,
			},
			// The link probe (spec §16.1): per connection the host keeps one inbound and one
			// outbound stream, and the limit allows two connections to the peer, one of them still
			// closing.
			ProtocolProbe: probeStreamLimits(wire.LinkProbeInboundStreamsPerPeer, wire.LinkProbeOutboundStreamsPerPeer),
			// Sized by the rules that use /ipfs/ping/1.0.0, each way: P-15 (spec §8.7.4) holds at most one proof
			// per connection, never on the newest, so maxPeerConns - 1 at once, and the link sampler holds one RTT
			// ping per peer (links.go, claimPing). libp2p's own limit (3 outbound, 4 in all) is below that: it
			// refused proofs, which then gave no verdict and left a crashed peer's dead circuit open.
			ping.ID: {StreamsInbound: pingStreams, StreamsOutbound: pingStreams, Streams: 2 * pingStreams},
		},
	}
	inner, err := libp2pManager(limits.Build(scaling.Scale(memoryLimit, fdLimit)))
	if err != nil {
		return nil, fmt.Errorf("p2p: resource manager: %w", err)
	}
	return newAdmission(inner, nodeAdmitConfig()), nil
}

// libp2pManager is libp2p's resource manager with cfg, its per-IP connection limiter and its connection rate
// limiter switched off: the admission layer owns both (RF-1, RF-3, RF-5). Left on, they count every circuit
// under its relay's IP address (go-libp2p #2805), and an endpoint with no IP would share one /56 rate bucket
// (x/rate SubnetLimiter with a zero address).
func libp2pManager(cfg rcmgr.ConcreteLimitConfig) (network.ResourceManager, error) {
	unlimited := func(p string) []rcmgr.NetworkPrefixLimit {
		return []rcmgr.NetworkPrefixLimit{{Network: netip.MustParsePrefix(p), ConnCount: math.MaxInt}}
	}
	opts := []rcmgr.Option{
		rcmgr.WithNetworkPrefixLimit(unlimited("0.0.0.0/0"), unlimited("::/0")),
		rcmgr.WithConnRateLimiters(&rate.Limiter{}),
	}
	return rcmgr.NewResourceManager(rcmgr.NewFixedLimiter(cfg), opts...)
}

// peerName returns the PeerID of p, if it is valid.
func peerName(p peer.ID) (transport.PeerID, bool) {
	name := transport.PeerID(p.String())
	return name, transport.ValidPeerID(name)
}

// admitted reports whether p may connect: Options.Admit accepts it, or the
// window opened by [Node.SetOpen] is open.
func (n *Node) admitted(p peer.ID) bool {
	name, ok := peerName(p)
	if !ok {
		return false
	}
	return n.opts.Admit == nil || n.opts.Admit(name) || n.isOpen() || n.isAllowed(p)
}

// allowance is a window of [Node.Allow] for one peer.
type allowance struct {
	until time.Time
	timer *time.Timer
}

// isAllowed reports whether [Node.Allow] lets p in now.
func (n *Node) isAllowed(p peer.ID) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return time.Now().Before(n.allowed[p].until)
}

// Allow lets the authenticated peer who in until the given time, as [Node.SetOpen] does for every peer: a device that
// joins lets in the host it contacts, and no one else (rule IV-7). A zero or past time ends it, replacing any earlier
// one; at its end, who's connections are closed unless it is admitted otherwise or a lobby exchange with it is in
// progress (rule IV-6).
func (n *Node) Allow(who transport.PeerID, until time.Time) {
	p, ok := parseID(who)
	if !ok {
		return
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	if old := n.allowed[p]; old.timer != nil {
		old.timer.Stop()
	}
	delete(n.allowed, p)
	if d := time.Until(until); d > 0 {
		n.allowed[p] = allowance{until: until, timer: time.AfterFunc(d, func() { n.endAllow(p) })}
		n.mu.Unlock()
		return
	}
	n.mu.Unlock()
	n.endAllow(p)
}

// endAllow closes p's connections at the end of its window, unless the node closed.
func (n *Node) endAllow(p peer.ID) {
	if !n.isClosed() {
		n.closeStranger(p)
	}
}

// isOpen reports whether the stranger window is open.
func (n *Node) isOpen() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return time.Now().Before(n.openUntil)
}

// SetOpen lets in any authenticated peer, member or not, until the given time,
// instead of only the peers [Options.Admit] accepts: the invitation of a new
// person needs a stranger to connect and speak to the lobby (see
// [Node.HandleLobby]). A zero or past time closes the window, replacing any
// earlier one. When it closes, the connections of the peers that
// Options.Admit does not accept are closed. Without Options.Admit every peer
// is admitted already and the window has no effect.
func (n *Node) SetOpen(until time.Time) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	if n.openTimer != nil {
		n.openTimer.Stop()
		n.openTimer = nil
	}
	n.openUntil = until
	if d := time.Until(until); d > 0 {
		n.openTimer = time.AfterFunc(d, n.sweep)
		n.mu.Unlock()
		return
	}
	n.mu.Unlock()
	n.sweep()
}

// sweep closes the connections of the peers that are no longer admitted, but
// those with a lobby exchange in progress: its end closes them (rule IV-6).
func (n *Node) sweep() {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.wg.Add(1)
	n.mu.Unlock()
	defer n.wg.Done()
	for _, p := range n.h.Network().Peers() {
		n.closeStranger(p)
	}
}

// Local returns the node's identity.
func (n *Node) Local() transport.PeerID { return n.local }

// Addrs returns the addresses the node listens on, each ending with
// /p2p/<id> so that it is enough to dial the node. Addresses of a wildcard
// listener are expanded to each local interface. With relays, the addresses
// through them are included once a slot is reserved, even when the relay is on
// a private or loopback address; in RelayOnly mode they are the only ones, so
// there may be none yet.
func (n *Node) Addrs() []string {
	addrs := n.h.Addrs()
	// AutoRelay only advertises relays on public addresses; a node whose relay
	// is on a LAN (or the loopback interface) is still reachable through it,
	// so the address is built here.
	n.mu.Lock()
	for id := range n.reserved {
		for _, c := range circuitPrefixes(map[peer.ID]peer.AddrInfo{id: n.relays[id]}) {
			if !slices.ContainsFunc(addrs, c.Equal) {
				addrs = append(addrs, c)
			}
		}
	}
	n.mu.Unlock()
	if len(addrs) == 0 { // none yet, in RelayOnly mode before a relay is reserved
		return nil
	}
	mas, err := peer.AddrInfoToP2pAddrs(&peer.AddrInfo{ID: n.h.ID(), Addrs: addrs})
	if err != nil {
		return nil
	}
	out := make([]string, len(mas))
	for i, ma := range mas {
		out[i] = ma.String()
	}
	return out
}

// Connect connects to peer at addrs and returns once a connection is
// established; the PeerUp follows when the sync stream is open. An address
// may end with /p2p/<id> but need not; one naming another peer is an error.
// It succeeds at once if the peer is already connected.
func (n *Node) Connect(ctx context.Context, to transport.PeerID, addrs []string) error {
	id, ok := parseID(to)
	switch {
	case !ok:
		return fmt.Errorf("p2p: connect: %s is not a peer id", boundAddr(string(to)))
	case id == n.h.ID():
		return errors.New("p2p: connect: cannot connect to ourselves")
	}
	info := peer.AddrInfo{ID: id}
	for _, a := range addrs {
		ai, err := parseAddr(a, id)
		if err != nil {
			return fmt.Errorf("p2p: connect: address %s: %w", boundAddr(a), err)
		}
		info.Addrs = append(info.Addrs, ai.Addrs...)
	}
	if n.isClosed() {
		return transport.ErrClosed
	}
	n.mu.Lock()
	n.connecting[id]++
	n.mu.Unlock()
	defer n.connectDone(id)
	// The caller chose to try now (an invitation's retry, the window just opened):
	// a dial refused earlier must not refuse this one for minutes.
	n.forgetDialFailures(id)
	if err := n.connect(ctx, info); err != nil {
		// id, not to: parseID proved to is id's canonical form, and the decoded id's own base58 stays so
		// even if that check moves.
		return fmt.Errorf("p2p: connect to %s: %w", id, boundDial{err})
	}
	return nil
}

// connect is the node's call of the host's Connect (P2PT3-1): info's addresses stay in the
// peerstore's Addrs for the whole call, whatever identify sweeps meanwhile.
func (n *Node) connect(ctx context.Context, info peer.AddrInfo) error {
	defer n.ps.pin(info.ID, info.Addrs)()
	return n.h.Connect(ctx, info)
}

// connectDone ends a call of Connect to id, whatever its outcome.
func (n *Node) connectDone(id peer.ID) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.connecting[id]--; n.connecting[id] <= 0 {
		delete(n.connecting, id)
	}
}

// lateLink reports whether c is the late end of an upgrade attempt (rule H-19): an outbound direct connection
// to a peer that is not a relay, which the node, once the swarm registered c, neither holds a circuit to, nor
// wants, nor is connecting to on request. Whoever started the attempt (the upgrader's call, libp2p's one-shot on
// context.Background, the answerer's punch on the service's context), cancelling it does not stop a dial the
// swarm already made, nor can the connection be traced back to its dial (the swarm replaces the caller's
// context): the reasons to keep it are read here instead, after its registration and before the swarm accepts
// streams on it. Inbound connections are not checked: refusing a member is Admit's job. It takes mu and releases
// it before returning, so the caller closes c without it.
func (n *Node) lateLink(c network.Conn) bool {
	if c.Stat().Direction != network.DirOutbound || isCircuit(c.RemoteMultiaddr()) {
		return false
	}
	p := c.RemotePeer()
	n.mu.Lock()
	_, relay := n.relays[p]
	keep := relay || n.want[p] != nil || n.connecting[p] > 0
	n.mu.Unlock()
	return !keep && n.circuitTo(p) == nil
}

// errBadAddr stands for a ticket address that is not a multiaddr naming the peer; the library's parse error, which
// repeats the raw input, never enters the chain: the error's text goes to the logs and a ticket is not trusted
// (CWE-117; plan docs/plans/2026-12-23-rdv4-ticket-address-and-known-reasons.md).
var errBadAddr = errors.New("not a multiaddr that names the peer")

// boundAddr returns its argument — a ticket address, or any other string the ticket chose — quoted when it is
// printable ASCII without a blank and 1 to 255 bytes (every canonical multiaddr and peer id is), and otherwise a
// placeholder naming only the length, a number the client computes (spec §8.4.4's rule applied to the ticket).
func boundAddr(addr string) string {
	bounded := len(addr) > 0 && len(addr) <= 255
	for i := 0; bounded && i < len(addr); i++ {
		bounded = addr[i] >= '!' && addr[i] <= '~'
	}
	if !bounded {
		return fmt.Sprintf("(a value of %d bytes)", len(addr))
	}
	return strconv.Quote(addr)
}

// boundDial wraps a dial failure so that its text is one line the ticket cannot forge: each dialed address
// re-encoded from the parsed multiaddr through boundAddr and its cause reduced to a class from the error's type,
// never the dialer's own text; Unwrap keeps the typed chain (errors.Is, errors.As) intact.
type boundDial struct{ cause error }

func (e boundDial) Unwrap() error { return e.cause }

func (e boundDial) Error() string {
	var de *swarm.DialError
	if !errors.As(e.cause, &de) {
		return dialClass(e.cause)
	}
	parts := make([]string, 0, len(de.DialErrors)+1)
	for _, te := range de.DialErrors {
		parts = append(parts, boundAddr(te.Address.String())+" "+dialClass(te.Cause))
	}
	if len(parts) == 0 {
		parts = append(parts, dialClass(de.Cause))
	}
	if de.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("and %d more", de.Skipped))
	}
	return strings.Join(parts, ", ")
}

// dialClass is the closed class of a dial failure, from the error's type and never its text.
func dialClass(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "context canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context deadline exceeded"
	case errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case errors.Is(err, swarm.ErrNoTransport):
		return "no transport"
	default:
		return "failed"
	}
}

// parseAddr parses a multiaddr that is, or leads to, the peer id.
func parseAddr(s string, id peer.ID) (*peer.AddrInfo, error) {
	ai, err := peer.AddrInfoFromString(s)
	if err != nil {
		// No /p2p/ part: the address is the peer's.
		var err2 error
		if ai, err2 = peer.AddrInfoFromString(strings.TrimSuffix(s, "/") + "/p2p/" + id.String()); err2 != nil {
			return nil, errBadAddr // the parse error's text repeats the raw input (RDV4)
		}
	}
	if ai.ID != id {
		// The named peer is the ticket's choice: its base58 form can be any length (an identity multihash).
		return nil, fmt.Errorf("names peer %s, not %s", boundAddr(ai.ID.String()), id)
	}
	return ai, nil
}

// Drop closes the connections to peer and forgets what is known about it,
// including that it was wanted (see [Node.Want]). It is for revocation: revoke
// the peer in Options.Admit first, or it may reconnect at once. A revoked peer
// (Admit refuses it) is also removed from the address book for the current
// project (see [Options.Scope]), and the book is saved at once; a peer still
// admitted (dropped for a fault) keeps its entry. The peer's PeerDown follows
// as for any lost link.
func (n *Node) Drop(who transport.PeerID) {
	id, ok := parseID(who)
	if !ok || id == n.h.ID() {
		return
	}
	n.unwant(id)
	n.mu.Lock()
	n.forgetPaceLocked(id) // a removed peer is refused by Admit, and has no resync to run
	n.mu.Unlock()
	_ = n.h.Network().ClosePeer(id)
	n.forgetAddrs(id)
	if !n.member(id) && n.book.forget(id, n.scope()) {
		if !n.book.flush(time.Now(), false) { // not coalesced: the address leaves the disk now
			n.book.signal() // failed: run retries it
		}
	}
}

// Hangup closes the connections to peer, but unlike [Node.Drop] leaves it
// wanted and in the address book: a wanted peer is dialed again, as after any
// lost link. What libp2p knows of a peer that is not wanted is forgotten. It is
// for a peer that was dialed to be greeted and did not answer. The peer's
// PeerDown follows if it was announced.
func (n *Node) Hangup(who transport.PeerID) {
	id, ok := parseID(who)
	if !ok || id == n.h.ID() {
		return
	}
	n.mu.Lock()
	_, wanted := n.want[id]
	n.mu.Unlock()
	_ = n.h.Network().ClosePeer(id)
	if !wanted {
		n.forgetAddrs(id)
	}
}

// forgetAddrs removes what the peerstore holds of id.
func (n *Node) forgetAddrs(id peer.ID) {
	n.h.Peerstore().RemovePeer(id)
	n.h.Peerstore().ClearAddrs(id)
}

// Resync restarts the sync with peer on its open connection, as the failure of a write does (spec
// rule L): the outbound stream is closed gracefully, so that what was written to it reaches the
// peer, and replaced, and the peer is announced down, then up when the new stream opens. The peer
// stays connected and admitted, an invitation included: nothing is refused. The resyncs of a peer
// are paced (rule OB-6, spec §7.3): one is run at once, a later one waits until 2 s have passed
// since the previous, 4 s after that one, doubling up to a minute and back to 2 s after ten quiet
// minutes. It does not block: a resync asked while another waits is that one.
//
// It reports whether a PeerDown of the peer follows, or already happened since the ask: false for
// a peer the node does not know, for itself and for a closed node. With no stream open at the
// moment (it is being replaced), the next opening announces the peer down, then up.
func (n *Node) Resync(who transport.PeerID) bool {
	id, ok := parseID(who)
	return ok && n.resyncPeer(id)
}

// resyncPeer is Resync for a peer known by its ID.
func (n *Node) resyncPeer(id peer.ID) bool {
	if id == n.h.ID() {
		return false
	}
	n.mu.Lock()
	ps := n.peers[id]
	if n.closed || ps == nil {
		n.mu.Unlock()
		return false
	}
	p := n.paced[id]
	if p == nil {
		p = new(pace)
		n.paced[id] = p
	}
	now := time.Now()
	switch wait := p.until.Sub(now); {
	case p.timer != nil: // the one that waits covers this ask
		n.mu.Unlock()
	case ps.out == nil: // no stream to replace: the opening that follows is the restart
		ps.resyncOwed = ps.connected || ps.opening
		n.mu.Unlock()
		return ps.resyncOwed
	case wait > 0:
		downs := ps.downs
		p.timer = time.AfterFunc(wait, func() { n.paceFired(id, p, ps, downs) })
		n.mu.Unlock()
	default:
		p.claim(now)
		s := ps.out
		n.mu.Unlock()
		n.retireOut(ps, s)
	}
	return true
}

// claim records a resync run at now and sets the cadence of the next.
func (p *pace) claim(now time.Time) {
	switch {
	case p.gap == 0 || now.Sub(p.last) > resyncMemory:
		p.gap = minResyncGap
	default:
		p.gap = min(2*p.gap, maxResyncGap)
	}
	p.until, p.last = now.Add(p.gap), now
}

// paceFired runs the resync that waited for the end of p's cadence, unless the peer went down
// since it was asked (the webview started afresh then) or settled.
func (n *Node) paceFired(id peer.ID, p *pace, ps *peerState, downs int) {
	n.mu.Lock()
	if n.closed || n.paced[id] != p || p.timer == nil || n.peers[id] != ps || ps.downs != downs {
		n.mu.Unlock()
		return
	}
	p.timer = nil
	p.claim(time.Now())
	s := ps.out
	if s == nil { // being replaced: the opening that follows is the restart
		ps.resyncOwed = ps.connected || ps.opening
	}
	n.mu.Unlock()
	if s != nil {
		n.retireOut(ps, s)
	}
}

// forgetPaceLocked forgets the cadence of id, and the resync that waits. n.mu is held.
func (n *Node) forgetPaceLocked(id peer.ID) {
	if p := n.paced[id]; p != nil && p.timer != nil {
		p.timer.Stop()
	}
	delete(n.paced, id)
}

// retireOut replaces the outbound stream s of ps, closing it gracefully.
func (n *Node) retireOut(ps *peerState, s network.Stream) {
	n.lostOut(ps, s, false, true, false, true)
}

// Recv returns the next event, blocking until one arrives, ctx is done or
// the node is closed (then it returns [transport.ErrClosed]).
func (n *Node) Recv(ctx context.Context) (transport.Event, error) {
	for {
		n.mu.Lock()
		if n.closed {
			n.mu.Unlock()
			return transport.Event{}, transport.ErrClosed
		}
		if len(n.queue) > 0 {
			q := n.queue[0]
			n.queue[0] = queued{}
			n.queue = n.queue[1:]
			n.mu.Unlock()
			n.budget.Release(q.cost)
			return q.ev, nil
		}
		n.mu.Unlock()
		select {
		case <-n.wake:
		case <-n.done: // loop back to the closed check
		case <-ctx.Done():
			return transport.Event{}, ctx.Err()
		}
	}
}

// Peers returns the peers announced with a PeerUp and not yet with a
// PeerDown, sorted.
func (n *Node) Peers() []transport.PeerID {
	n.mu.Lock()
	defer n.mu.Unlock()
	peers := make([]transport.PeerID, 0, len(n.peers))
	for _, ps := range n.peers {
		if ps.up {
			peers = append(peers, ps.name)
		}
	}
	slices.Sort(peers)
	return peers
}

// Reserve takes size bytes of the node's receive budget, the one that bounds
// the events waiting for Recv, and reports whether they were free. The mux
// that reassembles fragments above the node charges its partial messages
// here, so that all memory held for incoming data counts against one budget.
// Give them back with [Node.Unreserve].
func (n *Node) Reserve(size int) bool { return n.budget.TryAcquire(size) }

// Unreserve gives back bytes taken with [Node.Reserve].
func (n *Node) Unreserve(size int) { n.budget.Release(size) }

// Close disconnects every peer, stops the node and waits for its goroutines.
// It is idempotent. Connected peers observe a PeerDown; this node's pending
// events are discarded.
func (n *Node) Close() error {
	n.closeOnce.Do(func() {
		n.mu.Lock()
		if n.stop != nil {
			n.stop()
		}
		n.closed = true
		if n.openTimer != nil {
			n.openTimer.Stop()
		}
		for id := range n.paced {
			n.forgetPaceLocked(id)
		}
		for _, ps := range n.peers {
			n.resetMoveLocked(ps) // no move after Close (H-21)
		}
		n.queue = nil
		if n.bulk != nil {
			n.bulk.queue = nil
			n.bulk.budget.Close()
		}
		n.changedLocked()
		n.mu.Unlock()
		close(n.done)
		n.cancel()
		n.proofs.close()
		if n.pgate != nil {
			n.pgate.close() // the rounds waiting for a slot return
		}
		n.dialWG.Wait()
		n.budget.Close()
		if n.lan != nil {
			_ = n.lan.Close()
		}
		_ = n.sub.Close()
		_ = n.addrSub.Close()
		n.h.Network().StopNotify(n.notifee)
		if err := n.h.Close(); err != nil {
			n.closeErr = fmt.Errorf("p2p: close: %w", err)
		}
		n.probes.close()
	})
	n.wg.Wait()
	return n.closeErr
}

func (n *Node) isClosed() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.closed
}

// pushLocked queues an event for Recv, with the byte budget it holds. The
// announcements of peers are also queued for the bulk lane.
func (n *Node) pushLocked(ev transport.Event, cost int, c network.Conn) {
	if n.closed {
		return
	}
	if n.bulk != nil && (ev.Kind == transport.PeerUp || ev.Kind == transport.PeerDown) {
		n.bulk.pushLocked(ev, 0, nil)
	}
	n.queue = append(n.queue, queued{ev: ev, cost: cost, conn: c})
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// changedLocked wakes the goroutines waiting for a peerState to change.
func (n *Node) changedLocked() {
	close(n.chg)
	n.chg = make(chan struct{})
}

// ErrPortBusy reports that the port asked for is taken; [New] with Port 0 picks
// a free one instead.
var ErrPortBusy = errors.New("p2p: port busy")

// portFree checks that port can be bound on TCP and UDP (IPv4) before libp2p
// starts: libp2p fails a busy listen only after starting its services, and
// does not stop all of them.
func portFree(port int) error {
	addr := fmt.Sprintf(":%d", port)
	l, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("%w: tcp %d: %w", ErrPortBusy, port, err)
	}
	_ = l.Close()
	c, err := net.ListenPacket("udp4", addr)
	if err != nil {
		return fmt.Errorf("%w: udp %d: %w", ErrPortBusy, port, err)
	}
	_ = c.Close()
	return nil
}

// probeStreamLimits is the resource-manager limit of the probe's streams per peer: in inbound and out
// outbound, the total their sum. Zero blocks the direction.
func probeStreamLimits(in, out int) rcmgr.ResourceLimits {
	limit := func(n int) rcmgr.LimitVal {
		if n == 0 {
			return rcmgr.BlockAllLimit
		}
		return rcmgr.LimitVal(n)
	}
	return rcmgr.ResourceLimits{Streams: limit(in + out), StreamsInbound: limit(in), StreamsOutbound: limit(out)}
}

// newRelayAdmission is the relay's resource manager: libp2p's default limits, with the link probe's limit (a
// relay answers its clients, 4 inbound streams per peer, and never opens a probe stream) and the relay
// service's (RF-7: 130 relay-service and hop/stop streams per peer and direction, a circuit's two and room for
// a reservation; 8 192 in all, two for each of 64 × 63 circuits), in the admission layer: 64 connections per
// IP address, where a peer of the relay's Allow list leaves the count at its handshake (RF-2, RF-7).
func newRelayAdmission() (*admission, error) {
	scaling := rcmgr.DefaultLimits
	libp2p.SetDefaultServiceLimits(&scaling)
	perPeer := rcmgr.ResourceLimits{
		Streams:         2 * wire.RelayServiceStreamsPerPeer,
		StreamsInbound:  wire.RelayServiceStreamsPerPeer,
		StreamsOutbound: wire.RelayServiceStreamsPerPeer,
	}
	all := rcmgr.ResourceLimits{
		Streams:         wire.RelayServiceStreams,
		StreamsInbound:  wire.RelayServiceStreams,
		StreamsOutbound: wire.RelayServiceStreams,
	}
	limits := rcmgr.PartialLimitConfig{
		// Each circuit is two streams at the relay, besides the clients' own.
		System:      rcmgr.ResourceLimits{Streams: 4 * wire.RelayServiceStreams, StreamsInbound: 2 * wire.RelayServiceStreams, StreamsOutbound: 2 * wire.RelayServiceStreams},
		Service:     map[string]rcmgr.ResourceLimits{relayv2.ServiceName: all},
		ServicePeer: map[string]rcmgr.ResourceLimits{relayv2.ServiceName: perPeer},
		Protocol:    map[protocol.ID]rcmgr.ResourceLimits{circuitproto.ProtoIDv2Hop: all, circuitproto.ProtoIDv2Stop: all},
		ProtocolPeer: map[protocol.ID]rcmgr.ResourceLimits{
			ProtocolProbe:              probeStreamLimits(wire.LinkProbeInboundStreamsPerPeer, 0),
			circuitproto.ProtoIDv2Hop:  perPeer,
			circuitproto.ProtoIDv2Stop: perPeer,
		},
	}
	inner, err := libp2pManager(limits.Build(scaling.AutoScale()))
	if err != nil {
		return nil, fmt.Errorf("p2p: relay resource manager: %w", err)
	}
	return newAdmission(inner, relayAdmitConfig()), nil
}

// attachExisting starts the per-connection services on the connections that were there before the
// notifee: the probe, in the server build the filler, and the record of rule P-15.
func (n *Node) attachExisting() {
	for _, c := range n.h.Network().Conns() {
		n.linkProof(c)
		n.probes.attach(c)
		n.fillAttach(c)
		n.supersedeRegister(c)
	}
}

// directChanged reports whether e changes the node's own non-circuit addresses (E8, iroh's « new
// candidates »), and records them; a change of relay addresses alone is not one.
func (n *Node) directChanged(e event.EvtLocalAddressesUpdated) bool {
	var now []ma.Multiaddr
	for _, u := range e.Current {
		if !isCircuit(u.Address) {
			now = append(now, u.Address)
		}
	}
	same := len(now) == len(n.direct) && !slices.ContainsFunc(now, func(a ma.Multiaddr) bool {
		return !slices.ContainsFunc(n.direct, a.Equal)
	})
	n.direct = now
	return !same
}
