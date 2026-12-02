# P2PT1 — the « kept two circuits » arm stages its scene by construction (standard tier, test defect)

**Defect.** `TestUpgradeLateLinkClosed/kept_two_circuits` (`internal/transport/p2p/upgrade_late_sim_test.go:511`,
H-19) failed in CI (run 46752081590) with « no outbound direct connection registered » and passed 30/30 at rest.
Off-tree trace harness, seeds 1-120 × 4, three sweeps: 3 failures in 1440 runs (`55_1`; `44_1`, `108_2`), each seed
passing on its other repeats.

**Root cause (traces, spec §8.6).** b's first upgrader call (Dial, outbound circuit alone) is cancelled when b's
second, inbound circuit registers (b at 351 / 317 / 296 ms), before `b.Want(nil)` and before the duplicate closes (b
`CLOSED Inbound` at 400 / 375 / 341 ms). The spec states it: H-6 (§8.6 « Rythme »: a new circuit opens a new epoch,
the call in flight is cancelled, its result ignored; `protocol/directup/policy.go` `newEpoch`). With two circuits
nobody calls (H-15, `directup.Role` → None); after the close b's next Dial waits H-4's 1 s spacing (1.32 s). Meanwhile
a's libp2p one-shot, on its surviving inbound circuit, made its plain preliminary dial (`punchService.connect`, from
262-296 ms): it lands first (`a CONNECTED Outbound /ip4/2.2.2.1` at ≈ 0.8 s, `b CONNECTED Inbound /ip4/2.2.1.1` at
≈ 1.0 s), so b's call finds a direct link and opens none. Valid behaviour: a wants b, H-19 keeps it. The arm asserts
one of two legal winners, chosen per run by goroutine order at one simulated instant (natNet RNG, `sim_test.go:168`;
synctest controls time, not the order of runnable goroutines, [testing/synctest](https://pkg.go.dev/testing/synctest)).

**Fix.** A scene helper shared by the arm (seed 8) and `TestUpgradeLateTwoCircuitsSeeds` (seeds 1-120):
1. *Only b can open a direct link.* a: `SetNoAutoPunch` (no one-shot), `SetPuncher` stub (upgrader Punch,
   `upgrade.go:258`) and `SetDirectDial` stub (upgrader Dial: `o.punch` does not cover it, `launch` calls
   `n.dialDirect`, `upgrade.go:217`). The DCUtR answer side (a's dial as answerer, `dcutr.go:272-276`) is removed at
   its cause: b gets `SetNoAutoPunch` and a `SetPuncher` stub too, so no round ever reaches a; `SetOnAnswerDial` on a
   fails the scene (« scene: a answered a DCUtR round »). b's Dial stays real. `nn.openPinhole(a, b)` (test helper)
   lets b's dial through a's NAT (`sim_test.go:158`). The direct path stays blocked until the duplicate's close.
2. *The scene check* (a function on `testing.TB`), behavioural: at b exactly one direct connection, Outbound, kept
   5 s and carrying the session; at a none Outbound; b's Dial call (recorded by `SetOnUpgradeCall`) started after the
   duplicate's close and after `b.Want(nil)`, and the connection registered while b held the surviving circuit (the
   late landing H-19 keeps for a circuit alone); a's calls ≥ 1 and Punch-stub + Dial-stub hits == a's call count.
3. *Negative control* `two_circuits_negative_control`: a's one-shot on, b's Dial stub blocking, both pinholes open:
   a's dial lands Inbound at b; the scene check, run on a recording `testing.TB`, must report its « scene: » message.
Production diff: one seam, `Options.directDial` (read in `launch`), set only by `export_test.go`.

**Proof (`gates/P2PT1.toml`).** The arm, the negative control and the seeds under `-race`; the 480-run sweep, zero
failures; the seam set only from `export_test.go`; `go vet`, lint; `gates/P2PT1/RED.md` (diagnosis, verbatim trace
lines); the p2p package with `-race` (900 s cap, 562 s measured, E2E3er); inventory; `SIMPLIFY.md`.

**Risk.** a's dial loop dialing b from its address book, or an answer dial: the scene check fails with its message.

**Review (blind Opus, 2026-12-02).**
1 a's answerer dial: applied (b's rounds removed at the cause, `SetOnAnswerDial` guard, in Risk).
2 `-run` never ran the arm: applied (top-level alternation, testing's `splitRegexp`).
3 root cause: applied (H-6 specifies the cancel; no product question).
4 late landing: applied, adapted: H-15 forbids any call with two circuits and H-6 cancels the one before, so b's
landing Dial starts after the close; asserted as H-19's own condition (b not wanting a, a circuit held).
5 stubs reached: applied (call count ≥ 1, stub hits == call count).
6 seeded jitter: applied (dropped; one production seam).
7 static checks: applied (behavioural checks in the tests; one guard on the seam).
8 negative control: applied (deterministic red; `RED.md` stays diagnosis, checked on verbatim lines).
