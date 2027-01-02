# Drafts of FM1c-4b1, 4b2 and 4b3

Design: `docs/plans/2027-01-02-fm1c-4b-signed-decisions.md`. Nothing runs these files where they are. They come from one
prototype that held the three lots together and passed them all (2027-01-02); its patch is in the dispatch's report.

| File | Lot | Where it goes |
|---|---|---|
| `mutants.toml` | 4b1 | copied byte for byte to `protocol/policy/fm1c4b1.mutants.toml` by the code step |
| `4b2-council_test.go.txt` | 4b2 | `protocol/policy/`: devices that decide, on top of 4b1's frozen helpers |
| `4b2-reference_test.go.txt` | 4b2 | the same: the naive fold, and the fold in any order of arrival against it |
| `4b2-cases_test.go.txt` | 4b2 | the same: the plan's table of cases, one subtest per line |
| `4b2-decide_test.go.txt` | 4b2 | the same: gestures, budget, heads, and the sentence that closes the plan |
| `4b2-caps_test.go.txt` | 4b2 | the same: a journal at its caps, and the cost of a whole fold |
| `4b2-export_test.go.txt` | 4b2 | the same: what fills a journal without verifying, for the caps alone |
| `mutants-4b2.toml` | 4b2 | its catalogue, 33 mutants; the test that kills each mutant is named beside it |
| `4b3-vectors-policy.go.txt` | 4b3 | `cmd/vectors/policy.go`: an encoder from § 4.4's text, blind to the package |
| `4b3-vectors-policy_pins_test.go.txt` | 4b3 | `cmd/vectors/`: the generator still writes 4b1's `records.json` |
| `4b3-conformance-policy.go.txt` | 4b3 | `protocol/conformance/policy.go`: decoders `policy_op` and `policy_fold` |
| `4b3-reference.ts.patch.txt` | 4b3 | the TypeScript `reference.ts`: § 4.2's questions and § 4.4, from the text |
| `4b3-policy.test.ts.txt` | 4b3 | `frontend/packages/protocol/`: the frozen verdicts and reasons |

The tests of 4b2 need a freeze tag and its name in their functions, like 4b1's. 4b3 replaces the one `proposed` vector
of `protocol/vectors/policy.json`, which describes the abandoned text entries; the file is not kept here (1.4 MB): the
generator writes the same bytes each time. Its `trust_list` case, `list-departures-then-earlier-op`, holds the
TypeScript member list to what mutant B7 breaks in Go; it lives in `policy.json` because the gate of FM1b-4j5 pins
`hybrid.json`.

With 4b2, SV-2 of `docs/protocol/spec.md` § 4.2 says which decisions of the subject it means, as PD-14 does:

> - **SV-2.** Au-delà de 64 têtes, l'émetteur garde d'abord celles qui couvrent les décisions **debout** (PD-9) du
>   **sujet** de l'op (une tête couvre ses ancêtres), puis les autres. Une décision du sujet qui reste hors de `seen`
>   tombe avec la coupe.
