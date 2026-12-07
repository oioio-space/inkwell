# PQ1d2c2a — red run on the unchanged tree (2026-12-07), each criterion run once

| criterion | result | reason |
|---|---|---|
| lint, pregate, trust-writers | red | protocol/trust test build: `undefined: NewAttestationV2` (3 sites) |
| app-writers (86 s) | red | creation and take-over write version 0 genesis with Ed25519 (W-1, W-3); classical signer not refused (W-2); attestation v1 refused on a hybrid list, `ErrClassical` (W-6). Hold: W-4 issue paths, W-5 classical signer refused, Ask admission key, TestJoinV2HybridProject |
| end-to-end | red | `a project created by the application is not hybrid` |
| go-mutants (6 s) | red | W1, W2, W8 anchors absent (new lines); W3, W4, W9 package does not build; W5, W6, W7 killed on today's code |
| regression | red | protocol module does not build (NewAttestationV2); the other packages of the module pass |
| netsim 1 2 5 (392 s) | green | the classical path; must still pass after the switch (binaries then create hybrid) |

## Review round (2026-12-07), app-writers and go-mutants re-run once
app-writers red: the earlier failures plus TestTakeOverOfAClassicalHistoryStartsAHybridProject (new take-over genesis is version 0, the list not hybrid); TestClassicalWiringStillAttestsV1 holds (characterization). go-mutants red: W1, W2, W8, W10 anchors absent, W3, W4, W9 do not build; W5-W7 killed.
