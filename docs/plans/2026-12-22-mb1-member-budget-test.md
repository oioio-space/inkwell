# MB1 — the member-budget test claims a count the host does not promise (2026-12-22)

Block MB1 (test defect; found on `main`, about 1 run in 300). Gate: `gates/MB1.toml`; measurements before the freeze:
`gates/MB1/FREEZE.md`; mutant catalogue: `internal/invite/mb1.mutants.toml` (F1-F5).

## Need

`TestHostV2MemberBudget` (`internal/invite/lobby2_test.go`, last block) fails rarely with
`4 concurrent requests on a bucket of 2 Welcomes served 1`. The block refills Bob's bucket with exactly two Welcomes'
worth, runs four concurrent `ServeV2` Asks of Bob, and requires exactly two `true` results. The question is whether
the host can serve one (a test defect) or whether the bucket lost a Welcome (a budget bug a member could exploit or
suffer).

## Cause, with evidence

**The four requests share one device key, and rule IV-3 supersedes all but the newest waiting request of a device
before the budget is consulted.** `Host.lock` (`internal/invite/flow.go`) records, per device key, the sequence number
of the newest request (`h.queued[key] = mine`) before waiting for the admission token; once a request has the token it
keeps it only if it is still the newest (`newest := h.queued[key] == mine`), otherwise it gives the token back and
fails. `decide` turns that failure into an empty outcome, `ServeV2` returns false and writes nothing; `Budget.Reserve`
is never reached. So `ServeV2 == false` means « refused by the budget » *or* « superseded » (the doc comment of
`ServeV2` lists both), and the number served depends on how the four goroutines overlap in the lock queue:

- no overlap (each request decided before the next arrives): two served, two refused by the budget;
- all four waiting at once: only the newest decides, one served, three superseded, and the bucket still holds the
  second Welcome.

A request is decided (and, the bucket holding two Welcomes, served) exactly when it is still the newest of the device
at its `newest` check. Once one request decides, the others queue behind its token and the newest of them decides
next: a decision in progress always yields two served, whatever its length. One served needs the opposite: every
request but the last one registered must find, at its own check, that a later request of the device has already
registered (`h.queued[key]` overwritten). With the token free, the gap between a request's registration and its check
is a few instructions (`h.mu.Unlock()`, a send on the empty channel `h.deciding`, `h.mu.Lock()`); one served needs the
next request to register inside that gap, for each of the first three in turn. That is why it is rare on the free
running burst (about 1 run in 300, as seen on `main`).

**Deterministic reproduction (no sleep, no wall clock).** No production seam is needed: the test helpers already have
one (`project.beforeIssue`, called inside `decide` while the admission token is held) and `export_test.go` already
exports `DecisionsWaiting`. In a `testing/synctest` bubble, Carol's Redeem blocks in `beforeIssue` on a bubble channel,
so she holds the admission lock; the four Asks of Bob are started; `synctest.Wait()` returns once every goroutine of
the bubble is durably blocked, which here means all four are blocked sending on `h.deciding` (a channel created in the
bubble by `NewHost`); then Carol is released, and **her signature fails** (`beforeIssue` returns an error), so the
list does not change and Bob's Welcome keeps the size the bucket was refilled for. The witness test
`TestMB1ReproSignatureFails` (`~/inkwell-scratch/mb1-repro/internal/invite/mb1repro_test.go`, on `main`'s code),
which keeps the old assertion, discriminates the cause (`scripts/heavy.sh`, Go 1.27.5, 2026-12-22, `-count=50 -v`):

| Host | Runs | Result, every run |
| --- | --- | --- |
| `main` | 50 | FAIL: `waiting for the admission lock: 4`, `served 1, reset without a write 3, list len 2`, and the flake's own message `4 concurrent requests on a bucket of 2 Welcomes served 1` |
| `main` with mutant F1 (no IV-3 supersession) | 50 | PASS: `waiting for the admission lock: 4`, `served 2, reset without a write 2, list len 2` |

The only difference between the two rows is IV-3's supersession, so it, and nothing else, turns two served into one.
An earlier version of this reproduction (`~/inkwell-scratch/mb1-repro_test.go.keep`) let Carol's signature succeed:
her Add grows the list, and Bob's Welcome with it, so the bucket refilled for two Welcomes of the old size holds only
one of the new size; it served 1 **even under F1** (20 failures out of 20, blind review of 2026-12-22, replayed here),
two causes at once, and is no longer evidence. `TestMB1_1SupersededAskNotCharged` has the discriminating design (its
`errHeld`) and its F1 kill (« answered 2 times ») is the same counterfactual: it, not a kept reproduction, proves the
cause in the gate. The reproduction stays outside the tree: it asserts the wrong claim on purpose.

**Not a budget bug.** Every refusal outside the budget happens before `Reserve`, and charges nothing; the bucket's
arithmetic is under `Budget.mu`; a member gains nothing by superseding its own requests (a superseded request gets no
Welcome) and loses nothing (the next request is served from the untouched bucket; `TestMB1_1` proves it). A peer cannot
use supersession against another device: `queued` is keyed by the requester's authenticated key.

**Why a member's Ask is superseded (spec §8.2.1).** The spec sentence, `docs/protocol/spec.md` § 8.2.1, end of IV-3:
« Une requête nouvelle d'un appareil **remplace** sa requête précédente que l'hôte n'a pas encore commencé à décider :
celle-ci finit sans réponse (flux réinitialisé) et ne signe jamais. Cela vaut pour Redeem ; un Ask d'un pair dont un
Ask attend déjà reçoit `3 Busy` (le premier finit par IV-4). » The first sentence is about any request of a device;
the second says how each kind meets it. The `3 Busy` clause is about an Ask that *waits* in IV-4's sense: a stranger's
Ask waiting for a person (`Host.addAsk`). A member's Ask never waits for a person: IV-3 step 1 sends it straight to
IV-2 under the admission lock (« un verrou d'admission pour toutes les demandes »), `Host.ask` calls `decide` without
`addAsk` (`internal/invite/flow.go`, `if h.cfg.List.Role(rq.key) > 0`), so no earlier Ask « attend » and `3 Busy`
cannot apply; what applies is the first sentence: an undecided earlier request of the device is replaced, as ADR 0046
states in general (« a device's newer request supersedes its undecided older one »). Two gaps remain, outside a test
block: « Cela vaut pour Redeem » can be read as restricting replacement to Redeem, and `Invitation.tla` applies
`Supersedes` in `HostRecv`'s Redeem branch only (a member's Ask is `MemberAskServed`, answered at once, the lock not
modelled). The wording names a member's Ask, and the model covers it, in block MB2 (→ MB2).

## Fix (tests only; the host is right)

The host's behaviour is the specified one (IV-3 supersede, then IV-8 reserve at the decision, §8.9.5). The defect is
the test's claim that four concurrent requests of one device are two budget decisions. The fix states each property
on the schedule that proves it, and keeps a free-running burst for the race detector with an assertion that holds
under every schedule:

1. `TestHostV2MemberBudget`, last block: four concurrent Asks, then three sequential ones; assert the burst served 1
   or 2 and that the burst plus the sequential requests served exactly 2. Under any schedule the bucket holds two
   Welcomes and nothing else is charged, so this is exact, not loosened: it catches an overdraw (3 or more), a charged
   superseded request (fewer than 2 in all) and a lost answer (0 in the burst: the newest request is never
   superseded).
2. `TestMB1_1SupersededAskNotCharged` (new, `internal/invite/mb1_test.go`, synctest): the reproduction above with the
   right claim: exactly one of the four answered, the three others reset without a write, then exactly one more
   Welcome served, then a reset.
3. `TestMB1_2StreamingWelcomeHoldsReservation` (new, synctest): the concurrency that matters for IV-8: a Welcome whose
   stream is held (its first write blocks, after the decision released the lock) keeps its whole reservation, so the
   bucket of two serves one more request and resets the next; once released and written whole, nothing comes back.
   Its schedule is fixed by channels and the project clock; the bubble only changes how a regression fails: a wait
   left unanswered is an immediate `deadlock` failure, not a hang until `go test -timeout` that `go_mutants` would
   count as « did not run ».
4. A helper `budgetOfTwo` spends the full bucket with a bounded loop (more than `B / total` Welcomes fails the test
   instead of looping forever when a mutant stops charging) and refills two Welcomes' worth.

The name TestHostV2MemberBudget is kept: `gates/PQ1d2b2b.toml` names it as the killer of its mutants H3 and H4.

### Rejected alternatives

- **Distinct devices for the four requests.** The budget is per device key: four keys are four buckets, the shared
  bucket is no longer tested.
- **Retry, or `-count` until green, or accept `served >= 1`.** Silences the symptom; `>= 1` alone also accepts an
  overdraw.
- **A production test hook** (an unexported hook field or a package-level func variable set from `export_test.go`,
  nil in production, called between the token and the `newest` check). It is the usual Go pattern when no seam exists,
  but one exists: `HostConfig.Issue` runs inside the lock, and `synctest.Wait` replaces any polling of
  `DecisionsWaiting`. No production line changes.
- **Polling `DecisionsWaiting` with a wall-clock deadline**, as `TestNewerRequestSupersedes` does
  (`internal/invite/admission_test.go`, a 10 s `time.Now()` deadline): the deadline is a delay a slow CI could trip;
  `synctest.Wait` is exact. Converting that test, on the same seam, is block MB3 (→ MB3): MB1 changes no test it does
  not need, and the gate keeps running `TestNewerRequestSupersedes` unchanged.
- **Serializing `ServeV2` per device in the host** so concurrent requests of one device are all budget decisions:
  contradicts IV-3 (the newer request supersedes the waiting one; ADR 0046, §8.2.1, quoted under « Cause »).
- **A Budget-level concurrent `Reserve` test in `protocol/invite`.** Reserve runs under the admission lock, so
  concurrent Reserves do not occur on the host; `End` does run concurrently with `Reserve` (streams end outside the
  lock), which the free-running burst of item 1 exercises under `-race`. It would also put `protocol/invite` in the
  diff and require its gremlins run (step 5) for no new evidence.

## Mutants the tests must kill

`internal/invite/mb1.mutants.toml`, applied through `go test -overlay` by the gate (criterion `go-mutants`):

| Id | File | Breaks | Killed by |
| --- | --- | --- | --- |
| F1 | flow.go | IV-3: a waiting request is not superseded by a newer one of the same device | TestMB1_1 (two answered) |
| F2 | flow.go | a superseded request is charged its Welcome | TestMB1_1 (no Welcome left after the four) |
| F3 | flow.go | a superseded request keeps the admission token | TestMB1_1 (synctest deadlock) |
| F4 | budget.go | a Welcome is charged when its stream ends, not at the decision | TestMB1_2 (third served) |
| F5 | flow.go | a member's Welcome is reserved as an admission's (never charged) | both (bounded drain) |

F4 is one anchor for a two-line defect: its replacement deletes `b.missing += want` from `Reserve` (the charge at the
decision) and makes `End` add what was written (`min(b.missing+r.reserved-refund, budgetCapacity)`, where
`r.reserved-refund` is `min(written, reserved)`) instead of refunding the rest; `Reserve` still refuses a Welcome the
bucket does not hold at the decision, which is not the defect. The mutated `budget.go` differs from the original by
exactly those two lines (`diff`, 2026-12-22: `57d56 < b.missing += want`, `71c70 < b.missing = max(b.missing-refund,
0)` / `> b.missing = min(b.missing+r.reserved-refund, budgetCapacity)`). So a Welcome still streaming has taken
nothing, the bucket of two serves the second and the third: TestMB1_2's third check fails.

Under F2 the three superseded requests reserve outside the lock and race the newest one, so the number answered is 0
or 1 depending on the schedule; the last check of TestMB1_1 (« a request that was not answered was charged », no
Welcome left) fails on every schedule, and is the kill reason.

Measured on the witness (revision 1, 2026-12-22, each mutant through Go's overlay with `-v`): F1
`mb1_test.go:88` « answered 2 times, want once » and `:91` « a request that was not answered was charged »; F2 `:88`
« answered 0 times » and `:91`; F3 `panic: deadlock: all goroutines in bubble are blocked`; F4 `:129` « a third was
not reset: the streaming one holds no reservation »; F5 `:53` and `:120` « a full bucket served more than B / total =
1533 Welcomes ». Criterion `go-mutants`, run verbatim: all five killed (gate log, `gates/MB1/FREEZE.md`).

## Open points

- §8.2.1's sentence « Cela vaut pour Redeem » names a member's Ask explicitly, and `Invitation.tla` models a member's
  Ask waiting for the admission lock and its supersession (with a mutant the model catches) → MB2.
- `TestNewerRequestSupersedes` polls `DecisionsWaiting` under a 10 s wall-clock deadline; it moves to `synctest.Wait`
  like `TestMB1_1`, which also retires its row of TB1's census of clock bounds → MB3.

## Sources

- Go `testing/synctest` (Go 1.25+, this module is on 1.27.5): `synctest.Wait` « blocks until every goroutine within
  the current bubble, other than the current goroutine, is durably blocked »; a send or receive on a channel created
  in the bubble is durably blocking, a mutex is not. https://pkg.go.dev/testing/synctest ;
  « Testing concurrent code with testing/synctest », https://go.dev/blog/synctest .
- The test-hook pattern (unexported hook, set from `export_test.go`, nil in production) and why it was not needed:
  `internal/invite/export_test.go` already uses it (`WithHooks`, `DecisionsWaiting`).
  The standard library does the same, e.g. `net/http`'s test-only exports and hooks:
  https://go.dev/src/net/http/export_test.go .
- RFC 2697 (single-rate token bucket), cited by `protocol/invite/budget.go`.
- Spec §8.9.5 and rules IV-3, IV-8 (`docs/protocol/spec.md`); ADR 0046 (repeatable admission).
