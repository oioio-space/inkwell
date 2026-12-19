# MR4 — reviews of the plan and the gate before the freeze

Reviewer: Codex (cross-family, subscription quota), read-only, on the draft plan
`docs/plans/2026-12-19-mr4-prv11-burst.md`, gate `gates/MR4.toml` and `gates/MR4/FREEZE.md`. Triage by the
integrating session.

## Round 1 — REJECT

Taken (all five):

1. The plan claimed more than the evidence showed (« the product is not at fault »), and it left the user-visible
   behaviour implicit. Taken: the plan now says « the reported failure is test timing ». It states the behaviour
   explicitly: an external editor that saves without an atomic rename can trigger a compilation of the half-written
   file, and the preview briefly shows that state until the change that completes the file supersedes it (only the
   latest seq is published). That is recorded as an accepted product decision, « Garder le comportement », in
   `docs/autonomous-decisions.md` (« 2026-12-19 — MR4 »: choice, why, alternatives), and the plan and the gate
   cite that entry. It is written in English because the document is in English (CLAUDE.md: an addition follows
   its document's language). Reading `preview.go` turned up no cheap correct alternative: `Changed` carries no
   content and Typst reads the files itself, so any stability check costs a delay or a read on every compilation.
   No block is filed for it.
2. `stalled` did not prove where or how often it stalled. Taken: the injection now finds the single write of
   `main.typ` in the burst loop. On main, the truncating `os.WriteFile` is split into the truncation, the stall,
   then the write: that is the CI's window. Any other writer (the candidate's atomic helper) is stalled at the
   same point, just before the write. Each stall logs « MR4-STALL i » through `t.Logf`. The verdict requires,
   for each of the three runs, exactly the markers 1 to 5 in order; otherwise it fails as « overlay did not
   inject ». Re-measured: main is red 3 of 3 with the CI's own message, « result after the burst has 1 pages,
   want 3 » (the earlier draft only reached the seq assertion). The candidate copy is green 3 of 3. Both paths
   logged five markers per run.
3. `structure` read as proof. Taken: its header now calls it a guard only, by text, and says the claims rest on
   `stalled` and on the multi-run results in `FREEZE.md`. The gate's preamble says the same.
4. The candidate was not measured: time per run, fake time during a compilation, the end of the bubble. Taken and
   measured through an overlay with fake and real clocks logged, five runs. The candidate takes 2.2 s a run at rest
   and 12.2 s a run with the stalls. From attach to the first result, fake time stays at 0 s while 1.1 s of real
   time passes. From the burst to its result, fake time is exactly 120 ms (the fifth change at 40 ms plus the
   80 ms debounce) for 1.1 s of real time. Fake time therefore does not advance during a compilation. Every run
   returned, well under the 300 s cap. Recorded in `FREEZE.md`.
5. The owner selection and the cap sum were not checked. Taken: in a scratch clone with the candidate
   `preview_test.go`, `gate_pkgs.py --owners --module .` prints exactly `./internal/app`. `gate_pkgs.py` was the
   only command without a timeout, so it now runs under `timeout -k 5 60` (0.4 s measured). `FREEZE.md` lists
   every timeout of every command: 20 + (20 + 300 + 20) + (120 + 60 + 900) + 60 + 20 = 1 520 s ≤ 2 700 s, the
   same sum as `gate.criterion_caps`. G-1, G-2 and G-3 all return None.

Set aside: none.

## Round 2 (Codex, ACCEPT)

Each round-1 finding is resolved: the product decision is recorded, the five ordered `MR4-STALL` markers are
asserted, `structure` is a guard only, the candidate is measured, and the caps are itemised. Residual, not blocking:
the markers prove the count and order of the stalls, not their exact place in the loop. The overlay's
truncate/stall/write split is described in the gate and in FREEZE.md.

## Code review, round 1 (Codex, REJECT)

- major — `writeAtomically` leaves its temporary file when the write or the close fails. Taken: every failure now
  removes it (`errors.Join(err, os.Remove(f.Name()))`).
- major — « attach registers its cleanup before p.Close, so p.Close runs first while Serve still runs ». Refuted:
  in PRV-11, `t.Cleanup(p.Close)` is registered before `attach` (internal/app/preview_test.go, subtest body), and
  `attachConn` registers `c.close(); <-done` after it (line 162). Cleanups run last-in first-out, so the connection
  closes and Serve ends before `p.Close`.
- minor — same as the first major. Taken.
- minor — SIMPLIFY.md said `store.Write` could not be used. Taken: it now says the test could open an `os.Root` and
  call it, but would test the wrong actor.

## Code review, round 2 (Codex, ACCEPT)

Confirmed the cleanup-order refutation (preview_test.go:262 then :162, LIFO). `writeAtomically` is correct: temp in
the target directory, errors joined, rename only after write and close, temp removed on every failure. The shared
engine is used safely from the bubble (its semaphore is created outside; Compile uses wall-clock time, not bubble
timers; the Preview's timers and Serve are created inside). Every PRV-11 assertion is kept at full strength, and the
comments are accurate.
