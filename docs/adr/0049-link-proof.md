---
status: proposed
date: 2026-12-06
decision-makers: [Mathieu]
---

# Hybrid link proof: a composite signature over the RFC 9266 channel binding

## Context and problem

Every link is encrypted under the hybrid key exchange X25519MLKEM768 (PQ1a, PQ1b), but it is still authenticated by
Ed25519 alone: the libp2p TLS certificate carries the peer's Ed25519 identity (spec §1.4.3, §17). A future quantum
adversary that forges Ed25519 can therefore end two TLS connections, present each side's identity to the other, and
relay. ADR 0048 binds an ML-DSA-65 key to each device in the member list, and PQ1d2 pins the lobby host's ML-DSA key in
the invitation ticket; neither helps unless each end proves, on the very connection, that it holds that key. A
signature of the host over a nonce and both identities is relayed unchanged; only a binding to the TLS channel stops a
relay (found while drafting PQ1d2b, 2026-12-06).

## Decision drivers

- One mechanism for every link (members, lobby host, strangers), so that the lobby has no variant of its own.
- Standard parts where they exist; nothing that Go's `crypto/tls` or go-libp2p cannot give us.
- A proof that a relay, a replay, a reflection or another key cannot pass (spec §8.8.5), proven by a model with mutants.
- No fallback: a link that does not prove itself is closed (a security rule is not negotiated, spec §5.4).

## Considered options

1. **TLS Exported Authenticators** ([RFC 9261]): post-handshake authenticators (Certificate, CertificateVerify,
   Finished) whose handshake context and Finished key come from the exporter (labels `EXPORTER-client authenticator
   handshake context`, `EXPORTER-server authenticator finished key`, …). It is the standard for "authenticate again,
   bound to this connection". But its CertificateVerify needs a TLS `SignatureScheme` for the composite ML-DSA-65 +
   Ed25519 signature, which only an IETF draft defines; Go's `crypto/tls` has no such scheme and no RFC 9261
   implementation, and go-libp2p's TLS certificate format would have to carry the ML-DSA key. We would write and
   maintain an authenticator encoder, a transcript hash and a certificate profile, for no property the next option lacks.
2. **A composite signature over the RFC 9266 `tls-exporter` channel binding** (chosen): each end signs, with the
   composite of RFC 10073 already in `protocol/sig` (ADR 0048), its TLS role, the channel binding of [RFC 9266]
   (exporter label `EXPORTER-Channel-Binding`, empty context, 32 bytes, unique per TLS 1.3 connection, RFC 8446 §7.5)
   and both TLS identities, in a new signature domain `link-proof`; the verifier recomputes the binding on its side.
   This is the use RFC 9266 defines the binding for (application-layer authentication bound to the channel), built only
   from standardised parts. Go gives `tls.ConnectionState.ExportKeyingMaterial` on both paths we already reach: QUIC
   (`gate.go`) and TCP and relayed circuits (`pqlink.go`).
   The same label serves QUIC: QUIC uses TLS 1.3's exporter interface ([RFC 9001] §4) and RFC 9266 §2 defines one
   label, `EXPORTER-Channel-Binding`, for TLS 1.3 whatever carries it; no QUIC-specific label exists in RFC 9266
   nor in the IANA TLS Exporter Labels registry (review DeepSeek, 2026-12-06, rejected).
3. **A host signature over a nonce and both identities, without the channel** (rejected): a relaying adversary
   forwards it unchanged and substitutes the joiner's key (spec §4.11.6, residual 1).
4. **Wait for libp2p** (specs #710, #711 on post-quantum identities): no date, and it would change every PeerID.

## Decision

Option 2, as `/inkwell/linkproof/1.0.0` (spec §8.8): the TLS client opens the stream once the link is secured; each end
writes its proof (5328 bytes: version, sigalg 2, role, its ML-DSA-65 key, the composite signature of
`role || cb || id_client || id_server` under `key || own identity`), reads and verifies the peer's within 10 s, before
any other `/inkwell/*` stream. The verifier compares the proven key with the key it expects: the bound key in each
hybrid list it shares with the peer (PQ1d2c), the ticket's pin for a lobby host (PQ1d2b), none for a stranger (whose
proven key is then the one an admission must carry). Any failure closes the connection, with no fallback.

Order (decided 2026-12-06, `docs/autonomous-decisions.md`): PQ1f comes before the inkwell half of PQ1d2b, so that the
lobby relies on the link proof plus the ticket's pin, with no lobby-specific mechanism.

### Consequences

- Good: one proof for every link; a relay, a replay, a reflection or another key is refused (model `LinkProof.als`,
  four mutants caught); the ticket pin of PQ1d2b and the bound keys of PQ1d2c get a place to be checked.
- Good: built from RFC 9266, RFC 8446 §7.5 and RFC 10073 only; no change to the TLS layer nor to PeerIDs.
- Bad: one more round of 5328 bytes each way per connection, and about 160 µs of verification at each end; no
  `/inkwell/*` stream before it (10 s at most).
- Bad: until PQ1d2c, member lists are classical and no key is expected for a member: the proof establishes possession,
  not membership (spec §8.8.5, residual 1).

### Confirmation

Gate `gates/PQ1f.toml`: vectors `linkproof.json` (17 cases, independent runner), the model and its mutants, named tests
of the codec and of the exchange on QUIC, TCP and a relayed circuit, fuzzing, mutation, and the netsim scenarios.

## More information

- RFC 9261, TLS Exported Authenticators (2022); RFC 9266, Channel Bindings for TLS 1.3 (2022), §2 (`tls-exporter`);
  RFC 8446 §7.5 (exporters); RFC 10073 (composite ML-DSA); ADR 0048 (hybrid signatures, bound keys).
- Re-examine when Go's `crypto/tls` gains a composite ML-DSA `SignatureScheme` and an RFC 9261 implementation, or when
  libp2p settles post-quantum peer identities (specs #710, #711).

[RFC 9261]: https://www.rfc-editor.org/rfc/rfc9261
[RFC 9266]: https://www.rfc-editor.org/rfc/rfc9266
[RFC 9001]: https://www.rfc-editor.org/rfc/rfc9001
