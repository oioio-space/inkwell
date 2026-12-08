# PQ1d2c4c — reviews

## Round 1 — cross-family pre-freeze review (free model via opencode), 2026-12-08: « fix first »

Scope: the spec (§8.2.2, §8.9.1, §8.9.6-§8.9.9, §18, §20.7), the `AskReason` model and its runs, and the gate
`gates/PQ1d2c4c.toml`, before the freeze. Seventeen findings: four accepted (#1 and #2 as one clarification, #3, #8),
thirteen rejected with the reason below.

### Accepted

| # | Finding (one line) | Change |
|---|--------------------|--------|
| 1 | §8.9.1: the host MUST send cleaned strings, yet the joiner MUST clean whatever the host sent: contradictory. | Not a contradiction, but the reason was implicit. §8.9.1 Hello now says the joiner cleans whatever arrives as defence in depth (nothing guarantees it that the host conforms). No new rule. |
| 2 | §8.9.1: the 255-byte wire bound per string is never reconciled with the 40-code-point cleaned name. | §8.9.1 Hello now says the 255 bytes bound only the framing: a conforming host sends each string already cleaned, so at most 40 code points (vector `rp-hello-name-255` stays: a non-conforming host's long name is accepted, then cleaned). |
| 3 | §8.2.2: the order of the member check (IV-2) and the decline memory is not stated, while `lobby-ask-remembered-member` expects the Welcome. | §8.2.2 « Mémoire des refus » now says a member is served before the memory (IV-2, step 1 of IV-3): it receives the Welcome and never a remembered reason. |
| 8 | `AskReason.tla`: no mutant checks the eviction order (`Put` drops `Tail(w)`, the oldest). | New property `OldestForgottenFirst` (R7, §8.2.2 « les plus anciens oubliés d'abord »: the memory holds exactly the devices judged and not forgotten, the oldest forgotten first by the fixed ghost `Evicted`), checked in both sound runs. New mutant MR14 `AskReasonEvictNewest` (`Put <- PutNewestForgotten`: a full memory keeps the oldest and forgets the judgement just made) on `AskReasonEvict.cfg`, caught by `OldestForgottenFirst` at depth 7 (a person refuses `j`, then `x`; the memory keeps `j`). Registered in `scripts/tla-check.sh` (shard 2/3), the README table, the spec's model sentences (§8.2.2, §8.9.9), CHANGES.md, the draft `tests-and-mutants.md`; the gate's `tla` criterion now pins 26 verdicts instead of 25; the `scripts/tla-check.sh` guard override is recomputed. |

### Rejected

| # | Finding (one line) | Reason |
|---|--------------------|--------|
| 4 | §8.9.7: Hello and Refused change without a major version bump. | `/inkwell/lobby/2.0.0` was never released: it is amended in place, and CHANGES.md records it (« garde son identifiant »). |
| 5 | §18: « the name is never in the mDNS announcement » has no normative rule. | §18 is informative; the announcement is libp2p mDNS used as is (spec, libp2p table: `mDNS` « tel quel »), which carries the PeerID alone, and §8.9.6 already states the name is never in it. |
| 6 | §8.9.1: the cleaning allowlist (`-`, `_`, `.`, `[`, `]`, space) has no rationale. | The rationale is the sentence that follows the rule: control, bidirectional and invisible characters are removed so a name cannot pass for another or change the layout. |
| 7 | `T_ask` = 120 s appears in three places, not as one constant. | `T_ask` is one named constant: its value (120 s) is written once, in §8.2.2 IV-4; the other places use its name. |
| 9 | The model uses abstract kinds, not the wire values 1-6; G9 and G10 are beyond it. | Wire values are covered by the `lobby_reply_v2` vectors and the Go mutants G9 and G10, not by the abstract model, by design (method v2 rule 16). |
| 10 | `NothingOutsideWindow` conflates the Hello leak and the memory leak. | They are already separated by their mutants: MR10 (`ReplayHidden`) and MR11 (`HelloHidden`) each break one and are each caught. |
| 11 | `Cap` 1 and 2 leave boundary bugs at 64 unexplored. | A small `Cap` is standard exhaustive bounding; the bound of 64 is covered by the Go tests (`TestDeclineMemoryForgetsOldest`, mutant G17). |
| 12 | The `spec` criterion's « name str8) appears twice » is a weak grep. | The `spec` criterion is a presence check; the normative correctness of the text is this review's job. |
| 13 | No criterion for « the name is not in mDNS ». | As #5: §18 is informative and mDNS announces the PeerID only. |
| 14 | No criterion for « NoAnswer reveals nothing beyond the wait time ». | An informative claim, not a rule a test can enforce. |
| 15 | `vectors-match-draft` checks only IDs; a stub generator with the 24 IDs would pass. | Checked against the gate: every `lobby_reply_v2` case is compared byte for byte with the draft (input as hex, or length and SHA-256), with its status, decoder, verdict and expected fields; the `invite.json` cases by description, context and expected fields. Not just IDs. |
| 16 | `go-mutants`: a mutant whose anchor is missing is silently skipped. | Checked against the gate: a bad file or anchor is appended to `bad` before `continue`, and any entry in `bad` fails the criterion; the catalogue's IDs must also equal G1-G18 exactly. |
| 17 | `fuzz-reply` runs only about 10 s of fuzzing. | The criterion is a smoke; the fuzz corpus runs in CI. |
