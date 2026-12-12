# QB1 — /simplify

Diff: `internal/transport/p2p/udpbuffers*.go` (reporter, unix probe, Linux force, stubs), one call at the top of
`New` and of `RunRelay`, `udpbuffers_test.go`. Reviewed by the integrating Opus session (code written by Sonnet).

- **Reuse:** the probe mirrors quic-go's own sequence (`sys_conn_buffers.go`, `sys_conn_buffers_write.go`,
  `sys_conn_helper_linux.go`); quic-go exports none of it, so it cannot be called. The logger default is the one `New`
  already uses (`cmp.Or(o.Log, slog.New(slog.DiscardHandler))`). `golang.org/x/sys/unix` is already a dependency.
- **Simplification:** applied: `grantedBuffer` took both the socket option and the side, one derivable from the other;
  it now takes the side only. Kept: the extra `unmeasurable` subtest (a probe that cannot measure logs and sets nothing,
  rule 3 of the plan).
- **Efficiency:** one loopback socket, once per process, before the first QUIC socket; nothing on a hot path.
- **Altitude:** the report lives in the only package that knows QUIC, so the app and the relay get it without wiring of
  their own. Checked that the app's real path passes its logger: `internal/app/node.go` `Start` sets `no.Log = log`
  from `main`'s logger; `StartNode`, which passes none, has test callers only. Set aside: a `sysctl.d` drop-in in the
  packages (decision of 2026-12-12 in `docs/autonomous-decisions.md`), widening PKG-01's pattern.

Cross-compiled: `GOOS=darwin` and `GOOS=freebsd` `go vet`, `GOOS=windows` `go build`, all clean.

Gate run 1: the base guard refused the `t.Skip` of `TestUDPBufferProbe` on platforms without a probe. Applied: the
test is per platform (`udpbuffers_unix_test.go` wants positive sizes, `udpbuffers_other_test.go` wants `ok` false),
so nothing is skipped and each platform checks what holds there.
Gate run 2: lint (errcheck) refused `defer c.Close()` of the probe socket; applied: the error is dropped explicitly, with the reason (nothing was written on it).
