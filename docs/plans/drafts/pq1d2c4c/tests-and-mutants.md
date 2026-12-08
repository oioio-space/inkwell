# PQ1d2c4c — named tests and mutants (step 1 draft, 2026-12-08)

What the gate requires, by the plan's « What must be proven ». Rule 16: each assertion at the cheapest layer that
keeps its defect class. Layers: the model (`AskReason.tla`, done at step 1); vectors on the pure codec and decision
(`protocol/invite`); Go unit and model tests on the `internal/invite` host and joiner over the in-memory `direct` lobby
with the fake clock (`T_ask`, the memory's span and bound are time rules: never real time); one Go app test over two
real runtimes (the wiring `Session.SetVisible(on, name)` → `NearbyPerson.Name`); Vitest component tests (what the
screens render); one Playwright walkthrough with two instances on the loopback LAN (the only place both screens exist).
No netsim scenario: Ask is LAN-only and no netsim topology shares a LAN (`drafts/pq1d2c4/current-state.md` §6).

The end by `T_ask` is proven with the fake clock (Go), not in the walkthrough: a real 120 s wait buys no defect class
the Go test misses. The walkthrough reaches `NoAnswer` by the window's end (the host switches « Visible à proximité »
off while the Ask waits), which is the same reason on the wire and costs seconds.

## Model (step 1, done)

| Run | What | Result |
|---|---|---|
| `INKWELL_TLA_ONLY='^AskReason'` (21 runs) | 2 sound (`AskReason`, `AskReasonEvict`), 14 mutants MR1-MR14, 5 witnesses (`docs/protocol/tla/README.md`, « AskReason ») | all green, 170 s in `mise run formal` without the cache |
| ancestors `^IV1(Ask|PQAsk|NoAskEnd|WindowKeepsAsk|StreamKeepsAsk)$` | `Invitation` unchanged; IV-4's ends and `NoLateAccept` keep holding | unchanged files: reused verdicts are acceptable outside the gate; the gate runs them with `INKWELL_FORMAL_NO_CACHE=1` |

## Vectors (code step; content frozen in `vectors.md`)

| Test | Layer | Defect class |
|---|---|---|
| `TestCorpus/lobby2.json/rp-*` (`protocol/conformance`, Go reference) | vectors, Go | the codec or the cleaning rule differs from §8.9.1 (third string, bound 769, reasons `5`/`6`/unassigned, `shown`) |
| `TestLobby2Vectors` (`protocol/cmd/vectors/lobby2_test.go`, independent runner, new `lobby_reply_v2` branch with its own decoder and cleaning from the spec) | vectors, independent | the reference and the spec text disagree |
| `TestDecideVectors`, `TestRetryVectors` (`protocol/invite/decide_test.go`) | vectors, Go | `Decide` answers another reason per cause (`lobby-answer-timeout`, `-window`), the memory is not a case of the decision (`lobby-ask-remembered-*`), NoAnswer retried |
| `TestGenerateMatchesCommittedCorpus` (`protocol/cmd/vectors/main_test.go`) | generator | the JSON was edited by hand |
| gate criterion `vectors-match-draft` (a short Python check) | — | the generated `lobby2.json`/`invite.json` cases differ from `drafts/pq1d2c4c/vectors.md` (ids, verdicts, expectations, SHA-256 of long inputs) |

## Go (`protocol/invite`, pure)

| Test | File | Defect class |
|---|---|---|
| `TestDecideReasonPerCause` (new, table over every `End` × member × visible) | `protocol/invite/decide_test.go` | IV-4: `EndDecline` → Declined; `EndTimeout`, `EndWindow` → NoAnswer; `EndStream` → no answer; `EndAccept` → IV-3; nothing signed on a refusal |
| `TestDecideRememberedReason` (new) | `protocol/invite/decide_test.go` | a stranger's Ask while visible with `Remembered` = r answers r (Declined or NoAnswer), before Busy; not visible: no answer; member: Welcome |
| `TestReplyBounds` (changed: reasons 1-4 and 6 decode, 0, 5, 7-255 refused; a Hello of 769 bytes decodes, 770 is refused) | `protocol/invite/bounds_test.go` | registry §20.7 and the Hello bound |
| `TestReplyRoundTrip` (changed: Hello with `Name`, empty and 255 bytes) | `protocol/invite/lobby_test.go` | `Encode` drops or cuts the name; `DecodeReply` misreads it |
| `TestCleanNameRule` (new; with the function moved into the protocol module, see `vectors.md` §1) | `protocol/invite/lobby_test.go` | the normative cleaning: letters `L*`, digits `Nd`, ` -_.[]`, trim, 40 code points (not bytes), trailing space trimmed after the cut, empty allowed |
| `FuzzReplyDecode` (seeds: every `rp-*` input) | `protocol/invite/lobby_test.go` | the decoder panics or accepts trailing bytes on a fuzzed Hello |

## Go (`internal/invite`, host and joiner, fake clock)

| Test | File | Defect class |
|---|---|---|
| `TestAskEndReasonOnTheWire` (new, table: refuse, `T_ask`, window off, window's natural end, stream end) | `internal/invite/pq1d2c4c_test.go` | the reason the joiner's `RefusedError` carries is the host's cause (Declined / NoAnswer / NoAnswer / NoAnswer / no reply and `ErrNoAnswer` at the joiner) |
| `TestDeclinedIsRemembered` (changed: asserts the remembered reason) and `TestNoAnswerIsRemembered` (new) | `internal/invite/admission_test.go` | the memory replays the reason it answered (Declined after a refusal, NoAnswer after `T_ask`), until `T_ask` after the end, then the people are asked again |
| `TestWindowEndIsNotRemembered` (new) | `internal/invite/pq1d2c4c_test.go` | an Ask ended by the window waits for a person in the next window (no replay) |
| `TestDeclineMemoryForgetsOldest` (new: 65 devices judged, the first one asks again) | `internal/invite/pq1d2c4c_test.go` | the bound of 64, oldest first; a forgotten device waits for a person |
| `TestDeclineMemoryOnlyInWindow` (new) | `internal/invite/pq1d2c4c_test.go` | a remembered device asking while the window is closed is reset with no reply |
| `TestAskReasonModel` (new, `pgregory.net/rapid` state machine; reference = `AskReason.tla`'s rules: cause → reason table, memory of the last judgement, never window or stream, span `T_ask`, a bound shrunk to 2 by a test hook or the real 64 with ≤ 66 devices) | `internal/invite/pq1d2c4c_test.go` | any sequence of {Ask by device d, reply lost then retry, refuse, accept, advance clock, window off/on} gives the joiner the reason of the host's cause, and the memory's replays and forgettings of the model |
| `TestHelloCarriesNameGivenAtOpening` (new) | `internal/invite/pq1d2c4c_test.go` | `SetVisible(true, name)` serves `name` cleaned; empty allowed; a rename shows only after a new `SetVisible(true, …)`; `SetVisible(false, …)`: no Hello |
| `TestHelloOnlyWhileVisible` (existing ancestor) | `internal/invite/flow_test.go` | no Hello, hence no name, outside the window |
| `TestJoinerShowsNameOrMachine` (new) | `internal/invite/pq1d2c4c_test.go` | `Joiner.Hello` returns the cleaned name, and the machine when the cleaned name is empty |
| `TestOnExpiredNamesTheRequestThatTimedOut` (existing ancestor, comment updated: the wire now says NoAnswer) | `internal/invite/pq1d2c4b_test.go` | the host's own person still learns the expiry |

## Go (`internal/app`)

| Test | File | Defect class |
|---|---|---|
| `TestAskOutcomeCodes` (changed: a row `ReasonNoAnswer` → `CodeAskNoAnswer`, and its wrapped form) | `internal/app/pq1d2c4a_test.go` | `askCoded` maps NoAnswer to the refusal's code, or to `CodeJoinInvalid` |
| `TestNearbyShowsChosenName` (new; two runtimes on the LAN, as `TestLanAskAndAnswer`; the gate fails on SKIP) | `internal/app/pq1d2c4c_test.go` | the wiring: `Session.SetVisible(true, "Marc")` on one runtime → `Nearby()` on the other has `Name` "Marc"; `SetVisible(true, "")` → `Name` "" and `Machine` set |
| `TestLanAskAndAnswer`, `TestNotVisibleIsInvisible` (existing ancestors) | `internal/app/invites_test.go` | the Ask path and the closed window unchanged |

## Webview (Vitest, `frontend/src/ui/askJoin.test.ts`)

| Test | Defect class |
|---|---|
| `J2n shows the sharer's name in each nearby row, the machine when the name is empty` (new) | UI: the row renders `machine` though `name` is set, or nothing when it is empty |
| `J3n names the person in the sent message` (new) | `join.ask.sent` uses the machine though a name is known |
| `J5d shows the refusal text for ask-declined and the no-answer text for ask-no-answer` (new, replaces the declined case of J5): asserts the exact strings of « Texts » below, fr and en: `ask-no-answer` after asking a row with name « Marc » → `join.ask.no-answer` with « Marc »; a row with an empty name → the same key with the machine; a row whose name and machine are both empty → `error.ask-no-answer`; `ask-declined` → `error.ask-declined`, unchanged | the two codes render the same text, the UI does not interpolate the row's name, the fallback order is wrong, or a name is expected on the coded-error path |
| `i18n` catalog tests (existing) | every new key in both catalogs, `codes_gen.go` regenerated (`CodeAskNoAnswer`) |

## Walkthrough (Playwright, `frontend/e2e/ask.spec.ts`, alice hosts, bob asks, loopback LAN)

| Test | Defect class |
|---|---|
| `ASK-4 the nearby row names the sharer` (new): alice sets her name « Alice » (share dialog field), turns visible; bob's row reads « {title} — Alice »; alice with no name: bob's row reads the machine | the name does not travel end to end |
| `ASK-5 a closed window reads as no answer, not a refusal` (new): alice sets her name « Alice », turns visible; bob asks; alice turns « Visible à proximité » off; bob's alert has exactly the text « Alice n'a pas répondu. Demandez-lui de garder Inkwell ouvert et visible, puis demandez de nouveau. » (French interface) and not « n'a pas accepté »; alice's member list unchanged | NoAnswer reaches the person as a refusal |
| `ASK-2` (existing, strengthened): the alert has exactly `error.ask-declined`'s French text (unchanged) and not « n'a pas répondu » | a refusal reads as no answer |

## Mutants (each must be killed; a timeout or a build failure counts as surviving)

Go mutants: one catalogue, `internal/invite/pq1d2c4c.mutants.toml` (protocol files included, run from the copy's
`protocol/`), anchor and replacement as `pq1d2c4a.mutants.toml`. Anchors on existing code are exact today; anchors
on new code are fixed by the implementer once it exists, before the gate's freeze of the catalogue. UI mutants use
`withMutant` (`frontend/src/mutant.ts`) inside the named Vitest tests.

| ID | Model twin | Defect (one realistic compiling edit) | Killed by |
|---|---|---|---|
| G1 | MR1 | `Decide`: `EndTimeout` answers `ReasonDeclined` (the new `case EndTimeout, EndWindow:` arm split back) | `lobby-answer-timeout`; `TestDecideReasonPerCause`; `TestAskEndReasonOnTheWire` |
| G2 | MR3 | `Decide`: `EndWindow` answers `ReasonDeclined` | `lobby-answer-window`; `TestDecideReasonPerCause`; ASK-5 |
| G3 | MR2 | `Decide`: `EndDecline` answers `ReasonNoAnswer` | `lobby-answer-decline`; `TestDecideReasonPerCause`; ASK-2 |
| G4 | MR6 | `addAsk` replays `p.Decide(p.Situation{Stage: p.StageAnswer, End: p.EndDecline})` (today's line, `internal/invite/flow.go`) instead of the remembered reason | `TestNoAnswerIsRemembered`; `TestAskReasonModel` |
| G5 | MR5 | the memory stores the other reason (`ReasonDeclined` ↔ `ReasonNoAnswer` at the store) | `TestDeclinedIsRemembered`, `TestNoAnswerIsRemembered`; `lobby-ask-remembered-*` |
| G6 | MR7 | `if ans.end == p.EndDecline \|\| ans.end == p.EndTimeout` (`flow.go`, today's line) gains `\|\| ans.end == p.EndWindow` | `TestWindowEndIsNotRemembered`; `TestAskReasonModel` |
| G7 | MR9 | the same line loses `\|\| ans.end == p.EndTimeout` (only a person's refusal remembered) | `TestNoAnswerIsRemembered`; `TestAskReasonModel` |
| G8 | MR10 | `s.Visible && ok && now.Sub(at) < AskTimeout` (`addAsk`, today's line) loses `s.Visible &&` | `TestDeclineMemoryOnlyInWindow`; `lobby-ask-remembered-not-visible` |
| G9 | — | `DecodeReply` accepts every reason from 1 to 6 (`rep.Reason < ReasonInvalid \|\| rep.Reason > ReasonNoAnswer`, `5` not excluded) | `rp-refused-reason-5`; `TestReplyBounds` |
| G10 | — | `DecodeReply` refuses `6` (the range kept at `ReasonFailed`) | `rp-refused-no-answer`; `TestReplyBounds` |
| G11 | — | `MaxReply` kept at `1 + 2*(1+maxFieldLen)` | `rp-hello-max`; `TestReplyBounds` |
| G12 | — | `Reply.Encode` writes `Machine` and `Title` only (the name dropped) | `TestReplyRoundTrip`; `rp-hello-name`; `TestHelloCarriesNameGivenAtOpening` |
| G13 | — | the host serves the name uncleaned (`Name: h.name` instead of the cleaned one) | `TestHelloCarriesNameGivenAtOpening` |
| G14 | — | the joiner returns `Machine` though the cleaned name is not empty (fallback inverted) | `TestJoinerShowsNameOrMachine`; `rp-hello-name` (`shown`) |
| G15 | — | the cleaning cuts at 40 bytes instead of 40 code points | `rp-hello-name-255`; `TestCleanNameRule` |
| G16 | — | `askCoded`: `case invite.ReasonDeclined, invite.ReasonNoAnswer:` → `CodeAskDeclined` | `TestAskOutcomeCodes`; ASK-5 |
| G17 | — | the memory's eviction drops the newest instead of the oldest (`at.Before` → `at.After`, `rememberDecline`, today's line) | `TestDeclineMemoryForgetsOldest` |
| G18 | MR11 | `hello()` serves without the visibility check | `TestHelloOnlyWhileVisible` (ancestor) |
| U1 | — | `AskJoin.svelte`: the row's text uses `person.machine` whatever `person.name` | `J2n …` |
| U2 | — | the row uses `person.name` with no fallback (empty row text) | `J2n …` |
| U3 | — | `ask-no-answer` rendered with the refusal's key | `J5d …` |

Equivalents to justify in `SIMPLIFY.md` if gremlins reports them: the memory's sweep boundary (`>=` vs `>` at exactly
`T_ask`, a single instant under the fake clock, pinned by `TestDeclinedIsRemembered`'s `T_ask - 1 ms` / `T_ask`
steps; any survivor here gets a test, not a justification, unless shown equivalent). `protocol/invite` is a
`protocol/*` package: « fini » step 5 requires gremlins ≥ 95 % on it.

## Texts (decided by the integrator, 2026-12-08)

The coded errors stay static: no name crosses the coded-error path (rule L-9). The asker's screen already shows the
host in the row it asked from; on `ask-no-answer` the UI interpolates that row's shown name itself (the cleaned `name`,
else the cleaned `machine`, §8.9.1), and uses the nameless static text only when both are empty. `ask-declined` keeps
its text.

| Key | fr | en |
|---|---|---|
| `join.ask.no-answer` (new, parameter `{$name}`: the row's shown name) | « {$name} n'a pas répondu. Demandez-lui de garder Inkwell ouvert et visible, puis demandez de nouveau. » | « {$name} did not answer. Ask them to keep Inkwell open and visible, then ask again. » |
| `error.ask-no-answer` (new, static; code `CodeAskNoAnswer`, `ask-no-answer`) | « La personne n'a pas répondu. Demandez-lui de garder Inkwell ouvert et visible, puis demandez de nouveau. » | « They did not answer. Ask them to keep Inkwell open and visible, then ask again. » |
| `error.ask-declined` (unchanged) | « La personne n'a pas accepté votre demande. Vérifiez avec elle, puis demandez de nouveau dans quelques minutes. » | « They did not accept your request. Check with them, then ask again in a few minutes. » |

`share.nearby.item` (« {$title} — {$machine} ») and `join.ask.sent` (« Demande envoyée à {$machine}… ») keep their
texts; the UI passes the row's shown name as the parameter (J2n, J3n). The gate's catalog criterion checks the three
rows above in both catalogs, as `gates/PQ1d2c4br.toml`'s did.

## Required code-step changes (decided by the integrator, 2026-12-08)

1. **The cleaning rule moves into `protocol/invite`** (normative since §8.9.1; `protocol` imports nothing of
   inkwell): one exported function there, used by the Go conformance runner for `lobby_reply_v2`'s `shown`;
   `internal/identity.CleanName` calls it, no second copy. `TestCleanNameRule` lives with it; the existing
   `internal/identity` tests stay as ancestors.
2. **`invite.Situation` gains `Remembered Reason`** (zero: nothing remembered): `Decide` answers it for a stranger's
   Ask while visible, before the Busy count, after IV-2's member check; `internal/invite.addAsk` fills it from the
   memory and stops hard-coding `Decide(StageAnswer, EndDecline)`; the memory stores the `Reason` it answered. The
   `lobby_decide` context `remembered` maps onto it (`vectors.md` §2).
3. Memory only while the window is open and before Busy: confirmed (today's `addAsk` order), now in §8.2.2.
