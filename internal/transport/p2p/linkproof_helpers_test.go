package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// A node a test builds without Options.LinkProof proves its links with an ML-DSA-65 key of its own.
func init() {
	testLinkProver = func(key ed25519.PrivateKey) LinkProver { return newProofKey(key).prove }
}

// proofKey is the pair of keys an end of a link proves with, as identity.Device holds them.
type proofKey struct {
	ed ed25519.PrivateKey
	ml *mldsa.PrivateKey
}

// newProofKey pairs ed with a fresh ML-DSA-65 key.
func newProofKey(ed ed25519.PrivateKey) proofKey {
	ml, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		panic(err)
	}
	return proofKey{ed: ed, ml: ml}
}

// prove is the LinkProver of k.
func (k proofKey) prove(role linkproof.Role, b linkproof.Binding) ([]byte, error) {
	return linkproof.Sign(k.ml, k.ed, role, b)
}

// public is the ML-DSA-65 key k proves.
func (k proofKey) public() []byte { return k.ml.PublicKey().Bytes() }

// ServeLinkProof makes the raw libp2p host h, whose Ed25519 key is ed, run the honest end of the link proof on
// each of its connections (spec §8.8.2), as a node does, so that a node accepts the /inkwell/* streams of a test's
// raw peer. It ignores failures: the node it talks to closes the connection.
func ServeLinkProof(h host.Host, ed ed25519.PrivateKey) {
	k := newProofKey(ed)
	run := func(c network.Conn, open func(context.Context) (network.Stream, error)) {
		l, err := linkOf(c)
		remote, err2 := remoteKey(c)
		if err != nil || err2 != nil {
			return
		}
		b := bindingOf(l, ed.Public().(ed25519.PublicKey), remote)
		own, err := k.prove(l.role, b)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), protocol.LinkProofTimeout)
		defer cancel()
		s, err := open(ctx)
		if err != nil {
			return
		}
		if d, ok := ctx.Deadline(); ok {
			_ = s.SetDeadline(d)
		}
		if _, err := exchangeProof(s, s.CloseWrite, own, l.role, b, linkproof.Expect{}); err != nil {
			_ = s.Reset()
			return
		}
		_ = s.Close()
	}
	h.SetStreamHandler(ProtocolLinkProof, func(s network.Stream) {
		run(s.Conn(), func(context.Context) (network.Stream, error) { return s, nil })
	})
	h.Network().Notify(&network.NotifyBundle{ConnectedF: func(_ network.Network, c network.Conn) {
		if l, err := linkOf(c); err != nil || l.role != linkproof.Client {
			return
		}
		go run(c, func(ctx context.Context) (network.Stream, error) {
			return newStreamOn(network.WithAllowLimitedConn(ctx, "test link proof"), c, ProtocolLinkProof)
		})
	}})
}

// markProven records the fake connections conns of a test's hand-built node n as proven, so that its stream
// openings, which wait for the link proof (spec §8.8.2), run as they did before the proof existed.
func markProven(n *Node, conns ...network.Conn) {
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	if n.lproofs == nil {
		n.lproofs = make(map[network.Conn]*linkState)
	}
	for _, c := range conns {
		st := &linkState{c: c, done: make(chan struct{})}
		st.settle([]byte("a proven key"), nil) // a connection proven with no key carries no scoped stream (R-E1)
		n.lproofs[c] = st
		if n.expects == nil {
			n.expects = make(map[peer.ID]linkproof.Expect)
		}
		n.expects[c.RemotePeer()] = linkproof.Expect{Member: true} // the peer of a hand-built node is a member
	}
	n.opts.ExpectMembers = true
}

// LinkMuxer is the node's muxer option, for a raw host that runs ServeLinkProof over TCP links or relay circuits:
// only through it does a multiplexed connection expose its link.
func LinkMuxer() libp2p.Option { return muxer() }
