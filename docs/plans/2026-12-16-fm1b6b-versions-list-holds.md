# FM1b-6b — the history of G read once, and the versions list told when bytes arrive

Block FM1b-6b, standard tier. Gate: `gates/FM1b-6b.toml`. It closes:
- UX-FM1b5-2 (minor: « Pas sur cet appareil » until a reload, `docs/ux/walkthrough-2026-12-16-fm1b5.md`);
- the double read of G's history behind UX-FM1b6a-2 (major: « Versions précédentes » shows nothing,
  `docs/ux/walkthrough-2026-12-16-fm1b6a.md`), proved in Vitest (§1).

UX-FM1b6a-2 was **not reproduced** on main cd082d7f in 31 runs (`gates/FM1b-6b/REDPROOF.md`). During the code, its
mechanism was found and proved in Vitest (§1, « The path the app does take »): a snapshot of G read after G moved on.
FM1b-6c confirms on the walkthrough's harness that the list opens in the failing orientation. If it still fails there,
FM1b-6c looks at the drawer's other keyed lists. This block's e2e FM1b6b-6 guards the person's path meanwhile.

## 1. Root causes (proved on main cd082d7f)

**UX-FM1b6a-2, a change read twice.** `UrlHistory.update` (`frontend/src/workspace/urlHistory.ts`) reads the changes
G gained since the doc it read last (`#seen`), with `A.getChanges(seen, doc)`. Its `catch` says that a `doc` which is
not a descendant of `seen` throws there, and the history is then read whole. **It does not throw.** A probe on the
pinned Automerge (`~/inkwell-archive/probe/getchanges.mjs`, out of the repo) gives:

| `seen` | `doc` | `getChanges(seen, doc)` |
|---|---|---|
| Alice's fork | the merge | 1 (Bob's change: right) |
| the merge | Alice's fork (older) | 0, and `#seen` moves back to the older doc |
| Bob's fork | Alice's fork (concurrent) | 2: Alice's change **and the base**, already read |

Each case past the first leads to a change read twice. Either the base is read again at once, or the delta is read
again at the next call, after `#seen` moved back. `#keep` appends what it reads, so the same op gives two
`BlobVersionRecord`s with one `counter@actor`. `BlobVersions.svelte` keys its rows by that id, and Svelte throws
`each_key_duplicate`.

**The path the app does take (found during the code, 2026-12-16).** The snapshots of one Automerge document share
its backend, which is changed in place. This holds for `A.change`, and for `A.applyChanges`, the way a DocHandle's doc
advances. `A.getChanges(old, snapshot)` and `A.getAllChanges(snapshot)` read to the backend's end, past the snapshot's
own heads. A probe on the pinned Automerge (`shared.mjs` in the integrator's archive) shows this:
`getAllChanges(r1)` gives 3 changes when `r1` has 2.

`FileDocs.#reconcile` takes G's doc, awaits `#place`, then reads the history from that doc. A change received during
the await is then read past the snapshot, and the next read, from the snapshot's heads, reads it again. That is two
records with one op id, and the duplicate key. The serial chain does not prevent it: the backend moves under the
snapshot, not through another reader. The race needs a change of G during one pass's await, which explains why 31
runs did not meet it. FM1b6b-1's last case reproduces it with a DocHandle-like doc, red before the fix (3 ids, 2
distinct).

The ancestry rule below stays as hardening of the contract, since the comment that says the case throws is false.
With snapshots that share one backend, `holdsHeads` holds both ways, so it cannot by itself prevent the double read.

**UX-FM1b5-2, no signal when bytes arrive.** `BlobVersions` asks Go which versions' bytes this device holds
(`workspace.blobsHeld`) only when its list of hashes changes. When a fetched version lands in the store
(`Files.fetch`, `internal/app/files.go`), nothing reaches the webview. A written copy is not announced either: only a
held or unsafe path is (`SetOnHeld` → `StoreServer.NotifyBlob`), and that notice is kept for every new connection,
since its banner must come back after a reload. Sending a written path through it would turn a banner notice into an
arrival log. The existing tests rightly count one notice per held path (`fm1b2b_test.go`, `fm1b2d_test.go`).

## 2. Design

**History reads move forward only.** `UrlHistory.update` decides from ancestry, with the project's own test `holdsHeads` (`frontend/src/store/heads.ts`,
  the cheap `getChangeMetaByHash` lookup of OP1r), and says what it did:
  - `doc` holds `#seen`'s heads: it reads `getChanges(seen, doc)` and returns « gained »;
  - `#seen` holds `doc`'s heads (an older doc): it returns « unchanged », and `#seen` stays where it is;
  - neither (a concurrent or replaced G): it reads the whole doc from cleared maps and returns « whole », as the
    `catch` meant to.
The `try`/`catch` is removed, since it never caught this case.

**Each change read once: the frontier actually read.** `UrlHistory` records the heads its read really reached:
`A.getBackend(doc).getHeads()`, taken in the same synchronous step as `backend.getChanges(...)`, and not the snapshot's
`A.getHeads(doc)`. The next read starts from that frontier, so a change handed over again by a stale snapshot is never
read twice. When the backend has not moved past it, the read is « unchanged » at once. This is the invariant itself
(« every change of G is read once »), held where changes are read, with no per-change state and no dedupe after the
fact. A hash set of read changes (the first draft) did the same at the cost of a set as large as G's history.
`FileDocs.#reconcile` is left as is: reading from a snapshot is now safe.

**A notice when bytes land, as `Listed` does.** A new store-stream status, `StatusStored`, is pushed with id 0 and no
payload. It means « the store gained a blob; whoever shows what it holds asks again ». Like `StatusListed` (FD-12), it
names nothing, and nothing is kept for a page that is not connected.
- Go:
  - `Files.SetOnStored(fn func())` is called from `fetch` once `svc.Fetch` stored the bytes, before the copies are
    written;
  - `StoreServer.NotifyStored()` pushes it, and `cmd/inkwell/main.go` wires the two next to `SetOnHeld`;
  - `maxStatus` becomes `StatusStored`.
- TS:
  - `Status.Stored` and the decoder's bound (`store/protocol.ts`);
  - `GoStorageAdapter.onStored(cb)`, whose callbacks also fire when the stream opens again after a close, since a
    push may have been lost in between (cheap and idempotent). The adapter reconnects lazily, on the next request, so a
    lost push is recovered then, and the open list's next ask is such a request;
  - `FileDisk.onStored`, wired in `workspace.svelte.ts` as `onListed` is, with `fakeDisk.pushStored()` in tests;
  - `FileDocs` counts the notices in a reactive `stored` and clears `#gone`, so a version whose revive failed is
    judged again by Go's answer. `blobVersions` reads `stored`, so the list's `gone` flags are derived again;
  - `workspace.blobsStored` is a getter returning `this.#fileDocs?.stored ?? 0`, and `BlobVersions` reads it in the
    effect that asks `blobsHeld`.
- `docs/protocol/CHANGES.md` records the new status, as the earlier ones are recorded.

Rejected:
- announcing written paths through `NotifyBlob`: it turns a kept banner notice into a log, and breaks the « once per
  held path » tests;
- re-asking `blobsHeld` on a timer: polling, a delay;
- a payload with the hash: the list asks for all its hashes anyway, at most `MAX_BLOBS_HELD`.

## 3. Proof (rule 16, cheapest layer that keeps each class)

| Id | Layer | What |
|---|---|---|
| FM1b6b-1 | Vitest, `workspace/urlHistory.fm1b6b.test.ts` | A snapshot read after its document moved on (one shared backend, through `applyChanges`), then the document: no id twice, and the records equal a fresh whole read. Over one G, with real docs, each read's return value is asserted. A descendant gives « gained ». An older doc after a newer one gives « unchanged », and the records stay those of the newest doc read. Two concurrent forks in turn give « whole ». A fork, then the merge, gives « gained ». After each read, every `versions()` id is unique, and `versions()` and the keys of `removed()` and `removedBlobs()` equal a fresh whole read of the newest doc read (no id named concurrently by two devices, so the first actor is not compared). |
| FM1b6b-2 | Vitest, `store/GoStorageAdapter.fm1b6b.test.ts` | A raw frame (status `Stored`, id 0, empty payload) through `FakeGoStore` reaches each `onStored` callback once, and none of `onExternal` or `onListed`. An unsubscribed callback is not called. A reconnection calls the callbacks once. |
| FM1b6b-3 | Vitest, `ui/history/BlobVersions.test.ts` and `workspace/files.stored.test.ts` | (a) Mounted, with the workspace's answers stubbed as the file's other tests do, a version Go does not hold: the row says « Pas sur cet appareil ». Once Go holds it and `blobsStored` rises, the same row offers going back, without a remount. (b) FileDocs over an `ed1kit` device: `fakeDisk.pushStored()` raises `stored`; a version whose revive failed (`gone`) is no longer gone after it. |
| FM1b6b-4 | Go, `internal/app/fm1b6b_test.go` | On the arrival rig (memnet), a fetched version calls the stored listener once, before its copy is written. A fetch that finds no peer does not call it. The held listener hears no written path. |
| FM1b6b-5 | Go, `internal/bridge/fm1b6b_test.go` | `NotifyStored` sends a frame the Go decoder reads as `StatusStored`, id 0, empty payload, to the connected stream. A connection opened afterwards gets none. |
| FM1b6b-6 | Chromium, `e2e/fm1b6b.spec.ts` | A guard of the person's path; it proves nothing of UX-FM1b6a-2. Alice first replaces logo.png four times, then the meeting of FM1b5-E2E-2. Once the toast is gone, **both** pages open « Actions de logo.png » → « Versions précédentes »: each shows its listbox with distinct option ids, and no `pageerror` is raised from the moment the pages reopened. |
| FM1b6b-7 | Chromium, same file | A second meeting. The told page follows the toast to the list while the bytes arrive. Once they are on its disk, the current row stops saying « Pas sur cet appareil » within 5 s, with the list kept open (the walkthrough's own test). |

Mutants:
- `ancestry`: the older-doc branch is removed, so an older doc falls to the whole read;
- `forkwhole`: the concurrent branch does not clear;
- `noask`: `BlobVersions` does not read `blobsStored`;
- `keepgone`: a Stored notice does not clear `#gone`;
- `nostored`: `fetch` does not call the listener.

Static checks hold the three one-line wirings: `main.go`, `onStored` in `workspace.svelte.ts`, and the
`blobsStored` getter's body.

**Red before the code** (`gates/FM1b-6b/REDPROOF.md`). Both e2e tests passed on main in every run: the race of
UX-FM1b5-2 is not met on this machine, and UX-FM1b6a-2's trigger was not reproduced. The classes are carried by
Vitest (FM1b6b-1, FM1b6b-3) and Go (FM1b6b-4, FM1b6b-5), whose new APIs and assertions are absent on main. The two e2e
tests are the person's-path guards, green on main as they will be after.

## 4. Sources

- Automerge, `rust/automerge/src/automerge.rs` (`get_changes(have_deps)` → `ChangeCollector::exclude_hashes`, read
  through `scripts/ghx.sh`): the changes reachable from the doc's heads minus those reachable from `have_deps`. A hash
  the doc does not know excludes nothing, and nothing is thrown, which is what the probe measured. The JS
  `getChanges(old, new)` passes `old`'s heads as `have_deps`.
- Automerge's JS API (`hasHeads`, `getChangeMetaByHash`) and the project's `holdsHeads`, whose cost OP1r measured
  (0.09 ms against about 250 ms for `hasHeads` on a 1 MiB change), give the ancestry test.
- The store stream's own precedent, `StatusListed` (FM1a FD-12): an id-0 push with no payload, nothing kept, and a
  page that asks again when it starts. The same shape serves a fact that names nothing.
- Alternatives weighed: a dedupe in `#keep` (it hides a double read, and leaves `removed()` and `#blobs` built from a
  read that went back); `A.getChangesAdded` (it needs both docs and diffs whole graphs at each call).

## 5. Out of scope

UX-FM1b6a-2's reproduction and fix go to FM1b-6c. The other minor items of the two walkthroughs stay with FM1c, as
`PROGRESS.md` routes them.
