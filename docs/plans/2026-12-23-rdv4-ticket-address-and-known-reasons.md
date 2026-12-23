# RDV4 — the ticket address is bounded in connect errors; known error-frame reasons become constants (2026-12-23)

Block RDV4 (security, small; born 2026-12-23 of the blind specification reviews of RDV2, « Out of scope » of
`docs/plans/2026-12-22-rdv2-handshake-error-text.md`; `PROGRESS.md`, line « RDV4 »). Gate: `gates/RDV4.toml`.
Executable specification: `internal/transport/p2p/rdv4_test.go` (RDV4-1, RDV4-2),
`internal/transport/p2p/rdv4_unit_test.go` (RDV4-3, RDV4-6 to RDV4-8), `internal/invite/rdv4_test.go`
(RDV4-4, RDV4-5); draft mutant catalogue `docs/plans/drafts/rdv4/go-mutants.toml`. Revised 2026-12-23 after the
blind specification review's REJECT (5 must-fix: a parsable hostile address, the cause classes, the peer id, the
spec's chain rule, the non-string reason).

## Need

Two error texts outside the rendezvous (§8.4) still carry values the host or the server chose, and both reach the
logs through Wails (rule L-9 of `docs/plans/2026-11-29-i18n1b-language.md`; CWE-117):

1. **The ticket address.** `internal/transport/p2p/node.go` (`Connect`) quotes a ticket address the host wrote:
   directly (`"p2p: connect: address %q: %w"`), and through the wrapped causes — `peer.AddrInfoFromString`'s parse
   error repeats its raw input, and go-libp2p's `swarm.DialError` prints each dialed multiaddr
   (`"\n  * [%s] %s"`, `dial_error.go`, v0.51.0). `internal/app/invites.go` (`join`) wraps that error
   (`ErrNoAnswer`) and the runtime logs its text. A hostile ticket can therefore put line breaks or terminal escapes
   into the log — the forged-entry shape of CWE-117 — through the one input the joiner types blind.
2. **The error frame's known reasons.** Since RDV2 the error frame ends the exchange with one constant
   (`invite: rendezvous server: read: error frame`) and no byte of the server is copied. But the magic-wormhole
   rendezvous protocol names reasons with one meaning worth telling apart: « crowded » — a third side claimed the
   same nameplate — says the code was probably typo-squatted or reused, not that the server broke. The log cannot
   distinguish it today.

## Place on the map

`docs/architecture/coherence.md` §7, row « Échange de clés de l'invitation », and §5 row RDV4. The address bound
lives where the untrusted string is formatted into an error, `internal/transport/p2p` (the module already owns
`parseAddr`); `internal/app` keeps wrapping, unchanged. The reason mapping lives in `internal/invite/mailbox.go`
beside the error-frame constant RDV2 wrote (ADR 0032). The rule itself is §8.4.4's: the client's error text never
copies a server- or host-chosen byte; a closed exact-match list is not a copy. Spec §8.4.4 gains one sentence
(CHANGES.md entry, bloc RDV4).

## Design (decided at the RDV2 specification reviews, 2026-12-22; revised after the RDV4 review, 2026-12-23)

1. **`boundAddr(a string) string`** (`internal/transport/p2p`): returns `strconv.Quote(a)` when `a` is printable
   ASCII (0x21..0x7E — no blank, no control, no high byte) and 1 to 255 bytes; otherwise a placeholder that
   names only the length, `fmt.Sprintf("(a value of %d bytes)", len(a))` — a number the client computes, as
   §8.4.4 allows. A **parsed** multiaddr is *not* printable by construction: the `dns*`, `sni` and `ip6zone`
   values are free bytes except `/` (go-multiaddr v0.16.1 `transcoders.go`: `dnsVal`, `ip6zoneVal`, read in tree),
   so `ma.Multiaddr.String()` can carry a line break — every address goes through `boundAddr`, parsed or not.
   Applied:
   - at the parse failure: `fmt.Errorf("p2p: connect: address %s: %w", boundAddr(a), errBadAddr)` where
     `errBadAddr` is a constant (`errors.New("not a multiaddr that names the peer")`); the library's parse error
     text (which repeats the raw input) is dropped from the chain, like RDV2's `rendezvousFault` drops causes;
     `parseAddr`'s `names peer %s, not %s` case bounds the **named** peer through `boundAddr` (the ticket's
     choice: an identity-multihash id makes its base58 form any length — review round 2) while the expected id
     stays raw (it is the caller's canonical id). `parseAddr`'s other caller, `internal/transport/p2p/dial.go`
     (the address book), discards the error without formatting it.
   - at the « is not a peer id » refusal: `boundAddr(string(to))` — `peer.Decode` accepts non-canonical encodings
     (the CID forms), so the raw string is the ticket's choice of bytes and length.
   - at the dial failure: the wrap prints the **decoded** id (`parseID` requires `id.String() == to`, the
     canonical base58 round-trip — the premise the review asked to prove; printing `id` keeps the text canonical
     even if that check ever moves) and wraps the cause in a `boundDial` whose `Error()` is a closed summary of
     the `DialError`'s typed parts — each dialed address through `boundAddr`, each cause reduced to
     `dialClass` (closed list: « context canceled », « context deadline exceeded », « timeout » from
     `net.Error.Timeout()`, « no transport » from `swarm.ErrNoTransport`, otherwise « failed »), the skipped
     count as « and N more » — never the cause's text — and whose `Unwrap()` returns the original error so the
     typed chain (`errors.Is`, `errors.As`) is intact. A non-`DialError` cause keeps only its class the same way.
     The chain rule (spec §8.4.4): the typed cause **stays reachable to the program**, whose own texts (the
     library's `Error()`) hold raw bytes; only the top text is ever logged or shown, and extracting the chain's
     text is the recorded residual below. The expected id printed as is (`connect to %s`, `not %s`) is bounded
     before `peer.Decode` runs: `transport.ValidPeerID` admits 1 to 64 printable bytes (held by `TestValidPeerID`,
     `internal/transport/transport_test.go`), and `parseID` requires the canonical round-trip. [done]
2. **Known reasons** (`internal/invite/mailbox.go`): the `frame` struct reads `Error json.RawMessage` (RDV2
   removed the string field with `CodeError`; `RawMessage` keeps a non-string member from failing the whole frame
   decode, on the error frame and on every other frame type, where it is ignored); the `error` branch decodes the
   member as a string and maps it by **exact equality** against a closed table —
   `{"crowded"}` → `fmt.Errorf("%w: read: error frame: a third side was reported on the nameplate",
   ErrRendezvous)`, worded as a report because the server is not trusted (§8.4.6) and the reason drives no
   security decision — and any other value (unknown string, non-string, missing member) keeps RDV2's constant
   (`%w: read: error frame`). The member's value never enters any text.

## Executable specification (frozen tests, guard `rdv4spec`)

- **RDV4-1** (`internal/transport/p2p`): `Connect` with hostile address strings fails with exact, pinned texts.
  Three fail the parse (a marker with `\n`, an ANSI escape, a 300-byte string): the whole chain carries no hostile
  byte and the placeholder names the length; a printable malformed address is quoted. Two parse (an `sni` value
  with a line break and the marker; one over 255 bytes) and reach the dial: the top text is exactly
  `p2p: connect to <id>: (a value of N bytes) no transport` (one fresh target peer per case — the peerstore keeps
  the addresses of an earlier `Connect`); only the top text is checked on the dial path (the typed chain keeps the
  library's error for the program).
- **RDV4-2**: `Connect` with a clean unreachable address fails with the exact text
  `p2p: connect to <id>: "<address>" timeout` (so neither « failed to dial » nor a cause's text can slip in);
  `errors.As` still finds `*swarm.DialError` through the bound; a context already over gives exactly
  `p2p: connect to <id>: context canceled` with `errors.Is(err, context.Canceled)` intact.
- **RDV4-3** (unit, guard `rdv4unit`): `boundAddr` admits every printable 0x21..0x7E (quoted, escapes pinned) and
  refuses a blank, a control byte, DEL, a high byte, the empty string, 256 bytes (placeholder with the length).
- **RDV4-4** (`internal/invite`): a server that ends with `{"type":"error","error":"crowded"}` — or its
  `\u`-escaped JSON form — ends the exchange with `errors.Is(err, ErrRendezvous)` and the exact text
  `… read: error frame: a third side was reported on the nameplate`; no chain text contains « crowd » or the
  test's marker.
- **RDV4-5**: any other reason (the marker, « crowded2 », « crowd », «  crowded », « Crowded », « crowded\n »,
  `null`, a number, an object, a missing member) keeps RDV2's constant text; a non-`error` frame carrying a
  numeric `error` member is still tolerated before the error frame.
- **RDV4-6** (unit): `boundDial` on a synthetic `swarm.DialError` — a hostile and a clean address, their classes,
  `Skipped` as « and N more », the no-per-address fallback, the non-`DialError` fallback — with the typed chain
  intact.
- **RDV4-7** (unit): `dialClass`'s closed list, one row per class, a foreign error (whose text carries a marker)
  giving « failed ».
- **RDV4-8** (unit): `Connect` refuses a non-canonical peer id — hostile bytes get the placeholder, a real id's
  CID form (accepted by `peer.Decode`, refused by `parseID`'s round-trip) is quoted — with exact texts.

Tests wait on signals and the test's own context only (TB1; memory of RDV2r): no duration literal, no timer.

## Out of scope and residuals

- The causes inside `DialError` beyond their class (a TLS alert's text, say): the class reduction drops them whole. [done]
- **Residual (recorded):** the typed chain below `boundDial` holds the library's own texts (raw addresses and
  causes); any future code that extracts the `DialError` and formats its text reopens the leak. The rule lives in
  spec §8.4.4 (« son texte NE DOIT être ni écrit ni montré »), the guard every future review reads. [done]
- libp2p's own logger (`swarm_dial.go` logs unresolved addresses at Warn) is not wired into inkwell's slog
  (no `go-log` dependency in `go.mod`); its stderr output is not a log file inkwell keeps. [done]
- RDV3 (showing the short code in the UI) and any UI text: rule L-9 already stops free text at the bridge. [RDV3]
- Other rendezvous reasons (« pruney », « bad request »…): the closed table starts at « crowded », the one the RDV2
  reviews named; adding one later is a one-line change under the same tests. [obsolete: no need identified; a
  later known reason is a one-line table entry under the same frozen tests]

## Sources

- go-libp2p (project fork of v0.51.x) `p2p/net/swarm/dial_error.go` (`DialError.Error` prints `[%s] %s` per
  address, `Skipped` as a count; `swarm_dial.go`: `ErrNoTransport` is a plain `errors.New`, so the class test uses
  `errors.Is` on it, not `errors.ErrUnsupported`; read in tree), `core/peer` (`Decode` accepts the CID encodings;
  `ToCid` builds one; read in tree).
- go-multiaddr v0.16.1 `transcoders.go`: `dnsVal` and `ip6zoneVal` refuse only `/`, so `dns*`, `sni` and
  `ip6zone` values are free bytes — a parsed multiaddr's `String()` is **not** printable by construction (read in
  tree; this corrects the first draft's claim, review must-fix 1).
- magic-wormhole mailbox server protocol: the `error` frame's `error` member; the server records « crowded » when
  more than two sides access a mailbox, and a claim on a full nameplate returns it to the client
  (https://magic-wormhole.readthedocs.io/en/latest/server-protocol.html, read 2026-12-23;
  https://github.com/magic-wormhole/magic-wormhole-mailbox-server). Why it applies here: inkwell's joiner speaks
  exactly this protocol (ADR 0032), and « crowded » is the one reason whose meaning changes what the person should
  do (new code), which the log must tell apart without copying the byte. Alternative set aside: subscribing to the
  server's `nameplates` listing to detect the third side earlier — a larger surface for the same signal.
- CWE-117 (log forging), as §8.4.4 already cites.
