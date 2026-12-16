# E2E4e — a claim already in the document is invisible to the e2e claims observer (PRV-108)

Block E2E4e (standard, born from E2E4d on 2026-12-16). Gate: `gates/E2E4e.toml`.

## 1. Cause, with its proof

PRV-108 (`frontend/e2e/preview.spec.ts`, two people, the same date in both exports) waits until each page has
heard the other's claim (`window.__inkwellClaims()`) and both replicas hold the same heads. Run alone on a fresh
server pair it failed 3 times out of 3 on `main` a865f17 (Chromium, retries 0, after its 45 s wait); in the whole
preview spec, first run, it failed too; on repetition, and on CI, it passed.

A trace (2026-12-16, temporary `console.log` in `observeClaims`, `frontend/src/workspace/observe.ts`) shows why:

    B attach t7id7G pre=[]                        (Bob's own untitled document)
    A change t7id7G a4e3691d                      (Alice's claim, written in the shared document)
    A attach t7id7G pre=["a4e3691d"]
    B attach t7id7G pre=["a4e3691d"]  (×4)        (Bob starts following the shared document: it already holds it)
    B change t7id7G 89451f60                      (Bob's claim)
    then for 45 s: A.claims = [a4e3691d*, 89451f60]  B.claims = [89451f60*]  A.heads = B.heads

The heads are equal, so Bob's replica holds Alice's claim; but `observeClaims` records only the claim changes that
reach the document through a `change` event **after** it starts watching (`getChangesMetaSince(after,
heads(before))`). A claim the document already holds when the page starts following it is never recorded. On a
fresh pair Alice claims before Bob follows the shared document, so Bob never « hears » her; on a repetition both
write new claims after the follow (new session actors), which hides the gap. The application is right; the e2e
observer is blind to the document's state at attach.

## 2. Fix at the root

`observeClaims` records, when the watch starts, the claim changes **of other people** the document already holds,
then those its `change` events bring, each change once (by its hash: the history follows the same document several
times in a page's life, four attaches in the trace). A claim recorded at attach carries `atAttach: true`: its `at` is
when this page first saw it, not when it was written.

What « mine » means to the specs does not change. Every reader waits for the claim **this session** writes
(PRV-108 `heard`, E2E3j-E1 `some(c => c.mine)`, `actor()` in offline.spec.ts and UX-X04b.spec.ts). `mineOf` counts
any actor of the same person, so an earlier session's own claim held at attach would satisfy those waits before this
session's claim lands (review round 1, finding 1). Own claims held at attach are therefore not recorded: before this
block the observer never held them either. Each session does write its own claim: a page writes under a new actor
(C-6), `#actorIs` resets `#claimed` for each actor (`frontend/src/ui/history/history.svelte.ts`), and PRV-108 passes
on repetition only because both pages' own claims of that session reach the other (without a new claim per session,
`heard` could never hold, since a page's list starts empty).

The handle may not be ready when the history attaches the watch: the seeding runs at once if `isReady()`, else on
`whenReady()`, and not after the watch is stopped. Netsim scenario 8 only reports these times (`frontend/e2e/netsim.spec.ts`,
« a report, never a clause »); its report gains the `atAttach` field so a time seen at attach is not read as a write
time. No netsim scenario is run by the gate: the reader is a report, its one-line change is checked statically.

This is the snapshot-then-subscribe rule of any observer of changing state: read the current state when
subscribing, then apply the deltas (Svelte stores call a new subscriber with the current value at once; RxJS's
`BehaviorSubject` replays its current value; automerge-repo's `DocHandle.doc()` gives the state a `change` listener
then extends). Automerge gives the claim changes held at attach with the same call the event path uses,
`getChangesMetaSince(doc, [])` (every change's metadata, hash included), so one function serves both paths.

Set aside: waiting in PRV-108 for « the heads are equal » alone (drops the check that each claim was written,
which the exports' date depends on: the claim is the last change); a longer wait (the claim never comes: waiting
does not help, and the rules forbid it); reading the claims from the document in the spec through a new global
(a second observer of the same fact); recording own claims at attach with a flag and narrowing every reader to
`!atAttach` (four specs changed for no gain: the readers want this session's claim, which the observer already gives).

## 3. Proof (gate `gates/E2E4e.toml`)

- Vitest, `frontend/src/workspace/observe.claims.test.ts` (browser-like environment: `mineOf` reads the profile's
  storage): E2E4e-1 another person's claim held at attach is reported (`atAttach` true, not mine); E2E4e-2 following
  the same document again reports each claim once (hashes unique); E2E4e-3 a claim written after the watch starts is
  reported (`atAttach` false); E2E4e-4 an earlier session's own claim held at attach is not reported; E2E4e-5 a handle
  not ready at attach is seeded once it is.
- Mutants (`frontend/src/workspace/e2e4e.mutants.toml`): no seeding (E2E4e-1), no deduplication (E2E4e-2), the event
  path reading nothing (E2E4e-3), own claims seeded too (E2E4e-4), no seeding of a handle not ready (E2E4e-5).
- Chromium: PRV-108 alone on three fresh server pairs, each passed; the whole preview spec and the three other specs
  that read the claims (E2E3j-E1, X04b-E1, UX-X04b-1/2) in one run on shared servers (earlier sessions' claims present),
  passed. Under `frontend/e2e` only `netsim.spec.ts` changes, by the `atAttach` field of its report.

## 4. Sources

- automerge-repo `DocHandle` (`doc()`, `change` event and its `patchInfo`): https://automerge.org/automerge-repo/classes/_automerge_automerge-repo.DocHandle.html
- Automerge change metadata (`hash`, `actor`, `message`): https://automerge.org/docs/reference/under-the-hood/storage/
- Svelte store contract (a subscriber is called with the current value at once): https://svelte.dev/docs/svelte/stores
- RxJS `BehaviorSubject` (replays the current value to new subscribers): https://rxjs.dev/api/index/class/BehaviorSubject
