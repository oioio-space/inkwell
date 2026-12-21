# RDV1 — the rendezvous client never follows a redirect (2026-12-21)

Block RDV1 (security; found by DEP5, `docs/plans/2026-12-21-dep5-go-minor-patch.md`, « Close-out »). Gate:
`gates/RDV1.toml`; executable specification: `internal/invite/rdv1_test.go` (RDV1-1 to RDV1-5) and the mutant
catalogue `internal/invite/rdv1.mutants.toml` (R1-R7); measurements before the freeze: `gates/RDV1/FREEZE.md`.

## Place on the map

`docs/architecture/coherence.md` §7, row « Échange de clés de l'invitation »: `internal/invite` owns the I/O, `protocol/invite`
the wire format (spec §8.4). RDV1 changes neither owner: one rule of the I/O side (the handshake to the mailbox server),
written in spec §8.4.1 since the spec is public (ADR 0034) and another client must apply it too. ADR 0032 (the
Wormhole rendezvous is a separate channel limited to `internal/invite`) holds: the fix stays in `mailbox.go`, the only
WebSocket dial of the module (criterion `structure`). Nothing planned contradicts it: no block surfaces the short code
in the interface today (see « What the person sees »), and DEP5 pins the same dial's contract (DEP5-1 to DEP5-5).

## Need

`internal/invite/mailbox.go` checks the configured rendezvous URL (`checkURL`: `wss://`, or `ws://` to the loopback)
and then dials it with `websocket.Dial(ctx, rawURL, nil)`. The check only holds if the dial contacts that URL and no
other. It does not: the library follows redirects, so the server at the checked URL chooses where the handshake goes.

### Verified on the pinned library (not assumed)

Read in the module cache (`go env GOMODCACHE`) on 2026-12-21, for `github.com/coder/websocket` v1.8.15 (pinned on
`main`) and v1.8.16 (DEP5):

| What | v1.8.15 `dial.go` | v1.8.16 `dial.go` |
| --- | --- | --- |
| no `DialOptions.HTTPClient` → `http.DefaultClient` | 75-76 | 76-77 |
| `CheckRedirect` replaced by a wrapper that rewrites `ws`/`wss` to `http`/`https`, calls the caller's `CheckRedirect` if any, **else returns `nil`** | 88-102 | 89-103 |
| the handshake is `opts.HTTPClient.Do(req)` | 223 | 241 |
| documented: `ErrUseLastResponse` from `CheckRedirect` gives the 3xx back as a non-101 answer, `resp` non-nil | — | 118-122 (`Dial`'s doc, 108-128) |

Go 1.27.5 `net/http/client.go`: `checkRedirect` uses `defaultCheckRedirect` (« stopped after 10 redirects », 845-847)
only when `Client.CheckRedirect` is nil (505-507). The wrapper above is never nil, so **the ten-hop limit never
applies**: a redirect loop runs until the context ends. `Location` is parsed (655-665) *before* `CheckRedirect` is
asked (711), and an unparsable one fails with `failed to parse Location header %q`; `ErrUseLastResponse` returns the
3xx as it is (716).

Measured (red run, `gates/RDV1/FREEZE.md`): a 301/302/303/307/308 to another origin (`ws://` or `http://`) or to a
path of the same server is followed, and the dial **succeeds** against the target; a redirect loop sent between
244 824 and 395 448 requests to the server in 10 s (about 38 000 a second on the loopback) before the test's context
ended; the same on v1.8.16 (380 047 requests in 10 s, `-modfile` with DEP5's `go.mod`). In the application the loop is
bounded only by the callers' contexts: 8 s to obtain a code (`codeSetupTimeout`), 30 s to fetch one (`fetchTimeout`).

The wormhole-william path: not on the product path. `mailbox.go` replaced its `rendezvous.Client` (PQ1e, ADR 0032
amendment); wormhole-william remains a test dependency only (`TestWormholeV2RefusesV1Peer` plays a v1 client against
its `rendezvousservertest`). Its client has the same behaviour: `rendezvous/client.go:136`
`websocket.Dial(ctx, c.url, nil)` on `nhooyr.io/websocket` v1.8.17, whose `dial.go:63` takes `http.DefaultClient` and
`dial.go:77` installs the same wrapper. Were it ever back on the product path, RDV1's rule would apply to it.

Variant search (the root cause is « an HTTP client that follows redirects past a URL check »): the root module has two
HTTP clients outside tests. `internal/sidecar/fetch/fetch.go:205` already re-checks every hop (`https` and an allowed
host, at most `maxRedirects`), at build time, where GitHub release downloads legitimately redirect to a CDN: the right
rule there. The rendezvous is the only variant. libp2p's WebSocket transport is not used by the product (only
`protocol/conformance/linkprobe.go`).

## Threat model

In the project's terms (`project-threat-model`: Byzantine peers; spec §8.4.6: the rendezvous server is untrusted, an
active attacker « le serveur compris » gets one SPAKE2 guess per code). The redirect does not weaken the PAKE: whoever
the handshake reaches gets one guess per code it consumes and never the ticket's plaintext. What it does weaken:

1. **Who can be the server.** The spec promises TLS to the configured server (§8.4.1) and that TLS hides everything but
   AppID, nameplate, sides, IP, sizes and timing from the network (§8.4.6, « Confidentialité »). A redirect to
   `http://`/`ws://` moves the exchange to cleartext: every on-path observer reads that metadata and every on-path
   attacker becomes « the server » (one guess per code, denial of service, a spent code), not only the operator the
   person chose.
2. **Where the device connects.** A redirect to another host hands the device's IP, the AppID, the nameplate and the
   timing to a third party the person never configured; to a LAN or loopback address, it makes the device send an
   HTTP GET with upgrade headers to a host of the server's choosing (client-side SSRF, OWASP's « unsafe redirect »).
3. **Amplification.** The loop above makes one device send tens of thousands of requests a second for up to 30 s, to
   targets the server chooses per hop: a reflector, and a stalled invitation.

Out of scope, on purpose: `HTTP(S)_PROXY` from the environment (`http.DefaultTransport`'s proxy) is the person's own
configuration, the OS's and the person's to protect (`feedback-trust-boundary-local-files`), unchanged by RDV1.

## Decision: refuse every redirect

`dialMailbox` dials through its own client whose `CheckRedirect` returns `http.ErrUseLastResponse`, passed as
`websocket.DialOptions.HTTPClient`; any 3xx answer to the handshake then ends the dial with `errRedirected`, an
`ErrRendezvous`. No second request is ever sent.

Why this rather than re-checking each hop with `checkURL`:

- **No legitimate redirect exists to keep.** magic-wormhole's own clients never follow one: Python's client
  (`autobahn` `WebSocketClientProtocol`) fails the handshake on any status but 101 (« FIXME: handle redirects »,
  `autobahn/websocket/protocol.py:4339`, master `484eb433b4e0`); the Rust client (`async-tungstenite`) returns
  `Error::Http` on any status but 101 (`tungstenite-rs` `src/handshake/client.rs:220`, master `0110ba3bcd13`). Browsers
  are forbidden to: the WHATWG WebSockets standard fetches the handshake with redirect mode « error ». A mailbox server
  that redirects works with no reference client, so refusing breaks nobody. The product's own default needs none:
  measured 2026-12-21 21:04 UTC (one handshake per path, `curl --http1.1` with the upgrade headers),
  `wss://relay.magic-wormhole.io/v1` and `/v1/` both answer `101 Switching Protocols` at once (`Server: Caddy`,
  `Magic Wormhole Mailbox 0.8.0+9.gb24687c.dirty`, TLS 1.3 with X25519MLKEM768); `/` answers 200.
- **Known consequence for operators of their own server.** A self-hosted mailbox server that answers the configured URL
  with a redirect, for example nginx `location /v1/` answering `301` from `/v1` to `/v1/`, worked before RDV1 and
  fails after it: the person sees the same as with an unreachable code service (« What the person sees »), and the
  only trace is « redirect refused: answered 301 » in the logs. Accepted: no reference client follows it either; the
  operator configures the exact URL the server answers with 101 (here `/v1/`).
- **The configured URL is the trust anchor.** A re-check would still let the server move the exchange to any `wss://`
  host, which `checkURL` accepts: the person configured one server, not « any TLS server it names ».
- **Re-checking does not compose with the library.** coder/websocket's wrapper rewrites `ws`/`wss` to `http`/`https`
  before our `CheckRedirect` sees the request, so `checkURL` would see `http://` and would need a reverse mapping tied
  to the library's internals; mutant R3 is that alternative (a loopback hop, which `checkURL` accepts, is followed) and
  RDV1-1 kills it.
- **It is the documented idiom on both layers**: `CheckRedirect` + `ErrUseLastResponse` (net/http) and coder/websocket
  1.8.16's own doc of `Dial` for that case (lines 118-122). A `RoundTripper` that turns a 3xx into an error was
  considered and rejected: net/http's `RoundTripper` contract says it « must return err == nil if it obtained a
  response, regardless of the response's HTTP status code ».
- RFC 6455 §4.1 leaves following to the client (« the server might redirect the client using a 3xx status code (but
  clients are not required to follow them) »); OWASP's SSRF prevention guidance says to disable redirect following
  where a URL was validated.

### Fix (implementation step; exact code, the mutants' anchors)

In `internal/invite/mailbox.go` (import `net/http`; `errRedirected` is already there, from the freeze):

```go
// errRedirected marks a handshake the server answered with a redirect (3xx), never followed: the URL checkURL
// accepted is the only one dialed (spec §8.4.1). It is an [ErrRendezvous].
var errRedirected = fmt.Errorf("%w: redirect refused", ErrRendezvous)

// rendezvousClient makes the handshake and never follows a redirect: CheckRedirect keeps the 3xx answer, which the
// dial then refuses (spec §8.4.1). coder/websocket's Dial wraps CheckRedirect but returns what it returns.
var rendezvousClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}}
```

and in `dialMailbox`:

```go
	conn, resp, err := websocket.Dial(ctx, rawURL, &websocket.DialOptions{HTTPClient: rendezvousClient})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	switch {
	case resp != nil && resp.StatusCode/100 == 3: // kept by rendezvousClient, not followed; Location is not ours to say
		return nil, fmt.Errorf("%w: answered %d", errRedirected, resp.StatusCode)
	case err != nil:
		return nil, fmt.Errorf("%w: %v", ErrRendezvous, err) //nolint:errorlint // the cause is not API.
	}
```

`export_test.go` exports `ErrRedirected = errRedirected` to the tests only. The application does not tell rendezvous
errors apart today: no file outside `internal/invite` names `ErrRendezvous` (a join error becomes `error.join`, an
invite error the `CodeError` text, « What the person sees »), so `ErrRedirected` would have no reader there. What a
refused redirect must be is spec §8.4.4's promise to every client, an `ErrRendezvous`: RDV1-1 and mutant R5 pin that. Proven before the freeze with `go test -overlay` (no product file
changed in the spec phase): the whole `internal/invite` package passes with it (15.4 s), on v1.8.15 and v1.8.16, RDV1
under `-race`, and each mutant R1-R7 is killed (`gates/RDV1/FREEZE.md`).

## Freeze

The freeze commit lands on `main` before the code and keeps it green (`feedback-freeze-keeps-main-green`): `go build`,
`go vet`, lint and the default `go test ./...` build and pass there. It carries the sentinel `errRedirected` in
`mailbox.go` (a declaration with no behaviour: nothing returns it yet), the `ErrRedirected` line of `export_test.go`,
and `rdv1_test.go` behind the build tag `rdv1spec`, which only this gate passes (`named`, `go-mutants`). So the gate is
red for the behaviour, not for a build failure, while no default suite runs RDV1. The implementation commit removes the
tag's header from `rdv1_test.go`; criterion `structure` fails while it is there, so every suite runs RDV1 from the merge
on. Why a tag: the gates before (P2PT2, PQ1d2c1, PQ1d2c6) kept their named tests out of the freeze commit (a draft in
the plan, the test file with the code), which leaves the named criterion red because the tests are missing; no earlier
gate committed a red Go test. The tag keeps their invariant (main green) and makes the frozen tests themselves the
executable specification, unchanged by the implementation but for that header.

## What the person sees

Nothing new, and no jargon: a refused redirect is one more way the code service is unusable, and the interface already
says what that means.

- **The person who invites** (`Session.Invite`): the code is optional (`Invitation.Code` stays empty, `CodeError` set);
  the interface shows and copies the invitation text only (`workspace.svelte.ts` `host()` reads `made.text`), so the
  invitation works as before, with no message.
- **The person who joins** and types a short code (`Session.Join`, code shape): the join fails as when the code service
  cannot be reached: « Could not join. Check the invitation and that the other person clicked “Invite”. » /
  « Impossible de rejoindre. Vérifiez l'invitation et que l'autre personne a cliqué sur « Inviter ». » (`error.join`,
  `workspace.join`'s catch). The words « redirect », « server », « rendezvous » never appear (glossary).

Neither screen changes, so no walkthrough. That this message is vague for an unusable code service (the invitation is
not at fault) is a residual of its own, not RDV1's to change → RDV3.

## Executable specification

`internal/invite/rdv1_test.go`, package `invite_test` (goleak through `TestMain`). A rig serves the configured URL
(`/v1`, answering the redirect) and a mailbox server at another origin (another loopback port); both count every
request that is not the first handshake, so « followed » is observed, not inferred.

| Test | Rule | On `main` (freeze tree, `-tags rdv1spec`) |
| --- | --- | --- |
| RDV1-1 `TestRDV1_1RedirectRefused` | 301, 302, 303, 307, 308 × (other origin `ws://`, other origin `http://`, same-origin path, no `Location`): `ErrRendezvous` and `ErrRedirected`, one request, nothing followed | 20 subtests red: followed and the dial succeeded; no-Location: untyped |
| RDV1-2 `TestRDV1_2RedirectLoopRefused` | a loop is refused at its first answer | 5 red, 244 824-395 448 requests in 10 s each |
| RDV1-3 `TestRDV1_3RefusalCarriesNoLocation` | the error names the status, carries no byte of `Location` | red (dial succeeded) |
| RDV1-4 `TestRDV1_4WormholeRefusesRedirect` | the real path: `Wormhole.Offer` and `Fetch` end with `ErrRendezvous` and `ErrRedirected`, nothing followed | 2 red: the target got the handshake |
| RDV1-5 `TestRDV1_5UnparsableLocationNotFollowed` | guard: an unparsable `Location` is not followed and ends with `ErrRendezvous` | green (net/http refuses it before `CheckRedirect`) |

Not testable without a product seam, and not needed: a `wss://` origin redirecting to `ws://`. The tests' client
trusts no test CA, and adding a CA hook to the product for it would widen the API; the refusal is scheme-independent
(`CheckRedirect` sees every hop), and R1-R3 prove it is the refusal, not a scheme rule, that the tests require.

Mutants (`internal/invite/rdv1.mutants.toml`, applied by `go test -overlay`): R1 `CheckRedirect` returns nil (the
library's following restored), R2 `Dial(..., nil)`, R3 re-check each hop (the rejected alternative), R4 untyped
refusal, R5 `errRedirected` not an `ErrRendezvous`, R6 only 302 recognised, R7 the `Location` in the error. All killed
by RDV1-1 or RDV1-3.

## Specification change

Spec §8.4.1 (row « transport vers le serveur »): the client **NE DOIT PAS** follow a redirect of the handshake; any 3xx
ends it (ErrRendezvous), no second request, the configured and checked URL is the only one contacted → RDV1. §8.4.4: the row
of a 3xx answer. §8.4.8: RDV1-1 to RDV1-5 as conformance (a transport behaviour, not a vector). The spec promises
`ErrRendezvous`, not « no byte of Location »: for an unparsable `Location` the text is net/http's (residual RDV2).

Rigour (`docs/engineering-principles.md` § 0): complete tier (protocol §8.4, the untrusted rendezvous). No formal model:
one stateless refusal before any state of §8.4.3; the TLA+ model `InvitationCode` already gives the server every power
over the messages, and the redirect adds no transition to it. Cross-family review of this plan and the gate before the
freeze, of the code after (`gates/RDV1/REVIEW.md`).

## Gate

`gates/RDV1.toml`: `spec`, `named` (under `-race`, `-tags rdv1spec`, `go test -json` kept: the 28 behavioural named tests, RDV1-1 to RDV1-4, and
apart the 5 RDV1-5 guards, which pin net/http's refusal of an unparsable `Location` across Go upgrades and that no
implementation dialing through net/http can turn red), `go-mutants` (R1-R7 via
`-overlay`, heavy.sh's own cap so a slot wait is not counted), `structure` (one WebSocket dial, through
`rendezvousClient`; the `rdv1spec` guard removed), `tests` (`scripts/gate_pkgs.py`, rule G-3), `protocol` (rule G-2: the spec is read by
`TestLimitsMatchSpecification`), `lint`, `scan-code`, `inventory`, `github` (rule G-4), `simplify-report` (with the
review). G-1 to G-4 checked with `scripts/gate.py`'s own functions before the freeze: no problem.

## Rejected alternatives

- **Re-check each hop with `checkURL`** (as `internal/sidecar/fetch` does for downloads): keeps a feature no reference
  client has, lets the server pick any `wss://` host, and fights the library's scheme rewrite (above). Mutant R3.
- **Cap the hops** (net/http's ten, restored by a `len(via)` check): still follows to cleartext or another host.
- **A `RoundTripper` that turns 3xx into an error**: breaks net/http's documented `RoundTripper` contract.
- **Re-check after the dial** (compare the final URL with the configured one): the second request has already left,
  the harm (cleartext, SSRF, amplification) is done; coder/websocket does not even expose the final URL.
- **Pin the server's IP or certificate**: out of scope; the public server's operator may change them, and §8.4.6 already
  names « un serveur de rendez-vous à soi » as the way to choose who runs it.

## Residuals

- **RDV2** (security, small): the text of a rendezvous handshake error can carry server bytes: net/http quotes an
  unparsable `Location` (`client.go:665`), coder/websocket quotes `Sec-WebSocket-Accept` and others, and `dialMailbox`
  wraps them with `%v`. They reach the logs and, on the inviting side, `Invitation.CodeError`, which crosses the bridge
  as Go text (`internal/app/invites.go:294`) though the webview never shows it (rule L-9 wants codes, not text). Root
  cause: no rule bounds what a library error from the untrusted server may carry; fix once in `mailbox.go` (a bounded,
  server-free text) and replace `CodeError` by a code or drop it. To file in `PROGRESS.md` beside RDV1 → RDV2.
- **RDV3** (UX, when the short code is shown): the joiner who typed a code that the code service cannot carry reads
  « Check the invitation… », which blames the invitation. When a block surfaces the code in the interface, a coded
  message (« codes are not working right now: paste the whole invitation ») belongs to it, with a walkthrough. To file
  in `PROGRESS.md`; no block shows codes today → RDV3.

## Sources

Read 2026-12-21.

- coder/websocket v1.8.15 and v1.8.16, `dial.go` (module cache; lines above);
  [v1.8.16 release](https://github.com/coder/websocket/releases/tag/v1.8.16);
  [nhooyr/websocket#333](https://github.com/nhooyr/websocket/issues/333) (why the wrapper rewrites `ws`/`wss` on
  redirect: following was made to work, not refused).
- Go 1.27.5 `net/http/client.go` (`CheckRedirect` doc line 79, `ErrUseLastResponse` 496-500, `checkRedirect` 504-507,
  `redirectBehavior` 514, `Location` parse 655-665, 711-716, `defaultCheckRedirect` 845-847);
  [net/http `Client.CheckRedirect`](https://pkg.go.dev/net/http#Client),
  [`RoundTripper`](https://pkg.go.dev/net/http#RoundTripper).
- [RFC 6455 §4.1](https://www.rfc-editor.org/rfc/rfc6455#section-4.1) (redirects not required to be followed);
  [RFC 9110 §15.4](https://www.rfc-editor.org/rfc/rfc9110#section-15.4) (redirect statuses).
- [WHATWG WebSockets Standard](https://websockets.spec.whatwg.org/), « establish a WebSocket connection »: redirect mode
  « error »; [W3C bug 22488](https://www.w3.org/Bugs/Public/show_bug.cgi?id=22488) (the RFC vs browser wording).
- [OWASP SSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html)
  (« disable the support for the following of the redirection »);
  [OWASP Top 10 A10:2021](https://owasp.org/Top10/A10_2021-Server-Side_Request_Forgery_%28SSRF%29/) (« disable HTTP
  redirections »).
- magic-wormhole Python: `src/wormhole/_rendezvous.py` (master `6e291c046e6c`, autobahn client factory),
  [autobahn-python `protocol.py`](https://github.com/crossbario/autobahn-python/blob/master/src/autobahn/websocket/protocol.py)
  (master `484eb433b4e0`, line 4339); magic-wormhole.rs `src/core/rendezvous.rs` (`d1146a910b66`, async-tungstenite),
  [tungstenite-rs `client.rs`](https://github.com/snapview/tungstenite-rs/blob/master/src/handshake/client.rs)
  (`0110ba3bcd13`, line 220); wormhole-william v1.0.8 `rendezvous/client.go:136` and nhooyr.io/websocket v1.8.17
  `dial.go:63,77` (module cache).
- Project: spec §8.4.1, §8.4.4, §8.4.6, §8.4.8; ADR 0032; ADR 0034; DEP5 plan and `internal/invite/dep5_test.go`
  (branch DEP5).
