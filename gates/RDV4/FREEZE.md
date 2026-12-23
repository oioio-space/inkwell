# RDV4 — freeze record

## Caps (G-1) and their measurements

Verbatim runs of each timed criterion on the witness tree (2026-12-23, after the review round 1 revision; warm
build cache, machine otherwise idle; the first-run figures of the pre-revision gate — named 7 s cold-ish — bound
the build overhead). Each command's internal timeout is far above 1.5 x the longest measured run, leaving headroom
for the cold -race builds a candidate tree starts from (the full internal/transport/p2p package builds in under
2 minutes cold).

| Criterion  | Measured (witness) | Measured (red, on main's code) | Internal timeout |
|------------|--------------------|--------------------------------|------------------|
| spec       | <1 s               | —                              | 20 s             |
| structure  | <1 s               | <1 s                           | 20 s             |
| named      | 2.1 s (7 s cold-ish) | 2 s                          | 600 s            |
| unit       | 2.0 s              | 2 s                            | 180 s            |
| go-mutants | 47.3 s (28 mutants) | <1 s                          | 1500 s           |

`tests`, `protocol`, `lint`, `scan-code` reuse the project-wide commands and caps proven by earlier gates
(RDV2r ran the same commands within their timeouts on this machine). max_minutes = 90 covers the sum of the
internal timeouts of the timed criteria plus the project-wide ones.

## Red on main, for the right reason (measured 2026-12-23 on the base 6e9849e8's code, witness stashed)

- named: exit 1 — `behavioural not passed 5/15 ['TestRDV4_1ConnectErrorCarriesNoRawAddress',
  'TestRDV4_2DialErrorIsBoundedButChainIntact', 'TestRDV4_ErrorFrameKnownReasons/crowded',
  'TestRDV4_ErrorFrameKnownReasons/escaped', 'TestRDV4_ErrorFrameKnownReasons/other_frame']` (the hostile
  address's marker and the library's parse text in the chain; « failed to dial »; the crowded frame
  undistinguished, its escaped form too, and the non-error frame's numeric member failing nothing on main since
  the field did not exist).
- unit: `exit 1, not passed 22/22; build: undefined: boundAddr; undefined: boundDial; undefined: dialClass`.
- go-mutants: `['internal/transport/p2p/rdv4.mutants.toml absent']`.
- structure: `['node.go: no boundAddr(addr string)', 'node.go: no boundDial', …]`.
