package p2p

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/core/sec"
	tptu "github.com/libp2p/go-libp2p/p2p/net/upgrader"
	libp2ptls "github.com/libp2p/go-libp2p/p2p/security/tls"

	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// errClassicalKEX is the reason a link is refused when its TLS 1.3 handshake did not establish its keys with the
// hybrid group X25519MLKEM768 (spec §1.4.3, RFC 10024): its traffic could be recorded now and decrypted once a
// quantum computer breaks X25519 alone.
var errClassicalKEX = errors.New("p2p: link key exchange is not X25519MLKEM768")

// requireHybridKEX accepts a completed TLS 1.3 handshake whose keys come from a fresh X25519MLKEM768 exchange, and
// returns errClassicalKEX otherwise. A resumed session is refused too: its keys come from an earlier handshake this
// state says nothing about (our links never resume: go-libp2p disables session tickets on both sides).
func requireHybridKEX(cs tls.ConnectionState) error {
	switch {
	case !cs.HandshakeComplete:
		return fmt.Errorf("%w: handshake not complete", errClassicalKEX)
	case cs.DidResume:
		return fmt.Errorf("%w: resumed session", errClassicalKEX)
	case cs.CurveID != tls.X25519MLKEM768:
		return fmt.Errorf("%w: negotiated %v", errClassicalKEX, cs.CurveID)
	}
	return nil
}

// pqSecurity is the stream security of every TCP link and relay circuit, node and relay alike: libp2p TLS 1.3 whose
// SecureInbound and SecureOutbound return a connection only once requireHybridKEX accepted its handshake. A relay
// circuit runs the host's upgrader over the relayed stream, so the check is end to end: a relay sees TLS records
// only, and cannot make a classical circuit possible. QUIC links are checked by the gater (gate.InterceptUpgraded).
type pqSecurity struct {
	*libp2ptls.Transport
	// refused, if not nil, is told of each connection refused, with the reason.
	refused func(peer.ID, error)
	// secured, if not nil, is told of each connection accepted, with its TLS state (tests).
	secured func(peer.ID, tls.ConnectionState)
}

// newPQSecurity builds the pqSecurity of key; its parameters are those libp2p.Security passes a constructor.
func newPQSecurity(id protocol.ID, key crypto.PrivKey, muxers []tptu.StreamMuxer, refused func(peer.ID, error), secured func(peer.ID, tls.ConnectionState)) (*pqSecurity, error) {
	t, err := libp2ptls.New(id, key, muxers)
	if err != nil {
		return nil, fmt.Errorf("p2p: TLS security: %w", err)
	}
	return &pqSecurity{Transport: t, refused: refused, secured: secured}, nil
}

// SecureInbound runs the TLS handshake as a server, then refuses a link whose keys are not hybrid.
func (s *pqSecurity) SecureInbound(ctx context.Context, insecure net.Conn, p peer.ID) (sec.SecureConn, error) {
	c, err := s.Transport.SecureInbound(ctx, insecure, p)
	if err != nil {
		return nil, err
	}
	return s.admit(c, requireHybridKEX(tlsStateOf(c)))
}

// SecureOutbound runs the TLS handshake as a client, then refuses a link whose keys are not hybrid.
func (s *pqSecurity) SecureOutbound(ctx context.Context, insecure net.Conn, p peer.ID) (sec.SecureConn, error) {
	c, err := s.Transport.SecureOutbound(ctx, insecure, p)
	if err != nil {
		return nil, err
	}
	return s.admit(c, requireHybridKEX(tlsStateOf(c)))
}

// admit returns c if refusal is nil; otherwise it closes c, tells refused, and returns refusal.
func (s *pqSecurity) admit(c sec.SecureConn, refusal error) (sec.SecureConn, error) {
	if refusal != nil {
		_ = c.Close()
		if s.refused != nil {
			s.refused(c.RemotePeer(), refusal)
		}
		return nil, refusal
	}
	if s.secured != nil {
		s.secured(c.RemotePeer(), tlsStateOf(c))
	}
	return c, nil
}

// tlsStateOf returns the TLS state of a connection libp2p TLS secured (its *tls.Conn is embedded), or the zero
// state, which requireHybridKEX refuses, for any other.
func tlsStateOf(c sec.SecureConn) tls.ConnectionState {
	if tc, ok := c.(interface{ ConnectionState() tls.ConnectionState }); ok {
		return tc.ConnectionState()
	}
	return tls.ConnectionState{}
}

// exporterLabel is the label of the RFC 9266 tls-exporter channel binding (RFC 9266 §2), read with an empty context
// (RFC 8446 §7.5).
const exporterLabel = "EXPORTER-Channel-Binding"

// channelBinding returns the RFC 9266 tls-exporter channel binding of the TLS 1.3 connection whose state is cs: what
// each end of a connection signs in its link proof (spec §8.8.1). The context is empty: in TLS 1.3, nil and empty
// contexts give the same exporter.
func channelBinding(cs tls.ConnectionState) ([]byte, error) {
	cb, err := cs.ExportKeyingMaterial(exporterLabel, nil, linkproof.ExporterBytes)
	if err != nil {
		return nil, fmt.Errorf("p2p: channel binding: %w", err)
	}
	return cb, nil
}

// streamLink returns the link a TCP link or a relay circuit gives its proof: nc is the connection pqSecurity secured,
// isServer whether this end ran its handshake as the TLS server (the upgrader passes the muxer the role it gave the
// security, so a hole punch's dialer that upgraded as the server is one here too).
func streamLink(nc net.Conn, isServer bool) (tlsLink, error) {
	tc, ok := nc.(interface{ ConnectionState() tls.ConnectionState })
	if !ok {
		return tlsLink{}, errors.New("p2p: channel binding: the connection is not secured by TLS")
	}
	cb, err := channelBinding(tc.ConnectionState())
	if err != nil {
		return tlsLink{}, err
	}
	role := linkproof.Client
	if isServer {
		role = linkproof.Server
	}
	return tlsLink{role: role, exporter: cb}, nil
}

// security is the one stream security option of nodes and relays: pqSecurity, and nothing else. Noise is not
// offered: multistream-select chooses the protocol before any authentication, so a second choice would let an
// active attacker strip TLS.
func security(refused func(peer.ID, error), secured func(peer.ID, tls.ConnectionState)) libp2p.Option {
	return libp2p.Security(libp2ptls.ID, func(id protocol.ID, key crypto.PrivKey, muxers []tptu.StreamMuxer) (*pqSecurity, error) {
		return newPQSecurity(id, key, muxers, refused, secured)
	})
}
