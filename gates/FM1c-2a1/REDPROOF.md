# FM1c-2a1 — red proof before the freeze

Tree: `main` after FM1c-1 (56affec2) with the specification of this block and no product code, 2026-12-31. Each test
names its rule FO-n (`docs/protocol/spec.md` § 4.10.3). « Green » tests are guards: they hold today and must go on
holding. The same tests are all green on a reference implementation kept outside the tree.

## Vitest (176 tests: 127 red, 49 green)

| Test | Rule | Red today with | Why |
|---|---|---|---|
| V1 | FO-1 | `FILE-GENESIS-4: expected {…} to deeply equal {…}` | `fileGenesis` has no `salt` |
| V2 | FO-1 | `tables: expected […] to deeply equal […]` | `dirNodeId` has no rank |
| V3 | FO-1 | `expected 0 to be greater than or equal to 5` | the draft's ranked blob ids are not in the vector file |
| V4 | FO-6, FO-10 | `store blob: expected '000000010002…' to be '000000012002…'` | no operation 32, no outcome 4 |
| C1 | FO-8 | `expected ['d1/d0/f.md', …] to deeply equal ['d0/f.md', …]` | the cycle is cut where each walk begins |
| C2 | FO-8 | `Property failed after 1 tests` | the same |
| C3 | FO-8 | a cycle of 10,000 folders gives another tree | the same |
| D1 | FO-2 | `not reached after 3 quiet rounds` | the file put back is not shared |
| D2 | FO-2 | `expected [1, 1] to deeply equal [2, 2]` | neither device founds a second node |
| D3 | FO-2 | `expected 'old.md' to deeply equal 'notes.md'` | the claim goes to the renamed file's node |
| O1 | FO-4 | `the renamed file stays: expected undefined to be 'x\n'` | finding 8: opening deletes the renamed copy |
| D4 | FO-2 | `expected ['x\n', undefined] to deeply equal ['x\n', 'x\n']` | the file's document is another node's: Bob never sees `notes.md` |
| O2 | FO-4 | `expected 'old.md' to deeply equal 'notes.md'` | the file is not taken for the node at its path |
| O3 | FO-4 | `expected 1 to be 2` | the file takes the renamed file's id |
| O4 | FO-4, ED-14 | `expected [] to deeply equal ['notes.md']` | `fileGenesis` has no `salt`: the node made under random digits is her file's |
| O5 | FO-4, ED-15 | `never under an open view: expected [] to deeply equal ['notes.md']` | for the same reason, her file is adopted under its open view |
| O7 | FO-4 | `her keystrokes keep the file hers: expected [] to deeply equal ['notes.md']` | the same, over what she typed |
| O8 | FO-4 | `expected [1, 1] to deeply equal [2, 2]` | the same: her file and the node are one |
| O6 | FO-3 | `it chooses no document: expected DocHandle{…} to be undefined` | the page that goes builds a document at rank 1, the renamed file's |
| O9, O10, O11 (2) | FO-3 | `expected ['HERS x\n', undefined] to deeply equal ['HERS x\n', 'HERS x\n']` (O9: `'x\n'`) | her text is in no file of hers that is shared |
| O12 | FO-3 | `expected 'HERS x\n' to deeply equal 'MORE HERS x\n'` | what she types once the page is back is not in the file |
| O13 | FO-3, FD-4 | `its copy is still there: expected [] to have a length of 1` | there is no safety copy |
| O14 | FO-4, FD-4 | `expected [] to deeply equal ['notes.md']` | her file is taken for the node's while a copy waits for it |
| O15 | FO-4 | `expected 'x\n' to deeply equal 'HERS x\n'` | Go refuses her file to the node: what she typed is dropped |
| O16 | FD-4 | `expected 'x\nMINE\n' to deeply equal 'MORE HERS x\nMINE\n'` | a stored copy opened again loses what the file gained, or what she typed |
| R1, R2, R4 | FO-3, FO-7 | `expected 1 to deeply equal 2` | the resumption computes rank 1 alone |
| R3 | FO-7 | `expected undefined to deeply equal 'other\n'` | the changed file is not shared under a rank |
| R5 | FO-3, FO-7 | `expected undefined to deeply equal 'notes.md'` | the new bytes are not shared under a rank |
| R6 | FD-4 | `expected [false] to deeply equal [true]` | the claim is attested before G is stored |
| R7 | FD-4 | `expected ['HERS x\n', undefined] to deeply equal ['HERS x\n', 'HERS x\n']` | the return leaves a pending claim, which then writes over it |
| R8 | FD-4 | `expected ['x\n', 'x\n'] to deeply equal ['HERS x\n', 'HERS x\n']` | the return writes under a shared document, which writes over it |
| R9 | FD-4 | `expected […(2)] to deeply equal [['HERS x\nMINE\n', …], …]` | the merged text is not recorded before it is written |
| R10 (3) | FD-4 | `expected [true, 'HERS x\n', +0] to deeply equal [true, 'x\n', 1]`, for a reader `[true, 'x\n', +0]`, when the right goes `[false, 'HERS x\n', +0]` | no record waits for the right to write: on the form, `main` keeps the text |
| R11 | FD-4 | `expected [2, 1] to deeply equal [1, 1]` | no order between two returns to one file |
| R12 | FD-4 | `expected [[+0, 1], …] to deeply equal [[1, 1], …]` | the record does not name the shared document |
| R13 | FD-4 | `the copy stays: expected [] to have a length of 1` | there is no safety copy |
| R14 (4) | FD-4 | `it waits: expected [] to have a length of 1` | no record waits, so none names its document |
| R15 | FD-4 | `expected ['x\n', 'x\n'] to deeply equal ['HERS x\n', 'HERS x\n']` | her text goes by the path, into another file |
| I1 | FO-2, FO-6 | `expected 1 to deeply equal 2` | the image put back is no node of its own |
| I2 (2) | FO-7 | `expected [] to deeply equal [Array(1)]` | the ranked claim is not sent again |
| I3 | FO-6 | `nothing was claimed, so nothing is settled: … ['settle:attested']` | one request stores and claims |
| K1, K2 | FO-10 | `expected 'evil.png' to deeply equal 'logo.png'` | the image is attested as another writer's node, or no node is hers |
| K3, K4 | FO-10 | `expected 'old1.md' to deeply equal 'notes.md'` | no second rank (their start) |
| K5 | FO-10 | `expected ['x\n', undefined] to deeply equal ['HERS x\n', 'HERS x\n']` | her file is attested as a folder of someone else |
| K6 | FO-10 | `expected [] to deeply equal ['notes.md']` | her claim is attested as the other document's node: no homonym is said |
| K7 | FO-10 | `expected ['settle:attested'] to deeply equal ['settle:taken']` | her image is attested as a text node |
| W1, W2, W3, W6 | FO-9 | `expected 'old.md' to deeply equal 'notes.md'` | no second rank (their start) |
| W4 | FO-9 | green | guard: a shared file renamed by someone else says nothing |
| W5 | FO-9 | `The property "dismissElsewhere" is not defined on the object` | no such banner |
| W7 (2) | FO-9 | `expected [] to deeply equal [{kind: 'elsewhere', …}]` | no such banner |
| W8 | FO-9, ED-14 | `expected [] to deeply equal ['notes.md']` | the view stays on a node her file is not |
| M1 (60) | FO-3, 4, 9, 10, FD-4 | `Property failed after 3 tests` (seed 2) | 31 of 60 seeds: a keystroke lost, doubled or in another file |
| M2, M3, M6 | FO-4, FD-4 | `expected ['A is lost', 'B is lost'] to deeply equal []` | fixed orders of the same search |
| M4, M5, M8 to M11 | FO-4, FD-4 | green | orders that only the new rules can break: each kills its mutant on the reference, M11 that of R14 |
| M7 | FO-4 | green | guard, without a mutant of its own (below) |
| B1 | FO-3 | `expected [] to include 'empty.md: ranks'` | no search, so no bound |
| B2, B4 | FO-3 | `expected [] to deeply equal ['big.md: ranks']` | the same |
| B3 | FO-3 | `expected {readOnly: false, …} to deeply equal {readOnly: true, …}` | the same |
| B5 | FO-3 | `expected '' to deeply equal 'HERS '` | the same: her keystrokes wait in a document at rank 1, whose id is taken |
| F1 | FO-5 | `expected undefined to deeply equal 'b\n'` | the folder is looked up by its derived id |
| F2 | FO-5 | `to have a length of 1 but got 2` | the renamed folder is created a second time |
| P2, P3 | FO-2, 5, 8 | `expected ['f.md', …] to deeply equal []` (files not shared) | 8 or 9 of 16 orders, 6 of 10 |
| N1, N2, N3 | FO-9 | `workspace.openNode is not a function` | no opening by node |
| N4 | FO-9 | `workspace.followNode is not a function` | the view does not follow |
| F3 | FO-5 | green | the wanted exception: a device that missed a folder's rename |

K3, K4, W1 to W3 and W6 stop at their start today, since nothing has a second rank. On the reference of the first round,
which had the ranks and not yet the rules of FO-10 and of FO-9's last two points, K1 to K3, W1 to W3, D4, O3 to O5, R2
and R4 were red on the behaviour itself; K4 and W4 were green, as guards must be. K5 and O6 came later: both are red
today on the behaviour. Each red one has its code mutant, but W2 and O4, which share those of K2, W1 and O3, and O8,
which shares those of O5 and O7.

O5, O7, O8, K6, K7, W6, R5 and B5 answer the second blind review; O6 and O9 to O16, R6 to R9, W7, W8 and M1 to M8 the
third. O11 and O12 are the two losses it found, red on the reference it read. Each of their mutants keeps the reference
as it is but for the fault, so each shows its test red on the behaviour itself. B3 and B5 take the ranks with folders:
257 texts would pass ED-13's bound of 256 texts first, and B3 then proved that bound instead (corrected).

R10 to R13, M9 and M10 answer the fourth review. M9 and M10 are two faults found when the model learnt to start with its
rights not known yet; no such order lost a text on `main`. M7 lost its mutant then: a document named while it is built
is also judged when it is published (M3), and the rule of M9 repairs what the earlier judgement prevented (12,000 orders
without it, no failure).

R14, R15, the third case of R10 and M11 answer the fifth review. On the reference of round 5 that case, R14, R15 and M11
are red on the behaviour itself: her text is stranded in its record, or in the file that took the old path.

The orders of P2 and P3 are drawn from fixed seeds, but ids are random, so a red order may change between two runs. A
run of M1 replays exactly: its time and its random bytes are the seed's.

Two tests of `files.op1.test.ts` (« OP1 review 1b » and « 2b ») now ask that the next start has the keystrokes, once.
Both are red today and green on the reference.

## Go (tag `fm1c2a1spec`)

The packages do not build, for the declared reason; without the tag they build and pass.

| Package | Red today with |
|---|---|
| `protocol/blob` | `undefined: blob.NodeIDAt` |
| `internal/bridge` | `undefined: bridge.OpStoreBlob`, `undefined: project.SettleTaken` |
| `internal/app` | `p.files.StoreBlob undefined`, `a.files.ClaimStoredBlob undefined` |

## e2e (Chromium and WebKitGTK)

| Test | Rule | Today |
|---|---|---|
| FM1c2a1-E2E-1 (FM-OPEN-4) | FO-9 | green, guard: the last file asked for already wins |
| FM1c2a1-E2E-2 (FM-OPEN-5) | FO-9 | red: `no __inkwellRename (FM1c-2a1; …)` |
| FM1c2a1-E2E-3 | FO-9 | red: the same; with the hook, red on a view that is opened again at a rename |
| FM1c2a1-E2E-4 (FM-OPEN-6) | FO-9 | green, guard: a closed file is already written |
| FM1c2a1-E2E-5 | FO-2 | red: the same |

No gesture renames a node before FM1c-3, so the three red ones stop at the missing hook, before the behaviour itself.
Vitest shows the behaviour red today (O1, D1, N1), and the code mutants show that these tests catch their fault.
