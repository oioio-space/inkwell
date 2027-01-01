package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/obs"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/mux"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// DefaultPort is offered first to listen on, so the same port can be opened
// once in a firewall.
const DefaultPort = 7419

// homeEnv overrides the directory holding this machine's identity; each
// end-to-end instance gets its own.
const homeEnv = "INKWELL_HOME"

// Network settings read from the environment until the settings screen exists
// (stage 2, task 11); the end-to-end and network-simulation tests rely on them.
const (
	// relaysEnv lists the relays to use, as multiaddrs ending in /p2p/<id>,
	// separated by commas or spaces.
	relaysEnv = "INKWELL_RELAYS"
	// netEnv set to relayOnly hides this machine's address: it talks to the
	// others through a relay only.
	netEnv    = "INKWELL_NET"
	relayOnly = "relay-only"
)

// HomeDir returns the profile folder, which holds this machine's identity:
// $INKWELL_HOME or, by default, "inkwell" in the user's configuration
// directory. It is created, private to the user, when missing. The
// single-instance lock lives there (ADR 0037), so it is known before anything
// in it is opened.
func HomeDir() (string, error) {
	dir := os.Getenv(homeEnv)
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("locating configuration directory: %w", err)
		}
		dir = filepath.Join(base, "inkwell")
	}
	// #nosec G703 -- the path is the user's own choice (environment) or their config directory.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating %s: %w", dir, err)
	}
	return dir, nil
}

// OpenHome opens the profile folder of [HomeDir]. The caller closes the result.
func OpenHome() (*os.Root, error) {
	dir, err := HomeDir()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", dir, err)
	}
	return root, nil
}

// StartNode starts the network node of the device stored in home, listening
// on port, or on a free port when port is busy. Canceling ctx stops the node.
// The node admits every peer; [Start] restricts it to the project's members.
// The relays and the relay-only mode come from $INKWELL_RELAYS and
// $INKWELL_NET=relay-only; an invalid combination is an error, never a silent
// fall back to direct connections.
func StartNode(ctx context.Context, home *os.Root, port int) (*p2p.Node, error) {
	dev, err := identity.LoadOrCreate(home)
	if err != nil {
		return nil, fmt.Errorf("loading identity: %w", err)
	}
	return startNode(ctx, dev, netOptions(port))
}

// netOptions returns the network options that come from the environment
// (relays, relay-only mode) for a node listening on port.
func netOptions(port int) p2p.Options {
	return p2p.Options{
		Port:      port,
		Relays:    strings.FieldsFunc(os.Getenv(relaysEnv), func(r rune) bool { return r == ',' || r == ' ' }),
		RelayOnly: os.Getenv(netEnv) == relayOnly,
	}
}

func startNode(ctx context.Context, dev *identity.Device, o p2p.Options) (*p2p.Node, error) {
	withLinkStepLog(ctx, &o)
	o.LinkProof = dev.LinkProof // the device signs each link's proof (spec §8.8); its ML-DSA key stays in identity
	node, err := p2p.New(ctx, dev.Libp2pKey(), o)
	if err != nil && o.Port != 0 {
		o.Port = 0
		node, err = p2p.New(ctx, dev.Libp2pKey(), o)
	}
	if err != nil {
		return nil, fmt.Errorf("starting network: %w", err)
	}
	return node, nil
}

// Options tunes [Start]. The zero value is valid.
type Options struct {
	// Log receives the diagnostics, never payload bytes. Nil discards them.
	Log *slog.Logger
	// Project is the open project the node serves; it must stay open until
	// [Runtime.Close]. It is required.
	Project *project.Project
	// RendezvousURL is the Wormhole rendezvous server that carries the short
	// codes: empty for the public magic-wormhole server, [NoCodes] for none.
	RendezvousURL string
	// Port is offered first to listen on; zero picks a free one.
	Port int
	// LAN turns the local network discovery on (the setting "Découverte sur
	// le réseau local"): this device then announces itself on the local
	// network and sees the others that are visible.
	LAN bool
	// LANService is the mDNS service name, to keep a group of devices (tests)
	// apart from the real network; empty means the usual one.
	LANService string
	// ExportChoose asks the person where to save an exported PDF (see
	// [PreviewOptions.Choose]); nil turns the export off.
	ExportChoose func(name string) (string, error)
	// StatsChoose asks the person, in a native save dialog, where to export
	// the statistics (see [obs.Options.Choose]); nil turns that export off.
	StatsChoose func(name string) (string, error)
	// AfterChange is set when this process image was started by the restart of a project
	// change: [Session.StartupNotice] then says, once, how it went.
	AfterChange bool
	// CanRestart is set where the process can restart itself on the same folder: a take-over is
	// offered and accepted only there (residual R-8 of the PC1 plan).
	CanRestart bool
	// OnJoinRequests receives full snapshots of the requests waiting for this device to answer.
	OnJoinRequests func([]JoinRequest)
	// OnJoinRequestExpired receives a request nobody answered in time, once, as it leaves the waiting list.
	OnJoinRequestExpired func(JoinRequest)
}

// NoCodes as [Options.RendezvousURL] turns the short codes off: invitations
// are then the text only, and nothing is sent to a code server.
const NoCodes = "off"

// Runtime is a running node with the trust wiring of the local project.
type Runtime struct {
	// Node is the network node.
	Node *p2p.Node
	// Session is the service bound to the frontend.
	Session *Session
	// Repo is the transport for the bridge: the frames of the project's
	// members only (see [Wiring.Repo]).
	Repo transport.Transport
	// Files is the storage the store stream serves: the project, its
	// multi-file tree and its blobs (see [Files]).
	Files *Files
	// Preview compiles the project and streams the result to the webview.
	Preview *Preview
	// Bridge is drained by a project change before anything is written (rule N-16): the store
	// and net servers of the webview use it.
	Bridge *bridge.Drain
	// Stats is the service of the local statistics, bound to the frontend.
	Stats *StatsService

	wiring    *Wiring
	inv       *invites
	chg       *change
	cancel    context.CancelFunc
	files     sync.WaitGroup
	statsLoop sync.WaitGroup
	// closeStats writes the last minute's statistics and releases their store, once.
	closeStats func() error
	// closeBook releases the address book's directory, once the node is closed.
	closeBook func() error
}

// Start starts the node of the device stored in home and wires it to the open
// project o.Project, whose member list gets this device as its admin on the
// first run. Only the members of the project can connect, apart from the
// people who are being invited (see [Session.Invite] and [Session.SetVisible]).
// The member list is kept in the project folder (.inkwell/trust), and so is
// the project the device joins. Canceling ctx or calling [Runtime.Close] stops
// everything; home may be closed once Start returns, and o.Project must stay
// open until Close.
func Start(ctx context.Context, home *os.Root, o Options) (*Runtime, error) {
	dev, err := identity.LoadOrCreate(home)
	if err != nil {
		return nil, fmt.Errorf("loading identity: %w", err)
	}
	list, store, err := openTrust(o.Project, dev)
	if err != nil {
		return nil, fmt.Errorf("opening project: %w", err)
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	book, err := openAddrBook(home, log)
	if err != nil {
		return nil, errors.Join(err, store.close())
	}
	closeBook := sync.OnceValue(book.Close) // after the node, whose Close saves the book
	// What an unfinished join left beside this folder goes before anything else runs (rule J-4).
	joinFailed, err := recoverJoin(o.Project)
	if err != nil {
		log.Warn("removing what an unfinished join left", "err", err) // the next start tries again
	}
	adm := NewMembership(list)
	// A folder that waits for the document of a join reaches the inviter at the addresses of
	// its record; once linked, the node keeps them in its address book (rule J-1).
	if rec, ok := o.Project.PendingJoin(); ok && rec.Project == list.Project().String() {
		adm.hint(transport.PeerID(rec.Inviter), rec.Addrs)
	}
	exp := newExpectations(list)
	no := netOptions(o.Port)
	no.Admit, no.ExpectMembers, no.LAN, no.LANService, no.Book = adm.Allows, true, o.LAN, o.LANService, book
	no.Scope, no.Log = adm.Scope, log
	node, err := startNode(ctx, dev, no)
	if err != nil {
		return nil, errors.Join(err, store.close(), closeBook())
	}
	exp.attach(node) // the keys the list binds, from the first connection on (spec §8.8.10)
	w := Wire(ctx, node, dev, list, adm, WiringOptions{Log: log, Save: store.save, OnListChange: exp.refresh})
	// The blobs' lane, its bytes counted per link for the statistics like the channels'.
	bulk := mux.Counted(testBulk(node.Bulk()))
	files, err := NewFiles(o.Project, bulk, FilesOptions{
		Allowed: w.isActive, // an active member: connected, admitted, and not suspended
		Drop:    w.drop,
		Log:     log,
		Project: list.Project(),
		Blob:    blob.Options{MaxProject: testProjectQuota()},
	})
	if err != nil {
		return nil, errors.Join(err, w.Close(), store.close(), closeBook())
	}
	var c carrier
	if o.RendezvousURL != NoCodes {
		c = invite.Wormhole{RendezvousURL: o.RendezvousURL}
	}
	inv := newInvites(ctx, node, w, dev, list, store, c, log, o.OnJoinRequests, o.OnJoinRequestExpired)
	inv.exp = exp
	s := NewSession(node)
	s.inv = inv
	// A start that follows a return to this document followed no change of this folder: it has
	// no sentence to say (rule J-2).
	s.chg = newChange(o.AfterChange && !takeReturned(o.Project), o.CanRestart)
	s.chg.joinFailed.Store(joinFailed)
	inv.chg, inv.folder = s.chg, o.Project.Path()
	s.proj = o.Project
	fctx, cancel := context.WithCancel(ctx)
	// Acquire this process's snapshot lease and reclaim abandoned sessions at startup.
	_, _ = sourceSnapshotPool()
	meter := new(obs.Meter)
	pv := NewPreview(PreviewOptions{
		Snapshot: func(ctx context.Context) (SourceSnapshot, error) { return snapshotProject(ctx, o.Project) },
		Root:     o.Project.Path(),
		Text:     o.Project.OwnsText,
		Title:    func() string { return o.Project.Meta().Title },
		Choose:   o.ExportChoose,
		Log:      log,
		Meter:    meter,
	})
	files.SetOnWrite(pv.Changed)
	nm := newNetMeter(meter)
	// The local statistics live in the profile folder, outside the project (rule P-2); the
	// application works without them.
	st, err := obs.Open(home.Name(), obs.Options{Meter: meter, Choose: o.StatsChoose, Projects: func() []string { return []string{o.Project.Path()} }})
	if err != nil {
		log.Warn("opening the statistics", "err", err)
		st = nil
	}
	r := &Runtime{Node: node, Session: s, Repo: w.Repo(), Files: files, Preview: pv, Bridge: s.chg.drain, Stats: NewStatsService(st, func() []obs.LinkState { return w.linkStates(bulk) }), wiring: w, inv: inv, chg: s.chg, cancel: cancel, closeBook: closeBook}
	r.closeStats = func() error { return nil }
	if st != nil {
		r.closeStats = sync.OnceValue(st.Close)
		r.statsLoop.Go(func() { runStats(fctx, st, nm, func() []obs.LinkState { return w.linkStates(bulk) }, log) })
	}
	r.files.Go(func() {
		if err := files.Run(fctx); fctx.Err() == nil && !errors.Is(err, transport.ErrClosed) {
			log.Error("blob service stopped", "err", err)
		}
	})
	return r, nil
}

// Close stops the blob service, the wiring and the node. It is idempotent. A recorded project
// change is written here, once the wiring, the lobby, the invitation host, the joins and the blob
// service have stopped, and before the member-list store closes (rule N-13).
func (r *Runtime) Close() error {
	r.cancel()
	r.Preview.Close()
	r.files.Wait()
	r.statsLoop.Wait()
	serr := r.closeStats()
	werr := r.wiring.Close()
	r.inv.stop()
	ferr := r.Files.Close()
	cerr := r.inv.finishChange(r.chg)
	return errors.Join(serr, werr, ferr, cerr, r.inv.close(), r.closeBook()) // in this order
}
