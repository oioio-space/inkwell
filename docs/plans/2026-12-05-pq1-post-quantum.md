# PQ1: hybrid post-quantum key exchange and signatures (2026-12-05)

Draft for the integrator. Block line: `PROGRESS.md` « PQ1 » (W94). Base: `main` at `c266207`. The user's decision
(`docs/design/decisions-utilisatrice.md`, 2026-12-05 00:25): every key exchange and every signature hybrid, the
classical algorithm and its NIST standard together. Tier: **complete** (peer bytes, trust), per slice below.

**Place on the map** (`docs/architecture/coherence.md` §7 has no row for these yet; PQ1c adds four, one owner each):
« Clés d'appareil » → `internal/identity` (sole holder of private keys, Ed25519 and the ML-DSA-65 seed);
« Signature » → `protocol/sig` (one signed-message builder, one verdict per algorithm; this closes COH1c I-9, the
prefix built twice in `identity/device.go:177` and `protocol/trust/op.go:382`); « Sécurité des liens » →
`internal/transport/p2p` (one predicate `requireHybridKEX`, used by the node and by `cmd/inkwell-relay`, which today
duplicates the security options at `internal/transport/p2p/relay.go:141-146`); « Échange de clés de l'invitation » →
`internal/invite` (wire format in `protocol/invite`). Invariants kept: libp2p only in `internal/transport/p2p`,
wormhole-william only in `internal/invite`, Go never imports Automerge.

## 1. Sources and measures

- NIST IR 8547 final (2026-10-27): quantum-vulnerable public-key algorithms deprecated after 2030, disallowed after
  2035 (<https://nvlpubs.nist.gov/nistpubs/ir/2026/NIST.IR.8547.pdf>). FIPS 203 (ML-KEM), FIPS 204 (ML-DSA).
- ANSSI strongly recommends hybrid for key establishment and signatures (its 2023 position paper,
  <https://messervices.cyber.gouv.fr/guides/en-follow-position-paper-post-quantum-cryptography>; summary
  <https://postquantum.com/security-pqc/anssi-france-hybrid-pqc-position/>); BSI TR-02102-1 asks for hybrid and
  category 3 or 5 parameters (<https://postquantum.com/security-pqc/bsi-tr-02102-cryptographic-guideline-update/>).
  Hence ML-KEM-768 and ML-DSA-65 (category 3), not the 44 set.
- RFC 10024 (Aug 2026), PQ/T hybrids for TLS 1.3: X25519MLKEM768 = 0x11EC, client share 1216 B, server 1120 B
  (<https://www.rfc-editor.org/rfc/rfc10024.html>).
- RFC 10073 (Nov 2026), composite ML-DSA: `COMPSIG-MLDSA65-Ed25519-SHA512`, M' = Prefix ‖ Label ‖ len(ctx) ‖ ctx ‖
  SHA-512(M), signature = ML-DSA-65 (3309 B) ‖ Ed25519 (64 B), non-separability (§9.2-9.4), test vectors (App. E)
  (<https://www.rfc-editor.org/rfc/rfc10073.html>).
- X-Wing (ML-KEM-768 + X25519), draft-connolly-cfrg-xwing-kem-11, ISE stream
  (<https://datatracker.ietf.org/doc/draft-connolly-cfrg-xwing-kem/>); Go 1.27 ships it as `hpke.MLKEM768X25519()`.
- PQ PAKE: only individual drafts (draft-vos-cfrg-pqpake, CPaceOQUAKE, <https://datatracker.ietf.org/doc/draft-vos-cfrg-pqpake/>);
  no implementation to adopt.
- libp2p: no PQ peer identity yet (specs issues #710 ML-DSA keys and #711 PKIX keys, open since April 2026,
  <https://github.com/libp2p/specs/issues/711>); Noise PQ only as a research PR (py-libp2p #1310, X-Wing HFS); go-libp2p
  has nothing. Noise HFS is an unmerged extension (<https://github.com/rweather/noise_spec/blob/kyber/extensions/ext_kyber.md>).
- Pinned stack, read: Go 1.27.4 `crypto/tls` defaults offer X25519MLKEM768 first, but `GODEBUG=tlsmlkem=0` in the
  environment silently removes it unless `CurvePreferences` is explicit (`crypto/tls/common.go:1287`); our libp2p
  fork's TLS identity sets no `CurvePreferences` (`p2p/security/tls/crypto.go:90`); `network.Conn.As(**quic.Conn)`
  exposes the negotiated `CurveID` without a fork patch; `libp2ptls.conn` embeds `*tls.Conn`. Relayed circuits are
  secured end to end by our configured stream security, today Noise X25519 only: a relay operator can harvest them.
- Measured here (Go 1.27.4, this machine, `-count 3`, scratch benchmark, indicative): Ed25519 sign 15 µs, verify 33 µs; ML-DSA-65
  sign 430-470 µs, verify 127 µs, key from seed 200 µs (196 KB alloc); ML-KEM-768 encaps+decaps 70 µs; X-Wing HPKE
  seal+open 170 µs; TLS 1.3 handshake in memory 430 µs (X25519) vs 600 µs (X25519MLKEM768), +43 KB allocated.

## 2. Slices, in merge order (each mergeable alone; key exchanges first: « harvest now, decrypt later »)

**PQ1a — QUIC links require X25519MLKEM768** (standard: one predicate on a handshake result, no new state, no peer
bytes parsed; cross-family review of the spec text; S, ≈ 150 lines). `requireHybridKEX(tls.ConnectionState) error`
in `internal/transport/p2p/pqlink.go`; `gate.InterceptUpgraded` calls it through `c.As(&qc)` for QUIC links and
refuses otherwise (fail closed, reason logged); the relay uses the same option builder. Spec: §1.4.3, §2 (L1), new
normative line « a link MUST negotiate X25519MLKEM768 (RFC 10024) and MUST be closed otherwise », `CHANGES.md`.
Tests (red first: T2): T1 `TestQUICLinkNegotiatesX25519MLKEM768` (two real nodes, loopback, reads `CurveID`); T2
`TestClassicalOnlyPeerIsRefused` (helper subprocess node under `GODEBUG=tlsmlkem=0`, the real dial path; no session,
reason seen); T3 `TestRelayLinkRequiresHybrid`. Gate: these under `heavy.sh` with `-race -count=20`, `go vet`,
spec lint; `BenchmarkLinkHandshake` reported, not judged (rule 8).

**PQ1b — TCP and relay circuits: libp2p TLS 1.3 instead of Noise** (standard+, S-M). Dropping TCP is not enough:
circuits need a stream security too, and TCP is the path when UDP is blocked. `libp2p.Security(libp2ptls.ID, …)`
wrapped by `pqSecurity`, whose `SecureInbound/Outbound` apply the same predicate before returning the conn; Noise
removed (no fallback: an unauthenticated multistream choice would let an active attacker strip TLS). Tests: T4
`TestTCPLinkIsTLSHybrid`, T5 `TestCircuitLinkIsTLSHybrid` (in-process relay), T6 `TestNoiseOnlyPeerIsRefused`, T7 the
DCUtR TCP upgrade (simultaneous open under TLS) through the existing `directup` tests. Gate: T4-T7, the
`internal/transport/p2p` package with `-race`, and `e2e:netsim:impaired` (pitfall PC1b: arrival and sync paths).

**PQ1e — Invitation v2: PAKE then hybrid KEM** (complete: peer bytes and the invitation state machine; M). Today the
wormhole carries the ticket (host PeerID, addresses, project, person, single-use secret) under SPAKE2 + secretbox; a
later discrete-log break plus an offline search of the short code reveals it. wormhole-william has no API for more than
one message, so we run the magic-wormhole client protocol ourselves on its public `rendezvous` package and its SPAKE2
dependency, with a new AppID: phase `pake` (as today) → K; joiner → host: X-Wing public key (1216 B) in a secretbox
under K (authenticated by the PAKE, so the mailbox server cannot swap it); host → joiner: `secretbox_K(HPKE-X-Wing(ticket,
info = "inkwell/invite/v2" ‖ transcript))`. Breaking either SPAKE2 or ML-KEM alone leaves the ticket sealed (nested
encryption under independent keys). Pasted-text invitations are unchanged (the person's own channel). Spec section,
`invite.json` v2 vectors, fuzzed decoders for each phase, `Invitation.tla` extended (new phases, abort at each,
replayed phase, mutants), security-auditor review. Tests: T8 `TestInviteV2SealsTicketUnderBothKeys` (decrypting with
only K, or only the X-Wing key, fails), T9 `TestInviteV2RejectsSwappedKey`, T10 `TestInviteV1CodeSaysUpdate`. Gate:
models, vectors, fuzz 10 min per decoder, `internal/invite` tests, netsim impaired.

**PQ1c — ADR 0048 and spec: hybrid signatures and crypto agility** (complete, step 1: spec, Alloy model with mutants,
vectors before code; M). Content: §3 a `sigalg` registry (1 = Ed25519 §3.3, 2 = RFC 10073 composite with ctx =
`inkwell/<domain>/v2`); every signed object gets a new version whose signed bytes carry `sigalg u8` and a length set by
it (op v3, attestation v2; policy-op, final-ack, listing-op, change are only proposed: born hybrid); a member key stays
its Ed25519 key (PeerID, seniority, lists unchanged) and gains a **bound** ML-DSA-65 key with a proof of possession
(Add v3 for newcomers, a self-authored `Bind` op for existing members, one per key); fold rules: once K is bound, a
sigalg-1 object by K counts only if it is an ancestor of K's binding (list ops) and never otherwise; two concurrent
bindings of K freeze K (read-only until removed); decision `crypto/min = 2` makes unbound keys read-only; v1 objects
stay readable forever (§1.4.4). Limits (`protocol/testdata/limits.json`, §16): op v3 ≤ 16 KiB (2049 B of parents +
3373 B signature + 1952 B key); the Welcome (256 KiB) can no longer hold 1024 hybrid ops (≈ 3.5 KiB each), so it carries
the frontier and the list follows by the trust sync (80 KiB messages). Fingerprint v2 (four words) over SHA-256(Ed ‖
ML-DSA key). Change signatures: one composite per author batch, not per change. Model `docs/protocol/alloy/KeyBinding.als`
(mutants: no ancestor rule, classical accepted after binding, first binding wins); `Invitation.tla` for the Welcome.
Settled at step 1, round 3 (2026-12-06, ADR 0048): the user decided « no mixing » after two rejected mixed designs:
every list is hybrid from a v3 genesis, classical ops and lists are refused (projects re-created); a device's ML-DSA key
is carried by the op that admits it (genesis, Add); no Bind, checkpoint or freeze; the Welcome carries the full list
streamed (≤ 16 MiB, lobby 2.0.0) and `Invitation.tla` is extended in PQ1d2; attestation v2 vectors come with PQ1d2.
PQ1d2 also (round-3 review): pins SHA-256 of the host's ML-DSA public key in the v2 ticket, so that the joiner
authenticates the lobby host post-quantum before sending its key; recalibrates IV-8 (§8.2.4) for Welcomes of up to
16 MiB; carries the joiner's ML-DSA key in its lobby request.

**PQ1d1 — `protocol/sig` and `internal/identity`** (complete, M): composite sign/verify against RFC 10073 App. E and
our vectors; `Signer.Sign(domain, msg) (sigalg, sig)`; the ML-DSA seed stored as PKCS#8 (RFC 9881, Go `crypto/x509`)
beside the Ed25519 key, created by the same race-safe `install`; TS reference verify with `@noble/post-quantum`
(self-audited only: conformance runner, never an app verdict; ADR 0008 entry). Mutation ≥ 95 % on `protocol/sig`.

**PQ1d2 — trust list v3** (complete, L), split on 2026-12-06 into three slices, in this order, each with its own gate,
because one gate cannot hold the protocol rules, the invitation and the app switch in 45 min (round 3 of PQ1c replaced
the `Bind` op and the read-only state of round 1: every list is hybrid from its genesis).

**PQ1d2a — `protocol/trust`: op v3, attestation v2, R-0/K-1/K-2** (complete, M; gate `gates/PQ1d2a.toml`). The pure
module only, additive (no file of `internal/`, `cmd/` or `frontend/src` changes, the app keeps v1 lists until PQ1d2c,
so `main` stays shippable): the op v3 codec (fuzzed), genesis v3, the storage rules of §4.11.3 (R-0, K-1 over standing
admissions, K-2, a standing Remove clears the binding), the signature checked under `liée(liste courante, auteur)`
before an op waits for its parents (§4.11.5), attestation v2 (§4.12, fuzzed); the 36 cases of `hybrid.json` and the 17
of `attest_v2.json` (written at step 1 with an independent runner, `TestAttestationV2Vectors`) enforced. Proves the
rules by named tests, two rapid properties mirroring `KeyBinding.als` (`TestListV3KeyBindingProperties`) and the
equality of the v3 and v1 folds (`TestListV3FoldMatchesV1`), 16 mutants, gremlins on the block's files. Obligation
(done step 5, whole package): the 21 survivors that gremlins leaves today in `protocol/trust` (2026-12-06, 285 mutants,
92.4 %) are killed by a test or justified as equivalent, one by one, in `gates/PQ1d2a/SIMPLIFY.md` (« mutation
protocol/trust »): `attest.go:109:11` NEGATION; `fold.go` 90:58, 375:52, 391:11, 489:28, 506:20 BOUNDARY, 506:13
ARITHMETIC; `list.go` 175:5 INCREMENT, 391:58, 458:16, 500:39, 518:16 BOUNDARY, 399:109, 463:47, 516:12 NEGATION,
465:12 and 469:13 ARITHMETIC and INVERT; `op.go` 320:11, 364:11 NEGATION. No TS reference for op v3: the webview does
not decode member-list ops, Go does (ADR 0011), so the Go reference and the independent runner are the two
implementations.

**PQ1d2b — the invitation carries the key** (complete, M). The joiner's ML-DSA key in its lobby request; SHA-256 of the
host's ML-DSA key pinned in the ticket v2, so that the joiner authenticates the host post-quantum before sending its key
(§4.11.2); the Welcome under `/inkwell/lobby/2.0.0`, op by op (each ≤ 16 KiB, verified on reading, in causal order,
≤ 16 MiB of ops), stopped by any malformed or refused op, and the joiner checking that its admission carries its own
key; IV-8 recalibrated for Welcomes of that size (§8.2.4); `Invitation.tla` extended to the stream before the first
emission (§4.11.7), with mutants; lobby vectors, fuzzed decoders, the netsim invitation scenario (impaired). Proves that
a joiner never stores a list whose admission of it carries another key, and that the stream ends in bounded time.

Split on 2026-12-06 in two slices, each with its own gate. **PQ1d2b1** (pure; gate `gates/PQ1d2b1.toml`): spec §8.3
(ticket v2, `"inkwell2:"`, `host_key_sha256`) and §8.9 (`/inkwell/lobby/2.0.0`, ten points), `Invitation.tla` extended
(`IV1PQRedeem`, `IV1PQAsk`, `IV1PQByz`; mutants MP1-MP3, MW1-MW3, six witnesses), `lobby2.json` (61 cases, independent
runner `TestLobby2Vectors`), limits of the new §16.1 row, then the `protocol/invite` codecs and pure decisions that pass
them. **PQ1d2b2** (inkwell): the lobby on 2.0.0 in `internal/invite` and `internal/transport/p2p`, the ticket's pin
given to `ExpectKey` on every connection to the host, the Add carrying the key proven on the link, the fingerprint v2 of
the Ask flow in `internal/identity` and its UI, IV-8's bucket enforced, and the netsim invitation scenario (impaired).

PQ1d2b2 split on 2026-12-06 in two slices, each with its own gate, because one gate cannot hold them in 45 min (sum of
caps 58 min) and because the host's Add must be a version 3 op, which nothing in the app can sign yet: `protocol/trust`
verifies v3 ops (PQ1d2a) but issues only classical ones (`List.build` signs Ed25519, the v3 ops of its tests are crafted
by hand). **PQ1d2b2a** (complete, S; gate `gates/PQ1d2b2a.toml`; pure and identity): `protocol/trust` issues on a
hybrid list (`GenesisV3`, `IssueWith`/`IssueBatch` sign version 3 ops with a composite signer, an Add carrying the
template's key; a classical signer refused on a hybrid list and a classical list never issuing v3, R-0), judged by the
same list's reader that `hybrid.json` proves against an independent runner; `internal/identity`: the device's ML-DSA-65
public key, the device as that composite signer, `FingerprintV2`; `protocol/invite`: the Wormhole Sealed message
carries a ticket v2 with its pin (§8.4.2). **PQ1d2b2b** (complete, M; gate `gates/PQ1d2b2b.toml`): the inkwell
wiring, dormant (decision of 2026-12-06): the list's kind follows its genesis when loaded (`buildList`), a node serves
the one lobby version of its list (§8.9.7, « Transition »), the host's 2.0.0 handler (the proven key from the
transport, `BindIn`, the Welcome streamed under `WelcomeDeadline` and the member's `Budget`), the joiner (version chosen
by the ticket, the pin given to `ExpectKey` on every connection to the host, `ReadWelcomeV2` under the same deadlines,
a `WelcomeError` final, a transport failure retried by IV-5), `ExpectKey` also answering the bound key of a peer of the
open hybrid list (§8.8.3, both when both apply), `FingerprintV2` in the Ask flow, the netsim invitation scenarios.

How the gates exercise a path that production does not take yet: `trust.GenesisV3` is called from tests only (a
boundary criterion checks it); the app's tests write a v3 genesis signed by the runtime's own device into its store,
then go through the app's real code: `Start` loads a hybrid list, `Session.Invite` issues an `"inkwell2:"` text (and a
code), a second runtime's `Session.Join` connects over real libp2p nodes with the link proof under the pin, the host
signs the v3 Add through `Wiring.IssueIf`, the Welcome streams, the joiner holds the project and restarts on a hybrid
list whose binding of it is its own key. Netsim runs the real binary, whose projects are classical until PQ1d2c: in
PQ1d2b2b it proves that the shared code on every invitation and connection (lobby dispatch, version choice,
`ExpectKey`) did not break the live path; the 2.0.0 path's netsim run needs hybrid lists end to end (sync, attestation
v2, reload) and is PQ1d2c's (→ PQ1d2c).

Research for PQ1d2b2 (2026-12-06):
- *Version choice without a ticket.* libp2p negotiates a stream's protocol with multistream-select, the dialer
  proposing its protocols in order of preference and the listener answering `na` to those it does not serve
  (<https://github.com/multiformats/multistream-select>; go-libp2p's `BasicHost.NewStream(ctx, p, pids...)` negotiates
  with go-multistream's `SelectOneOf`, which « will perform handshakes with the protocols on the given slice until it
  finds one which is supported », read in the pinned module sources). Taken for Hello and Ask
  during the transition, 2.0.0 first; rejected for a ticket, whose version names the lobby (§8.3: no fallback from a
  pinned lobby to an unpinned one). Its downgrade residual is bounded in §8.9.7 and removed by PQ1d2c (→ PQ1d2c).
- *Fingerprint v2 words.* The spec fixes the digest (`SHA-256("inkwell/fingerprint/v2" || id || key)`) and leaves the
  wording to the app. Taken: the v1 wording unchanged (Argon2id t=1, m=64 MiB over the input, 44 bits, four BIP39
  words), the input being the 32-byte digest and the salt `inkwell-fp-v2`: every candidate key in a search for a
  look-alike still costs one Argon2id (RFC 9106 §4, memory-hard), as in v1; the digest alone would cost a SHA-256.
  Rejected: more words (the UI compares four, ux-principles A-16), a new wordlist.

Research for PQ1d2b (2026-12-06):
- *Streamed, verified state transfer.* TUF bounds every download by a length known in advance and names the « endless
  data » attack (<https://raw.githubusercontent.com/theupdateframework/specification/master/tuf-spec.md>,
  <https://theupdateframework.io/security/>); Bitcoin Core verifies headers as they arrive, keeps bounded per-peer
  state and stores nothing of a chain before it is proven sufficient (anti-DoS headers sync, PR 25717,
  <https://mirror.b10c.me/bitcoin-bitcoin/25717/>, <https://bitcoincore.org/en/2024/09/18/disclose-headers-oom/>);
  Ethereum snap/1 caps each response by a byte soft limit and checks every range against a known root, a peer
  sending bad data being disconnected or deprioritised (<https://raw.githubusercontent.com/ethereum/devp2p/master/caps/snap.md>).
  Taken: the total announced in the header (TUF's known length, refused before reading), each object verified on
  arrival and the stream stopped at the first refused one (Bitcoin), nothing kept before the end. Beyond them: none of
  these checks the receiver's own place in what it receives; §8.9.3 step 7 does (its Add carries its key), which is
  what the pin and the link proof exist for. Delays: the project's own WB-1/WB-2 shape (idle bound plus a total
  proportional to the size at the link floor), rather than TUF's minimum average rate, which a server can meet while
  dripping.
- *Per-peer byte budgets.* A single token bucket, full at the start, refilled at a committed rate ([RFC 2697],
  <https://www.rfc-editor.org/rfc/rfc2697.html>); Bitcoin Core's `-maxuploadtarget` keeps a byte budget for serving
  history and stops serving it when spent (<https://mirror.b10c.me/bitcoin-bitcoin/6622/>). IV-8 version 1 counted
  Welcomes, blind to their size (16 MiB would give 8 MiB/s). Taken: a bucket per member device of one whole Welcome,
  refilled at version 1's sustained 128 KiB/s; the total is reserved at the decision and the unwritten bytes come back
  (the project's « jeton rendu »), so an honest retry cut midway costs only what it received. Rejected: a per-day
  budget (Bitcoin's; a member's need is one Welcome after a loss, not a daily volume); charging only at the end (a
  member could open four Welcomes at once on its four lobby streams before any is charged).
- *Pinning the host.* Syncthing authenticates a device by the SHA-256 of its certificate, recomputed after the TLS
  handshake, and drops the connection on a mismatch (<https://docs.syncthing.net/dev/device-ids>). The ticket v2 pins
  the SHA-256 of the host's ML-DSA-65 key instead (libp2p has no post-quantum identity: specs #710/#711), checked by the
  link proof of §8.8 on every connection to the host.
- *Measured* (2026-12-06, `BenchmarkIntegrateFullListV3`, `-count 3`, machine loaded by a CI run): a joiner verifies the
  costliest sealed list (1024 ops) in 257-336 ms; the host only reads and writes stored bytes, so IV-8 bounds upload
  bandwidth, not CPU.
- *The model changed the rules.* The first draft answered a key mismatch with `Invalid`; `IV1PQAsk` (two streams) found
  a ghost member: a link proven under the relay's key before the joiner's admission carried its retry. §8.9.2 now resets
  the stream and requires a member's link to be proven under its bound key.

**PQ1d2c — the app switches to v3** (complete, M). Genesis v3 at creation, every Add carrying the joiner's key from the
request, every op and attestation signed with `Device.SignComposite`; a v1/v2 list or attestation v1 on disk or from a
peer refused and said (« liste classique : ce projet vient d'une version d'inkwell d'avant le post-quantique, il faut le
recréer »); the v1 path deleted from `protocol/trust` and its vectors retired; the verify-once cache keyed by op hash so
that reopening a project does not re-verify 1024 ops (≈ 165 ms otherwise; OP1's open budget); `ux-walkthrough` for the
refusal message; netsim. A TS reference for op v3 only if the webview turns out to need to decode member-list ops
(decision of 2026-12-06, `docs/autonomous-decisions.md`). Proves that no classical op is ever written or accepted again.
Gap found while writing PQ1d2b2's gates (2026-12-06): spec §8.9.6 has the joining device show its own four words
(fingerprint v2 of its identity and ML-DSA key) for the person to compare with the host's, and the app has no such
display yet (the host shows the request's words only); PQ1d2c adds it to the join screen, in the same `ux-walkthrough`
(→ PQ1d2c).

**PQ1f — hybrid link proof** (complete, M; ADR 0049, spec §8.8; comes before PQ1d2b's inkwell half, order decided
2026-12-06). libp2p authenticates links with Ed25519 only, so a quantum adversary forging it can relay between two
peers; the ticket pin of PQ1d2b alone does not stop it. Each end of every link between two nodes proves, on
`/inkwell/linkproof/1.0.0` before any other `/inkwell/*` stream, that it holds its ML-DSA-65 key and is the TLS end of
this connection: a composite signature (RFC 10073) of its TLS role, the RFC 9266 `tls-exporter` binding and both TLS
identities. Chosen over RFC 9261 Exported Authenticators (no composite TLS `SignatureScheme` nor RFC 9261 in Go's
`crypto/tls`) and over a bare signature of a nonce (relayed unchanged). The verifier compares the proven key with the
bound key (PQ1d2c) or the ticket pin (PQ1d2b); failure closes the link, no fallback. Proven by `alloy/LinkProof.als`
(mutants: relay, replay, reflection, another key), `linkproof.json` (17 cases, independent runner), the codec and the
exchange on QUIC, TCP and a relayed circuit, fuzzing, mutation and netsim. Revisit when libp2p specs #710/#711 land. Split
PQ1f1 (pure codec, `gates/PQ1f1.toml`) then PQ1f2 (transport, netsim). Cross-family review of the spec and of PQ1f1's
gate (2026-12-06): Gemini 3.1 Pro ACCEPT; DeepSeek ACCEPT WITH CHANGES. Rejected: DeepSeek's « major », an
`EXPORTER-QUIC-Channel-Binding` label for QUIC: no such label exists in RFC 9266 nor in the IANA TLS Exporter Labels
registry, and QUIC exports through TLS 1.3's interface (RFC 9001 §4); ADR 0049 says so. Applied: the streams held
before the peer's proof are bounded by the existing per-peer, per-direction stream limit, and hold no more than the
transport's initial windows, unread (spec §8.8.2); an `na` to `/inkwell/linkproof/1.0.0` closes the connection at once
instead of waiting for `D_proof` (§8.8.4). PQ1f1 then superseded by PQ1f1b (a mutant table
naming the wrong vector; no proof removed). Review of PQ1f2's gate (2026-12-06): Gemini 3.1 Pro and DeepSeek, ACCEPT
WITH CHANGES. Applied: mutants P9 (no expected key passed to the verifier) and P10 (the peer's role passed as the
verifier's own); an active relay with two TLS legs closes both connections; trailing bytes after the proof close the
connection; a proof stream opened by the TLS server is refused (spec §8.8.4). Rejected: DeepSeek's « count a timed-out
mutant as killed » — a timeout is no catch (project rule): a hanging mutant counts as surviving, which only errs
toward more work.

## 3. Decisions (recommendation first)

| # | Question | Recommended | Rejected, why |
|---|---|---|---|
| D1 | TCP and circuits | libp2p TLS 1.3 (hybrid by Go, standard, tested upstream) | drop TCP (circuits remain); Noise HFS / PQNoise (no Go code, not standard) |
| D2 | Enforce the group | post-handshake predicate, no fork | `CurvePreferences` in the fork (one more patch; later via UP1) |
| D3 | Invitation | own wormhole layer + nested X-Wing | payload minimisation only (not hybrid: the user's decision); wait for PQ-PAKE (drafts) |
| D4 | Signature | RFC 10073 composite, domain as ctx | ad hoc concatenation; ML-DSA alone (not hybrid); ML-DSA-87 (+1.3 KB); FN-DSA (FIPS 206 not final) |
| D5 | Identity | Ed25519 key as name + bound ML-DSA key | re-key every device (loses PeerID and seniority); wait for libp2p PQ IDs |
| D6 | Binding author | self-authored `Bind`, one per key | admin-wrapped (migration stalls without an admin online) |
| D7 | Welcome size | frontier, then trust sync | raise `MaxLobbyReply` to ≈ 4 MiB (memory per stranger) |
| D8 | Invitation codes on the public server (PQ1e; decided 2026-12-05, integrator) | **three words** (number + three PGP words): a guessed admission ≈ 1 in 16 777 216 per spent code; Redeem admits a writer with no approval, so the guess rate is a security bound, and one more word is a small cost to dictate | two words (magic-wormhole's default, 1 in 65 536 per code); a rendezvous server of our own (an operated service) |

## 4. Risks

Sizes: an op grows ≈ 17×, a list of 1024 ops to ≈ 3.5 MiB, attestations +3.3 KB each (measure their rate before PQ1d2).
CPU: hybrid sign ≈ 450 µs, verify ≈ 160 µs; fold of 1024 ops ≈ 165 ms; handshake +170 µs (all benchmarked in the
slices, benchstat for `internal/transport/frame` and `internal/app` if touched). Mailbox servers may cap message size
(2.4 KB hex for the X-Wing key: test against the public server in PQ1e's smoke). Key reuse (Ed25519 in v1, composite
and the libp2p certificate) is safe only through distinct prefixes (RFC 10073 §9.3): a vector proves a composite's
Ed25519 half never verifies as a v1 signature. A key not bound before a quantum computer exists is lost (its binding
can be forged): the reason for « as soon as possible ». Breaking: after PQ1b and PQ1e every device and every deployed
`inkwell-relay` must run the new version together (no published release, so no 12-month window, as in the 1 → 2 change).

2026-12-07 — PQ1d2b2b: the owner approved fixing the frozen gate's mutant copy, which dropped `internal/sidecar/bin` (b4985cc; root-only ignores, nothing relaxed); the same defect in eight other frozen gates is block MUT2.
