# PQ1d2c6 — code reviews

## Opus review (2026-12-10)

Major M1 (a renamed UI mutant tag broke the frozen gate PQ1d2c4c's `ts-mutants`): fixed at the root, `withMutant`
names its copy by tag plus a hash of anchor and replacement, and U1-U3 are back on the PQ1d2c4c tests. Minors fixed:
the comparison runs before `NewStream` (AV-1, no multistream byte either); Go and TS unit tests for a superscript
digit and the Kelvin sign (hand mutants `IsDigit`→`IsNumber` and `toLowerCase()` now killed); `ErrNotAZ`; test-only
`wordsAt` removed; the person's name captured once; Enter on an incomplete entry says how many words were read. The
verdict cache's overlap with `identity.FingerprintV2` is left (pinned by G5; SIMPLIFY.md).

## Cross-family review on a free model (nemotron-3-ultra, raw: review-nemotron-code.md) — verdict « merge »

1. Verdict cache keyed without the connection: rejected. A verdict is a pure function of (identity, proven key,
   entry): two connections proving the same key give the same words, hence the same verdict; each attempt's gate
   still reads the key of its own connection (`p2p.CallLobby`, G13 `TestLobbyCallProvenKey`), and G5 proves a retry
   re-runs the comparison on the key it is given.
2. Step 8 not applied to Redeem: rejected. §8.9.3 step 8 is « Ask seulement » by design: on Redeem the connection
   already proved the ML-DSA key the ticket pins (`host_key_sha256`, §8.3), so the list comes from that host.
3. NFD combining marks separate words: rejected as a defect; it is the frozen §8.9.6 rule (a separator is any
   character that is neither a letter nor a digit), identical in Go, TS and both independent runners. The entry's
   reading is shown before sending and any wrong word stops with nothing sent (fail closed).
4. Argon2id computed three times: wrong, `ParseEntry` computes no Argon2id; one Argon2id per distinct (identity,
   key, entry), measured in SIMPLIFY.md's efficiency review.
5-10. Rejected: the cache is package-private by design and pinned (5); test-only reference runner kept simple and
   independent (6); the module's Go version is far above 1.23 (7); the TS ASCII check is correct and covered by the
   Kelvin and Turkish-i tests (8); e2e runs once by the frozen gate's rule and passed exactly 6 (9); G6's killers are
   the ones the gate's want-map lists (10).
