package app

import (
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// resyncNode is a memnet node that, like a p2p node, can resync a peer (rule OB-6).
type resyncNode struct {
	*memnet.Node
	asked chan transport.PeerID
}

func (n *resyncNode) Resync(who transport.PeerID) bool { n.asked <- who; return true }

// TestRepoPortForwardsResync: the repo port the router sends through passes a resync on to the
// node below it (rule OB-5); a node that cannot resync is not an error.
func TestRepoPortForwardsResync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		dev := newDevice(t)
		list := newProject(t, dev)
		node := &resyncNode{Node: net.Join(p2p.IDFromKey(dev.Public())), asked: make(chan transport.PeerID, 1)}
		w := Wire(t.Context(), node, dev, list, NewMembership(list), WiringOptions{})
		t.Cleanup(func() { _ = w.Close() })

		port, ok := w.Repo().(bridge.Resyncer)
		if !ok {
			t.Fatalf("%T does not implement bridge.Resyncer", w.Repo())
		}
		if !port.Resync("peer-x") {
			t.Error("Resync over a node that resyncs = false, want its answer, true")
		}
		select {
		case got := <-node.asked:
			if got != "peer-x" {
				t.Errorf("node resynced %q, want peer-x", got)
			}
		default:
			t.Error("the node was not asked to resync")
		}

		plain := join(t, net, newDevice(t), list) // a node with no Resync
		if plain.w.Repo().(bridge.Resyncer).Resync("peer-x") {
			t.Error("Resync over a node that cannot resync = true, want false")
		}
	})
}
