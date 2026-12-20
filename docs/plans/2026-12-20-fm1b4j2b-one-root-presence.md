# FM1b-4j2b — one Presence per peer and document (the root first)

Tier: **standard** (an app-side lifecycle fix; no byte from a peer is decoded differently, no protocol rule changes).
Base: main 81e0d057. Gate: `gates/FM1b-4j2b.toml` (freeze notes `gates/FM1b-4j2b/FREEZE.md`). Closes the « Travaux en
cours » line of `PROGRESS.md` for `run 50590563965` (CI of `main` red: WebKit e2e `UX-L2-4`).

## 1. The defect (traced, then replayed)

`frontend/e2e/ux/l2.spec.ts:111` (UX-L2-4) went red under WebKit with FM1b-4j2 (430d34d7). An instrumented trace of
Alice's side showed:

1. Alice shows `figures.csv`: the `$effect` of `frontend/src/App.svelte:387-418` owns a `Presence` on the **root**
   handle that announces `file` = the csv's G node. Bob sees it.
2. Alice clicks `main.typ`: the root editor (`ui/Editor.svelte` → `editor/setup.ts:154` → `presenceSync`,
   `editor/presence.ts:56-145`) starts a **second** `Presence` on the same root handle; its snapshot (main's node)
   leaves at t = 8 734 ms.
3. The App effect's cleanup then calls `presence.stop()`: `goodbye` at 8 740 ms.

automerge-repo 2.5.6 forgets a peer on `goodbye` by peer id alone (`dist/presence/Presence.js:67-69`,
`this.#peers.delete(peerId)`), with no instance id. The late goodbye erases the state the editor just announced.
Nothing restores it until the editor re-announces: on hearing from an unknown peer (`announce()`, :59-61) or on a
`snapshot`; heartbeats carry no state, and `markSeen` ignores unknown peers (`PeerPresenceInfo.js:22-26`). The
heartbeat is 15 s (`constants.js`), past the test's 15 s wait under WebKit. The reverse hand-over (root editor →
App) has the same race in the other order.

**Replayed on main 81e0d057** (throwaway probe, two real Repos over `SimNet` and the real `WailsNetworkAdapter`,
fake clock; `gates/FM1b-4j2b/FREEZE.md`): in both orders Bob has no place for Alice at every 100 ms sample for the
14 s after the hand-over; the control (one instance that changes its `file`) keeps it. The race is structural, two
`Presence` instances of one peer on one document; FM1b-4j2 only made it visible (the place became a node id
announced by the editor itself).

**The same race on file documents** (blind review round 1): a csv shown as a grid then as text (or back) runs
`sheetPresence` (`ui/sheet/presence.ts:32`) and `presenceSync` on the same csv handle. The probe replays it on main:
in both orders, Bob loses Alice's place on the csv for the 14 s window. The fix is therefore one Presence per
(this peer, document handle) for **every** handle, not a root special case.

## 2. Sources consulted

- automerge-repo 2.5.6, `node_modules/@automerge/automerge-repo/dist/presence/{Presence,PeerPresenceInfo,constants}.js`
  (the pinned version): `start` is idempotent while running, `stop` sends `goodbye`, peers are keyed by `peerId`.
- Automerge docs, « Ephemeral Data & Presence » (https://automerge.org/docs/reference/repositories/ephemeral/, via
  https://automerge.org/llms.txt): `new Presence({ handle })`, `start`, `stop()` « announce departure »; state is
  keyed by the authenticated `senderId` with a claimed `originId`, and « multiple Repos … may share one senderId ».
  Nothing says two instances in one Repo on one handle are supported.
- Upstream `automerge/automerge-repo` main, `packages/automerge-repo/src/presence/Presence.ts`, commit 2619c21578
  (2026-12-08, « fix(presence)!: key peer states by sender and origin »): a goodbye now deletes `{senderId,
  originId}`. The origin is claimed per backend, not per instance, so two instances in one Repo would still erase
  each other; upgrading would not remove this race.
- Upstream `packages/automerge-repo-react-hooks/src/usePresence.ts`: the hook makes **one** `Presence` per component
  (`useState(() => new Presence({ handle }))`) and stops it on unmount. That fits a single owner of a handle. Two
  components on one handle would hit the same race, and the hook does nothing to prevent it.

Conclusion: the library's model is one live `Presence` per (peer, handle). Shared ownership is the app's job.

## 3. Design

**`frontend/src/editor/sharedPresence.ts`** (new; one role: own this peer's presence on a document handle).
- `leasePresence(handle, me: { name, file? })` returns a lease. A per-handle table (`WeakMap<DocHandle, entry>`) holds
  the one `Presence` of each handle: the only `new Presence` in `frontend/src`. The first lease creates it, starts
  it and registers once the page-close pause/resume (`closePublisher`) and the `pagehide` goodbye that the sheet
  registers on its own today. A later lease gets the same instance and does not restart it.
- **The holder that arrives reconciles `name` and `file`**: it broadcasts its own `name` and `file`, or withdraws `file`
  when it has none (PF-2), on the shared instance. A rename made during a hand-over is therefore kept.
- **A lease never restarts an instance paused by `closePublisher`.** While the page is closing, a new lease joins
  the paused instance. Only `resume` starts it again, with the state as reconciled by then.
- `lease.place(node)`, `lease.rename(name)`, `lease.broadcast(channel, value)` (each recorded on the lease, see below) act on the shared instance. They replace
  `announcePlace`, which moves here. Presence cannot delete a channel, because an `undefined` value is refused by peers
  (PF-5). So a withdrawal is `stop()` then `start()` with the remaining state, on the same instance: the goodbye
  always comes before the new snapshot.
- **Channels per holder (round 2).** Each lease records the value it last set for every channel (`name`, `file`,
  `anchor`, `head`, ...). For each channel, the state announced on a handle is the value of the most recent holder
  that set it.
- `release()` is idempotent per lease and removes that lease's listeners. **A non-last release restores the
  remaining holders' values channel by channel.** For each channel the released holder had set, the announced value
  becomes that of the most recent remaining holder that has it, broadcast if it differs. The channel is withdrawn
  only when no remaining holder has it, e.g. a cursor `anchor`/`head` that no remaining holder set, or a `file` that
  the remaining holder lacks (PF-2). A withdrawal is the `stop`/`start` pattern on the one shared instance; nothing
  else stops it. So the csv grid → text hand-over keeps the text editor's live `anchor`/`head`, which the sheet and
  `presenceSync` both write. The last release unregisters the close hooks, stops the instance (the only `goodbye`)
  and deletes the entry, so a later lease starts a fresh, running instance.
- `rootPresence(handle, me, onPeople)` (same module): the root presence the App shows when the file shown is not
  the root. It takes a lease, maps peer states to people for `workspace.hearNames`, and returns its release. The
  `$effect` of `App.svelte:387-418` only calls it and returns the release. App.svelte imports no `Presence` and
  stops none.

**Callers.** `presenceSync` (the text editor, every text document), `sheetPresence` (the grid of a csv) and
`rootPresence` all take leases. None of them calls `stop`/`start` on a presence any more. `presenceSync` on a file
document that nobody else holds behaves as today (one lease).

**Rejected alternatives:** a retry, a longer wait, a re-broadcast timer, or a delay of the App's cleanup. Each would
shorten or hide the window but keep two instances that erase each other. A root-only lease was also rejected
(round 1): the csv grid↔text hand-over has the same race.

## 4. Proof (gate `gates/FM1b-4j2b.toml`, rule 16: cheapest layer that holds the class)

| Layer | What | Why this layer |
|---|---|---|
| Vitest, two real Repos on `SimNet`, fake clock | FM1b4j2b-P1..P7 (`frontend/src/editor/sharedPresence.fm1b4j2b.test.ts`), driving the real `rootPresence`, `presenceSync`, `sheetPresence` | ordering of goodbye vs snapshot across peers; deterministic, no 15 s real wait |
| Structure (grep) | `new Presence` only in `sharedPresence.ts`; the App, the editor and the sheet lease; no `stop`/`start` on a presence in them | the race comes back the moment a second owner appears |
| Code mutants (replayed catalogue, FM1b-4j2's mechanism) | 13 mutants, each killed by its named test | the tests catch the rules they claim |
| e2e Chromium | UX-L2-4, FM1b4j-A4c, first attempt | the real app keeps the journeys |
| GitHub candidate (WebKit) | first-attempt ci.yml run on `candidate/fm1b4j2b*`, all green; UX-L2-4 and FM1b4j-A4c passed on their first try in the shards' JSON reports | WebKit is where the race showed; CI retries once, so a job's success alone could hide a flaky pass |

Named tests (each drives the real functions; Bob is a second Repo):
- **P1**: App → root editor (`rootPresence`, then `presenceSync` joins with a new name and main's node, then the root
  release). Bob always has a `file` for Alice, from 1 s on main's node and the new name, until 20 s.
- **P2**: root editor → App, the same, ending on the csv's node.
- **P3**: a non-last `release` sends no `goodbye`, and a second `release` of one lease changes nothing.
- **P4**: only the last release sends a goodbye, exactly one. Bob then forgets Alice, and a new lease starts a running
  instance that Bob sees. While the page is paused (`pauseClosePresence`), a new lease sends nothing. Only
  `resumeClosePresence` brings the instance back, with the joining lease's place.
- **P5**: there is one instance, the same `Presence` for every live lease, with one ephemeral listener on the handle.
- **P6**: the root editor leaving while the App holds. Bob's state for Alice has no `anchor`/`head` and has the App's
  `file`. On the wire, the withdrawal is `goodbye` then `snapshot` from the one instance. The App's people list holds
  Bob again within 1 s. In the PF-2 case (the shown csv has no node), Alice is left with no `file`, and Bob's
  `presenceSync` on main draws no cursor for her.
- **P7**: csv grid → text and text → grid (`sheetPresence` and `presenceSync` on one csv handle, both writing
  `anchor`/`head`). Bob always has the csv's node for Alice until 20 s. After each hand-over he still has the
  remaining holder's `anchor`/`head`: restored, not withdrawn.

## 5. Risks

- After a withdrawal (`stop`/`start`), the instance's peer table restarts empty until the peers answer the snapshot
  (≤ 500 ms, `announce()`). People lists may miss entries for that long. P6 requires them back within 1 s.
- `release` order inside a Svelte flush: the design no longer depends on it, and P1, P2 and P7 prove it in both orders.
