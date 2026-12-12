# QB1 — the app reports a small UDP buffer limit itself (standard tier)

## Need

CI5's first GitHub run (48927400879) failed PKG-01: the installed app's log held quic-go's line « failed to
sufficiently increase receive buffer size (was: 208 kiB, wanted: 7168 kiB, got: 416 kiB). See
https://github.com/quic-go/quic-go/wiki/UDP-Buffer-Sizes ». PKG-01 reads `panic|fatal|cannot open display|Failed to`
in the log as a failure. The line is true (Ubuntu's stock `net.core.rmem_max` is 212992 bytes), but it is not an error,
and it bypasses the app's structured log: quic-go writes it with the standard `log` package (quic-go v0.64.1,
`sys_conn.go` `wrapConn`, once per process).

## Research (2026-12-12)

- quic-go wiki « UDP Buffer Sizes » (https://github.com/quic-go/quic-go/wiki/UDP-Buffer-Sizes): QUIC asks for 7 MiB
  buffers (`desiredBufferSize`, `sys_conn_buffers_nonopenbsd.go`); without them throughput on fast distant links is
  capped. The remedy is the administrator's: `sysctl -w net.core.rmem_max=7500000` and `wmem_max`. quic-go offers
  `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true` to drop its own message (read at the moment it would print).
- Storj leaves the sysctl to the node's administrator and documents it
  (https://docs.storj.io/node/get-started/quic-requirements/linux-configuration-for-udp).
- Computed (window / RTT): at 100 ms RTT a 208 KiB window caps one connection near 16 Mbit/s, ample for text changes and ordinary
  attachments.

## Decision

1. The app does not change system settings: no `sysctl.d` drop-in in the packages (a network-wide ceiling raised by an
   editor would surprise an administrator, for a gain inkwell's traffic rarely needs). Alternative set aside, recorded
   in `docs/autonomous-decisions.md`.
2. `internal/transport/p2p` (the only package that knows QUIC) probes, once per process, what the kernel grants a UDP
   socket on 127.0.0.1 that asks for 7 MiB, with quic-go's own sequence (`sys_conn_buffers.go`,
   `sys_conn_buffers_write.go`): `SetReadBuffer`, read `SO_RCVBUF`, and if short `SO_RCVBUFFORCE` (Linux) then read
   again; the same for the send side. The sizes compared are the ones the kernel reports, doubled on Linux, as quic-go
   compares them. When either side is short it logs one `Info` record through the node's `slog` logger (`UDP buffers
   below what QUIC asks for`, receive and send got and wanted in KiB, the two sysctl names), then sets
   `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true` unless the person set it already. That variable turns off quic-go's
   message for both directions (`sys_conn.go` `wrapConn`, one `setBufferWarningOnce`). The report replaces quic-go's,
   it does not hide the condition. `os.Setenv` is safe for concurrent use; what matters is order, so the probe runs
   at the top of `New` and `RunRelay`, before `libp2p.New` opens the first QUIC socket.
3. The probe is built for `unix` only; elsewhere a stub reports that it cannot measure, and nothing is logged or set:
   quic-go keeps its own message.
4. Both `New` (the app) and `RunRelay` (the relay) call it.

## Proof

Tests in `internal/transport/p2p` (gate `gates/QB1.toml`):
- `TestUDPBufferReport/short` — an injected probe below 7 MiB gives exactly one `Info` record with the sizes and
  sysctl names, and the variable set;
- `TestUDPBufferReport/enough` — a probe at 7 MiB logs nothing and leaves the variable unset;
- `TestUDPBufferReport/person-set` — a variable the person set is kept as is;
- `TestUDPBufferReport/once` — two calls on one reporter, one report (the reporter is a value holding its
  `sync.Once`, so tests never share the process-wide one);
- `TestUDPBufferProbe` — the real probe on this machine returns positive sizes without error.
The end-to-end proof is CI5's next candidate: PKG-01 on Ubuntu 24.04 (stock 208 KiB) passes with the record in the
log as `level=INFO`.
