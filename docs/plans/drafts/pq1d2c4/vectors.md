# PQ1d2c4a — fingerprint vectors (written 2026-12-07; English words, W105)

## Where

- File: `protocol/vectors/fingerprint.json` (written, uncommitted), the §21 format (`{spec, spec_version, generator,
  vectors: [{id, status, enforce, description, decoder, context?, input_hex?, verdict, expect}]}`), every case
  `status: proposed`, `enforce: step-3` (= `conformance.CurrentStep`), no `scope`. Referenced from §8.9.6 and §8.9.8.
- Generator (independent of the Go code): `protocol/cmd/fingerprint-vectors/main.mjs`, `node:crypto` only (OpenSSL
  3.5: SHA-256, Argon2id, Ed25519 from a seed, ML-DSA-65 from a seed via the PKCS#8 seed-only form), written from the
  §8.9.6 text. It refuses a word list whose SHA-256 is not the BIP-39 English one. Command (Node ≥ 24.7):

      node protocol/cmd/fingerprint-vectors/main.mjs internal/identity/wordlist/en.txt > protocol/vectors/fingerprint.json

  Deterministic (two runs, `cmp` equal; the gate's `vectors-go` re-runs it and compares). Registered beside
  `cmd/repo-vectors` in the spec's « Générateurs » bullet and in `notGenerated` of `protocol/cmd/vectors/main_test.go`
  (`TestGenerateMatchesCommittedCorpus` would otherwise fail: « committed but not generated »).
- Runners (written in 4a):
  1. TypeScript, independent: `frontend/packages/protocol/fingerprint.test.ts` (`@vitest-environment node`),
     `@noble/hashes` 2.4.0 `sha2.js` + `argon2.js` (already pinned by `frontend/packages/protocol`), its own bit
     extraction, the English list's SHA-256 checked against the BIP-39 hash written in the test.
  2. Go reference: `protocol/conformance` decoders `fingerprint_v2`, `fingerprint_indices`, `fingerprint_wordlist`
     over `protocol/fingerprint` (runs in `TestCorpus`, required at step 3).
  3. App path: `internal/identity` `TestFingerprintV2Vectors`, every `fingerprint_v2` case through
     `identity.FingerprintV2` twice (cold, then cached).
- Three Argon2id implementations agree on every case: OpenSSL (generator), `@noble/hashes` and Go `x/crypto` (checked
  for this draft on fp-golden against today's `TestFingerprintV2Golden`).

## Decoders and fields

`fingerprint_v2` — the whole derivation. `input_hex`: `id [32] || key [1952]`. `expect`: `digest_hex`, `tag_hex`
(8 bytes), `indices` [4], `words_en` [4]. `verdict: accept`.

`fingerprint_indices` — bit extraction alone (pins the 44-bit window, word order, mask). `input_hex`: the 8-byte tag;
`expect.indices` [4].

`fingerprint_wordlist` — the list. `context.lang`: `en`; `expect`: `sha256_hex`, `count` 2048, `samples` {0, 1, 1024,
2047 → word}.

## Cases (11; values from the generated file)

| id | input | indices | words_en | kills |
|---|---|---|---|---|
| fp-golden | id = Ed25519 public key of seed 00…1f, key = 1952 × `5a` | 642 1072 1288 435 (tag `5050c2841b3cd472`) | expect maid patient cushion | any derivation change |
| fp-key-last-byte | same id, key's last byte `5b` | 1903 1021 813 1563 | unknown leisure grant sell | M1 key omitted or truncated |
| fp-id-other | id of seed 09×32, key = 1952 × `5a` | 984 1510 1615 2012 | kitchen rubber size wine | identity omitted |
| fp-real-keys | id of seed 09×32, ML-DSA-65 key of seed 07×32 (SHA-256 `d3a1e51e…b5f9aa`, same key as `@noble/post-quantum` `ml_dsa65.keygen`) | 476 72 1821 1003 | describe animal together latin | a real key, end to end |
| ix-zero | `0000000000000000` | 0 0 0 0 | — | — |
| ix-ones | `ffffffffffffffff` | 2047 ×4 | — | mask width |
| ix-msb | `8000000000000000` | 1024 0 0 0 | — | word order, endianness |
| ix-second | `0010000000000000` | 0 1024 0 0 | — | per-word shift |
| ix-lsb44 | `0000000000100000` | 0 0 0 1 | — | M6 window off by one |
| ix-below | `00000000000fffff` | 0 0 0 0 | — | low 20 bits ignored |
| wl-en | lang en | sha256 `2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda`; 0 abandon, 1 ability, 1024 length, 2047 zoo | — | list swapped or edited |

The French list is not in the vectors: it is no longer used for the comparison (W105); 4a removes
`internal/identity/wordlist/fr.txt` and the `lang` parameter.

## Effect on existing runners before 4a's code (measured)

- `protocol/conformance` `TestCorpus` fails on the 11 cases: « decoder not implemented: fingerprint_v2 » (required at
  step 3). Committing `fingerprint.json` before the Go reference therefore turns `go test ./...` in `protocol` red: the
  vectors go in with the code, or on the block's branch only (integrator's call).
- `frontend/packages/protocol` `conformance.test.ts` stays green (its default step is 1, so step-3 cases are only
  reported).
- `protocol/cmd/vectors` `TestGenerateMatchesCommittedCorpus` stays green (`notGenerated` updated).

Cost: four Argon2id calls per full runner (≈ 0.2 s Go, ≈ 0.9 s noble). Fuzzing: none (no decoder of peer bytes; the
inputs have fixed sizes checked by §8.9.1's fuzzed decoder). The webview never computes the words.
