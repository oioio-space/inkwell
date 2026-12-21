//go:build server

package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync/atomic"

	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// withLinkStepLog makes the node record every step of the link sampler and every new figure of a
// connection's probe, one line each (`linkstep`, `linkfigure`), so that the network simulation can
// replay the level at every figure and judge each sampler step against it (plan C5S, rule R1; NC1):
// the headless build the end-to-end tests run (`-tags server`) logs them; the desktop build never
// does, and never sets the option (TestLinkProbeOnlyBridgeReads).
func withLinkStepLog(ctx context.Context, o *p2p.Options) {
	sink, _ := linkStepSink(ctx, os.Stderr)
	// libp2p numbers connections from 1 in each process: the process id keeps a connection of a
	// restarted process apart from its predecessor's in one log, so the replay never mixes them.
	proc := strconv.Itoa(os.Getpid()) + "/"
	if o.Log == nil { // the node's own lines (abandoned moves among them) in the netsim logs
		o.Log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	o.OnLinkStep = func(s p2p.LinkStep) {
		if s.Conn != "" {
			s.Conn = proc + s.Conn
		}
		sink(s)
	}
}

// linkStepQueue is how many steps wait for the logger before the sampler drops one.
const linkStepQueue = 256

// linkStepSink returns the callback of [p2p.Options.OnLinkStep] writing to w, and the count of
// steps it dropped. The callback runs on the sampler's and the probes' goroutines and must not wait for the log: it
// hands the step to a goroutine through a buffer, and drops it, counted, when the buffer is full.
// A drop is written as its own line (`linkstepdropped count=N`) so the test that replays the steps
// knows a step is missing, instead of reading a gap as a quiet second.
func linkStepSink(ctx context.Context, w io.Writer) (func(p2p.LinkStep), *atomic.Uint64) {
	log := slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey) {
				return slog.Attr{} // t is the sampler's own instant
			}
			return a
		},
	}))
	steps := make(chan p2p.LinkStep, linkStepQueue)
	var dropped atomic.Uint64
	go func() {
		var reported uint64
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-steps:
				if d := dropped.Load(); d != reported {
					log.Info("linkstepdropped", "count", d-reported)
					reported = d
				}
				if s.Figure {
					log.Info("linkfigure", "peer", string(s.Peer), "conn", s.Conn, "t", s.At.UnixMilli(), "seq", s.Figures, "quality", s.Level.String(), "lossPermille", int(s.LossPermille), "check", s.Checked.UnixMilli(), "pto", s.CheckedPTO.Milliseconds())
					continue
				}
				log.Info("linkstep", "peer", string(s.Peer), "t", s.At.UnixMilli(), "kind", s.Kind.String(), "quality", s.Level.String(), "lossPermille", int(s.LossPermille), "conn", s.Conn, "figures", s.Figures)
			}
		}
	}()
	return func(s p2p.LinkStep) {
		select {
		case steps <- s:
		default:
			dropped.Add(1)
		}
	}, &dropped
}
