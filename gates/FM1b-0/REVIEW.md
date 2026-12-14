# FM1b-0 — cross-family review of the spec, model and gate before the freeze

Complete tier. Codex is out of quota until 2027-01-06 and Antigravity until about 2026-12-20. OpenRouter is not
recharged (the owner's choice). The cross-family reviewer is therefore DeepSeek v4.1 Flash (free, through opencode,
agentic in the worktree). Gemini 3.6 Flash was asked three times on 2026-12-14; each call returned HTTP 503 (high
demand).

## Round 1 — DeepSeek, REJECT

DeepSeek's run ran out of context before writing its review. Its findings come from its own work-state summary, which
lists the verdict and the findings (raw log archived in `~/inkwell-archive/2026-12-14/FM1b-0`). The model author (formal-modeler, Opus) checked each finding
against the code and fixed what was real:

| # | Finding | Verdict, evidence, fix |
|---|---|---|
| 1 | Major: the plan promises « vectors pass in Go and TS » for FM1b-0; the gate checks structure only | Real. The plan's FM1b-0 row asks for well-formed drafts; running them moves to FM1b-1. |
| 2 | Major: BN-10 checks for an outside edit, streams the bytes, then renames: a TOCTOU window | Real. `WriteBlob` checks (tree.go:408), streams (:436), then a plain rename (atomic.go:85-96); the person's editor is another process. BN-10 now requires a recheck just before publication, then an exchange that keeps the replaced file (renameat2 RENAME_EXCHANGE, renamex_np RENAME_SWAP, ReplaceFileW with a backup). In the model: three-step publication, property OutsideEditNeverLost, mutants NoRecheck and PlainRename, witness WindowKept. |
| 3 | Major: after ErrExternalEdit the `done` latch holds the copy for good | Real, and the first sound model had it too (files.go:466, 440-441, 251-256). « Prendre la leur » makes the copy due again (DueAgain), caught by mutant HeldLatches. BN-8 now says « tenu n'est pas fait ». Setting aside a claimed blob is FM1b-2's work (tree.go:614-635). |
| 4 | Minor: no malformed `blob_node_id` vector | Real. Six cases added. |
| 5 | Minor: a forged size counted as a decoding reject | Real. A forged size now decodes and is a fault of the node (BN-4, BN-9), and the vectors carry `fault: "node"`. |
| 6 | Minor: BN-3 says Claim, but BN-6 describes a free claim | Real. BN-3 requires FD-4's free claim, pending until the node is written (FM1b-1). |
| 7 | Minor: readers never verify the node id | False. The id survives a replacement or a move; BN-2 now says that readers must not recompute it. |
| 8 | Minor: model omissions | Partly real. « trop gros » and the 64-peer cap are now listed under « Not covered », with the reason. The full `mise run formal` is green (684 TLA verdicts). |
| 9 | Minor: an honest `Replace` may forge a size | False. Under the threat model any writer may forge (model header and README). |

## Round 2 — DeepSeek, ACCEPT

All nine items were confirmed fixed, each with evidence. Two new findings, both applied before the freeze:

| # | Finding | Triage |
|---|---|---|
| A | The gate's `vectors` criterion does not protect the round-1 additions (accept and reject per decoder, the forged-size fault) | Fixed: both decoders need accept and reject cases, and at least two forged sizes must be accepted with `fault: "node"`. |
| B | The model header cites BN-1 to BN-12 | Fixed: BN-1 to BN-10. |
