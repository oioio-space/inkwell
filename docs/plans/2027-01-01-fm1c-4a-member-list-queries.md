# FM1c-4a: what the member list tells a decision

Rules SV-1 to SV-7 of `docs/protocol/spec.md` § 4.2; gate `gates/FM1c-4a.toml`; plan
`docs/plans/2026-12-31-fm1c-files-split.md`, D1. Today an admin who is removed loses every decision they ever took,
since no op says what its author had seen of them. This block adds the sentence and the questions; the journal is
FM1c-4b.

## API (`protocol/trust`, pure additions)

```go
// heads, each once, those covering subject's first; never issues an op; the list does not modify the slice
type DecisionHeads func(subject ed25519.PublicKey) []Hash
type Option func(*List)
func WithDecisions(heads DecisionHeads) Option
func NewV3(id ProjectID, opts ...Option) *List                // no call site changes

type Cut struct{ Seen []Hash; Hash Hash }
func (l *List) InPast(h Hash, frontier []Hash) bool
func (l *List) EverAdmin(key ed25519.PublicKey, frontier []Hash) bool
func (l *List) AdminAt(key ed25519.PublicKey, frontier []Hash) bool
func (l *List) CutsOn(key ed25519.PublicKey, frontier []Hash) []Cut // standing, not in frontier's past, in ≺ order
```

`IssueWith`, `Issue` and each op of `IssueBatch` ask the source for their own subject, **before** the list locks
itself (the journal may query the list), keep the first 64 heads and sort a copy of them. A template's own `Seen` is
replaced, by nothing when there is no head. A head given twice is a bug of the source: `ErrMalformed`, nothing is
signed. No source, or no head: today's bytes.

The source runs on the goroutine that issues. It must not issue an op itself (it would be asked again, without end), and
the journal must not hold its own lock while it issues one.

## Table of cases (`TestFM1c4aCases`, one subtest per line; C is an admin made by A)

| Case | `AdminAt(C)` | `EverAdmin(C)` | `CutsOn(C, nil)` |
|---|---|---|---|
| Empty frontier; frontier naming an unknown or a pending op | no | no | all: it has seen none |
| Frontier before C's admission | no | no | |
| C removed by A (r) | before r yes, at r no | yes at both | r |
| Demoted (d), then promoted again (u) | d no, u yes | yes | d: what C decided without seeing it stays dead |
| Two concurrent cuts, a demotion d and a removal r | at both no, at r no, **at d alone yes** | yes | d and r |
| Suspended (s), then resumed (v) | s no, v yes | yes | s: lifted, it still cuts what had not seen it (S3(b)) |
| Resumed while another suspends (s2) | at both no | yes | s and s2 |
| Suspended (s), then removed (r) and added again (i) | s no, i yes | yes | s and r |
| Cut by B, whose own removal did not see the cut (voided) | yes | yes | none |
| Cut by a junior of C | yes | yes | none; if C had already left, its departure alone |
| C's own departure (o) | at o no | yes | o |
| Demoted by B, leaves (o); a removal of B voids the demotion | at o no | yes | o, though not a « sortie » of §4.9 |
| C left (o), then signs another departure (o2) as if before | at both no | yes | o and o2: limit 2 below |
| C removed (r), then signs a departure as if before | at r no | yes | r: the departure is dead |
| Demoted (d), removed (r) by an accomplice who had not seen d | **at d alone yes** | yes | d and r: limit 1 below |
| C removed, had granted X without showing it | `AdminAt(X)` no | `EverAdmin(X)` yes | nothing names X |

`InPast(h, F)` is true for F itself and for a voided op, false for an unknown or a pending h. « At d alone yes » is
the fold's own answer: rule 4 keeps the removal and drops d. A decision C makes there has seen d, so it falls to the
removal, whose honest author cannot have held it; an accomplice's removal can name it.

Two devices with the same ops always answer the same, in any order of arrival: the answers read one fold, which is a
function of the set. `EverAdmin` and `InPast` never change once F is stored; `AdminAt` and `CutsOn` can, when a
concurrent op arrives: that is how a removal takes effect.

Two limits are accepted, each with its case in the table; the amendment of ADR 0030 states them:
1. An admin demoted, then removed by an accomplice whose op names it, makes a **new decision stand**
   (`DemotedStandsByAnAccomplice`). The accomplice is an admin and could have promoted them again, so nobody gains a
   power; but the decision still stands once the accomplice is removed. SV-5 stays as it is: an op and a decision are
   judged by the same lines. → FM1c-4b
2. Someone who **left** can make their own past decisions fall, at any time, by a second departure that names none.
   Letting one departure suffice would let them add new decisions after leaving, which is worse. Someone *removed*
   cannot do it. → FM1c-4b

A defect that the base already has, apart from this block: an admin who left comes back through a second key that they
alone made admin (`spared`, `protocol/trust/fold.go`), and that key's decisions stand too. → TR2

## Cost

The first question after an op arrives folds the list, as every reading does today (0.4 to 1.9 ms at 1,024 ops); the
others do not. Each makes at most 64 unions of 1,024-bit sets, then one pass over at most 1,024 ops. Worst lists found
(frontiers of 64; i7-1370P): an admin suspended 1,022 times gives `InPast` 1.0 µs, `AdminAt` 12 µs, `CutsOn` 28 µs; a
writer never made admin, whose list is read in vain, gives `EverAdmin` 3.7 µs. So a full journal (8,192 decisions, these
last three each) takes at most 0.36 s. The gate bounds each one (criterion « cost »).

Two hostile costs were found and removed:
- `lastLive` and `followsRemoves` were quadratic in the ops on one key: 98 µs per `AdminAt` with 510 suspensions and
  resumptions, 0.8 s per journal. They become one pass over bit sets, shared with the fold, so an op and a decision are
  judged by the same lines.
- « for each decision and each cut, `InPast` » is up to 1,024 × 1,023 questions of 1.1 µs, 1.1 s. So `CutsOn` takes
  the decision's frontier, which ADR 0030's signature did not. `InPast` stays, as the plan asks; if FM1c-4b ends
  without a use for it, it goes there.

The fold takes the same time as today (`BenchmarkFoldAtCap`, benchstat, 10 runs each: no difference at p < 0.05) on one
condition: what the sweep decided on a key **replaces** the sweep's table `base`, never adds to it. Kept beside it, the
« cascade » list cost 9 % more.

## Choices, and what was set aside

1. **`AdminAt` judges on the whole list, not on `past(F)` folded alone.** ADR 0030 D1(a) says both (« dans la liste
   pliée sur `past(Members)` », « règles 3(a) et S3(a) pour une op hypothétique »), and they differ: with the first, a
   removed admin promotes a second key in an antedated op and decides for ever through it, and no cut names that key
   (`NoPuppet`, mutant `FrontierAlone`). Keyhive and p2panda make the same choice: what a removed manager delegated
   falls.
2. **The journal orders the heads, the list keeps 64.** The plan put the cover in `List`, as `capPrev` does for
   `Prev`; but the list holds no decision, and `policy` depends on `trust`, never the reverse.
3. **Every kind carries `Seen`**, not only cuts: one rule without an exception, and a promotion that says what it had
   seen costs 32 bytes per head.
4. **Each cut answers for its own issuer.** Bob removes Alice having seen her decision; Carol, who received the removal
   but not the decision, suspends her: the decision falls (`LaterCutHadNotReceived`). Letting Carol's op inherit Bob's
   `Seen` was set aside. Colluding admins can already hide a decision and show it late: Bob removes Alice naming it,
   Carol removes Bob, and it stands. Without inheritance, a second cut of Alice by someone who did not receive the
   decision makes it fall; with it, it would not. What can appear is limited to what was signed before Bob's cut.
   - What falls may be the decision that kept a file: Bob trashes it, Alice restores it, Carol cuts Alice without having
     received that, and the file goes back to the trash. Nothing is lost while nothing purges. A purge must not rest on
     an order that a later cut can still reverse. → FM1c-14
   - Honest people can avoid it: Carol's list holds Bob's cut, whose `Seen` names a decision she lacks. Before cutting a
     key, a device fetches the decisions that the standing cuts on it name. → FM1c-5
5. **`seen` is not checked on reception.** No receiver can know what an issuer held. An admin who leaves it empty
   undoes decisions of the person it removes, which an admin can do by deciding the contrary.

## Prior art

- Keyhive, [convergent
  capabilities](https://github.com/inkandswitch/keyhive/blob/main/design/convergent_capabilities.md): a revocation may
  record the content heads it retains, which is `Seen`; a delegation dies with its issuer's standing. Its threat model
  says, as here, that late and antedated content cannot be told apart.
- Matrix, [server-server API v1.16](https://spec.matrix.org/v1.16/server-server-api/): an event is checked at the
  state before it **and** at the current one (« soft failure »), because a banned member can refer to old parts of the
  graph.
- [p2panda-auth](https://docs.rs/crate/p2panda-auth): « strong removal » voids a removed manager's concurrent actions
  and what depends on them. There one graph holds everything, so an op's parents say what its author had seen;
  decisions live in a second graph here, hence `Seen`.
- OpenMLS was set aside: MLS orders its commits, which a project without a server cannot.

## What FM1c-4b relies on

- A4: `EverAdmin(author, members)`. D1: `AdminAt(author, members)`, and each `CutsOn(author, members)` has the
  decision in the past of its `Seen`. Resolve the `Seen` of each cut once per fold, not once per decision.
- It gives `DecisionHeads`: a greedy cover of the subject's decisions, then the other heads, each once. ADR 0030 is
  amended there by choices 1 and 4, the two limits above and the new `CutsOn`, where « sortie » (D1(b)) means any
  standing self-cut.
- The queries do not limit the length of a frontier: the stated cost holds because a decision names at most 64 ops, so
  its decoder refuses more before any query. → FM1c-4b
- FM1c-5 gives the source where the application rebuilds a list (`internal/app/persist.go`, `buildList`); the list
  made at a join (`protocol/invite/welcome2.go`) is only stored, and issues nothing. There the source runs on the
  wiring's goroutine (`internal/app/wiring.go`, `Issue` and `IssueBatch`): calling `Wiring.do` from it would block for
  ever. → FM1c-5
- A decision stored between the call to the source and the lock of the list is not in `Seen`, and falls if it is the
  subject's: the application stores decisions on the goroutine that issues. → FM1c-5
- The code step: `trustquery.json` and its generator (`docs/plans/drafts/fm1c4a/`), copied as they are; no `enforce`
  until the TypeScript reference exists, since `PENDING_TS` is frozen empty.
