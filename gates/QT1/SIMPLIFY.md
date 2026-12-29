# QT1 — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), on the witness over the freeze commit
a40181e4 (`git diff HEAD` plus `scripts/quotas.py`, `scripts/quotas_test.py`, `scripts/testdata/quotas/`); the four
angles (reuse, simplification, efficiency, altitude) worked through in turn, without subagents.

## Findings

17 findings: 11 applied, 6 set aside. The shape is right (one reader per executor, one `World`, one replay path). Line
numbers are those of `scripts/quotas.py` before the review.

- Reuse: A1-A3 applied; N1, N2 set aside.
- Simplification: A4-A7 applied; N3, N4 set aside.
- Efficiency: A8, A9 applied; N5, N6 set aside.
- Altitude: A10, A11 applied.

## Applied

- A1 Reuse (l. 238, 240, 290, 321, 344): « `HTTP <status>`, or `no answer` » was written in four readers; one
  `refusal(status)`.
- A2 Reuse (l. 28, 117, 164): the grammar of a duration was written twice, and a parsed text was joined again to check
  it; one `AMOUNT` serves `duration` and « Resets in ». The strip of a final period, which no caller needs, is gone.
- A3 Reuse (l. 85, 94): `replay_world` turned a recorded body and a recorded stdout into text with the same
  expression; one local `text`.
- A4 Simplification (l. 170-189): `read_grok` kept the message with the status and tested it three times; it keeps
  `(when, status)`, where no status means answered.
- A5 Simplification (l. 260-264): the reuse of a Gemini verdict took two conditions and a cleared entry; one condition.
- A6 Simplification (l. 295-300): the OpenRouter key cap was read three times; one `cap`.
- A7 Simplification (l. 74, 109, 194): `World` converted a path that is already one, `moment` replaced a `Z` that
  `fromisoformat` reads since Python 3.11, and `glob` was imported for what `Path.glob` does.
- A8 Efficiency (l. 355-364): the readers ran one after the other, so each silent executor added its whole time limit
  (30 s a request, 60 s a command). They write nothing in common and now run in a thread pool, lines in the same order.
  Measured offline with 0.5 s for each request and command: 3.5 s before, 1.0 s after, same lines.
- A9 Efficiency (l. 183): `grok --version` ran on every call though its result only matters when no turn is logged; it
  runs only then.
- A10 Altitude (l. 270-273): how long a verdict is kept was decided from the words shown to the user
  (`note.startswith("daily")`, `note != "no answer"`), so a rewording would have changed the probe policy.
  `gemini_verdict`, which knows the case, returns the time until which its verdict is reused.
- A11 Altitude (l. 33-51): a handler refused redirects and a nested `try` turned the resulting `HTTPError` back into an
  answer. One processor, `EveryAnswer`, hands every status back as it came, which removes the cause of both. The unit
  test of the old handler is replaced by one of the processor the opener really holds.

`scripts/quotas.py` has 387 lines (383 before): the repetitions removed do not quite pay for the thread pool and the new
docstrings. Startup (`--help`, mean of ten runs): 72 ms, 67 ms before.

## Set aside

- N1 `scripts/fetch_pinned.py` also uses `urllib`: it streams a file and raises on a refusal; nothing to share.
- N2 The « no key » line of four readers: each names its own variables; a helper would hide one line behind another.
- N3 `antigravity_group` and `codex_line` both gather parts and return times: their fields, texts and the case of an
  empty bucket without reset time differ; a common function would take more parameters than it saves lines.
- N4 `World` as a dataclass: same length, one more import.
- N5 Reading the logs of Codex and Grok from the end: the Grok log is 1.2 MB and is filtered by text before any JSON
  is parsed; a backward reader would be more code for little time.
- N6 Not writing the Gemini cache when nothing was probed: one small file, and a second state to follow.

`mise.toml`, `.env.reference`, `docs/executors.md`, `docs/exigences.md` and the fixtures need no change. No
`protocol/*` package is touched, so there is no mutation run.

## Verified

After the fixes, on the final code, offline, through `heavy.sh`:

- `python3 -I -m unittest discover -s scripts -p 'quotas_test.py' -v`: exit 0, 8 tests.
- `behaviour`, `readers`, `no-key`, `structure` and `live` of `gates/QT1.toml`, verbatim: exit 0 each.
- `mise run lint:env` (run directly): exit 0.
- Old and new code give the same lines for Grok and Codex on this machine's real logs, and the same value for twelve
  durations, valid and not.
- Not run by this review: `lint`, `lint:clock`, the guard and the rehearsal, which must see the final diff.

## Code review (2026-12-29)

Blind review by Claude Opus (`effort=high`): 2 must-fix, 4 should, 9 notes. Applied test first: 16 failures and 2
errors before the code, then green.

Applied:

- M1: a cut or unreadable HTTP exchange is status 0, and the Gemini cache is written in a `finally`.
- M2: a bucket without `remaining_fraction` shows `remaining_amount` (« n left », empty at 0); with neither, an `error`
  line. Decision: a `disabled: true` bucket is ignored, since a quota switched off limits nothing.
- S1: `--fresh` without an answer no longer erases a verdict that is still valid.
- S2: one test per rule in `scripts/quotas_test.py` (class `Rules`).
- S3: the OpenRouter balance is rounded to 6 decimals before it is compared with 0.
- S4: a Codex window without `used_percent` or `window_minutes` is an `error` line.
- N1: a Cloudflare 429 with code 3040 (out of capacity) is `unavailable`; 3036 and other 429 stay the daily allowance
  (https://developers.cloudflare.com/workers-ai/platform/errors/).
- N2: a `retryDelay` without `quotaId` is printed; a `quotaId` without delay says « 429 without retry delay ».
- N3: a share left is rounded up and a share used rounded down, so neither reads as the limit before it is reached.
- N7: a key that no header can carry is `error invalid key`, checked before the request, never shown.
- N8: `moment()` removed.

Set aside:

- N4: only this program writes the cache; a change of shape would come with `--fresh`.
- N5: not seen with the real `agy`; the time limit bounds it.
- N6: `timeout=30` bounds each socket operation, not the whole exchange (urllib's design); noted.
- N9: the plan is frozen; the two extra overrides cover the new files on the freeze base; W110 changes at the merge.

Mutants: the reviewer's eleven, with twelve more for these fixes, run against the final tests: 23 of 23 fail them
(10 of the 11 survived before).

### Round 2

Verdict ACCEPT: 1 should, 4 notes.

Applied:

- R2-S1: unit tests for the five rules that had none (verdict never reused past its return time, one hour at most,
  503 kept, Grok 429, Antigravity latest reset); the unused `fresh` parameter of `probes()` is gone.
- R2-N1: a disabled bucket is shown as « <window> disabled »; it still limits nothing, and a group with only disabled
  buckets stays `unknown`.
- R2-N3: a Gemini model whose reading fails has its own `error` line; the other models keep theirs.

Set aside:

- R2-N2: a space in the account id reads « no answer », a non-ASCII model name « invalid key »; no leak either way.
- R2-N4: recorded in the `## Code` section of `gates/QT1/REVIEW.md`.

Mutants: the reviewer's second list (31) and two for R2-N1 and R2-N3, run against the final tests: 33 of 33 fail them.
