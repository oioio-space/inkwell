# IV1 — disposition of the cross-family review of the spec and the gate (round 1)

- **Review.** `gates/IV1/SPEC-REVIEW.md`: DeepSeek V4 Pro through `scripts/review-or.py`, $0.055, 2026-11-28, on the
  bundle `gates/IV1/review-bundle.md`.
- **Cut.** The answer was cut at `max_tokens` after the twelve questions, C1 and the beginning of C2. It is not rerun
  (coordinator's decision). The cut part of C2 is read from what was written: a slow network.
- **Verdict.** None was given; the twelve answers accept the design.

| Finding | Severity | Disposition | Where |
|---|---|---|---|
| Q1 root cause proven; CI evidence consistent | — | agreed, no change | — |
| Q2 IV-2 gives no oracle and no signature; IV-8 bounds the traffic | — | agreed, no change | — |
| Q3 order complete; a crash after the signature and before the ticket is consumed loses an in-memory ticket, with no danger | — | agreed, no change (the ticket is volatile by design, §8.3) | — |
| Q4 `D_dec` against the joiner's margin is sound | — | agreed, no change | — |
| Q5 IV-6 bounded; RF-4 counts places, not connections | — | agreed; the step 2 tests on the real node confirm it (plan §9) | — |
| Q6 retry schedule consistent; « connection closed » only on a fault | — | agreed, no change | — |
| Q7 a new member's Ask outside the window, to an **old** host (no IV-2), gets no answer, then retries, then « connexion perdue »: a compatibility nuance | minor | **accepted**: IV-9 now says it | spec §8.2.6 (IV-9) |
| Q8 the model's abstractions and fairness are valid; no vacuous property; mutants caught for the right reason | — | agreed. Re-checked after C1: three mutants (MI4, MI4 with MI16, MI18) had become uncatchable, because with a room of at most one op the size check masked a second admission. The room is now 0 to 2, and each is caught again by its named property | `tla/Invitation*.cfg` |
| Q9 no vector for a member whose Welcome would not fit | — | **accepted**, with C1 | `invite.json` |
| Q10 nothing indispensable missing from the gate | — | agreed, no change | — |
| Q11 the rejected options are rightly rejected | — | agreed, no change | — |
| Q12 D5 (no root in the Welcome) rightly not taken | — | agreed, no change | — |
| **C1** IV-2 answers a member with a Welcome without checking that it fits in 262 144 bytes; the list can have grown since the admission | **major** | **accepted.** See « C1 » below | spec IV-2, IV-3 step 1, §8.2.6; model; vectors; gate; ADR |
| **C2** (cut) a reply slower than the joiner's deadline: needless retries, a liveness limit the model does not show | minor | **accepted for the spec, rejected for the model.** See « C2 » below | spec IV-7 |

## C1

- **Rule.** IV-2: a member's Welcome obeys the same bound as any other. If it would exceed 262 144 bytes, the answer
  is `5 TooLarge` and nothing changes. IV-3 step 1 says the same. §8.2.6 names the residual: an admitted device whose
  Welcome was lost, and whose list then outgrew the bound, cannot join by invitation. That is the invitation's
  existing limit (`ReasonTooLarge`), to lift with a paged Welcome if it ever matters.
- **Model.**
  - The list's size is now a counter: the ops signed here plus `Grow`, the ops other admins add outside the lobby,
    never fair, bounded by `MaxGrow`. It is measured against the Welcome's `room` (0 to 2 ops, chosen at the start).
  - New rule operator `MemberSized`; new property `WelcomeFits` (S8): no Welcome over the bound is ever sent, a
    member's included.
  - `NoGhost` and `CommittedJoins` now accept TooLarge as an admitted device's outcome. That is the residual above,
    not a silent loss.
  - The old constant `fits` let the list grow without bound under a fixed answer. It was replaced, because it hid C1.
- **Mutant.** MI19 `IV1MemberNoSize` (`MemberSized <- Off`) is caught by `WelcomeFits` in 11 steps: `j` is signed in,
  its Welcome is lost, the list grows, and the retry would send an oversize Welcome. The witness
  `IV1WitnessMemberTooLarge` shows the residual is reached.
- **Vectors.**
  - Every `lobby_decide` case now has `fits_now` (the current list's Welcome fits; `fits` implies it).
  - There are four new cases: `lobby-redeem-member-too-large`, `lobby-ask-member-too-large`,
    `lobby-answer-accept-member-too-large`, and `lobby-redeem-member-too-soon-too-large` (IV-8's rate is decided
    before the size).
  - 45 cases in all.
- **Gate.**
  - `tla`: 34 runs, with `WelcomeFits`, MI19 and the witness.
  - `vectors`: the digest of the 45 cases.
  - `docs`: the IV-2 anchor.
  - `invite`: a new named test, `TestMemberWelcomeTooLarge` (« IV-2 member too large »).
  - `mutants`: Go mutant MG7, the member's Welcome sent without the size check.
- **ADR 0046.** Updated: its decision and its consequences list the bound.

## C2

- **Spec, accepted.** IV-7's margins hold only if the reply takes less than 10 s to arrive; the spec now states it.
  A slower reply is, for the joiner, a transport failure: it retries (IV-5), and IV-2 makes the retry harmless.
- **Model, rejected.** A reply that arrives after the joiner's deadline is, for every property, the same event as a
  reply lost on its way. The model already has that event: `CircuitClose` kills a reply in flight, and the
  `lostWelcome` witness reaches it. A separate « late » action would add states and no behaviour. Liveness under
  repeated slowness is bounded like liveness under repeated loss: by the attempts (IV-5), with the residual of §8.2.6.

## The formal runtime (coordinator's point 2, not a review finding)

- **Hosted cold times.** Over the last 54 CI runs of `main` (`gh run view`), the cold peaks are 21.3 min for TLA
  shard 1/3, 16.6 min for 2/3 and 32.5 min for 3/3, against a cap of 45 min each (`.github/workflows/ci.yml`,
  `timeout-minutes: 45`).
- **Ratio.** Measured here the same day: `SendPath` takes 44 s here and 79.9 s on GitHub (CI2's table), a ratio of 1.8.
- **IV1 as drafted (34 runs).** After C1, its two Wide configurations alone took 7.7 min here, about 14 min hosted:
  shard 2/3 would reach about 33 min, the level of 3/3.
- **Reduced, with evidence.** Every mutant and witness is caught on the two base configurations, and a second loss
  only repeats the first retry path. So the Wide runs are dropped from the suite; their one-off results are in the
  README. IV1 is now 32 runs, 84 s here, about 2.5 min hosted, so shard 2/3's cold peak goes from 16.6 to about
  19 min (42 %).
- **No rebalance, no cap raised.** 3/3 stays the nearest to its cap (72 %) and IV1 does not touch it.
- **Locally,** the cold sequential suite (about 35 min before IV1) is what needs several 900 s passes; IV1 adds 84 s
  to it.

# Code review (step 2, after the smoke)

- **Cross-family.** The bundle `gates/IV1/code-review-bundle.md` was prepared for it (ten questions).
- **Adversarial security review, Opus.** « accept with fixes »: one major finding and five more. All six were
  accepted and fixed in TDD; each finding, its fix and the test that failed first are in `gates/IV1/SIMPLIFY.md`,
  « Security review of the code ».

| Finding | Severity | Disposition | Where |
|---|---|---|---|
| A member forces the rebuild of the whole Welcome under the admission lock, IV-8's refusals included | major | accepted: no build before the size matters (`SizeMatters`), one build per state of the list | `protocol/invite/decide.go`, `internal/invite/flow.go` |
| TooLarge after a signed Add when the list grows between the check and the signature | — | accepted: deadline and size checked again where the list's changes are serialized | `flow.go`, `internal/app/wiring.go` `IssueIf`; spec IV-3, ADR 0046 |
| A stream that ended can still win the admission lock | — | accepted: an ended context gives the lock back, no answer | `flow.go` `lock` |
| The joiner's window lets in every stranger; the first connection has no deadline | — | accepted: `p2p.Node.Allow` for the host only; the first `Connect` bounded | `internal/transport/p2p/node.go`, `internal/app/invites.go` |
| A lost Declined asks the people again | — | accepted: the decline is remembered for `T_ask`, 64 devices at most | `flow.go`; spec IV-4, ADR 0046, CHANGES |
| Survivor `lobby.go:215` is not equivalent | — | accepted: killed by `TestEncodeKeepsALongestName` | `protocol/invite/bounds_test.go`; SIMPLIFY « mutation » |

# Defect SHEET-MU (2026-11-29): review of the fix and re-formalization

- **Review.** `gates/IV1/MU-REVIEW.md`, cross-family: **ACCEPT**. The fix is correct (only a member's outstanding ticket
  is consumed, and only when the Redeem is answered with a Welcome; a refusal or no answer leaves it). It is also
  safer: a served invitation can no longer be replayed by another device for 15 min. And it is complete (spec, vector,
  oracle invariant, `TestMemberRedeemSpendsTicket`).
- **Model.** The review judged the code and the spec; the model had not seen the case (one ticket, no member presenting
  an open one). Re-formalized per the golden rule: re-invitations bounded by `MaxOpen`, the property `ServedSpent`
  (S9, IV-2), the mutants MI20 (the old IV-2, caught by S9 in 11 steps) and MI21 (spend on refusal, caught by
  `RefusalChangesNothing` in 12 steps), and two witnesses. Details and numbers: `gates/IV1/SIMPLIFY.md`, « Defect
  SHEET-MU ».
- **Gate.** `gates/IV1r.toml` supersedes `gates/IV1.toml` as a whole: the `vectors` digest and the `tla` runs only.

| Finding | Severity | Disposition | Where |
|---|---|---|---|
| A member's Welcome left the ticket it presented open: 16 re-invitations filled the host's table (SHEET-MU) | major | **fixed**: IV-2 spends it, nothing signed; a refusal or no answer leaves it | spec §8.2.1, `decide.go`, `flow.go`, `invite.json`, `TestMemberRedeemSpendsTicket` |
| The model could not show it (one ticket) | major | **re-formalized**: S9, MI20, MI21, two witnesses | `Invitation.tla`, `InvitationReinvite.cfg`, README « Invitation » |
| The frozen gate pins the old corpus and 32 runs | — | **superseded** by `gates/IV1r.toml`, two criteria changed | `gates/IV1r.toml` header |
