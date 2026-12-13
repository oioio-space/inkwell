# FM1a2 — reviews of the specification and the gate, before the freeze

Plan `docs/plans/2026-12-13-fm1a2-main-red-after-fm1a.md`, gate `gates/FM1a2.toml`. Rigour: standard (blind Opus
review with a checklist, plus Gemini on its free quota).

| Round | Reviewer | Verdict | Findings |
|---|---|---|---|
| 1 | Opus (blind) | reject | 1 stale saved heads after a removal (library); 2-4 the WebKit playwright mutant cannot run outside the container, is a race, may exceed its cap; 5 OP1-E3 no longer forces its unpublished path; 6 the repro claimed an order Playwright does not keep; 7 a failed flush leaves the view at « claim »; 8 T1 sound; 9 `#resume` attests an orphan node |
| 1 | Gemini 3.8 Flash | — | HTTP 503 (high demand), no answer |
| 2 | Opus (blind) | accept | 1 filing as FM1a3 acceptable (no application path found; check the different-heads case there); 2 one number for OP1-E3's red runs (fixed); 3 OP1-E3 does not prove which branch ran (FM1b owns it) |
| 2 | Gemini 3.8 Flash | accept | 1 stale heads (filed FM1a3); 2 no deterministic test or mutant for the mark (fixed: `markDocBuilt`, FM1a2-T2, mutant FM1a2-NoReadyMark); 3 a failed flush wedges the view (filed FM1b); 4 a retired claim is flushed before it is dropped (set aside: rare path, and G is read after the mark on purpose) |

Answers: round-1 findings 2-4 — the playwright mutant was removed, then the mark became a pure function with its own
test and vitest mutant (round 2, Gemini 2); 5, 7 → FM1b; 9 → SI2; 1 → FM1a3 after an application test (open an
untouched file, opt it out, resync, publish the same bytes) did not reach it while a library probe did; 6 → the repro
runs CI's whole shard 2 as `ci.yml` lists it.
