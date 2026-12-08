package app

import (
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
)

// TestNI2brRestartPairReachesBridge is Annex A of rule P-18 (spec §8.7.3): a transport restart is a PeerDown of the
// peer followed by its PeerUp, in one step, with the connection kept. Through Wiring the webview gets both, in that
// order, never merged into nothing and never one dropped, so that the adapter's handshake restarts the other side; the
// frames that follow are delivered.
func TestNI2brRestartPairReachesBridge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		devA, devB := newDevice(t), newDevice(t)
		listA := newProject(t, devA)
		a := join(t, net, devA, listA)
		b := join(t, net, devB, fork(t, listA))
		net.Link(a.id, b.id)
		if _, err := issueW(a.w, trust.OpAdd, devB, trust.RoleWriter, "b"); err != nil {
			t.Fatal(err)
		}
		if ev := next(t, a.w.Repo()); ev.Kind != transport.PeerUp || ev.Peer != b.id {
			t.Fatalf("A got %v from %s, want PeerUp of B", ev.Kind, ev.Peer)
		}
		synctest.Wait()

		// The transport restarts its session with B: both events are queued before the webview reads either.
		net.Partition(a.id, b.id)
		net.Link(a.id, b.id)
		synctest.Wait()
		for _, want := range []transport.Kind{transport.PeerDown, transport.PeerUp} {
			if ev := next(t, a.w.Repo()); ev.Kind != want || ev.Peer != b.id {
				t.Fatalf("after the restart: %v from %s, want %v of B (the pair must reach the bridge, in order)", ev.Kind, ev.Peer, want)
			}
		}
		synctest.Wait()
		if err := b.w.Repo().Send(t.Context(), a.id, []byte("again")); err != nil {
			t.Fatal(err)
		}
		if ev := next(t, a.w.Repo()); ev.Kind != transport.Message || string(ev.Payload) != "again" {
			t.Errorf("after the restart: %v %q, want the frame B sends", ev.Kind, ev.Payload)
		}
	})
}
