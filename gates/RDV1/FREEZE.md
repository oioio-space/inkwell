# RDV1 — measurements before the freeze (2026-12-21)

Tree: branch RDV1 at `9799211d` (main), coder/websocket v1.8.15, Go 1.27.5, with the freeze set only: the plan, spec
§8.4 edits, `PROGRESS.md` lines, the sentinel `errRedirected` in `internal/invite/mailbox.go` (a declaration, no
behaviour), the `ErrRedirected` line of `export_test.go`, `internal/invite/rdv1_test.go` behind the build tag
`rdv1spec` (plan, « Freeze »), `internal/invite/rdv1.mutants.toml`, this gate. Each criterion command was run verbatim
(`bash -c`, from the worktree root), except `lint`, `scan-code` and `protocol`, which the integrator runs verbatim on
the final freeze tree (review finding 1: the spec worker may not run golangci-lint, and the two others ran on the first
draft only). Durations are wall-clock.

## The freeze keeps main green

| Check (no tag) | Result | Duration |
| --- | --- | --- |
| `go build ./...` | ok | — |
| `go vet ./...` | exit 0, no finding | 2.0 s |
| `go vet -tags rdv1spec ./internal/invite/` | ok | — |
| `scripts/heavy.sh go test -count=1 ./internal/invite/` | ok (RDV1 not built: « no tests to run » for `-run RDV1`) | 15.4 s |
| criterion `tests` (every package, gate_pkgs, test:ci flags) | exit 0, 30 packages ok | 144.2 s |

`errRedirected` is used by `export_test.go` (`.golangci.yml` `tests: true`), so `unused` has nothing to report; lint
itself was not run here (above).

## Each criterion on the freeze tree (red for the right reason)

| Criterion | Exit | Duration | Why |
| --- | --- | --- | --- |
| spec | 0 | 0.0 s | spec §8.4.1, §8.4.4, §8.4.8 and the plan's sections present |
| named | 1 | 61.6 s | the behaviour: « behavioural not passed 28/28 », « guards not passed 0/5 » (below) |
| go-mutants | 1 | 1.2 s | R1-R4, R6, R7: anchor found 0 times (`rendezvousClient` and the 3xx case do not exist yet); R5's anchor, the sentinel, is there |
| structure | 1 | 0.1 s | `websocket.Dial(ctx, rawURL, nil)`; no `rendezvousClient`; the `rdv1spec` guard still in `rdv1_test.go` |
| tests | 0 | 144.2 s | 30 packages ok (RDV1 behind its tag) |
| protocol | — | — | to run on the final tree (finding 1); the first draft's run: exit 0, 4.1 s, before the spec's §8.4.1 rewording |
| lint | — | — | to run on the final tree (finding 1) |
| scan-code | — | — | to run on the final tree (finding 1); the first draft's run: exit 0, 9.4 s, « No vulnerabilities found », before the sentinel |
| inventory | 0 | 4.8 s | 0 unfiled items (RDV1, RDV2, RDV3 filed in `PROGRESS.md`) |
| github | 1 | 0.1 s | `gates/RDV1/GITHUB.md names no « run: <id> » line` (no candidate run yet) |
| simplify-report | 1 | 0.1 s | no `SIMPLIFY.md`, no `REVIEW.md` yet |

`named`, verbatim (`-race -tags rdv1spec`, heavy.sh's own `--timeout 120`), the red in detail (its `go test -json`
stream, read then discarded: the green run writes `gates/RDV1/named.json`). The 28 behavioural named tests are RDV1-1 to
RDV1-4; the 5 RDV1-5 guards are counted apart (review finding 7): they pin net/http's own refusal of an unparsable
Location across Go upgrades, and no implementation dialing through net/http can turn them red.

- RDV1-1: 20/20 subtests fail. With a Location: « the exchange went on, want the redirect refused » and « 1 requests
  followed the redirect, want 0 » (15); no Location: `err = … expected handshake response status code 101 but got 30x,
  want ErrRendezvous and ErrRedirected` (5).
- RDV1-2: 5/5 fail at the 10 s context: `the handshake path saw 49315 / 56023 / 49565 / 45837 / 45742 requests, want 1`
  (under `-race`; about 38 000 a second without it, below).
- RDV1-3: « the exchange went on ».
- RDV1-4: offer and fetch: `…, want ErrRendezvous and ErrRedirected` and « 1 requests followed the redirect, want 0 ».
- RDV1-5 (guards, apart): 5/5 pass.
- Totals: 18 « 1 requests followed », 16 « the exchange went on ».

History of the draft: the first draft committed no sentinel, so `named` failed in 0.3 s on a build error
(`export_test.go:77:21: undefined: errRedirected`), `tests` exited 123 (`internal/invite [build failed]`) and `go vet`
of the package broke: red for the wrong reason, and main not green. Fixed by the sentinel and the tag (plan,
« Freeze »).

`named`'s previous form, `timeout -k 10 120 ./scripts/heavy.sh go test …`, ran out its cap at 120.1 s with no test event
on this tree (`heavy.sh: 2 heavy jobs already running, waiting for a slot…`: another block's CI container held both
slots), red for the wrong reason; it now uses heavy.sh's own `--timeout -k 10 120`, as `go-mutants` does (below).

`go-mutants`' first run used `timeout -k 5 60 heavy.sh …` per mutant: R1 and R2 were reported « survived » while the
`tests` criterion and a second job held both heavy slots; replayed alone, R2 fails at once (20 subtests « the exchange
went on », « 1 requests followed »). Cause: the outer `timeout` counted the wait for a slot. The criterion now uses
heavy.sh's own `--timeout 60`, whose cap starts once the slot is held (CA1a), and reports « never ran » apart from
« survived ».

Rules G-1 to G-4, through `scripts/gate.py`'s own functions on this gate: `deadline_problem`, `spec_tests_problem`,
`gate_pkgs_problem`, `candidate_problem` all `None`; caps sum 3 000 s = `max_minutes` 50.

## Behavioural red without -race (first draft: a stub sentinel by `go test -overlay`, no tag)

`timeout 600 scripts/heavy.sh go test -overlay=… ./internal/invite/ -run RDV1 -count=1 -v`: exit 1, 51.1 s; the same
28 failures as `named` above.

- RDV1-1: 20/20 subtests fail. With a Location: « the exchange went on, want the redirect refused » and « 1 requests
  followed the redirect, want 0 » (15); no Location: `err = … expected handshake response status code 101 but got 30x,
  want ErrRendezvous and ErrRedirected` (5).
- RDV1-2: 5/5 fail at the 10 s context: `the handshake path saw 383254 / 394461 / 370775 / 395448 / 244824 requests,
  want 1` (net/http's ten-hop limit does not apply: coder/websocket's `CheckRedirect` wrapper returns nil).
- RDV1-3: « the exchange went on ».
- RDV1-4: offer and fetch: `invite: wormhole offer|fetch: invite: rendezvous server: failed to get reader: received
  close frame …, want ErrRendezvous and ErrRedirected` and « 1 requests followed the redirect, want 0 ».
- RDV1-5: 5/5 pass (guard: net/http refuses an unparsable Location before `CheckRedirect`).

Same on coder/websocket v1.8.16 (`-modfile` with DEP5's `go.mod`, `go list -m` confirms v1.8.16): RDV1-1/302/
other-origin-ws followed, RDV1-2/302 « 380047 requests » in 10 s.

## The fix of the plan, proven feasible (`go test -overlay` with the plan's mailbox.go, nothing committed)

| Run | Result | Duration |
| --- | --- | --- |
| whole `internal/invite`, v1.8.15 | ok | 15.4 s (16.2 s wall) |
| whole `internal/invite`, v1.8.16 (`-modfile`) | ok | 16.9 s |
| `-race -run TestRDV1_` | 37 PASS lines (5 tests, 32 subtests) | 3.0 s |
| criterion `named`, command with `-overlay` added (first draft, before the tag) | « RDV1 named: 33 named tests passed », exit 0 | 6.9 s |
| criterion `named` as frozen (`-tags rdv1spec`), with `-overlay` added, before the guards were counted apart | « RDV1 named: 33 named tests passed », exit 0 | 72.5 s (cold `-race` build of the tagged package) |
| criterion `named` final form, with `-overlay` added | « RDV1 named: 28 behavioural named tests passed, and the 5 RDV1-5 guards », exit 0 | 3.0 s |
| criterion `go-mutants` (with `-tags=rdv1spec`), source read from the fix | R1-R7 killed (R1-R6 by RDV1-1, R7 by RDV1-3), exit 0 | 29.1 s |
| criterion `structure`, mailbox.go read from the fix | exit 0 | < 1 s |

Expected on the green candidate, from these numbers: named under 10 s, go-mutants under 30 s, structure and spec under
1 s; `tests` is the long one (144.2 s here, every package).

## Review revision (blind Opus review, 2026-12-21; Codex accepted)

Applied in the freeze set: finding 2, `rdv1_test.go`'s header no longer says net/http follows « up to ten » redirects
(the wrapper replaces the default `CheckRedirect`, so the ten-hop limit never applies); 3, the plan cites coder/websocket
1.8.16 `dial.go` 118-122 (the `ErrBadStatus`/`ErrUseLastResponse` paragraph of `Dial`'s doc, 108-128), not 116-126;
4, R5's reason is spec §8.4.4's promise of `ErrRendezvous` to every client, and the plan and `structure` no longer say
the application maps `ErrRendezvous` (no file outside `internal/invite` names it); 5, spec §8.4.1 says the configured
server is the only rendezvous server contacted, a proxy configured on the device staying allowed; 6, the plan records
the default relay measured directly (2026-12-21 21:04 UTC, `/v1` and `/v1/` answer 101 at once, `/` 200) and the
consequence for an operator whose own server redirects; 7, `named` counts the RDV1-5 guards apart. Finding 1 (`lint`,
`scan-code`, `protocol` verbatim on the final tree) is the integrator's. Rules G-1 to G-4 after the revision: all
`None`, caps 3 000 s. `go vet` of `internal/invite` with and without `-tags rdv1spec`: ok; `gofmt -l`: nothing.

## Integrator runs (final freeze tree, 2026-12-21)

Run verbatim by the integrator on the final freeze set, after the Opus review's revision:

| Criterion | Exit | Duration | Note |
|---|---|---|---|
| lint | 0 | 13 s | golangci-lint clean, `errRedirected` used by export_test.go |
| scan-code | 0 | 8 s | gosec + govulncheck: no vulnerabilities |
| protocol | 0 | 1 s | `TestLimitsMatchSpecification` ran in package `protocol` (0.087 s) |
