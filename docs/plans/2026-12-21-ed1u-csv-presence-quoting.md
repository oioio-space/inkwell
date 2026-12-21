# ED1u: the ED1 end-to-end test establishes presence before the edit whose bytes it checks

Block ED1u (fix of `main`), standard tier. Gate: `gates/ED1u.toml`.

## Defect, with its proof

GitHub run 50819475902 (candidate run `candidate/ge1main` at main's tip a748b7a2, shard `ci-e2e-2`, WebKit) failed
`frontend/e2e/ed1.spec.ts:61` (ED1-E2E-1) twice, first try and retry, on the same bytes: Alice's disk held `C,"7"` where
the test expected `C,7`. Diagnosis (a scratch note outside the repository): the bytes come from
Bob's cell edit. `Sheet.svelte` sets `model.safeQuoting = people.length > 0` from the document's presence; `CsvModel`
then writes `rawCell("7", ",", true)`, which is `"7"`. Automerge carries the bytes unchanged and Alice's disk projection
writes them as they are (only the line endings are hers).

That is the product doing what ADR 0026 decided (« Conséquences », « Édition collaborative »): while another person
is in the file, every cell written is quoted, because two concurrent replacements of one cell are concatenated in an
order fixed by actor ids and only systematic quoting keeps one cell (`collab.test.ts`, CSV-04b, both actor orders);
alone, a person gets RFC 4180 minimal quoting. The ADR records the cost: extra bytes while someone else is there.

The test asserted the « alone » bytes for a write made while Alice has the file open. Whether Bob's grid had already
heard Alice's presence when he typed decided the bytes: earlier runs passed because the presence had not arrived yet,
run 50819475902 failed because it had. **Root cause: the test does not establish the state whose bytes it asserts**;
its expectation races presence discovery and is the wrong one for the state the scenario means (two people in the
file). ED1-E2E-3 inherits the same expectation (`toContain("C,7")`).

## Fix (test only; product unchanged)

- ED1-E2E-1 waits, before Bob's edit, until each one's grid shows the other's name tag (`.tag`, the person's name).
  The tag is the user-visible sign of presence; it is set in the same `refresh` of `ui/sheet/presence.ts` that calls
  `onPeople` first, which sets `safeQuoting` (`Sheet.svelte`), so a visible tag implies the writer's model quotes.
  This is the signal SHEET-MU-01 already uses. No sleep.
- It then asserts the ADR's bytes for that state: Alice's disk `nom,qte\r\nA,1\r\nB,9\r\nC,"7"\r\n` (her CRLF) and
  Bob's disk `nom,qte\nA,1\nB,9\nC,"7"\n` (his system's line ending), each exactly.
- Alice's first edit (`9`) is deterministic as it stands: presence is one per document and peer, and a peer leases
  a file document's presence only when it shows that file (`ui/sheet/presence.ts`, `editor/presence.ts`; the App's
  `rootPresence` leases the root document, not `data.csv`'s). Bob opens `data.csv` only after Alice's disk holds
  `B,9`, so Alice's write is made with no other presence on the document: minimal quoting, `B,9`, asserted exactly
  (unchanged).
- ED1-E2E-3 starts from the exact bytes ED1-E2E-1 left: `nom,qte\r\nA,1\r\nB,9\r\nC,"7"\r\n`.

No expectation is loosened into « either form »: each assertion states the bytes ADR 0026 prescribes for the state
the test has established.

## Other specs

Searched: every e2e spec touching a CSV (`ed1`, `sheet`, `ex0*`, `files`, `fm1b*`, `ux/*`). The two-person sheet
tests (`sheet.spec.ts`, SHEET-MU-*) compare both texts and count cells (`converged`), or check `toContain` of the
typed value, so the quoting form does not matter to them; none asserts minimal quoting with two people present.
Only ED1-E2E-1 and ED1-E2E-3 did.

## Alternatives set aside

- Change the product so that presence alone does not quote (diagnosis' « root fix »): that is a reversal of ADR 0026
  (studied there, « Étudié, non retenu : des guillemets minimaux sûrs ») and belongs to block SH1, which already carries
  it (PROGRESS.md, from ED1, 2026-12-04); not a fix of this test.
- Accept either `C,7` or `C,"7"`: hides which state the test ran in; refused by the rule « never loosen a test ».
- Wait with a delay: not a signal; refused.

## Exit criterion

`gates/ED1u.toml`: structure; the ED1 CSV tests repeated without retry under WebKit (CI image) and Chromium; a mutant
(the old minimal expectation, with presence awaited) failing deterministically on the received `C,"7"` bytes;
inventory; candidate run; simplify report.
