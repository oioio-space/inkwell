# FM1b-2d and FM1b-2e — review before the freeze

Reviewer: Nemotron 3 Ultra (`nvidia/nemotron-3-ultra-550b-a55b:free`, OpenRouter via opencode), a family other than the
author's, read-only on the worktree; two rounds (method v2, rule 3). Briefs and raw answers archived in
`~/inkwell-archive/2026-12-15/` (round 2 wrote a file despite its read-only brief; moved there, unread by any tool).

## Round 1 — spec BN-11, model BlobArrival, both gate drafts: ACCEPT, one major

1. **Major, applied.** BN-11 said the base is recorded « dans la même écriture » without saying which; the model
   records it at the copy's write or adoption and at the claim's settlement for a publication. The sentence now says
   so, never at the G write, and that the base survives a restart with the record.
2. Minor, covered: no TLA mutant for a base lost at restart — the Go test `TestBlobBaseRecordedWithWrite/reopened` and
   the Go mutant of the reopen path prove it; the model has no restart step.
3. Minor, set aside: the toast's 10 s is a UI duration, not a safety property; Vitest FM1b2d-T7 and its mutant `undolong`.
4. Minor, set aside: a reader never publishing is the webview's rule (Go has no roles); Vitest and the TS mutant
   `readerpublishes`, plus Go's half (the edited file is never written over).
5. Minor, done: FM1b-2c's gate is superseded by `gates/FM1b-2c2.toml`; its manifest is committed.

## Round 2 — the gates in detail: FM1b-2d ACCEPT; FM1b-2e REJECT, five majors

1. E2E-2's ban on `keepMine(`: **set aside, not a defect.** BN-11 removes the question on her own replacement, so
   E2E-2 must not click any « Garder » button; the ban is the point.
2. E2E-3 only required the button text: **applied**, the static check now requires a `.click(` on « Garder celui reçu
   (le mien est mis de côté) ».
3. and 4. E2E-4 and E2E-5 only required helper calls: **applied**, the static check now requires `expect`
   assertions over both disks (`aliceFile(`, `bobFile(`), the set-aside copy « ma version » in E2E-4, and the click of
   « Annuler » / « Reprendre la version du projet ».
5. `:!gates` pathspecs « unquoted »: **set aside, not a defect.** They are list elements of `subprocess.run`, never
   seen by a shell.
6. Minor, noted: old-code-mutants 186 s of a 400 s cap, under half; measured with the machine idle.

No third round: the two round-2 rejections are reasoned above, the three valid ones strengthen the gate.
