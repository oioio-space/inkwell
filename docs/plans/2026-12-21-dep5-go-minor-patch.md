# DEP5 — Dependabot PRs #17 (Go minor/patch) and #15 (mise-action) (2026-12-21)

Block DEP5 (standard tier, dependencies). Gate: `gates/DEP5r.toml`; measurements before the freeze:
`gates/DEP5r/FREEZE.md`. Procedure: DEP1 and DEP4 (`docs/plans/2026-11-22-dep1.md`, « DEP4 »): apply by hand on the
block branch, prove with the gate and a candidate run, then close both PRs with a pointer to this plan.

## Need

- PR #17 (`go-minor-patch`, head `f62b9063`) is red at `deadcode` (run 50790029507): `scripts/deadcode.sh` pins
  `golang.org/x/tools` at v0.53.0 on purpose (« never silently upgrade the analyzer ») and the PR moves `go.mod` to
  v0.54.0. Dependabot cannot move the pin; the fix is to move it in the same change, not to drop it.
- PR #15 (`jdx/mise-action` 5.4.0 → 5.6.1) is green but moves two of the four uses: Dependabot reads workflows, not the
  composite action `.github/actions/mise-tools/action.yml` (two uses). DEP4 moved all four together; so does DEP5.

## Changes

| File | Change |
| --- | --- |
| `go.mod`, `go.sum` | Byte for byte PR #17's head (fetched with `gh api …/contents?ref=f62b9063`); `go mod tidy -diff` and `go mod verify` clean. |
| `scripts/deadcode.sh` | Pin v0.53.0 → v0.54.0; the history comment gains « then to v0.54.0 with DEP5 (2026-12-21) ». The pin stays deliberate and in one place. |
| `.github/workflows/ci.yml`, `.github/workflows/ci-image.yml`, `.github/actions/mise-tools/action.yml` (×2) | `jdx/mise-action@ea69a564b0fc6275e517b0f8e00bb1c5cb3cbedd # v5.6.1` (the v5.6.1 tag's commit, `api.github.com/repos/jdx/mise-action/git/ref/tags/v5.6.1`, a lightweight tag on a commit). |

`protocol/go.mod` is not touched: Dependabot reads `/` only (`.github/dependabot.yml`), and the protocol module keeps
its own `x/crypto` v0.59.0 and `x/sys` v0.50.0. Aligning it is not in #17 and nothing in the bumps fixes a defect it
reaches (below); left out to keep the block to the PRs.

## Why each update is taken

Sources: the PR body (Dependabot's release notes) and the commit lists `gh api repos/<owner>/<repo>/compare/<a>...<b>`
read on 2026-12-21; advisories from `https://vuln.go.dev/index/modules.json` and `https://vuln.go.dev/ID/<id>.json`.

- **github.com/coder/websocket 1.8.15 → 1.8.16**
  ([release](https://github.com/coder/websocket/releases/tag/v1.8.16),
  [compare](https://github.com/coder/websocket/compare/v1.8.15...v1.8.16); source diff of the two module trees read
  2026-12-21). The release does change behaviour on our surface (`internal/invite/mailbox.go`: `Dial`, `Read`,
  `Write`, `Close`, `SetReadLimit`); the claim is not « no change » but « no change to `mailbox.go`'s contract », each
  change tied to a named test of `internal/invite/dep5_test.go` (criterion `websocket-contract` of the gate) or, where
  no test can reach it, to an assessed impact:
  - #587, a non-101 answer matches the new `ErrBadStatus` (error text unchanged): **DEP5-1**. A server answering 200
    or 503 with a body fails `dialMailbox` with `ErrRendezvous`; the error names the status, carries no byte of the
    body, and does not match `websocket.ErrBadStatus` (we wrap with `%v`: the library's cause is not our API); no
    goroutine is left (`goleak`).
  - #591, no body read after a failed 101: **DEP5-2**. A 101 with a wrong `Sec-WebSocket-Accept` on a connection the
    server holds silent now fails at once (1.8.15 read the upgraded connection as a body until its 3 s timer) and the
    client drops the connection. A gain for us: a hostile rendezvous server can no longer stall an invitation 3 s
    this way.
  - #610, handshake headers parsed lazily (iterators, empty list elements skipped, `name;` refused): **DEP5-3**. We
    dial without compression, so any extension in a 101 still fails the dial with `ErrRendezvous` (`permessage-deflate`,
    an unknown one, one after empty elements). The server-side changes of #610 (`Accept`'s subprotocol choice,
    deflate parameters) are not on our path: `mailbox.go` only dials.
  - #583, `Close` rewrites an over-long reason or an invalid code instead of failing: **DEP5-4** pins our only call,
    `Close(StatusNormalClosure, "")`: the server still sees 1000 with no reason. The rewrite itself is unreachable from
    `mailbox.go` (constant code and empty reason; no test of ours can reach it without changing our code), so its
    assessed impact is none. The library's own close on a protocol error (`writeError`, for example a frame past
    `SetReadLimit`) now truncates an over-long reason instead of sending a 1011; our reasons there are the library's
    short texts, and `TestMailboxFrameOverReadLimitCloses` pins that the exchange still ends with `ErrRendezvous`.
  - #583, a received close reason with invalid UTF-8 is repaired to U+FFFD: assessed impact none on the bytes we
    report, since `CloseError.Error()` quotes its reason with `%q` (valid text on 1.8.15 too) and `mailbox.go` wraps it
    with `%v`; no test of ours can tell the two versions apart. **DEP5-5** is a regression guard for the read loop
    only, not evidence about #583: a server closing with code 4000 and a non-UTF-8 reason ends the read loop with
    `ErrRendezvous`.
  Checked on 1.8.15 (`go test -modfile -overlay`, only coder/websocket moved back, DEP5-1's `ErrBadStatus` line
  dropped since 1.8.15 lacks it): DEP5-2 and DEP5-3 are red there (each dial took 3.0 s, the #591 stall), DEP5-1, -4
  and -5 pass on both, as they pin contract the release must keep; Hand mutants of `mailbox.go` killed: wrapping the dial error with
  `%w` (DEP5-1), closing with `StatusGoingAway` (DEP5-4) (`gates/DEP5r/FREEZE.md`). DEP5-1 reads the status from
  the library's message text (« … but got 200 »), our only way to name it: a wording change there is a test update.
  Timing margin: `dialFails` bounds « at once » at 2 s against the 3 s stall it must tell apart; reruns take
  milliseconds, but under `-race` on a loaded runner the margin is 1 s. A future flake there is diagnosed (machine
  load, a new stall), never « fixed » by raising the bound (golden rule). Taken: protocol-correctness fixes on
  the rendezvous client, no API we use removed.
- **golang.org/x/crypto 0.60.0 → 0.61.0** ([compare](https://github.com/golang/crypto/compare/v0.60.0...v0.61.0)):
  one commit, `go.mod: update golang.org/x dependencies`. Our surface: `hkdf`, `nacl/secretbox`. Taken to stay on the
  current release line (next security fix lands there).
- **golang.org/x/sys 0.50.0 → 0.51.0** ([compare](https://github.com/golang/sys/compare/v0.50.0...v0.51.0)):
  `SetMemPolicy` maxnode fix, full-length abstract unix sockets, no `faccessat2` on Android, `cpu.X86.HasVPCLMULQDQ`,
  auxv constants, wasm32 CPU defs. We use `unix` and `windows` for files, locks and disk space; none of the changed
  calls. Taken: fixes only, no change to our calls.
- **golang.org/x/text 0.44.0 → 0.45.0** ([compare](https://github.com/golang/text/compare/v0.44.0...v0.45.0)):
  `internal/export/idna: fix an infinite loop in CheckJoiners` ([golang/go#82864](https://github.com/golang/go/issues/82864);
  only with `CheckJoiners(true)` and no mapping or label validation, « highly unusual »), plus a dependency update. We use
  `cases`, `language`, `unicode/norm`, not idna. No advisory (vuln DB, 2026-12-21). Taken: a liveness fix upstream.
- **golang.org/x/tools 0.53.0 → 0.54.0** ([compare](https://github.com/golang/tools/compare/v0.53.0...v0.54.0)):
  mostly gopls; for us it is the `deadcode` analyzer (`go/ssa`, `go/callgraph/rta`). Relevant commits: `go/ssa: omit
  impossible type assertions from generic instances` (d66a297), `go/analysis/passes/buildssa: include package-level
  function literals` (f24becf), the `internal/gcimporter` → `internal/exportdata` rework and `go/packages: report go list
  error in export mode if it lists nothing` (03dfcdf). Effect measured on this tree: `deadcode -json ./cmd/...` at v0.53.0
  and v0.54.0 report the same 64 functions (37 exported), byte-identical lists. Taken: the analyzer moves with go.mod,
  pin and baseline unchanged otherwise.
- **Indirect** (from #17's `go mod tidy`): x/mod 0.44.0 (`sumdb: check record lines match the lookup`, ML-DSA-44
  cosignatures — [compare](https://github.com/golang/mod/compare/v0.43.0...v0.44.0)), x/net 0.65.0 and x/term 0.49.0
  (dependency updates only), x/telemetry pseudo-version.
- **jdx/mise-action 5.4.0 → 5.6.1** ([v5.5.0](https://github.com/jdx/mise-action/releases/tag/v5.5.0),
  [v5.6.0](https://github.com/jdx/mise-action/releases/tag/v5.6.0),
  [v5.6.1](https://github.com/jdx/mise-action/releases/tag/v5.6.1),
  [compare](https://github.com/jdx/mise-action/compare/v5.4.0...v5.6.1)): new optional inputs `min_version` (5.5.0) and
  `cache_tasks` (5.6.0, experimental, default `false`), and on GitHub Enterprise Server only, `github_token` no longer
  sent to github.com (5.6.1, its only breaking change). We run on github.com and set none of the new inputs: no
  behaviour change for us. Taken: a token-leak fix upstream, supported release (their `SECURITY.md`: latest only).

Security: no open advisory affects the versions we leave. The vuln DB's recent entries for these modules
(GO-2026-5023 x/crypto/ssh fixed 0.52.0; GO-2026-5932 x/crypto/openpgp; GO-2026-5026, -7051, -7052 x/net fixed ≤ 0.64.0)
are all fixed at or below our previous versions or concern packages we do not import. `scan-code` (govulncheck) is the
proof on the tree.

## deadcode baseline

`mise run deadcode` passes on v0.54.0 (no new unreachable exported function). Found, not caused by DEP5 (identical on
v0.53.0): six baseline lines are no longer reported, so they are stale (the script checks new names only):
`protocol/invite.OpenSealed`, `protocol/invite.OpenSealedTicket`, `protocol/sig.VerifyComposite`,
`protocol/sig.VerifyCompositeContext`, `protocol/trust.GenesisV3`, `protocol/trust.NewV3`. Their comments say PQ1d2 and
PQ1d2c remove them; those blocks made them reachable but left the lines. Surgical rule: not cleaned here; filed for the
integrator as a coherence item → DC1 (a baseline line that no longer matches should fail the check, the root cause, not
just these six lines).

## Performance

No benchstat block (unlike DEP4, where blake3 sat on `internal/blob`'s hashing path). `internal/blob` imports only
`x/sys/unix` (disk space, `space_unix.go`); `internal/app` reaches x/text (`norm`, `language`), x/crypto, x/sys and
coder/websocket, but none of the commits listed above changes code on a benchmarked path (frames, mux, blob hashing,
app document paths); `internal/transport/frame` and `mux` import none of the bumped modules. This is not a performance
change in the sense of CLAUDE.md « Performance mesurée ».

## Gate

`gates/DEP5r.toml`, DEP4's shape adapted: `versions`, `build` (both modules, tidy, verify), `deadcode`, `tests` (every
root package via `scripts/gate_pkgs.py`, go.mod changed; `-short -timeout=8m` as `test:ci`), `websocket-contract` (the
named tests DEP5-1 to DEP5-5, each required to pass, added after Codex's review), `lint`, `lint-actions`,
`scan-code`, `inventory`, `github` (rule G-4, `scripts/candidate_run.py DEP5`), `simplify-report`. Each criterion was
run verbatim on the updated tree before the freeze: `gates/DEP5r/FREEZE.md`.

## Close-out

After the merge: close #17 and #15 with a comment pointing to DEP5's merge commit (public act on the project's own
repository, standing procedure of DEP1/DEP4).
- Pre-existing, outside this bump: `internal/invite` dials the rendezvous with coder/websocket's default HTTP client,
  which follows redirects, so `checkURL` checks the first URL only → RDV1 (security, filed in PROGRESS.md).
