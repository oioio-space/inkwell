# FM1b-4m1: a gesture on an open file never costs her place, a key or a click

Step 1 of « fini » (rigour: standard; complete for §9.4). Rules: `docs/protocol/spec.md` §4.10.1 (FD-4 « Attente »,
ED-14's banner), §5.5 (rule L), §9.4 (« Droit rendu »); `docs/design/spec.md` §5.7 (GF-1 to GF-3). Gate:
`gates/FM1b-4m1.toml`. It extends FM1b-4k's one hand-over (`#leaveDocument`, `#backFrom`, `takeBack`), never a second.

## Root causes

| # | What she meets | Cause, each proved by a red run |
|---|---|---|
| 1 | « Ne pas synchroniser » while typing: caret at the start, a word cut | her first edit is published just before, so Go refuses the opt-out; `optOut` asks for the file again all the same (`files.svelte.ts:3247`); it opens on the same document, now as a handle and no longer as the pending text, so `#openAt` counts another view (`workspace.svelte.ts:573`) and `{#key}` mounts it again (`App.svelte:859`) |
| 2 | the same in a table: the next keys go nowhere | the same remount; then `focusBack` knows the text editor only (`focusBack.ts:24`): after **any** menu over a table the keyboard is on the page. A table put on the screen never takes it either, while the editor does (`editor/setup.ts:244`) |
| 3 | write right removed, then given back: nothing leaves until a restart | a refused change counts as sent for its sender (`sentHashes`, rule L); the refusing side remembers it (`coverage.ts:59`); Go refused her attestations meanwhile; `#receiveRoles` (`WailsNetworkAdapter.ts:467`) undoes none of the three. If she types on, her next change lacks the refused one: the peers then exchange messages without end (N2) |
| 4 | right lost before the first publication: no file, no sending, no banner | a key alone asks for a publication (`onChange`, `files.svelte.ts:1756`); `rightsChanged` (4197) passes first edits by; the banner (1160) reads the outbox only |
| 5 | « Prendre la leur » on a file never shared | `takeTheirs` holds the publication during the move (`stage = "aside"`, 4375), and nothing asks for it again when Go refuses (a, T1); the text goes back **after** the move (4394): a stop in between leaves a document whose path is the other person's by then, and the next start merges **her private keys into the other's shared file** (b, T2) |
| 6 | first click on « Garder la version du projet » ignored after a key | the last key is not on the disk yet, and `takeTheirs` leaves without a word (4357; 4359 and 4367 too). No layout shift and no rebuilt button: T3 is red with no screen at all |
| 7 | her private keys in the document someone else shares (the review's M3, M4; three more paths red on the base) | a kept text names a **path**, and `#aimOf` (1858) takes whatever is shared there for the file she typed in, though her file may have left that path |
| 8 | `Thumbs.db` can be typed in under a banner that says it is not synchronised, until her first key closes the view | she opened it before the pass read that it is excluded; `open` judges that once (1333), and the pass that learns it (`#discover`) leaves the view shown as it is |

## Invariants

1. **The view leaves the screen only for another content, and the keyboard is in what is shown** (GF-1, GF-2).
2. **What a missing right held back leaves when the right returns, with no key and no restart; meanwhile she is told.**
3. **What she typed in a file never shared goes back only to that file, never to a document someone else shares at its
   path**.
4. **A click is followed by its effect, or by the reason on the same banner** (GF-3).

| Path to the same state | Rule | Test |
|---|---|---|
| opt-out refused on a first edit; a file shared meanwhile; a click on its own row | 1 | E2E-1, W1, W2 |
| another document, or the disk's text in its place: a new view | 1 | W2, W3 |
| a menu, or an answer, over a text, a table, an overlay; a table that replaces a text | 1 | E2E-2, F1 to F3, B2, B3, G1, G2 |
| right back, told in any order; then more typing; after a dropped link; a device taken off the list | 2 | N1, N2, N5, N6, N8 |
| told to her after the others gave up; she typed before her page knew it | 2 | N7, N9 |
| nothing refused; another reader's change | 2 | N3, N4 |
| first edit shown, or left for another file; a right that flaps; a restart; beside other banners | 2 | R1 to R5, B1 |
| Go refuses the move; the page goes right after it; she may not write | 3 | T1, T2, T5 |
| a key typed during the move, the page gone: her view on the bytes his began with; an older file set aside | 3 | T8, T18, T19 |
| the exits of an answer, below | 4 | T1, T3, T4, T6, T7, T12 to T15, B4, E2E-3 |

**Exits of an answer.** One place says why (`#stays`); it is the only way out without a move.

| Exit | The banner says | Test |
|---|---|---|
| « Garder la version du projet », hers shared: done | nothing more, her file has its own name | T3 |
| same: the last key or the move fails; no name for hers; Go kept it | `failed`, or `changed` | T4 (one place for all) |
| same: hers or the other file changed, or was deleted, outside | `changed`, naming that file; it does not come back | T13, B4 |
| hers not shared: done | « moved », with the new name | T5 |
| same: changed outside since the question, or since a view of it was read | `changed`; that view opens again, and the next click moves it | T15, T18 |
| same: her text cannot reach it; the disk fails; it is not text | `changed`; `failed`; `failed` | T7 and T20, T6, T21 |
| same: Go refuses the move | `taken`, `notHers`, `changed` | T1, T12 |
| same, on an image | as Go answers (since FM1b-2b) | `files.held` |
| « Garder le mien » | the question ends; on an image Go refuses, the reason, or `changed`, `failed` | T14 |
| the question is already over | no banner is left | none needed |

**A file excluded while it is open** (FD-6): a view is editable only if no rule read so far excludes its file.

| The page learns the exclusion | What she sees | Test |
|---|---|---|
| before she opens the file | read-only at once | FM1a-T6e |
| before, while or after its document is built | the view opens again once, read-only | T16, FM1a-E2E-10 |
| from Go's refusal of her first key | the view opens again read-only, possibly twice (her key going back, then the exclusion read), her key in her file | FM1b4k-A6 |
| from « Ne pas synchroniser », the document built or not | the same | FM1b4k-A5, A7 |
| and « Resynchroniser » lifts the rule, later or right behind (no other gesture does) | editable again | T17 |

**A kept text** (a return, a safety copy, a marked copy, each rewrite) has one way to its target, `#aimOf`, so one
judge, `#isOf`: T2, T7 to T11, T18, T19.

## Options

| Cause | Chosen | Set aside |
|---|---|---|
| 1, 2 | **keep the view** when it edits the same pending text or the same document; `focusBack` uses `focusContent`, which knows the table | save and restore caret, scroll and undo around the remount: CodeMirror users report a misplaced caret when a focused view gets another state ([1]); undo, an open composition and the grid would each need their own copy |
| 3 | **start the session again with the peers of whom something was refused**, forget the refusals, attest again | resend each refused change by its hash: a second way to send, beside Automerge's. Automerge itself chose the restart: a peer going from read-only to writable sets `needs_reset`, and the other clears `sent_hashes` ([2]) |
| 4 | **`rightsChanged` asks for the publication**, through the same `#publishSoon` as a key; the existing banner covers it | poll, or publish at the next pass: later, and a second place that decides |
| 5 | **return the text with `#backFrom`, then move**: one order, the one of every other ending | mark the move ahead for the next start: a new stored state to recover, for the same result |
| 6 | **write the last keys first** (`projection.flush`, never forced), then judge; each way out gives its outcome | disable the button while a save is due: the click is still lost, and manual save would block it for ever |
| 7 | **judge from what is stored**, as §4.10.1 says (« À son fichier seul ») | an identity in the record: a format to change, nothing for the records already stored, and the same judgment needed for those |
| 7, a view read on other bytes | **do not move; open the view again**, and the next click moves | close the view before the move: the keys she types meanwhile would be lost; take the new bytes as the ones she typed on: false, and the merge relies on them |
| 8 | **act where the rules are read** (`#listOptOuts`), with the give-back of « Ne pas synchroniser »; `open` keeps no copy of it | let `open` judge again when it ends: the pass may come later still; only ask for the view again: `open` then gives the text back and asks a second time |

[1]: https://discuss.codemirror.net/t/cursor-isnt-behaving-when-saving-and-reloading-states/3913
[2]: https://docs.rs/crate/automerge/latest/source/src/sync/state.rs

Focus after a control that disappears goes to a logical element ([APG][3], failure [F85][4]). A click on an element
replaced between press and release depends on the browser ([Pointer Events minutes][5]): one more reason to keep the
view and the banner.

[3]: https://www.w3.org/WAI/ARIA/apg/patterns/dialogmodal/
[4]: https://www.w3.org/WAI/WCAG21/Techniques/failures/F85.html
[5]: https://www.w3.org/2023/11/22-pointerevents-minutes.html

**Model.** `CoverageHoldRegain` proves that everyone converges once the right is back to both sides at once; the mutant
`RegainNoRestart` breaks it. The order of arrival is proved by N1, N5, N7 and N9 alone. One signed change gives at most
one restart by each side of a pair, which a hostile peer cannot bring about. The budget of `arrive` (3, then one every
20 s) may delay it by about 20 s when the link has just dropped twice or more: the review measured 20.5 s.

## What the person sees

Nothing new to read: her caret stays, her click works. The sentence of FM1b-4k (`files.waiting`) now also covers a file
not shared yet, and ED-14's question says why her file stayed with the existing `files.aside.*`, naming the file
concerned. No key of `fr.json` or `en.json` changes.

To look at in the walkthrough before the merge: while an answer runs (about 100 ms) its buttons are disabled, so the
keyboard may be on the page until it ends (GF-2).

## Surface of the code

`workspace/files.svelte.ts` (`#publishSoon`, `#waitingPaths`, `#projectNow`, `#stays`, `#leaveShared`,
`#leaveUnshared`, `#giveUp`, `#replayAll`, `#returnOwed`, `#isOf`, `#underAsideName`, `#keepMineBlob`, `#close`,
`#unbind`),
`workspace/workspace.svelte.ts` (`#openAt`), `ui/focusContent.ts`, `ui/shell/focusBack.ts`, `ui/FileBanners.svelte`,
`ui/sheet/Sheet.svelte`, `net/coverage.ts` (`regained`), `net/WailsNetworkAdapter.ts` (`#regained`). No Go, no message,
no stored format. A prototype passed the block's tests and the existing suites of these folders.

## Measured

On the prototype, 2027-01-01, this machine; caps in `gates/FM1b-4m1.toml`, which sum to 3660 s (`max_minutes` 61).

| Run | Result | Time | Cap |
|---|---|---|---|
| the block's tests | green; on the tree red, except the ten the gate lists | 17 to 23 s | 120 s |
| code mutants | 36 of 36 killed, each by its test | 89 to 135 s | 400 s |
| complete Vitest suite | 3110 passed, none failed | in `fe-check` | 1000 s |
| the eleven end-to-end files, Chromium | 87 passed, 3 skipped | 378 s | 900 s |

## Not covered

- **A kept text whose file cannot be told** waits in the outbox, unseen, until FM1c-6a shows it: the file was renamed or
  deleted outside; or both folders received the same new bytes and the other person shared them first, so her file is
  still there. The review found no gesture that leads to the second.
- **Typing while ED-14's question is up** shares her file; in about half of the projects hers then takes the name and
  the question goes away under the pointer. Older than this block: in the report, for the integrator to place.
- **A click on another file while the one shown is opened again** (an opt-out, a refusal, now row 8) is lost: `#openAt`
  keeps the last opening asked for, hers or not. Older than this block: in the report, for the integrator to place.
- **A file opted out for good** becomes the disk's text, read-only: another view, its caret at the start.
- **After a restart as a reader**, the copy of a first edit never shared has no banner; it leaves when the right
  returns (R5).
- **She typed before her page knew the right was gone, and learns its return over 30 s after the others:** the next
  session repairs it, for nothing answers a `history-request` yet.
- **A right removed and given back in one signed change:** Go announces no role change, so what was refused in between
  waits for a restart, as today.
- « Prendre la leur » takes about 100 ms longer: her document leaves the storage before the move.
