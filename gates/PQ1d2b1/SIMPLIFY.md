# PQ1d2b1 — /simplify notes

Scope: the whole diff of the block against `main` (aef8e98): `protocol/invite` (ticket v2 in `ticket.go`, request v2
and the bind rule in `lobby2.go`, the streamed Welcome and its delays in `welcome2.go`, IV-8 version 2 in `budget.go`,
their tests and `pq1d2b1.mutants.toml` I1-I10), the five `lobby2.json` decoders in `protocol/conformance/lobby2.go`,
`enforce: step-3` in `protocol/cmd/vectors/lobby2.go` and the regenerated `protocol/vectors/lobby2.json` (only the
`enforce` field added), and the deadcode baseline. Checklists: `go-style-guide`, `vuln-guard`, `secret-guard`,
`simplify`, `helper-ergonomics`.

## Applied

- Reuse instead of copies: version 2 of the ticket shares version 1's encoder, address fitting, text unwrapping and
  decoder (`Ticket.text`, `Ticket.encode`, `unwrapText`, `decodeTicket` take the version, the pin being the only
  difference); version 2 of the request shares version 1's field reader (`readRequest`), so `DecodeRequest` and
  `DecodeRequestV2` differ only by the sigalg and key that follow. No private copy of §4.11.3: the Welcome is stored
  through `trust.NewV3` and `List.Apply`, the own-key check is `List.BoundKey`, the bind rule's member key too.
- The conformance decoders are the only glue between `lobby2.json` and the package: `TestLobbyV2Vectors` runs the
  cases through `conformance.Reference`, so there is one Go reading of each vector, not two.
- One rule, one function: the cut of §8.9.5 is `WelcomeDeadline` only; the conformance timing decoder derives
  `cut` from it (`now ≥ deadline`) instead of a second formula.
- The read-error classification lives in one place (`readFull`): an end of stream fails the step being read
  (`*WelcomeError`), any other error is the transport's, returned wrapped; the trailing-byte check of step 6 reads one
  byte and tells `io.EOF` from the rest.
- `Budget`'s zero value is a full bucket (it counts what is missing), so a host that restarts starts full with no
  constructor; the count is exact in nanobytes (r × Δt in ns), the spec's « par exemple en millièmes d'octet » taken
  at the clock's own resolution; the refill is capped at the fill time (128 s) before multiplying, so no overflow.
- Lint (Go 1.27 `embedlit`, `unlambda`) applied in the tests.
- `scripts/deadcode-baseline.txt`: the new public API is reached from `protocol/conformance` only until PQ1d2b2 wires
  the lobby (→ PQ1d2b), the same treatment as `trust.NewV3` and `sig.VerifyComposite` before their wiring.

## Discarded

- A `WelcomeCut(total, elapsed, idle)` export next to `WelcomeDeadline`: a second spelling of the same rule; the app
  needs the deadline (to set on the stream), the vectors the cut, which follows from it.
- Encoding each op once and keeping the encodings for `Send`: it would materialize up to 16 MiB per Welcome on the
  host, against §8.9.5 (« rien n'est matérialisé d'avance »); `NewWelcomeV2` encodes once to measure, `Send` once to
  write.
- A `Joiner.Project` zero value meaning « Ask »: a forgotten field would then accept any project; a nil pointer is
  explicit.
- A defensive « op stored » check after `List.Apply` in `store`: duplicates and missing parents are refused before
  `Apply`, so `Apply` cannot buffer the op; the check would be unreachable.

## Cross-family code review (DeepSeek, Gemini 3.1 Pro: ACCEPT WITH CHANGES)

Each change has a test that failed before it.

- Both: `WelcomeDeadline` computed `1000 × total` in `int`, which overflows on 32-bit targets at the bound (16 MiB ×
  1000 > 2^31): the deadline went 2 min 47 s into the past. Now in int64. Red before, under `GOARCH=386`:
  `TestWelcomeV2Deadline` (16 MiB cases) and `TestLobbyV2Vectors/wt-*`; green after on amd64 and 386 (the whole
  package runs under `GOARCH=386`).
- DeepSeek: `ReadWelcomeV2` paced after storing an object, so the joiner's verification time was added to the next
  object's D_obj, against §8.9.5 (« lu en entier en au plus D_obj après le précédent »). `pace` now comes right after
  the object's bytes are read, before decoding and storing. Red before: `TestWelcomeV2RoundTrip` counts the paces of
  streams that fail at steps 3, 4 and 5 (the failing object is paced too).
- DeepSeek: a copied `Grant` refunded its reservation twice. Root fix rather than a `noCopy` marker (which only `go
  vet` sees, and not every copy): the reservation lives behind a pointer that copies share, so the first `End` on any
  copy zeroes it. Red before: `TestWelcomeV2Budget/a_copy_of_a_grant_refunds_nothing_more` (two half-bucket Welcomes,
  one ended twice through a copy, must not free room for the second).

## mutation protocol/invite

gremlins (`--workers 4 --timeout-coefficient 10 ./invite`): Killed 256, Lived 9, efficacy 96.6 % (was 91.4 % with 16
survivors before the block). Nine of those were killed by new boundary tests: `TestParseCodeLength`
(64 characters), `TestDecodePakeBodyLength` (256), `TestDecodeVersionDepth` (objects and arrays at depth 16 and 17),
`TestSealTicketTextBounds` (10 and 1024 bytes, a leading NUL), and `TestTicketV2RoundTrip` (« inkwell1: » alone is an
old ticket); the two new ones of the Welcome reader's length bounds (`size < 1`, `size > MaxWelcomeV2ObjectBytes`) by
the « len one » and « len at its bound » cases of `TestWelcomeV2BoundsBeforeRead`. Gremlins marks the conditions of `case` lines « not covered »: the four header bounds of
`ReadWelcomeV2` were mutated by hand (`n < 1`, `n > maxWelcomeOps`, `total < n`, `total > MaxWelcomeV2Bytes`, each
to its boundary twin) and each is killed by `TestWelcomeV2BoundsBeforeRead`.

The 9 survivors are equivalent (same verdict and same error class on every input):

- `budget.go:69:29` `d > 0` → `d >= 0`: at `d == 0` the refill is 0 and `last` is set to the value it has.
- `lobby2.go:42:12` and `lobby.go:74:12` `len(b) > MaxRequest` → `>=`: the longest valid request is 2258 bytes
  (version 2) or 305 (version 1), so a request of exactly 4096 bytes is malformed either way (`ErrMalformed`).
- `lobby.go:258:7` `v > MaxReply` → `>=` in `reader.u32`: a length of exactly `MaxReply` cannot be read from a reply
  of at most `MaxReply` bytes whose header was consumed, so it is a truncation instead of a length error, both
  `ErrMalformed`.
- `lobby.go:259:12` `r.err == nil` → `!=` in `reader.u32`: an oversized length then yields 0 without an error, and
  the empty op fails `trust.Decode` (`ErrMalformed`); with an earlier error, the first error is replaced by another
  `ErrMalformed`.
- `wormhole.go:139:59` `i+1` → `i-1`: the word number in an error message, not its class.
- `wormhole.go:378:43` `Cmp(fieldP) >= 0` → `> 0`: an X25519 key equal to p is u = 0, whose shared secret is all
  zeros, refused next as « low order » (`ErrMalformed`).
- `wormhole.go:509:7` `n < 0` → `<= 0`: a plaintext starting with 0x00 is then read whole, and its text (starting
  with 0x00) is not an invitation (`ErrMalformed`) instead of a padding fault (`ErrMalformed`).
- `wormhole.go:512:7` `n < minTicketText` → `<=`: a 10-byte text is no ticket (every ticket text is longer), refused
  by `ParseText` (`ErrMalformed`) instead of by the padding check (`ErrMalformed`).
