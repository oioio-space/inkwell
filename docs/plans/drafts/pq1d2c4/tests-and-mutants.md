# PQ1d2c4 — named tests and mutants (step 1 draft, 2026-12-07)

Rule 16: each assertion at the cheapest layer that keeps its defect class. Layers used: vectors (pure derivation),
Go unit and model tests on the `invite` host/joiner with the in-memory `direct` lobby (`lobby2_helpers_test.go`)
and a fake clock (binding and lifecycle), one Go app test over real runtimes (the real wiring, §0 point 5), Vitest
component tests (what each screen renders and calls), one Playwright walkthrough with two real instances (the only
place both screens exist). No TLA+/Alloy change: the model already holds `FPMatch` and catches
`IV1PQFingerprintEdOnly`; it runs as a regression ancestor. No netsim: Ask is LAN-only and no netsim topology shares a
LAN (`current-state.md` §6); the walkthrough's two instances on the loopback LAN are the cheapest real proof, and
netsim scenario 1 (Redeem) stays in the ancestors of the regression suite, not of this gate.

## PQ1d2c4a (Go, vectors)

| Test | Layer | Defect class it holds |
|---|---|---|
| `TestCorpus/fingerprint.json/*` (`protocol/conformance`, Go reference over `protocol/fingerprint`) | vectors, Go | the protocol module's derivation differs from the vectors; the JSON is the generator's output (`cmp` in the gate) |
| `fingerprint.test.ts` « fingerprint.json (spec §8.9.6) » (`frontend/packages/protocol`) | vectors, independent TS | derivation differs from the spec text (digest, Argon2id parameters, bit window, lists) |
| `TestFingerprintV2Vectors` (`internal/identity`) | vectors through the cached app function | cache or wrapper returns other words (English) |
| `TestJoinerWordsAreThoseOfItsRequest` (`internal/invite`) | unit, `direct` with a serve hook that captures the request | I1: decode the captured `RequestV2`, recompute `FingerprintV2(KeyOf(from), r.Key)`, equal to `Joiner.Words` |
| `TestAskWordsMatchAcrossSides` (`internal/invite`) | integration, real `Joiner.Ask` → real `Host` via `direct` | I1 + I2 + I3: `Pending()[0].Words == joiner.Words()`; with `proven` ≠ joiner key: no pending at all |
| `TestAskFingerprintV2` (existing, field renamed to `Words`) | unit | I2: host words over identity + proven key; change with the key alone |
| `TestAnswerBoundToShownWords` (`internal/invite`) | unit | I4: `Answer(id, otherWords, true, writer)` → `ErrNoRequest`, nothing signed, request still pending; `Answer(id, words, …)` → admitted |
| `TestAskAnswerModel` (`internal/invite`, `pgregory.net/rapid`) | model-based: random sequences of {ask by device d (1-3 devices, one may be a relay with another proven key), retry after a cut stream, answer(id, words of any displayed row, refuse/reader/writer), timeout, window off, new Host (ID reuse)} against a reference model | I4 + I6: an Add is signed iff an answer carried the words of that same request, the request was pending, and the decision was accept; signed key = proven key; no other Add |
| `TestRedeemCreatesNoPending` (`internal/invite`) | unit | I7: a Redeem never appears in `Pending()` and calls no fingerprint |
| `TestLanAskWordsMatchAndBindAnswer` (new; `internal/app`; `TestLanAskAndAnswer` stays as ancestor) | app integration, two runtimes, mDNS | real wiring: `b.OwnWords() == a.Requests()[0].Words`, all four in the English list; `Answer` with other words → `request-gone`, no member; refuse → `ask-declined` at b; accept with the shown words → member. The gate fails on SKIP (`go test -json`: only `pass` counts) |
| `TestOwnWordsAreEnglish` (`internal/app`) | unit through `Session` | W105: `OwnWords` and the host's `JoinRequest.Words` are entries of the English BIP-39 list and equal `FingerprintV2`'s English output, whatever the interface language (`LanguageService.Set("fr")` first) |
| `TestAskOutcomeCodes` (`internal/app`) | unit, table over `RefusedError` reasons, `ErrHostNeedsUpdate`, `OutcomeClosed`, invalid reply | each stop maps to its code; no Go text reaches the webview |
| Existing ancestors | — | `TestAskEndsWithStream`, `TestAskEndsWithWindow`, `TestLanAskAcceptReject`, `TestMemberAskOutsideWindow`, `TestAskAdmissionAddCarriesTheProvenKey`, `TestWordlists2048Unique4Prefix`; protocol `./invite/...`; `TestLobby2Vectors`; TLC `IV1PQAsk` and `IV1PQFingerprintEdOnly` |

## PQ1d2c4b (screens)

| Test | Layer | Defect class it holds |
|---|---|---|
| `askJoin.test.ts` (Vitest, `testkit.svelte.ts`, Session mocked) | component | J-machine: every state of `spec.md` §3 reachable by its event, shows its string; J3 renders exactly `OwnWords` (4 `<li>`, order, English even under a French interface), never `Requests`; placeholder until resolved; cancel and dialog close cancel the promise; codes → texts; other asks disabled in J3 |
| `joinRequests.test.ts` | component | H-machine: each row shows its own four words; each button calls `Answer(id, decision, words)` with the words **read from that row's DOM**; no button focused or suggested; buttons disabled in H3; `request-gone` removes the row with its text; snapshot event replaces the list |
| `joinRequestBanner.test.ts` | component | I5: the banner has one action, which opens the dialog; no accept |
| `ask.spec.ts` ASK-1 (Playwright, alice hosts, bob asks, loopback LAN) | e2e walkthrough | both pages show four words before any accept; bob's words (bob's DOM) equal alice's row (alice's DOM); alice's own words, from `OwnWords` on alice, differ; accept (écriture) → bob joins, `Synchronisé`; words and screenshots kept as walkthrough evidence |
| `ask.spec.ts` ASK-2 | e2e | refuse → bob shows `error.ask-declined`; alice's member list unchanged |
| `ask.spec.ts` ASK-3 | e2e | bob cancels → alice's row disappears; nobody admitted |
| `join.spec.ts` JOIN-3 (unchanged) | e2e | I7: the invitation path shows no words |
| `i18n` catalog tests (existing) | unit | every new key in both catalogs, codes generated |

## Mutants (each must be killed; a timeout or build failure counts as surviving)

Go mutants go to one catalogue, `internal/invite/pq1d2c4a.mutants.toml` (protocol files included, run from the copy's `protocol/`) (anchor /
replacement, as `pq1d2b2b.mutants.toml`); UI mutants use `withMutant` (`frontend/src/mutant.ts`) inside the named
tests. Anchors on new code are fixed by the implementer when the code exists; anchors on existing code are exact.

| ID | Plan mutant? | Defect (one realistic compiling edit) | Killed by |
|---|---|---|---|
| M1 | yes: omit ML-DSA key from preimage | digest without `key` (today `fingerprint.go:122` `h.Write(key)` deleted; after the move, the same line in `protocol/fingerprint`) | vectors fp-golden, fp-key-last-byte (all three runners); `TestAskFingerprintV2` |
| M2 | yes: display host's words twice | both sides compute over the host: `Joiner.Words` uses the asked host's identity and the key it proved, and the host uses `h.cfg.SelfKey, h.cfg.SelfBoundKey` — the two screens then agree and prove nothing | `TestJoinerWordsAreThoseOfItsRequest` (joiner half), `TestAskFingerprintV2` (host half), ASK-1 (alice's own words differ from the shown ones) |
| M3h, M3j | yes: words from unproved key | host: `identity.FingerprintV2(key, bound, h.cfg.Lang)` (`flow.go:379`) → `identity.FingerprintV2(key, h.cfg.SelfBoundKey, h.cfg.Lang)`; joiner: `Joiner.Words` over `j.Key` → over a key loaded apart from the request (e.g. `CompositePublic()`) | `TestAskFingerprintV2`; `TestJoinerWordsAreThoseOfItsRequest`. (Words over the request's `key` field instead of `bound` is equivalent while §8.9.2's reset holds; its higher-order form, reset removed, is `pq1d2b2b` H1, kept as ancestor) |
| M4 | yes: continue after mismatch | Go: `Host.Answer` ignores `shown`; UI: a row's accept button calls `Answer` with the words of the snapshot's first row, or stays enabled after « Refuser » | `TestAnswerBoundToShownWords`, `TestAskAnswerModel`; `joinRequests.test.ts` |
| M5 | no | words not in English (W105): the protocol word list or the app's output switched to another list (e.g. the French one, today `fingerprintLang = "fr"`, `internal/app/invites.go:32`) | `TestOwnWordsAreEnglish`, `TestLanAskWordsMatchAndBindAnswer`, vectors |
| M6 | no | 44-bit window off by one: `>> (64 - fpWords*fpBitsPerIdx)` (`fingerprint.go:181`) → `>> (64 - fpWords*fpBitsPerIdx - 1)` | ix-lsb44, ix-msb, fp-golden |
| M7 | no | (4b) the webview translates or re-renders the words in the interface language | `askJoin.test.ts`, `joinRequests.test.ts` (French interface, English words) |
| M8 | no | stale answer: `Answer` matches by ID only after a new `Host` reuses ID 1 | `TestAskAnswerModel` (new-Host event) |
| M9 | no | Redeem computes words and registers a pending | `TestRedeemCreatesNoPending`, JOIN-3 |
| M10 | no | cancel admits: `await` treats `EndStream` as `EndAccept` (`flow.go:521` `ans.end = p.EndStream` → `p.EndAccept`) | `TestAskEndsWithStream` (existing), ASK-3 |
| M11 | no | the banner offers « Accepter » | `joinRequestBanner.test.ts` |
| M12 | no | J3 shows words before `OwnWords` resolves (e.g. the previous request's) or from `Requests()` | `askJoin.test.ts` |
| M13 | no | accept button gets `autofocus` / suggested style (Enter accepts) | `joinRequests.test.ts` |

Equivalents to justify in `SIMPLIFY.md` if gremlins reports them: arithmetic on the `????` placeholder path (sizes
are guaranteed by §8.9.1), and LRU-capacity boundaries in the cache (no effect on words). `protocol/fingerprint` is a
`protocol/*` package: step 5 of « fini » requires gremlins ≥ 95 % there (small package: a few minutes; outside the
gate).
