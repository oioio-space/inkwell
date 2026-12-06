package p2p

import (
	"net"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/network"
	libp2pyamux "github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-yamux/v5"

	"github.com/oioio-space/inkwell/internal/transport/frame"
)

// The yamux timers and window of the TCP path (block SP1; QUIC has its own
// streams). Each is a rule of docs/plans/2026-11-09-send-path-design.md that
// the send-path model proves together with frame.WriteIdle.
const (
	// muxWriteTimeout is yamux's ConnectionWriteTimeout (SP1-4, D-SP1-1): it
	// bounds the write valve and both phases of a keepalive ping, 120 s each,
	// where yamux's default of 10 s closed healthy sessions behind a relay hop.
	muxWriteTimeout = 120 * time.Second
	// muxKeepAlive is the keepalive period (SP1-4, D-SP1-3), libp2p's own,
	// stated here with the timers it must fit.
	muxKeepAlive = 30 * time.Second
	// streamWindow is the pinned yamux stream window (SP1-5, D-SP1-2): initial
	// equals maximum, so there is no auto-tuning and the update quantum stays
	// 128 KiB. 256 KiB is yamux's smallest allowed window.
	streamWindow = 256 << 10
)

// A write may not be cut by the valve before the reader gives up on it; this
// fails to compile otherwise.
const _ = uint(muxWriteTimeout - frame.WriteIdle - 1)

// muxConfig returns the yamux configuration of the node and of the relay: a
// copy of libp2p's own defaults, so that the package-level default is never
// mutated, with the constants above stated.
func muxConfig() *yamux.Config {
	cfg := *libp2pyamux.DefaultTransport.Config()
	cfg.ConnectionWriteTimeout = muxWriteTimeout
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = muxKeepAlive
	cfg.InitialStreamWindowSize = streamWindow
	cfg.MaxStreamWindowSize = streamWindow
	return &cfg
}

// muxer is the libp2p option that installs [muxConfig], behind boundMuxer.
func muxer() libp2p.Option {
	return libp2p.Muxer(libp2pyamux.ID, boundMuxer{(*libp2pyamux.Transport)(muxConfig())})
}

// boundMuxer is yamux whose connections carry the link of the TLS connection under them (spec §8.8.1): once
// multiplexed, a TCP link or a relay circuit no longer exposes its TLS state, and the muxer is the last layer that
// sees it with this end's TLS role.
type boundMuxer struct{ network.Multiplexer }

// NewConn multiplexes nc and binds the result to nc's link.
func (m boundMuxer) NewConn(nc net.Conn, isServer bool, scope network.PeerScope) (network.MuxedConn, error) {
	link, err := streamLink(nc, isServer)
	if err != nil {
		return nil, err
	}
	mc, err := m.Multiplexer.NewConn(nc, isServer, scope)
	if err != nil {
		return nil, err
	}
	return &boundConn{MuxedConn: mc, link: link}, nil
}

// boundConn is a multiplexed connection with the link of its TLS connection.
type boundConn struct {
	network.MuxedConn
	link tlsLink
}

// As gives the link to a *tlsLink target, as network.Conn.As does through the upgraded connection, and defers to
// the multiplexer otherwise.
func (c *boundConn) As(target any) bool {
	if t, ok := target.(*tlsLink); ok {
		*t = c.link
		return true
	}
	return c.MuxedConn.As(target)
}
