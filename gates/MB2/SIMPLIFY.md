# MB2 — /simplify on the model diff

## Applied
- One shared action: the Redeem branch's supersession block became `Enqueue(d, s)`, called by both the Redeem and the
  member's-Ask branches of `HostRecv` — no copy, and the two paths cannot drift (reuse; the structure criterion pins
  the two call sites).
- Two ghosts only (`newest`, `supersededDecided`), grouped as `qvars` and threaded as one `UNCHANGED qvars` in the
  actions that do not touch them; they add no state to a sound run (the four unchanged counts in the README show it).
- `HostCommit` serves a member's Ask through its existing IV-2 branch: no new commit action, one comment line and the
  `served` guard (`Flow = "redeem"`) are the whole change there.

## Set aside
- An invariant « at most one `check` per device » instead of the ghosts: it states a mechanism, not the rule; S13
  (`SupersededSilent`) states IV-3 itself (a superseded request is never decided), and the ghosts cost no state.
- Modelling the accepted stranger's Ask at the lock: `HostAskDone` decides in one step (an admitted abstraction, so
  supersession cannot arise there in the model); the revised sentence covers that path normatively, and the live Go
  case is proved by `TestMB1_1SupersededAskNotCharged` (mutant F1). Named in the README's « Not covered » sentence.
- A second mutant config for the Redeem flow's supersession: `IV1NoSupersede` (MI16) already covers it.

## Verified
- All 101 `^IV1` runs green without the verdict cache on the witness (290 s; five sound configs exhaustive with
  liveness, every mutant and witness violated on its named property), red on the base for the pinned reason (257 s);
  `structure`, `spec`, `tooling`, `protocol` green verbatim; rehearsal 0 findings.
- Late touches, each re-reviewed before the freeze (blind rounds 1-2): the sentence's criterion form, « inconnu » put
  back, the hardened MI22 constants check, README rows and counts refreshed, ghost comments saying « decided » only.
  After the code review (ACCEPT, 3 doc SHOULDs applied): the Invitation-family count recounted (48, not 53: 6 sound,
  26 mutants, 16 witnesses; `^IV1` selects 101 in all with `IV1Code*`, `IV1PQLink*`, `IV1PQMember*`), and the
  `IV1Redeem`/`IV1Reinvite` rows set to the logged counts with S13.
  [done]

Reviewer: the integrating session (Claude Fable 5) on the full diff; blind code review in REVIEW.md ## Code.
