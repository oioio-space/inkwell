# FM1b-4m1: review and simplification of the whole diff

Reviewer: a blind Opus session (medium effort) that wrote neither the rules nor the code, in two rounds; findings decided and
checked by the integrating session. The code was written by a Sonnet session from a prototype of the specification's author.

Rules first: two blind reviews of the specification (REJECT, then ACCEPT), all findings applied before any product code. Then
the code: ACCEPT with three should-fix, then ACCEPT without any.

## Applied

- **S1, GF-3:** « Prendre la leur » compares the file with the text its flush wrote, not with a document that one key of the
  other person has moved on: no false « could not be moved » (X1).
- **S2:** a close or a project change given up tells the files that she may write again, and no « waiting » banner shows while
  closing or leaving (X2 to X4). The call ends `resumeAfterClose`, so nothing in it can leave the page inert.
- **S3, §9.4:** a refusal made before any attestation does not outlive the return of the right (X5, mutant `StraysKept`).
- Tests for four lines that none held: a suspension lifted, the reset after an unheard return, a peer that left while cut, the
  name restored when Go did not move (X6 to X9, one mutant each); the stale reason of a refused answer goes (X10).
- **Simplification:** three groups of lines removed, since no order of events reaches them: the guards on an empty first list,
  the clearing of `#cut` and its filter (420 random network sequences logged), the idle guard of `#unbind`. One helper returns
  her text and drops the document instead of three copies; leaving a file is two functions with one role each; one loop replays
  what was kept; the unused stage `aside`, a last `onChange` and a function with one caller are gone.
- Anchors of the older mutants that the diff moves follow the code, each replayed and caught.

## Set aside

- Moving `mayWrite` beside `MemberRole` in the protocol package: another package's surface, for a mock's comfort.
- Splitting `files.svelte.ts`: not in a block that changes its behaviour.
- Opening the view once, not twice, after Go's refusal of a first key: a special case that depends on the order of the queue; the
  note says it.
- `#unbind` without its guard: when Go fails to record « Ne pas synchroniser », her text goes back to her file and is shared at
  her next key, where it was shared at once. Nothing is lost, and not sharing is what she asked for.
- Defects that `main` already has, filed in `PROGRESS.md`: FM1b-4n (an excluded file renamed on disk is sent; typing goes on in
  `main.typ`), FM1b-4m2 (five random seeds, endless empty sync messages while a right is missing), UX1.

## Verified

- Random orders of gestures, refusals, restarts and a second person: 160 seeds, twice: no private text sent, nothing that `main`
  does not show. Return of a right, 180 sequences: 2 stay apart against 42 on `main`, both from the accepted arrival rate.
- Mutation: 41 mutants of 41 caught on the webview; no package of `protocol/*` is touched, so gremlins has nothing to run.
- Interface: `docs/ux/walkthrough-2027-01-01-fm1b4m1.md`, six scenarios, no regression.
- Typing path: the lock is tested first on each key; no work added.
