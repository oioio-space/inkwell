# RDV2 — the text of a rendezvous error carries no byte of the server (2026-12-22)

Block RDV2 → RDV2 (security, small; residual of RDV1, `docs/plans/2026-12-21-rdv1-rendezvous-redirects.md`,
« Residuals »; `PROGRESS.md`, line « RDV2 »). Gate: `gates/RDV2r.toml`; executable specification:
`internal/invite/rdv2_test.go` (RDV2-1 to RDV2-3, RDV2-7), `internal/invite/rdv2_fault_test.go` (RDV2-6),
`internal/app/rdv2_test.go` (RDV2-4, RDV2-5), `protocol/invite/rdv2_test.go` (`CheckNameplate`, the repeated member),
the draft vectors `docs/plans/drafts/rdv2/vectors.md` (decoder `invite_v2_nameplate`) and the draft mutant catalogue
`docs/plans/drafts/rdv2/go-mutants.toml`; measurements before the freeze: `gates/RDV2r/FREEZE.md`. Revised on
2026-12-22 after two blind reviews of the specification (one Codex, one Opus; both « revise »), then after an Opus re-check (« revise »): « Revision » and « Revision 2 » at the end.

**Order (2026-12-22):** RDV2 is frozen and gated after block MB1 lands on `main`. MB1 (specified separately, its own
worktree) owns the intermittent `TestHostV2MemberBudget` (`internal/invite/lobby2_test.go`), which RDV2's `tests`
criterion runs and which RDV2 does not touch; until MB1 lands, a red `tests` would not be RDV2's.

## Place on the map

`docs/architecture/coherence.md` §7, row « Échange de clés de l'invitation »: `internal/invite` owns the I/O with the
mailbox server, `protocol/invite` the wire format and its pure rules (spec §8.4). RDV2 changes neither owner. The
bound on error texts lives where the untrusted bytes enter, `internal/invite/mailbox.go` (ADR 0032: the Wormhole
rendezvous stays in `internal/invite`). The rule on the nameplate is a public, pure rule of the code's form (spec
§8.4.1), so it lives beside `NewCode` and `ParseCode` in `protocol/invite`, as `CheckNameplate`, with conformance
vectors another client runs (ADR 0034: inkwell imports the protocol module, never a private copy of its rules);
`internal/invite` calls it. The application (`internal/app/invites.go`) only stops forwarding free text to the webview,
as rule L-9 of `docs/plans/2026-11-29-i18n1b-language.md` already asks (« a Go error the webview shows is an
`i18n.Error` … any other error is `internal` (its text logged, never sent) »). Nothing planned contradicts it: no block
shows the short code yet (RDV3 will, with its own coded message).

## Need

The person never reads these texts: the inviting side's interface shows and copies the invitation text only
(`frontend/src/workspace/workspace.svelte.ts:1721-1729`), and a join's error reaches the webview as a code
(`i18n.MarshalError`). What reads them is whoever reads the logs (the person sending a log to get help, a developer,
the operator of a self-hosted server), and the webview's memory, where `Invitation.CodeError` arrives as Go text. The
need is twofold: a hostile rendezvous server, which the spec already treats as untrusted (§8.4.6), cannot write into
either; and the log still says enough to act on (no server at that address, a name that does not resolve, a
certificate refused, a status, a close code), since dropping the library's text drops that diagnosis with it.

## Threat model

Peer = adversary (`project-threat-model`: Byzantine peers), and the rendezvous server is untrusted (spec §8.4.6: an
active attacker « le serveur compris » gets one SPAKE2 guess per code). Anyone who controls the configured server, or
an on-path attacker of a `ws://` loopback test server, chooses every byte of the handshake answer, its TLS certificate,
every close frame and every JSON frame. The harm here is not the key exchange (RDV2 touches no cryptography) but what
those bytes become:

1. **Log forging (CWE-117).** inkwell's own logger is `slog.NewTextHandler` (`cmd/inkwell/main.go:55`), which quotes a
   value holding a space, a control character or a non-printable rune (`log/slog/text_handler.go`, `needsQuoting`,
   Go 1.27.5 line 148), so a forged line cannot start there. But Wails' HTTP transport logs a failed binding call's
   error text as the **message** of its record (`pkg/application/transport_http.go:391`, `t.error(err.Error())`,
   Wails v3.1.0), and its development logger writes the message raw (`internal/tint/tint.go:84`,
   `buf.WriteString(r.Message)`; production builds discard it, `logger_prod.go`). A join by code through a hostile
   server makes that message carry the server's bytes; the mailbox server's `error` frame is free text, newlines
   included (measured: `invite: rendezvous server: rdv2-server-marker-9b4d\nlevel=ERROR msg=forged`).
2. **Misleading content in the logs.** Even quoted, the server writes prose into inkwell's record (« invitation sent »,
   a URL to visit, up to `MaxRendezvousFrame` = 8 KiB per error frame, or up to 99 certificate names joined by
   `, `), which a person reading a log for support takes as inkwell's own words.
3. **Free text across the bridge.** `Invitation.CodeError = err.Error()` (`internal/app/invites.go:294`) sends that
   text to the webview, the one channel rule L-9 keeps to codes.
4. **A code the server wrote.** `allocate` takes the server's `nameplate` as it is (`mailbox.go:250`) and `Offer`
   makes the code of it (`wormhole.go:137`): a hostile server makes the host hand out, and send to the webview in
   `Invitation.Code`, a « code » of its choosing (measured: `rdv2-server-marker-9b4d-frequency-bookshelf-bottomless`,
   `-clergyman-chisel-disbelief` for an empty nameplate, 31 digits giving a code a joiner refuses). Spec §8.4.1
   promises the code's form (`^[0-9]+(-[a-z]+){3}$`, at most 64 characters) and makes the joiner refuse any other;
   the host never checked it.

Out of scope, on purpose: the configured URL itself (`checkURL` quotes `url.Parse`'s error, `mailbox.go:83`) is the
person's own input, not the server's (`feedback-trust-boundary-local-files`); the base32 error of a pasted
invitation text (`protocol/invite/ticket.go:157`: Go's « illegal base32 data at input byte N », a number of the
person's own paste; the same error is reached from the peer's Sealed through `OpenSealed`, harmless there too, since
the client formats a bounded integer and copies no input byte, which §8.4.4's sentence allows, like
`ticket.go:176` « version %d » and `:214` « %d addresses »).

In scope since the re-check (« Revision 2 »): a numeric phase beyond §8.4.2 that `exchange.accept` quotes in its
`ErrMalformed` (`wormhole.go:332`, `"%w: phase %s"`). The peer chose the number, or the server forged it before the
key; only ASCII digits, but up to a frame's size (measured: 4000 digits in one error), and §8.4.4's row names the
condition (« phase numérique au-delà de celles du §8.4.2 »), never the value. §8.4.4's rule (an ErrMalformed of the exchange cites no
byte of the server or the peer) covers it: RDV2 drops the number.

## Root cause

No rule bounds what a library error, or a field, from the untrusted server or peer may become in inkwell's text.
`mailbox.go` turns each library error into text with `%v` at its three I/O steps and the error frame with `%s`:

| Step | `main` (`508f2a32`) | Server bytes it carries (measured on `main`, `gates/RDV2r/FREEZE.md`) |
| --- | --- | --- |
| handshake | `mailbox.go:126` `fmt.Errorf("%w: %v", ErrRendezvous, err)` | coder/websocket v1.8.16 `dial.go:266` Connection `%q`, `:270` Upgrade `%q`, `:274` Sec-WebSocket-Accept `%q`, `:315` Sec-WebSocket-Protocol `%q`; net/http (Go 1.27.5) `client.go:665` « failed to parse Location header %q »; `crypto/x509` (Go 1.27.5) `verify.go:112-142`, `HostnameError.Error` joins the certificate's DNS names raw (« certificate is valid for <names>, not <host> »), and `:159-171` `UnknownAuthorityError` quotes a candidate authority's Common Name |
| read | `mailbox.go:160` same | coder/websocket `close.go:72` « status = %v and reason = %q » |
| error frame | `mailbox.go:175` `fmt.Errorf("%w: %s", ErrRendezvous, f.Error)` | the whole `error` member, raw |
| write | `mailbox.go:220` same | a write after the server's close quotes its reason |

and `allocate` (`mailbox.go:242-251`) claims and returns any nameplate. The application then forwards the text
(`invites.go:294`) and a join's error carries it into Wails' log (above).

Reproduction (`go test -tags rdv2rspec -run '^TestRDV2_' ./internal/invite/ ./internal/app/` on `main`, nothing else
changed): every behavioural named test fails, each on the marker its hostile server sent or on a text that is not the
specified class, e.g. `invite: rendezvous server: failed to WebSocket dial: WebSocket protocol violation: invalid
Sec-WebSocket-Accept "rdv2-server-marker-9b4d", key "…"`, `… received close frame: status = StatusCode(4000) and reason
= "rdv2-server-marker-9b4d"`, `… tls: failed to verify certificate: x509: certificate is valid for
rdv2-server-marker-9b4d.example, not localhost`, the invitation's JSON
`{"…","codeError":"invite: wormhole: … \"rdv2-app-marker-41c7\" …"}`, and `Offer made the code
"rdv2-server-marker-9b4d-frequency-bookshelf-bottomless"` (full list: `FREEZE.md`).

Variant search (the root cause is « text or a code built from bytes of the untrusted rendezvous or peer »): every
`Errorf` of `internal/invite` and `protocol/invite` with `%q`, `%s` or `%v` (`grep`, 2026-12-22): `flow.go:972`,
`:998` name the libp2p peer ID the person chose to ask (inkwell's own value), `wormhole.go:326` names a phase of the
closed set, `:332` the numeric phase (in scope, above), `:383` gospake2's constant texts (`third_party/gospake2`, no
input quoted); `protocol/invite/ticket.go:157` (set aside above); and **`protocol/invite/wormhole.go:278`**, `JSON
member %q repeated`, which quotes a member name the peer chose (in V, §8.4.2) or the server forged (a PAKE body before
the key): the same cause, so RDV2 fixes it too, as `wrapJSON` (`wormhole.go:304`) already does for the decoder's own
text. The server's other fields (`mailbox`, `side`, `phase`, `body`) go back to the server or into the exchange's
checks, never into text.

## Design

One function at the trust boundary, `rendezvousFault`, is the only way a library error of the rendezvous becomes
text, through a closed list of classes read from the error's **type**, never its text; the error frame gets a
constant; the host checks the nameplate with the protocol's `CheckNameplate` before claiming it; a repeated JSON
member is refused without its name; the application drops `CodeError` and logs why an invitation has no code. Exact
code (the mutants' anchors).

In `protocol/invite/wormhole.go`, after `NewCode`:

```go
// maxNameplateLen is the longest nameplate whose every code fits MaxCodeLen: MaxCodeLen less the three hyphens and the
// longest word of each of the code's three columns, odd, even, odd (spec §8.4.1); 30 for the list the spec publishes.
var maxNameplateLen = func() int {
	n := MaxCodeLen - 3 // the three hyphens
	for i := range 3 {
		longest := 0
		for _, w := range pgpWords {
			longest = max(longest, len(w[wordColumn(i)]))
		}
		n -= longest
	}
	return n
}()

// CheckNameplate refuses, with ErrMalformed, a nameplate the rendezvous server allocated that is not 1 to
// maxNameplateLen ASCII digits: [NewCode] could make of it a code that [ParseCode], so every joiner, refuses (spec
// §8.4.1). Its error never quotes the nameplate, which is the server's.
func CheckNameplate(nameplate string) error {
	if nameplate == "" || len(nameplate) > maxNameplateLen || strings.Trim(nameplate, "0123456789") != "" {
		return fmt.Errorf("%w: nameplate is not 1 to %d ASCII digits", ErrMalformed, maxNameplateLen)
	}
	return nil
}
```

and in `jsonValue` (`wormhole.go:278`):
`return nil, fmt.Errorf("%w: JSON member repeated", ErrMalformed) // the name is the peer's: never quoted`.

In `exchange.accept` (`internal/invite/wormhole.go:332`):
`return fmt.Errorf("%w: numeric phase outside §8.4.2", ErrMalformed) // the number is the peer's: never quoted`.

In `internal/invite/mailbox.go` (imports `crypto/tls`, `syscall` and
`p "github.com/oioio-space/inkwell/protocol/invite"`):

```go
// rendezvousFault is the ErrRendezvous of a failure at step ("handshake", "read" or "write") that the server can cause
// or shape. Its text is inkwell's alone: the step and a class from a closed list (faultClass), never a byte the server
// sent (net/http quotes an unparsable Location, coder/websocket the handshake headers and a close frame's reason, Go's
// TLS client the certificate's names; spec §8.4.4, RDV2). The cause is dropped, but for a context's end, kept in the
// chain for errors.Is: its text is Go's own.
func rendezvousFault(step string, resp *http.Response, cause error) error {
	for _, end := range []error{context.Canceled, context.DeadlineExceeded} {
		if errors.Is(cause, end) {
			return fmt.Errorf("%w: %s: %w", ErrRendezvous, step, end)
		}
	}
	return fmt.Errorf("%w: %s: %s", ErrRendezvous, step, faultClass(resp, cause))
}

// faultClass names what failed, for the person or a log to act on, from the cause's type and never its text: a close
// by its code, the answer by its status, the network by Go's error types; anything else is "failed".
func faultClass(resp *http.Response, cause error) string {
	if ce, ok := errors.AsType[websocket.CloseError](cause); ok {
		return fmt.Sprintf("closed with status %d", int(ce.Code))
	}
	if _, ok := errors.AsType[*net.DNSError](cause); ok {
		return "name not resolved"
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](cause); ok {
		return "certificate refused"
	}
	if ne, ok := errors.AsType[net.Error](cause); ok && ne.Timeout() {
		return "timed out"
	}
	switch {
	case errors.Is(cause, websocket.ErrMessageTooBig):
		return "frame too large"
	case resp != nil && resp.StatusCode != http.StatusSwitchingProtocols:
		return fmt.Sprintf("expected 101, got %d", resp.StatusCode)
	case resp != nil: // a 101 whose headers do not complete the handshake
		return "refused"
	case errors.Is(cause, syscall.ECONNREFUSED):
		return "connection refused"
	}
	return "failed"
}
```

and:

- `dialMailbox`: `case err != nil: return nil, rendezvousFault("handshake", resp, err)` (the 3xx case of RDV1 stays
  first, unchanged: its text is already a number);
- `read`: `err = rendezvousFault("read", nil, err)`; the error frame:
  `err = fmt.Errorf("%w: read: error frame", ErrRendezvous) // its text is the server's: never quoted`; `frame` loses
  its `Error` field (nothing reads it any more);
- `send`: `return rendezvousFault("write", nil, err)` (the read loop's reason, when set, still wins, as today);
- `allocate`, between `await` and `claim`:

```go
	if err := p.CheckNameplate(f.Nameplate); err != nil { // the server's bytes: checked before claim, never quoted
		return "", "", fmt.Errorf("%w: allocate: %w", ErrRendezvous, err)
	}
	mailbox, err = m.claim(ctx, f.Nameplate)
```

In `internal/app/invites.go`: `Invitation.CodeError` is removed (its doc and `Code`'s pointer to it reworded); codes
turned off return the text alone; an `offer` error is logged at Info, then the text alone is returned:

```go
	if err != nil { // the invitation works without a code; err's text is inkwell's (internal/invite bounds the server's)
		inv.log.Info("invitation without a code", "err", err)
		return out, nil
	}
```

The code step also adds the vectors (`docs/plans/drafts/rdv2/vectors.md` § 0: generator, independent runner,
reference, `runnerDecoders`), copies the draft catalogue to `internal/invite/rdv2.mutants.toml`, and removes the tag
line of the four test files.

The texts, a closed set: `invite: rendezvous server: <handshake|read|write>: <class>`, the class one of `failed`,
`refused`, `expected 101, got N`, `closed with status N`, `frame too large`, `name not resolved`, `connection refused`,
`certificate refused`, `timed out`, `context canceled`, `context deadline exceeded` (N a number inkwell formats:
net/http admits three-digit statuses only; a close code is a `uint16`); plus the constants `read: error frame` and
`allocate: invite: malformed: nameplate is not 1 to 30 ASCII digits`. RDV2-1, RDV2-2 and RDV2-6 check every such text
against `^invite: rendezvous server: (handshake|read|write): [a-z0-9 ,]{1,40}$` or exactly: no quote, line break or
byte of the server fits.

Why this design:

- **Drop, do not escape.** Escaping (`%q`, `strconv.QuoteToASCII`, a length cap) still writes the server's words into
  inkwell's record, bounded or not, and still depends on every sink escaping alike (Wails' development logger does
  not). CWE-209's mitigation and GitLab's DAST guidance say the same of user-facing errors: map failures to fixed
  codes, keep detail where the attacker cannot write it.
- **Classes by type keep the diagnosis.** The review asked whether one class, `failed`, was enough: it is not, for the
  person who runs their own server or whose network blocks the default one. What they act on is which kind of
  failure it was, and Go says that in the error's type, not only in its text: `*net.DNSError` (the name does not
  resolve: a typo in the URL, no DNS), `syscall.ECONNREFUSED` under `*net.OpError` (nothing listens there: wrong
  port, server down), `*tls.CertificateVerificationError` (Go 1.20+: the TLS client refused the server's certificate:
  wrong host, self-signed, expired), a `net.Error` whose `Timeout()` is true and that is not the context's (a
  transport timeout), and, from coder/websocket, `CloseError` and `ErrMessageTooBig`. `errors.AsType` (Go 1.26) reads
  them without the text; each class is a constant or a number. The order puts the context's end first (net's dial
  timeout `Is` `context.DeadlineExceeded`, `net/net.go:634`), the close and the resolver next (a `DNSError` is a
  `net.Error` too, its own `Timeout()` included), then the transport timeout. Detail beyond the class (which name,
  which certificate) is the server's to choose and stays out; the person can reproduce it with any client. On Windows
  a refused connection is `WSAECONNREFUSED`, which `syscall.ECONNREFUSED` does not match (`syscall/zerrors_windows.go`
  invents its own value): the class falls to `failed`, safe and still inkwell's; inkwell's CI tests on Linux only.
- **Drop the cause from the chain too.** Wrapping makes the cause part of the API (Go blog, « Working with Errors in
  Go 1.13 »; Go wiki, Error Values FAQ), and any later `%v` of an unwrapped error would print it again. Only a
  context's end stays (its text is Go's constant, and callers test it with `errors.Is`, RDV2-1 and RDV2-6 for both
  `context.Canceled` and `context.DeadlineExceeded`); DEP5-1 already requires that `websocket.ErrBadStatus` not cross
  the API, which this generalises. The nameplate refusal keeps the protocol's `ErrMalformed` in the chain: its text is
  the protocol's constant. RDV2-1 walks the whole chain.
- **One place.** Every rendezvous I/O error goes through `rendezvousFault` (criterion `structure` counts its three
  calls and refuses any other `ErrRendezvous, err)` in `mailbox.go` and `wormhole.go`); a new step must use it.
- **Remove `CodeError` rather than code it.** Nothing reads it (`frontend/src`, `frontend/e2e`: no `codeError`; the
  bindings are generated, `.gitignore:36`), the invitation works without a code, and « a package is created at the
  step that needs it, never empty for later » applies to a field: RDV3, which will show the code, adds the coded
  reason it needs (`i18n` key), from a known class → RDV3. `Refused` shows the existing pattern for a result's
  coded reason. The log line is at Info, the level the person's own logs keep (`cmd/inkwell/main.go`), so the reason
  is there when they send a log.
- **The nameplate rule in the protocol module.** It is a rule of the code's public form (spec §8.4.1), pure, and
  another client needs it as much as inkwell: so `protocol/invite.CheckNameplate`, its bound derived from the word
  list that defines the words (no number written twice: a list with longer words lowers it everywhere at once), with
  vectors a third party runs. Checking it in the host, before the claim, keeps the spec's promise that the joiner's
  refusal (`ParseCode`) never has to catch a code the host made, and refuses before inkwell sends anything more to
  that server. The bound is exact: 30 digits and the three longest words give 64 characters (`TestCheckNameplate`,
  and the vectors `longest` and `too-long`).

## The protocol part (`docs/protocol/README.md`, the ten points)

The new rule is a part of §8.4 (the host's check of the allocated nameplate). Point by point:

1. Normative text: spec §8.4.1 (« L'hôte **NE DOIT PAS** faire de code d'un *nameplate* alloué … »), §8.4.4 (its row;
   the rule on error texts), §8.4.8 (decoder `invite_v2_nameplate`).
2. Identifier: none new; the rule belongs to `inkwell.app/invite/v2` (§8.4, already in the registry). `CHANGES.md`:
   entry « Bloc RDV2 ».
3. Form: the nameplate is the `nameplate` string of the server's `allocated` frame; its range, 1 to 30 bytes `0`–`9`;
   any other value is refused before `claim` (ErrRendezvous, `ErrMalformed` in the chain).
4. State machine: none new; the check sits between `allocated` and `claim` of §8.4.3; a refusal ends the offer as any
   ErrRendezvous does (no retry, the invitation text alone).
5. Errors: the refusal's text is a constant (no byte of the nameplate); the frame's size is already bounded by §8.4.5.
6. Security: the threat model above (a server choosing the code; the error text as a carrier).
7. Interoperability: a server that allocates magic-wormhole's nameplates (decimal digits, short) is unaffected; a
   joiner of an earlier revision never sees a refused nameplate, since the host makes no code of it.
8. Vectors: `invite.json`, 13 `invite_v2_nameplate` cases (draft until the code step), read by the Go reference and
   the independent runner, which derives the bound from the word list itself; fuzzed by `FuzzCheckNameplate` against
   the spec's regular expression and the round trip through `NewCode` and `ParseCode`.
9. Formal model: none, as before: a stateless predicate on one string, before any state of §8.4.3; the model
   `InvitationCode` (TLA+) already gives the server every power over the messages and has no transition here. The
   executable model is the differential of two independent readings of the spec (reference, runner), the fuzzer and
   the mutants, as ADR 0051 and 0052 do for stateless decoders; written in `CHANGES.md` (« Bloc RDV2 »), which is
   the record of an amendment that changes no decision of ADR 0032 and so needs no ADR of its own.
10. The text suffices: the cross-family review of the specification (`gates/RDV2r/REVIEW.md`, « Specification »)
    lists what an implementer would have to guess; this revision answers the two first reviews.

## What the person sees

Nothing changes on screen, so no walkthrough. The inviting person still gets the invitation text when the code
service is unusable (`Invite` returns it, as today); the joining person still reads `error.join`. A self-hosted server
operator reading the log sees, for example, `level=INFO msg="invitation without a code" err="invite: wormhole: invite:
rendezvous server: handshake: refused"`, or `… handshake: connection refused`, `… handshake: certificate refused`,
`… handshake: name not resolved` (it was the library's sentence with the server's header or certificate names) and no
longer a server's error frame text.

## Executable specification

| Test | Rule | On `main` (with its tag) |
| --- | --- | --- |
| RDV2-1 `TestRDV2_1HandshakeTextCarriesNoServerByte` | a 101 with the marker in Sec-WebSocket-Accept, Connection, Upgrade or Sec-WebSocket-Protocol (`handshake: refused`); an unparsable Location (`handshake: failed`); a 503 with the marker in its reason and body (`handshake: expected 101, got 503`); a silent server until the deadline (`handshake: context deadline exceeded`, `errors.Is` DeadlineExceeded) or until the caller cancels (`handshake: context canceled`, `errors.Is` Canceled); a closed port (`handshake: connection refused`); a TLS server whose certificate names the marker (`handshake: certificate refused`): exact text, shape, no marker in the chain | 10 red |
| RDV2-2 `TestRDV2_2ReadLoopTextCarriesNoServerByte` | a close frame 4000 with the marker as reason (`read: closed with status 4000`), an error frame with the marker and a line break (`read: error frame`), a frame past the read limit (`read: frame too large`) | 3 red |
| RDV2-3 `TestRDV2_3HostRefusesForeignNameplate` | nameplates `rdv2-server-marker-9b4d`, 31 digits, empty, `+42`: `Offer` ends with `ErrRendezvous` and `ErrMalformed` (`allocate: invite: malformed: nameplate is not 1 to 30 ASCII digits`), no code, no `claim` sent; guard `30-digits`: the longest code is 64 characters and parses, and `Offer` makes a code a joiner accepts | 4 red, the guard green |
| RDV2-4 `TestRDV2_4InvitationCarriesNoServerText` | through a hostile server, `Session.Invite`'s JSON has no marker and no `codeError`; the log has no marker and has `level=INFO msg="invitation without a code"` with the bounded text | red |
| RDV2-5 `TestRDV2_5JoinErrorCarriesNoServerText` | `Session.Join` with a code through a hostile server: its error text (Wails' log message) and the runtime's log carry no marker | red |
| RDV2-6 `TestRDV2_6FaultClassCarriesNoServerByte` (`internal/invite`, package `invite`, tag `rdv2runit`) | `rendezvousFault` on causes of the types Go and coder/websocket return, each carrying a marker in every text it has: a resolver's `*net.DNSError` under `*net.OpError` (`name not resolved`), `ECONNREFUSED` (`connection refused`), a `*tls.CertificateVerificationError` (`certificate refused`), a `net.Error` timeout (`timed out`), a 503 and a 101 (`expected 101, got 503`, `refused`), a `CloseError`, `ErrMessageTooBig`, any other error (`failed`), and both context ends kept for `errors.Is` | build fails: `rendezvousFault` undefined |
| RDV2-7 `TestRDV2_7UnknownPhaseIsNotQuoted` | a hostile peer on the host's mailbox sends a `pake` body, then a phase of 4000 digits beyond §8.4.2: `Offer`'s outcome is an `ErrMalformed` ending `invite: malformed: numeric phase outside §8.4.2`, and no error of the chain carries the number | red: the number is quoted |
| `TestCheckNameplate`, `FuzzCheckNameplate`, `TestRepeatedMemberIsNotQuoted` (`protocol/invite`, tag `rdv2rspec`) | the 13 cases of the draft vectors; the widest code of 30 digits is exactly 64 characters; the fuzzer: accepted exactly when `^[0-9]{1,30}$`, and every accepted nameplate's codes parse back; a repeated member of V is refused as `invite: malformed: JSON member repeated` | build fails: `CheckNameplate` undefined |

RDV2-6 has its own tag because it calls the unexported `rendezvousFault`, which does not exist before the code: under
`rdv2rspec` it would stop `internal/invite`'s whole test binary from building and hide the red of RDV2-1 to RDV2-3.
It reaches the classes no loopback server stages deterministically (a resolver's answer depends on the machine's DNS;
a transport timeout that is not the context's needs a 10 s wait); RDV2-1 stages the others end to end.

Mutants (`docs/plans/drafts/rdv2/go-mutants.toml`, copied to `internal/invite/rdv2.mutants.toml` at the code step,
through `scripts/go_mutants.py`): E1 the fault prints its cause, E2 the refused class names a header, E3 the close
class names the reason, E4 the context error leaves the chain, E5 and E6 the handshake and the read loop back to `%v`,
E7 the error frame quoted, E8 the peer's numeric phase quoted; X1 a cancelled context no longer kept; C1 the name class lost, C2 the certificate class
quotes the cause, C3 the refused-connection class lost, C4 the timeout class inverted; N1 no nameplate check, N2 the
check after the claim, N3 `ErrMalformed` dropped from the chain; P1 the bound forgets a hyphen, P2 the bound reads one
column, P3 empty accepted, P4 non-digits accepted, P5 30 digits refused, P6 the repeated member quoted; A1 the log
line removed, A2 the log line at Debug. Each is killed by its named tests on the witness (`FREEZE.md`). Gremlins on
`protocol/invite` (definition of done, step 5) adds its own mutants of the new code. The write step has no behavioural
test: a write fails on its own only when the connection dies while the read loop is alive, which no test can stage
without a race; criterion `structure` pins its wiring.

## Specification change

Spec §8.4.1 (the code): the host **NE DOIT PAS** make a code of a nameplate that can leave the code's form; it refuses,
before `claim`, a nameplate that is not 1 to 30 ASCII digits (ErrRendezvous), 30 being 64 less three hyphens less the
longest odd, even and odd words of the list. §8.4.4: the row of that nameplate, and the rule that the text of an
error of the exchange (ErrRendezvous, ErrMalformed) is the client's alone (step, closed class, numbers), citing no byte
the server or the peer chose, neither in its text nor in the chain it wraps ([CWE-117]). §8.4.8: the decoder
`invite_v2_nameplate`, and RDV2-1 to RDV2-7 as conformance of the transport's behaviour. `CHANGES.md`: « Bloc RDV2 ».
These edits are in the freeze set, with the plan and the tests.

Rigour (`docs/engineering-principles.md` § 0): complete tier (bytes from an untrusted party; §8.4 changes). Formal
model: none (point 9 above). Cross-family review of this plan and the gate before the freeze, of the code after
(`gates/RDV2r/REVIEW.md`, criterion `simplify-report`).

## Freeze

After MB1 lands (top of this plan). The freeze set: this plan, the spec and `CHANGES.md` edits, the four test files
behind their build tags (first line: `rdv2rspec` for `internal/invite/rdv2_test.go`, `internal/app/rdv2_test.go`,
`protocol/invite/rdv2_test.go`; `rdv2runit` for `internal/invite/rdv2_fault_test.go`), the drafts
`docs/plans/drafts/rdv2/vectors.md` and `docs/plans/drafts/rdv2/go-mutants.toml`, `gates/RDV2r.toml`,
`gates/RDV2r/FREEZE.md`, the row of `docs/objectif-en-cours.md`. No product file changes, and `protocol/vectors` is
untouched, so `main` stays green (`feedback-freeze-keeps-main-green`): the default suites do not build the tagged
files, and the catalogue stays a draft under a name outside `*.mutants.toml`, since `scripts/code_mutants.py --check`
(in `pregate`) refuses a tracked catalogue whose anchors are absent. The implementation removes the tags' lines;
criterion `structure` fails while any file holds one.

## Gate

`gates/RDV2r.toml`, rule G-5's format: `spec` (pass: the freeze carries it), `named` (red: 20 behavioural named tests,
the RDV2-3 guard apart), `unit` (red: `CheckNameplate` and `rendezvousFault` undefined), `vectors-match-draft` (red:
no `invite_v2_nameplate` case), `vectors-go` (red: the 13 cases not passed in the reference and the runner),
`go-mutants` (red: no catalogue), `structure` (red), `mutation` (pass: gremlins on `protocol/invite`, efficacy
≥ 95 %; 96.5 % on `main`), `tests` (pass, `scripts/gate_pkgs.py`, rule G-3), `protocol` (pass, rule G-2: the whole
protocol module), `lint`, `scan-code` (pass), `inventory`, `github` (rule G-4), `simplify-report` (after the
candidate). G-1 to G-4 checked with `scripts/gate.py`'s own functions: no problem.

## Slices

None: one rule at one boundary, about 90 lines of product code across three files, and the vectors.

## Alternatives set aside

- **Escape and cap the cause** (`%q` or `strconv.QuoteToASCII`, a length cap): bounded but still the server's prose in
  inkwell's record; rests on every sink escaping (Wails' development logger writes the message raw); keeps the cause in
  the chain. Mutant E1 is this alternative's text.
- **One class, `failed`, for every network failure** (the first draft): no server byte either, but the person loses
  what the library's text told them (no server there, a name that does not resolve, a certificate refused). The types
  carry it without the text.
- **Classify by the error's text** (`strings.Contains(err.Error(), "connection refused")`): the text is what the server
  shapes and what libraries change between versions (DEP5 saw coder/websocket #591, #610); the type is the API.
- **Keep the cause in the chain, hide it from `Error()`** (a type whose `Unwrap` returns it): one `%v` of an unwrapped
  error anywhere prints it again; nothing reads the cause today.
- **Code `CodeError` (a key) now**: a field nobody reads; RDV3 owns the person-facing message and will add the key it
  needs.
- **Bound at the sink** (a log handler that escapes, or a wrapper in `internal/app`): the text is already in the error
  by then, every sink and every future caller must remember; the boundary where the bytes enter is one place.
- **Filter only `Sec-WebSocket-Accept` and `Location`**: the library adds headers to its texts between versions; a
  closed list of classes does not depend on them.
- **The nameplate rule in `internal/invite`** (the first draft, `nameplateOK` with `MaxCodeLen - 34`): a public rule
  written where no other client reads it, its bound a number written by hand; the protocol module owns the code's form.
- **Validate the nameplate in `Offer`** (`p.ParseCode` of the made code): after `claim`, so one more request to the
  hostile server, and the refusal would depend on the random words drawn (31 digits pass with short words): flaky.
- **Bound `ParseCode`'s nameplate at 30 too**: the joiner already refuses any code past 64 characters, which is all
  its safety needs; a code of 31 to 49 digits with short words is well formed and parses today, and refusing it would
  change the joiner's verdicts with no harm to prevent. The host's check is about what the host makes.
- **An end-to-end test of `name not resolved`** (a `.invalid` host, RFC 6761 §6.4): Go's resolver does not short-cut
  that name, so the answer depends on the machine's DNS (an offline sandbox may time out first, giving the context's
  class); RDV2-6 gives the classifier the resolver's error type instead.

## Residuals

None in RDV2's boundary. RDV3 (the coded message when the code is shown) keeps its place; it will read the bounded
classes above. Two variants found by the specification re-check of revision 2 (`gates/RDV2r/REVIEW.md`) lie outside
§8.4 and go to block RDV4 [RDV4]: `internal/transport/p2p/node.go:1054` (and libp2p's dial errors under `:1069`)
quote a ticket address the host chose into the join's error, which `internal/app/invites.go:469` wraps and Wails logs
(bounded: `validAddr` admits printable ASCII without a blank, at most 255 bytes, and `%q` escapes it, so no line can
be forged); and the error frame's known reasons (« crowded », a third side on the nameplate) could map by exact match
to inkwell's own constants, so the log tells that case apart without copying a byte.

## Revision (2026-12-22, after the blind reviews of the specification)

| Review point | Change |
| --- | --- |
| Opus 1, coordinator (1): the nameplate rule is public and pure | `protocol/invite.CheckNameplate`, its bound derived from the word list; 13 vectors (draft); the ten points; gremlins on `protocol/invite` in the gate |
| Codex E4, Opus X1, coordinator (2): the context sentinels | RDV2-1 `deadline` and `canceled` assert `errors.Is`; RDV2-6 both; mutant X1 |
| Codex, coordinator (3): §8.4.8 and `spec` name only RDV2-1 to RDV2-3 | §8.4.8 names RDV2-1 to RDV2-6 (`internal/invite`, `internal/app`) and the decoder; `spec` checks it |
| Opus 3, coordinator (4): `failed` loses the diagnosis | classes from the error's type (`faultClass`), RDV2-1 `connection-refused` and `certificate`, RDV2-6, mutants C1-C4 |
| Opus 5: a TLS case | RDV2-1 `certificate` (the marker in the certificate's names) |
| Codex, Opus 2, coordinator (5): the intermittent `TestHostV2MemberBudget` | block MB1; RDV2 frozen and gated after MB1 lands (top of this plan, `FREEZE.md`) |
| Opus 6: the slot wait counted by the mutants' caps | measured again with the machine as the full gate has it; noted in `FREEZE.md` |
| Opus 7: `protocol/invite/wormhole.go:278` quotes a peer's member name | same cause: fixed in RDV2 (test, mutant P6), §8.4.4's rule covers ErrMalformed |
| Opus nits | `red_because` names the missing function; mutant N2 (check after claim); A2 (Info level); `CHANGES.md` entry |
| Found while revising | a tracked catalogue with absent anchors fails `pregate` (`code_mutants.py --check`): the catalogue is a draft until the code step |

## Revision 2 (2026-12-22, after the Opus re-check)

| Re-check point | Change |
| --- | --- |
| 1 (medium): `wormhole.go:332` quotes the peer's numeric phase, against §8.4.4's new sentence; the plan wrongly said the spec row names the value | in scope (« Threat model »): the number dropped (« Design »), RDV2-7, mutant E8, `structure` checks the line; §8.4.8 and `spec` name RDV2-7; `CHANGES.md` row |
| 2 (low): RDV2-6 walks the chain with `errors.Unwrap`, blind to a two-`%w` node | `faultChain` walks `Unwrap() error` and `Unwrap() []error` |
| 3 (low): `vectors-go`'s `red_because` matches any message naming the decoder | pinned to the runner's first message |

## Sources

Read 2026-12-22.

- [CWE-117: Improper Output Neutralization for Logs](https://cwe.mitre.org/data/definitions/117.html) (log forging;
  output encoding as mitigation); [CWE-209: Generation of Error Message Containing Sensitive
  Information](https://cwe.mitre.org/data/definitions/209.html) (map failures to fixed messages);
  [GitLab DAST check 209.1](https://docs.gitlab.com/ee/user/application_security/dast/checks/209.1.html) (custom error
  codes, details in logs).
- [OWASP Logging Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html) (sanitise event
  data against log injection: CR, LF, delimiters); [OpenSSF pyscg-0022, Neutralize Untrusted Data in
  Logs](https://best.openssf.org/Secure-Coding-Guide-for-Python/06_logging/pyscg-0022/);
  [SEI CERT IDS03-J](https://wiki.sei.cmu.edu/confluence/display/java/IDS03-J.+Do+not+log+unsanitized+user+input);
  [CodeQL go/log-injection](https://codeql.github.com/codeql-query-help/go/go-log-injection) (Go's own rule for it).
- [Go blog, « Working with Errors in Go 1.13 »](https://go.dev/blog/go1.13-errors) (wrapping makes the error part of
  your API; « if you don't want to commit to supporting that error … you shouldn't wrap »);
  [Go wiki, Error Values FAQ](https://go.dev/wiki/ErrorValueFAQ); [Go 1.26 release notes](https://go.dev/doc/go1.26)
  (`errors.AsType`); [Go 1.20 release notes](https://go.dev/doc/go1.20) (`tls.CertificateVerificationError`);
  [RFC 6761 §6.4](https://www.rfc-editor.org/rfc/rfc6761#section-6.4) (`.invalid`).
- Go 1.27.5 sources (`go env GOROOT`): `log/slog/text_handler.go` 78, 148-170 (`needsQuoting`); `net/http/client.go`
  665 (« failed to parse Location header %q »); `crypto/x509/verify.go` 112-142 (`HostnameError`: the DNS names
  joined raw, up to 99), 159-171 (`UnknownAuthorityError` quotes a Common Name), 598 (the host name is checked before
  the chain); `crypto/tls/common.go` 1894-1895; `net/net.go` 634 (`timeoutError.Is`), 734 (`DNSError.Timeout`);
  `errors/wrap.go` 167 (`AsType`); `syscall/zerrors_windows.go` 39, 174 (an invented `ECONNREFUSED`).
- coder/websocket v1.8.16 (module cache): `dial.go` 151-153 and 157-187 (the response is returned with the error),
  266, 270, 274, 296, 315, 325; `close.go` 72; `errors.go` 14 (`ErrMessageTooBig`); `read.go` 527-529.
- Wails v3.1.0 (module cache): `pkg/application/transport_http.go` 390-391, 414-416; `internal/tint/tint.go` 82-86;
  `pkg/application/logger_prod.go` 10-12 (production discards), `logger_dev.go` 14-15.
- Project: spec §8.4.1, §8.4.4, §8.4.6, §8.4.8; ADR 0032; ADR 0034; ADR 0051, 0052 (point 9 of stateless parts); RDV1
  and DEP5 plans and tests; `docs/plans/2026-11-29-i18n1b-language.md` (rule L-9); `docs/engineering-principles.md`
  § 0; `docs/protocol/README.md` (the ten points); `docs/plans/drafts/pq1d2c6/vectors.md` (draft vectors).

## Supersede: gate RDV2r (2026-12-23)

`gates/RDV2r.toml` supersedes `gates/RDV2.toml` (frozen d9af6287, never on main; same criteria, tags renamed
`rdv2rspec`/`rdv2runit`): the TB1 clock lint refused eight undeclared sites in the frozen tests, and two of them
asserted a refusal a hang would satisfy. The tests now wait on signals and the test context only (see
`gates/RDV2r/FREEZE.md`, « Supersede »); assertions and test names are unchanged.
