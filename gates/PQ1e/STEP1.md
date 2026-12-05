# PQ1e step 1: every criterion once on the tree before the code (2026-12-05)

Tree: worktree `inkwell-PQ1e` at `main` 79fdae7 plus the step-1 files (spec §8.4 v2, §16.1 row and its constants in
`protocol/limits.go`, §20.9, §21, CHANGES.md, ADR 0032 amendment, plan D8, the 70 `invite_v2_*` vectors and their
generator, the reference cross-checks `TestXWingMatchesDraft11`, `TestKeyScheduleMatchesRFC9180PSK`,
`TestInviteV2CryptoVectors`, and the pinned reference data `protocol/testdata/xwing-draft11.json` and
`protocol/testdata/hpke-rfc9180-psk.json`). Run after the push of `main` ended, machine otherwise idle.

## Second run, after the security review (verdict: crypto core sound, not ready to freeze)

| Criterion | Verdict | Time | Why (red for the right reason, or green as expected) |
|---|---|---|---|
| lint | green | 8 s | step-1 Go files lint clean (after two `unparam` fixes: the key schedule's fixed KDF and AEAD) |
| pregate | green | 3 s | — |
| docs | red | 0 s | `internal/invite/wormhole.go` still names the v1 AppID; the named tests are absent |
| boundary | red | 0 s | `internal/invite` lacks gospake2, `github.com/coder/websocket`, `SetReadLimit(` and the wss:// default; `protocol/invite/wormhole.go` absent |
| vectors | red | 0 s | the 70 cases are not yet enforced (`enforce` absent: no reference decoder exists) |
| named | red | 8 s | « no tests to run » in the three packages |
| fuzz | red | 1 s | « no fuzz tests to fuzz » (`FuzzDecodePakeBody`, the first run) |
| go-mutants | red | 0 s | `internal/invite/pq1e.mutants.toml` absent |
| protocol | green | 9 s | the reworked §16.1 row (frame, frame-count, byte and `T_pair` bounds) is bound to its constants |
| packages | green | 48 s | the existing `internal/invite` and `internal/app` invitation tests, unchanged |
| netsim | green | 13 s (build cached) | scenario 1 PASS |

Reference checks (in `protocol/cmd/vectors`, green): the hand-written X-Wing gives draft-11 Appendix C's public keys,
ciphertexts and shared secrets (3 vectors) and decapsulates them; the RFC 9180 key schedule gives the CFRG mode_psk
vector's key, base nonce and first ciphertext; the same encapsulation sealed in mode_base opens with Go 1.27.4's
`crypto/hpke` (which has no PSK mode); the public server `wss://relay.magic-wormhole.io/v1` answered a WebSocket
upgrade (101, `Magic Wormhole Mailbox 0.8.0`) over TLS 1.3 with X25519MLKEM768 (2026-12-05).

## Cross-family review (accept with changes), 2026-12-05

Rerun: lint, protocol and formal (37 s, the modeler's criterion) green; docs, boundary, vectors (80 cases, not yet
enforced), named (`third_party/gospake2` absent: its test does not exist yet), fuzz, go-mutants red for the absent
code. pregate red because `scripts/tla-check.sh` (the modeler's change) needs a `gates/guard-overrides.json` entry
(base guard « gate dependency changed »): the integrator's to add. SPAKE2 measured: the latest gospake2 fails the
« key » vector of `protocol/testdata/spake2-python.json`; with the one-line fix of wormhole-william `f4634821` both
vectors pass.

## Decision D8 (three-word codes), 2026-12-05

docs and named rerun: still red only for the absent code (the spec's §8.4 now passes every listed check, three-word
form and 16 777 216 included; `TestOfferCodeHasThreeWords` is absent); protocol green (10 s). No vector encodes a
code (T binds the nameplate only); no French UI string describes the code's words (`frontend/src/i18n/fr.json` speaks
of « l'invitation » only).

## First run (before the review)

lint and pregate were red on step-1 formatting (gofumpt, `unparam` on the vector generator's helper), protocol was
red on the new §16.1 row (constants not yet bound), and fuzz was **green with nothing fuzzed** (`go test -fuzz`
exits 0 when no target matches): the criterion now requires « fuzz: elapsed » in each run and refuses « no fuzz
tests to fuzz ».
