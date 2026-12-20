# FM1b-4j2b — /simplify

Reviewer: Claude Opus (integrating session), with two Sonnet review passes (reuse and simplification; efficiency and
altitude) and the blind Opus code review, over the block's diff (`editor/sharedPresence.ts` and its test,
`editor/presence.ts`, `editor/setup.ts`, `ui/sheet/presence.ts`, `App.svelte`, `workspace/closePage.ts`, the two
mutant catalogues). Constraints kept: one `new Presence`, in `leasePresence`; the frozen test titles and mutant ids,
killers and descriptions.

## Applied

- [done] Page lifecycle in one place: `closePage.ts` holds the one `pagehide` listener (pause) and a `pageshow`
  listener that resumes a page restored from the back/forward cache (`persisted`); before, a restored page stayed
  silent for good, and the sheet's own listener had that defect alone. `registerClose` is `closePublisher` alone.
  Named test: « a page restored from the bfcache resumes announcing ».
- [done] `lease.file()` returns the holder's own last `file`, not the shared announced one: during a hand-over the
  editor's cursor filter no longer reads another holder's node.
- [done] The people mapping lives once (`peopleOf`, `lease.people()`), used by the editor, the sheet and
  `rootPresence`.
- [done] Release idempotence is the holder set itself (`if (!shared.holders.delete(holder)) return;`), no
  `released` flag; `rootPresence` returns `lease.release`; `initialPresence` is module-private; the `stateOf`
  comment says what the code does (the latest write; withdrawn when that write is undefined).
- [done] Mutants `mdouble` and `mapp` re-anchored on the new lines, ids, killers and frozen descriptions unchanged;
  both checked against their descriptions by the integrating session.

## Set aside

- [obsolete: the old `presenceSync` and the sheet sent `anchor`/`head` on every selection or document change too; not
  part of this defect, and a dedup changes when peers refresh] Drop `force` on cursor broadcasts.
- [obsolete: unchanged from before the block, one allocation per remote event] Skip `onPeople` when the people list
  did not change.
- [obsolete: at most three holders per handle] One listener set per entry instead of four listeners per lease.
- [obsolete: the two `write` lines of the joining branch carry the frozen anchors of `mplace` and `mname`] Fold the
  first-holder and joining branches into one path.
- [obsolete: the pause check guards a first lease on an already-paused page, as the implementation notes] « Dead »
  `if (!created.paused)`.
- [obsolete: the tests read it; a test-only accessor adds an indirection for no gain] Hide `PresenceLease.presence`.
- [obsolete: 230 lines, one concern (one instance per handle); a split would add an interface] Split the module into a
  class and a facade.

## Verified

- [done] `leasePresence` is the only `new Presence` in `frontend/src` (criterion `structure`).
- [done] After the changes: `structure`, `vitest` (733 tests), `types`, `code-mutants` (13 killed) green.
