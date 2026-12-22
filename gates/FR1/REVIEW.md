# FR1 review

## Specification

Blind reviews of the plan `docs/plans/2026-12-21-fr1-freeze-rehearsal.md` (Appendix D lists every finding and its
fix), `gates/FR1.toml`, `gates/inventories/FR1.toml`, the mutant catalogue and the prototype the witness half runs.

Reviewer: Codex gpt-6-luna (high)
- **Early rounds: REVISE.** Two issues:
  - the forgery claims overreached;
  - the cost wording did not hold.

  The integrator decided that a purpose-built forgery is outside the trust boundary, so only the wording was fixed.
- **Round 3: REVISE (major).** The heavy-wait signal was read from the criterion's own output.

  It became a per-run file outside the tree. Only the outermost heavy.sh writes it, and the variable is unset for its
  child.
- **Round 4: REVISE (major).** The deadline extension had no bound.

  The wait credit is now capped at max_minutes per phase. Past the cap, a slot-starved set-up finding is reported and
  never reused.
- **Round 5:**
  - pid-keyed intervals close on completion or cleanup, and their union is credited;
  - queue_free trusts only heavy.sh's own --timeout;
  - the caps are honest at 1.5 times the measures;
  - G-1 to G-4 return None;
  - heavy_cap_test and gate_rehearse_test pass.

Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high in rounds 1 to 3, then medium)
- **Rounds 1 to 3: REVISE.** Issues:
  - the slot wait counted against the caps;
  - the fixture contract was not prototyped;
  - --prefer-offline was used;
  - FREEZE_RULE_BASE was undefined;
  - the three-measures wording.
- **Round 4: REVISE.** Issues:
  - a failed result was reused like a green one, and is now always rerun;
  - the phase deadline counted waits, and now counts work only;
  - the edited-log wording;
  - untested mixed caps and the real heavy.sh;
  - the --exclusive wording.
- **Round 5: ACCEPT, with minors.** The open queued line and the concurrent sum were fixed with per-pid lines and a
  cleanup close; the queue_free anchor and stale text were fixed as well.
- **Round 6: ACCEPT, with two minors**, both applied (D.4):
  - § 4.6 states that the credit assumes no concurrent work in a criterion, and that CPU contention is not discounted;
  - the fixtures cap went to 105 s, on a 67.9 s measure at load 6.

Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (high), blind review of the whole implementation diff against the frozen gate and the plan.

No finding. Checked: G-5 fails closed on a missing baseline or record, a changed delta or TOML, unreadable logs, or
recomputed findings (`scripts/gate.py`, `freeze_problem`); `--check-freeze` reads only newly staged gate additions,
so a commit that freezes nothing does no rehearsal work. `--rehearse` stages B+D in a temporary index and builds the
base in the cache outside the worktree; trailer and key recomputation, the non-reuse of failed results, the union of
slot waits and its per-phase cap, and the `queue_free` accounting hold; `heavy.sh` unsets the wait variable before its
children, so only the outermost call writes it. The 23 guard overrides match the changes they cover; no secret or home
path in the changed content. Replayed: `gate_rehearse_test.py` (20 tests), `heavy_cap_test.py` (6 tests),
`gate.py --base-guard`.

Verdict: ACCEPT
