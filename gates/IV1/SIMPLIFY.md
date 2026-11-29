# IV1 — /simplify review (step 3)

Diff : 7b1e34f..working tree (worktree `inkwell-iv1`, block IV1, step 2), Go and `scripts/netsim/mutants.toml`.
Four read-only reviews (reuse, simplification, efficiency, altitude) ran on the whole diff; the findings were deduplicated
and each was applied or dismissed below. After the fixes the touched packages pass with `-race`, MG1-MG7 are caught
(anchors of MG3, MG5 and MG7 moved with the code, tuples unchanged) and the out-of-tree NS8 witness passes 10/10.

## Applied

| Finding | Change |
|---|---|
| Vector decoding written twice (`protocol/invite/decide_test.go` and `protocol/conformance/invite.go`) | `TestDecideVectors` and `TestRetryVectors` run `invite.json` through `conformance.Reference`, as `protocol/admit` and `protocol/directup` do; one table of names |
| The first-send time held twice (`join`'s closure and `attempts`) | `attempts` owns it and passes it to the attempt (`admitFunc`) |
| A failed reconnection decided by a second `NextAttempt` call | the failure is logged and left to the next attempt, which fails in transport at once: `NextAttempt` is the one decider; the reconnection's deadline is the start budget, not a fresh 30 or 150 s |
| Hand-written timer and `select` in the retry loop | local `sleep(ctx, d)` |
| The whole member list encoded under the admission lock for a stranger's Redeem without a ticket | the Welcome is encoded only when the size can matter (`Decide` answers Invalid first, IV-3 order, proved by `TestDecideInvariants`); one `welcome()` helper for both encodings |
| `addAsk` collected the waiting Asks into a slice on each Ask | a plain loop |
| The close rule of a stranger written twice (`sweep`, end of an exchange) | `Node.closeStranger`, one rule for both (IV-6) |
| One-byte read buffer allocated per stream | a stack array |

## Dismissed

| Finding | Why |
|---|---|
| `Host.waiting` is read only by a test hook | it is the observable of « waits for the admission lock » that `TestNewerRequestSupersedes` needs to order its two requests without sleeping; one int |
| `invites.lobby` exists for a test | the lossy lobby must wrap the real node after the runtime started; injecting through `newInvites` would mean a second runtime constructor |
| `Fits`/`FitsNow` could be one size field | the `Situation` mirrors the frozen vectors' context (`fits`, `fits_now`) |
| Re-exported constants in `internal/invite` | the package forwards the protocol's API to the application (`protocol.go`), as for every other name |
| A shared `peerCounter` for `connecting` and `lobbying`, a counted window `OpenWhile` on the node | wider refactors of `node.go` and of the `lobbyNode` interface than the block needs; the sentinel window is local to `invites` |
| The retry loop belongs in `invite.Joiner` | plan §8 puts it in `internal/app` (`enter`), which owns the reconnection |
| `IssueIf` takes a callback | the deadline is the lobby's clock (`inv.now`), not the trust list's; one user, kept narrow |
| `welcomed` purge on each Welcome, one lock per peer in `sweep` | bounded by the members answered in 2 s, and by the connected peers; not on a hot path |
| `pickName` not used by the other decoders of `conformance` | outside the diff |
| `addsOf` written in two test packages | two packages, three lines |

## Decision taken at step 2 (recorded in `docs/autonomous-decisions.md`)

- IV-8 counts the Welcomes a member asks again (IV-2). An admission's own Welcome is not counted, so a member's first
  request right after its admission is answered: the frozen NS8 witness retries at once on its fake clock.
- `TestJoinCancelledInvitationIsUsed` (PC1b, J-2) asserted today's « the same text after « Annuler » is Invalid ». Under
  IV-2 the same device is a member and gets the Welcome again with nothing signed; the test now asserts that, and that
  another device is refused.

## Security review of the code (Opus, adversarial, after the smoke): fixes in TDD

Verdict « accept with fixes ». Each fix came with a test that failed first on the code before it (the failure read).

| # | Finding | Fix | Test, failure first seen |
|---|---|---|---|
| 1 (major) | every member request rebuilt the whole Welcome (up to 256 KiB) under the admission lock, IV-8's refusal included | `p.SizeMatters` (pure: does `Decide` depend on the size?) skips any build for a request refused before the size; the Welcome is cached per state of the list (its length: the list only grows) | `TestMemberWelcomeBuilds`: « 10 requests refused for their rate built the Welcome 10 times », « built 11 more times »; `TestSizeMatters` |
| 2 | the size was checked before the wiring signed: another admin's ops could grow the list meanwhile, and TooLarge came after a signed Add | `HostConfig.Issue` takes the host's `ok` check, run by `Wiring.IssueIf` on the wiring goroutine right before the signature: deadline and size on the list of that instant | `TestRefusalChangesNothing`, case « a list grown past the bound while the Add waited for its signature »: it answered a Welcome with the Add signed |
| 3 | `select` may pick the lock's token for a stream that has ended | after the lock, an ended `ctx` releases it: no answer, nothing signed | `TestEndedStreamSignsNothing`: « a Redeem whose stream had ended was answered (437 bytes) » |
| 4 | the joiner's window let in every authenticated stranger until it closed; the first `Connect` had no deadline | `p2p.Node.Allow(peer, until)`: a window for one peer; a join lets in its host, a greeting the devices it greets; the first `Connect` is bounded by the request's deadline | `TestJoinWindowLastsTheRequest`: « a window opened to "" until 2562047h…: a join lets in its host only »; `TestAllowLetsInThatPeerOnly` |
| 5 | a lost Declined made the joiner's retry ask the people again | a decline by a person or by `T_ask` is remembered for `T_ask` (64 devices at most, the oldest forgotten first): a new Ask gets Declined at once, through `Decide(StageAnswer, EndDecline)`; the decision core and the vectors are unchanged; spec IV-4 and CHANGES say it | `TestDeclinedIsRemembered`: the retry got no answer while the people were asked again |
| 6 | the survivor `lobby.go:215` was not equivalent: a 255-byte string that starts with `\xff` | the test pins it | `TestEncodeKeepsALongestName`, which fails on the mutant |

The model (`Invitation.tla`) already decides size and signature in one atomic step (`HostCommit`, `HostAskDone`), which
is what fix 2 makes true of the code; a remembered decline is a person's decline in the model's terms (`HostAnswer`),
a subset of its behaviours. Neither needs a model change. MG3's anchors follow fix 2 (both size checks off), MG6's
follow fix 4 (the host's window for 2 min); the tuples are the frozen ones.

## mutation protocol/invite

gremlins on `./invite` from `protocol/` (4 workers, coefficient 10, `-count=1`, memcap): before IV1 72.97 % (20 lived).
After IV1, with the tests of `bounds_test.go` and `decide_test.go`: 94.38 %, 84 killed, 5 lived. The security review
showed one of the five (`lobby.go:215`) was not equivalent; `TestEncodeKeepsALongestName` kills it (checked by hand on
the mutant), so 4 survive, each equivalent: the mutated program gives the same verdict on every input. The gremlins
measure is rerun once the machine is free (`SizeMatters` adds mutants).

| Survivor | Mutant | Why equivalent |
|---|---|---|
| `lobby.go:74` `len(b) > MaxRequest` → `>=` | refuses a request of exactly 4096 bytes as too long | the longest valid request is a Redeem of 1 + 32 + 16 + 1 + 255 = 305 bytes: a 4096-byte input is refused by the decoder anyway, with `ErrMalformed` in both |
| `lobby.go:249` `v > MaxReply` → `>=` | an op length of exactly 262 144 is « length » | after the reply's header fewer than 262 144 bytes remain, so the original's `take` fails « truncated »: `ErrMalformed` in both |
| `lobby.go:250` `r.err == nil` → `!=` | an oversize op length no longer sets the error | it returns 0, so the next op decodes from 0 bytes and `trust.Decode` fails: `DecodeReply` returns `ErrMalformed` in both |
| `ticket.go:123` `len(s) < len(textPrefix)` → `<=` | the bare prefix « inkwell1: » is « not an invitation » | the original decodes an empty body and fails on the version byte, truncated: `ErrMalformed` in both |

## Regression `TestLanAskAndAnswer` (gate criterion `regression`)

Red three times in three at rest (`-race -count=3`), each time « timed out waiting for the second request » after 15 s.
The suspect, the joiner's one-peer window (`Node.Allow`, fix 4), is not the cause.

- **Cause.** Fix 5 (spec IV-4): a device whose Ask a person declined gets Declined at once to any new Ask for `T_ask`,
  and the people are not asked again. The test, written before IV1, declined Bob and then had Bob ask again at once,
  expecting the host to show the request: that is the behaviour IV-4 now forbids.
- **Proof.** A probe test read the second Ask's result: « the request was declined » after 14 ms, the host showing 0
  requests (the Ask reached the host, so the window let it through). With the remembered decline disabled in
  `Host.addAsk` (the one condition, restored after), the unchanged test passed.
- **Fix.** The test follows the frozen rule, and asserts more, not less: Bob's second Ask must end Declined
  (`RefusedError{ReasonDeclined}`) with no request shown to the people (an app-level IV-4 witness over the real LAN);
  the accept path (reader, held answer, restart, link) runs for a third device, Carol, as before for Bob. The code is
  unchanged. `nearbyHost` replaces the inline mDNS wait, now used twice.
- **Results.** `TestLanAskAndAnswer` `-race -count=3`: 3 passes; `internal/app` and `internal/invite` `-race`: ok;
  `mise run lint`: ok.

## Defect SHEET-MU and its re-formalization (2026-11-29)

- **Defect.** IV-2 gave a member's Redeem its Welcome « without touching tickets ». A member re-invited 16 times
  within 15 min (an open ticket lives 15 min) filled the host's table of 16 open tickets (`maxTickets`), and the host
  could no longer invite anyone: e2e SHEET-MU failed under WebKit on IV1's candidate run.
- **Fix (code, accepted by the cross-family review `gates/IV1/MU-REVIEW.md`).** A member's Redeem answered with a
  Welcome spends the open ticket it presents; nothing is signed; a refusal or no answer leaves the ticket.
  `protocol/invite/decide.go` (`Consume` on a member's Welcome for a Redeem of an outstanding ticket),
  `internal/invite/flow.go` (the consume moved out of the signing branch), the vector
  `lobby-redeem-member-ticket-outstanding` (`consume: true`), spec §8.2.1 IV-2, CHANGES.md, and the new test
  `TestMemberRedeemSpendsTicket`.
- **Why the model missed it.** `Invitation.tla` had one ticket and no member presenting an open one: on IV-2's member
  path the ticket was never outstanding, so « changes nothing » and « spends the ticket » were the same behaviour.
- **Re-formalization (smallest change that exhibits the rule).**
  - Two constants: `MaxReinvite` (re-invitations of the member `j`) and `MaxOpen` (the bound on open tickets).
  - `HostReinvite` (never fair; only while fewer than `MaxOpen` tickets are open, only a member) and `ReinviteExpire`.
  - `j` presents any text it holds (`pres`, chosen at `JSend`).
  - The new rule operator `MemberSpends == MemberReply = "welcome"`, read in `HostCommit`'s member branch.
  - The ghost `served` and the property `ServedSpent` (S9, IV-2): a ticket a Redeem was answered with the Welcome for
    is spent, a member's included. `TypeOK` checks `NOpen <= MaxOpen`.
  - Every existing configuration has `MaxReinvite = 0`, `MaxOpen = 1`: `IV1Redeem` and `IV1Ask` keep exactly their
    state counts (86,848 and 37,134 distinct) and now also check S9 on the first ticket.
  - The new sound configuration `InvitationReinvite.cfg` (`IV1Reinvite`): one circuit loss, two re-invitations with
    at most one open ticket, room 1 and one outside growth. 166,281 states, 49,434 distinct, depth 23, liveness
    included, 11 s.
  - MI20 `IV1MemberKeeps` (`MemberSpends <- Off`, the old IV-2) is caught by `ServedSpent` in 11 steps: `j` signed in,
    its Welcome lost, `j` re-invited, its retry presents the re-invitation and gets the Welcome, and the ticket stays
    open, filling the one place.
  - MI21 `IV1MemberSpendsRefused` (`MemberSpends <- On`) is caught by `RefusalChangesNothing` in 12 steps: a member's
    TooLarge spends the ticket.
  - Two witnesses: `IV1WitnessMemberServed` (a member's Welcome spends an open re-invitation) and
    `IV1WitnessInviteAfterSpend` (with the table full, the spend gives the place back and a person invites again).
  - IV1 is now 37 runs (3 sound, 22 mutants, 12 witnesses), 101 s here without the cache (84 s before). That is about
    3 min hosted at CI2's ratio of 1.8, so TLA shard 2/3's cold peak stays about 19.5 min of its 45.
- **Gate.** `gates/IV1r.toml` supersedes `gates/IV1.toml` as a whole. The `vectors` digest is
  `791a4905f2d03db8cff5a6b5630ec8a27a4aee72ed9cb0246dcdace88998e593` (still 45 cases), computed here by the criterion's
  own canonical form; HEAD's file gives the frozen `e7a38a42…`. `tla` counts 37 runs and checks the structure of
  `MemberSpends` and `ServedSpent`. Every other criterion is byte-identical (checked by parsing both files). IV1r's
  `docs`, `tla` and `vectors` criteria pass on the worktree (`tla`: 144 s with the wait for an idle machine).
- **Not covered (README).** A stranger presenting a re-invitation; more than one open ticket at once; a re-invited
  member's new join after it joined (its retry within the same join reaches the same host decision).
