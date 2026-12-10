package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
)

// Block PQ1d2c6 (spec §8.9.6 AV-1 to AV-4): the device that joins types the host's four words and compares them with the
// words of the connection before it sends anything.

// hostWordsOf is what a person types from the screen of the host runtime: its own four words (spec §8.9.6, AV-4).
func hostWordsOf(t testing.TB, host *Runtime) string {
	t.Helper()
	w, err := host.Session.OwnWords()
	if err != nil {
		t.Fatal(err)
	}
	return entryOf(w)
}

// connectNode is a lobby node that counts the connections asked of it and lists one nearby device.
type connectNode struct {
	windowNode
	connects atomic.Int32
}

func (f *connectNode) Connect(context.Context, transport.PeerID, []string) error {
	f.connects.Add(1)
	return nil
}

func (f *connectNode) Nearby() []p2p.Nearby { return []p2p.Nearby{{ID: "host"}} }

// TestAskIllegibleConnectsNothing (AV-2): what the person typed that is not four words of the list ends the Ask with the
// code ask-words-illegible before the node is asked for any connection, a window or a stream.
func TestAskIllegibleConnectsNothing(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	dev, err := identity.LoadOrCreate(root)
	if err != nil {
		t.Fatal(err)
	}
	node := &connectNode{}
	inv := &invites{node: node, dev: dev, log: slog.New(slog.DiscardHandler), now: time.Now, chg: &change{}}
	for _, entry := range []string{"", "expect maid patient", "expect maid patient cushion zoo", "expx maid patient cushion", "ex1ect maid patient cushion"} {
		_, err := inv.ask(t.Context(), "host", "Bob", entry)
		if codeOfErr(err) != i18n.CodeAskWordsIllegible || !errors.Is(err, invite.ErrEntryIllegible) {
			t.Errorf("AV-2: Ask with the entry %q = %v, want the code ask-words-illegible", entry, err)
		}
	}
	node.mu.Lock()
	defer node.mu.Unlock()
	if n := node.connects.Load(); n != 0 || len(node.attempts) != 0 || len(node.windows) != 0 {
		t.Errorf("AV-2: %d connections, %d streams, %d windows after illegible entries, want none", n, len(node.attempts), len(node.windows))
	}
}

// TestLanAskWithHostWords (AV-1, AV-4): two real runtimes over mDNS. A person types the words of her own device where the
// host's are wanted: ask-words-differ, and nothing reaches the host. She then types the words the host shows
// (Session.OwnWords): the host's request shows her own words, and once it is accepted she is in.
func TestLanAskWithHostWords(t *testing.T) {
	a, _ := startRuntime(t, nil, true)
	b, _ := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError()); err != nil {
		t.Skipf("mDNS is not available here: %v", err) // the gate counts a skip as a failure
	}
	if err := a.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	near := nearbyHost(t, b)

	ownB := ownWordsOf(b)
	// A request that is sent would wait for a person to answer: the bound makes a missing comparison fail at once.
	wrong, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	_, err := b.Session.Ask(wrong, near[0].Peer, "Bob", entryOf(ownB))
	if codeOfErr(err) != i18n.CodeAskWordsDiffer || !errors.Is(err, invite.ErrWordsDiffer) {
		t.Fatalf("AV-1: Ask with the joiner's own words = %v, want the code ask-words-differ", err)
	}
	if reqs := a.Session.Requests(); len(reqs) != 0 {
		t.Errorf("AV-1: the host shows %+v after words that differ, want no request", reqs)
	}

	shown := hostWordsOf(t, a)
	errc := make(chan error, 1)
	resc := make(chan JoinResult, 1)
	go func() {
		res, err := b.Session.Ask(context.Background(), near[0].Peer, "Bob", strings.ToUpper(shown)) // case does not matter
		resc <- res
		errc <- err
	}()
	var reqs []JoinRequest
	waitUntil(t, "the request", func() bool { reqs = a.Session.Requests(); return len(reqs) == 1 })
	if reqs[0].Words != ownB {
		t.Errorf("AV-4: the host's request shows %v, want the joiner's own words %v", reqs[0].Words, ownB)
	}
	if err := a.Session.Answer(reqs[0].ID, "writer", reqs[0].Words); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("Ask with the host's words = %v, want admitted", err)
	}
	<-resc
	if got := a.role(b); got != trust.RoleWriter {
		t.Errorf("the host sees the joiner as %v, want writer", got)
	}
}
