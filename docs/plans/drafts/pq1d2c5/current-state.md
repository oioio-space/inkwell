# Current state (PQ1d2c5)

- `internal/transport/p2p/stream.go:38-69`: connectedness notification samples `n.admitted(peer)` and immediately tries `startOpenLocked`; `:90-99` gates only on connected/admitted and opens project sync. `:108-117` opens `ProtocolSync` on a chosen existing connection and probes link metrics; it does not call `awaitLink` or compare project key here.
- `internal/transport/p2p/linkproof.go:195-218`: link proof state is keyed by `network.Conn` and begins at connection notification. `:230-263` can await proof; `:265-279` exposes the proved ML-DSA key. `:303-350` compares proof against `Options.ExpectKey` if provided. This is connection authentication, with expected key dependent on configured callback.
- `internal/app/wiring.go:55-68`: membership admission is keyed by PeerID/Ed25519 identity; `:181-184` installs membership for transport admission. `internal/app/node.go:223-234` wires `Admit`, `Allowed`.
- Project-stream routes: outbound session `stream.go:90-117`; incoming `/inkwell/sync` stream handler is located by `rg -n 'ProtocolSync|handle.*Sync|SetStreamHandler' internal/transport/p2p`. Both need inspection/guard alignment during implementation.

Residual event order: (1) establish connection while peer is unknown, proof completes without project expected-key binding; (2) ticket Welcome admits peer and updates membership/key expectation; (3) connectedness is already true, so no fresh connected event is guaranteed; later membership/wiring may trigger stream opening using the pooled connection. Existing code's stream gate is admitted+connected, not proof-bound-to-current-project-key. Search found no named regression test for this three-event sequence; the plan explicitly identifies it as open residual.

Replay: `nl -ba internal/transport/p2p/stream.go | sed -n '38,117p'`; `nl -ba internal/transport/p2p/linkproof.go | sed -n '195,350p'`; `nl -ba internal/app/wiring.go | sed -n '55,68p;181,184p'`.

Sources: project contract is `docs/protocol/spec.md` §§4.11, 8.9 and plan `docs/plans/2026-12-07-pq1d2c-switch.md` section PQ1d2c5. External background: [RFC 9266](https://www.rfc-editor.org/rfc/rfc9266.html) defines TLS exporter channel binding; [libp2p connections](https://docs.libp2p.io/concepts/transports/) describes connection-level transport sessions. Neither makes this project's per-project key comparison redundant.

## Incoming protocol handlers

| Registration | Handler | Proof/key check before project data? |
|---|---|---|
| `internal/transport/p2p/node.go:694` `/inkwell/linkproof/1.0.0` | `linkproof.go:353-370` | This is proof exchange, not project data; verifies during connection bootstrap. |
| `node.go:695` `/inkwell/sync/2.0.0` | `stream.go:466`, via `serveInbound` | No visible `awaitLink` or expected-key comparison at handler entry; `held` is lifecycle only. Risk path for project frames. |
| `node.go:696` `/inkwell/bulk/…` (`ProtocolBulk`) | `stream.go:451-460`, then bulk lane | No visible link-proof/key guard before lane handler; must gate before `b.handle`. |
| `lobby2.go:39` `/inkwell/lobby/2.0.0` | `lobby2.go:43-…` | `held` wrapper; `serveLobby` consumes request and passes `linkKey(conn)` as `proven` (`lobby2.go:44-45`); inspect full serve path for request-before-proof ordering. |
| `probe.go:72` `ProtocolProbe` | `ps.handle` | `heldBy(ctx, awaitLink, …)` (`probe.go:65-72`) ensures proof before probe payload; probe is transport metadata, not project data. |

Search replay: `rg -n 'SetStreamHandler|SetStreamHandlerMatch|HandleStream|Register.*Handler' internal/transport/p2p internal/app internal/invite protocol --glob '*.go'`; production registrations found only above; app/invite/protocol have no libp2p stream handler registrations.
