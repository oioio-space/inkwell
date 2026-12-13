# WC1f — review before the freeze

Reviewer: Gemini (gemini-3.8-flash, API key, free tier), one round, over the plan, the gate, and the test and probe
excerpts they rest on, 2026-12-13. Verdict: ACCEPT.

## Findings

1. Minor: `LoadRange` returns `incremental` keys before `snapshot` keys (lexical order); the loader must load the
   snapshot first. Applied at implementation: `wc1-stored-text.mjs` loads every snapshot chunk, then every incremental
   one, as automerge-repo's `StorageSubsystem.loadDoc` does.
2. Minor: `seed` returns nothing, and `base.Doc` must come from the `durable` answer. Applied at implementation: `seed`
   returns that page witness.

Confirmed by the reviewer: the diagnosis is proven (plan §2), the fix asks the store itself instead of inferring from
events, no assertion is loosened, ADR 0011 holds (Automerge runs in node, out of the Go process), the gate is red on
OP1r's tree for the right reason, and the mutant is killed deterministically by HungStoreForce (its stuck write means
the store never holds the cut).
