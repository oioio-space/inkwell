# P2PT1 — the diagnosis of the old arm (red record)

The old `TestUpgradeLateLinkClosed/kept_two_circuits` failed 3 times in 1440 traced runs (seeds 1-120 x 4 repeats,
three sweeps, off-tree harness `TestTraceTwoCircuits`): `55_1`, `44_1`, `108_2`; each seed passed on its other repeats.
The reproducible red of the fix is the negative control (`two_circuits_negative_control`, deterministic); this file
keeps the diagnosis, with the trace lines verbatim (`zz_trace_test.go`, times since the scene's start).

## Cause (H-6, spec §8.6)

b's first upgrader call (Dial, its outbound circuit alone) is cancelled when b's second, inbound circuit registers:
H-6 (a new circuit opens a new epoch, the call in flight is cancelled, its result ignored). With two circuits nobody
calls (H-15); after the duplicate's close, b's next call waits H-4's spacing. Meanwhile a's libp2p one-shot, on its
surviving inbound circuit, makes its plain preliminary dial, which lands first: valid behaviour (a wants b, H-19
keeps it), and b's call then finds a direct link and opens none. The arm asserted one of two legal winners.

## TestTraceTwoCircuits/55_1

```
321.419052ms b upgrader call dial
351.112103ms b DIAL upgrader direct returned failed to dial: context canceled
351.112103ms b CONNECTED Inbound /ip4/1.2.0.1/udp/8000/quic-v1/p2p/12D3KooWDpJ7As7BWAwRMfu1VU2WCqNjvq387JEYKDBj4kx6nXTN/p2p-circuit
399.861414ms b CLOSED Inbound /ip4/1.2.0.1/udp/8000/quic-v1/p2p/12D3KooWDpJ7As7BWAwRMfu1VU2WCqNjvq387JEYKDBj4kx6nXTN/p2p-circuit
834.745281ms a CONNECTED Outbound /ip4/2.2.2.1/udp/8000/quic-v1
1.004571935s b CONNECTED Inbound /ip4/2.2.1.1/udp/8000/quic-v1
1.321419052s b upgrader call dial
1.329504632s b DIAL upgrader direct returned <nil>
        zz_trace_test.go:103: REPRO: no outbound direct at b
```

## TestTraceTwoCircuits/44_1

```
288.822758ms b upgrader call dial
317.436191ms b DIAL upgrader direct returned failed to dial: context canceled
375.101871ms b CLOSED Inbound /ip4/1.2.0.1/udp/8000/quic-v1/p2p/12D3KooWDpJ7As7BWAwRMfu1VU2WCqNjvq387JEYKDBj4kx6nXTN/p2p-circuit
796.838999ms a CONNECTED Outbound /ip4/2.2.2.1/udp/8000/quic-v1
969.068559ms b CONNECTED Inbound /ip4/2.2.1.1/udp/8000/quic-v1
1.288822758s b upgrader call dial
1.289818103s b DIAL upgrader direct returned <nil>
        zz_trace_test.go:103: REPRO: no outbound direct at b
```

## TestTraceTwoCircuits/108_2

```
295.981139ms b upgrader call dial
296.027719ms b DIAL upgrader direct returned failed to dial: context canceled
340.895065ms b CLOSED Inbound /ip4/1.2.0.1/udp/8000/quic-v1/p2p/12D3KooWDpJ7As7BWAwRMfu1VU2WCqNjvq387JEYKDBj4kx6nXTN/p2p-circuit
807.708882ms a CONNECTED Outbound /ip4/2.2.2.1/udp/8000/quic-v1
967.010845ms b CONNECTED Inbound /ip4/2.2.1.1/udp/8000/quic-v1
1.295981139s b upgrader call dial
1.295981139s b DIAL upgrader direct returned <nil>
        zz_trace_test.go:103: REPRO: no outbound direct at b
```

## The fix, measured

The scene (a's one-shot and calls stubbed, b's dial real, one pinhole) gives one winner. The negative control gives
the other one (a's dial lands Inbound at b) and the scene check rejects it. Seeds 1-120 x 4 repeats: 480/480 passed.
