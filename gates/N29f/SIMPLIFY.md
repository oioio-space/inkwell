# N29f — /simplify review

Reviewer: Claude Opus 5.5 (main session), 2026-12-13, inline on the whole block diff (client.ts, client.test.ts,
App.svelte: 20 changed lines; four parallel agents judged out of proportion).

## Applied

- The `revision` field, its parameter on `open` and `change`, and its spread in the new-document literal are gone:
  nothing read it besides the equal-text guard (plan §2).
- App.svelte no longer computes `A.getHeads(doc).join(",")` for the language service at its four call sites, nor
  the `automerge-getHeads` profiling stage: one heads read and one string join fewer per keystroke.

## Set aside

- Skipping the `language.open` call in App.svelte for heads-only change events: the client's equal-text guard
  already makes it a no-op, and a second guard at each call site would duplicate it.
- Re-asking CodeMirror for completion after a cancellation: it would mask a false cancellation (plan §3).

## Verified

- `vitest run src/language`: 6 files, 37 tests pass (2026-12-13).
- Mutant replayed by hand (`if (doc.text === text && doc.version < 0) return;`): N29f-1 fails; client.ts restored
  (anchor found once again).
