# TB1 — clock bounds in tests: measured liveness only (2026-12-22)

Block TB1 (standard, test; born 2026-12-21 of the patchwork audit W116, `docs/plans/2026-12-21-patchwork-audit.md`
§ 4.4; absorbs TC2). Gate of the first slice: `gates/TB1r.toml` (supersedes `gates/TB1.toml`, never on main: see « Census », TB1r); measurements before the freeze: `gates/TB1r/FREEZE.md`.
Measuring tool: `scripts/clock_bounds.py` (`--census`), committed with the freeze; its tests:
`scripts/clock_bounds_test.py`. The lint, `scripts/clock_lint.py` (`--check`, `--write-ledger`), is the
implementation: it imports the census and judges it, so the census stays exactly as frozen (one role per file; the
freeze rehearsal's rule G-5 forbids the implementation to change a frozen file). Revised the same day after two blind reviews (Opus, 12 findings; Codex, 5 points)
and two rounds of re-checks by the same reviewers; each finding and where it is answered: `gates/TB1r/FREEZE.md`,
« Review ».

## Need

Eleven blocks broke on one cause, each fixed alone, and the next came anyway:

| Block | Bound | Proven cause |
|---|---|---|
| TC1 (11-16) | fold cost asserted by the clock | « by counts, not the clock » |
| E2E3er (12-01) | `go-p2p` cap 480 s | never measured; the run takes 562 s |
| DEP4r, DEP4p, DEP4s (12-07) | bench cap 1 200 s | « copied from OBS1 without measuring »; the run takes ≈ 25 min |
| E2E4a, E2E4a2, E2E4a3 (12-12) | shard caps | two shards do not fit 20 min on a slow runner; then a 1.27× slower machine |
| MR3 (12-19) | Vitest default 5 s | 25 of 34 ES1 tests fail at 10 % CPU |
| MR4 (12-19) | PRV-11 in real time | fixed with `testing/synctest` |
| WC1g (12-20) | ≈ 25 per-step literals | « unmeasured per-step wall-clock bounds » |
| TC2 (12-21, open) | `WriteProjection` ≤ 25 ms | 26.7 ms under the push CI's load |

What the person gets: a `main` that stays green for reasons in the product, not in the runner's load; a red test
that means a defect. What a developer gets: one place that says how long a test may wait, and a machine that refuses
a new guess.

**Place on the map** (`docs/architecture/coherence.md` §7, principle 6 of `docs/engineering-principles.md` § 0): the
notion is « how long a test may wait ». Today it has no owner: every test file picks its own literals (39 distinct
values for 1 080 liveness bounds with a value, census below). TB1 makes `testdata/clock-bounds.json` its single owner
for the tests, as `protocol/testdata/limits.json` owns the protocol's limits; gate caps stay owned by FR1's rehearsal
(`docs/plans/2026-12-21-fr1-freeze-rehearsal.md` § 4.6); the netsim judge's bounds stay with zone 6 of the audit (C5,
NC2b). Neighbours it must not contradict: FR1 (frozen at `7b98591c`, being implemented: caps ≥ 1.5 × the longest of
three rehearsed runs), WC1h (the window-close walk's single budget, faults injected at a named state), principle 5 of
§ 0 (« une attente d'absence se prouve sur un signal explicite, jamais sur un silence chronométré »).

**Tier: standard.** The lint is a pure function of the tree, the table, the ledger and the ledgers of the bases
`scripts/guard-bases.sh` gives: no shared state, no concurrency, no peer bytes. Its decision table is « The lint »
below, and the gate's `lint-spec` cases are that table row by row.

## The rule

1. **A test asserts a wall-clock bound only as a liveness bound**: an upper bound on waiting for something that must
   happen (a select arm on a timer that fails the test, a deadline, a context timeout, an I/O deadline, a
   count-bounded poll, a Vitest or Playwright timeout, a runner's default). Its value is **declared** in
   `testdata/clock-bounds.json`, at or above a **floor computed from durations measured on the CI image** (« The floor
   of a declared bound »).
2. **A cost is asserted by counts or by `testing/synctest`**, never by the wall clock: bytes or records written, calls
   made, allocations (TC1, TC2); a delay's semantics under a fake clock (MR4; Vitest fake timers on the TypeScript
   side). A clock measurement of cost stays a benchmark (`go test -bench`, `mise run bench:*`), compared with
   benchstat, never a test assertion. An order between two timestamps (`a.Before(b)`, `t1 - t0 > 0`) is not a cost.
3. **Real time is never a synchronization**: no sleep before checking a state, no `waitForTimeout`, no absence proved
   by a timed silence, no fault injected « after 50 ms ». Wait on a signal (a channel, an event, a web-first
   assertion), or use a fake clock.
4. **A wait is shorter than what encloses it**: a declared bound is below its test's timeout (Playwright's test
   timeout, Vitest's `testTimeout`, `go test -timeout`), as Chromium's `TestTimeouts` checks tiny ≤ action ≤
   action_max ≤ launcher.
5. **A gate cap follows FR1's rehearsal** (≥ 1.5 × the longest of three green runs); this block only counts them.
6. When a declared bound fails on CI, the row is re-measured and the cause found (golden rule); the value is never
   raised to make a gate pass.

The rule lives in one place: `docs/engineering-principles.md` § 0, point 5 (which already forbids timed silences),
gains one sentence naming the table and this plan; the implementation of TB1 writes it (gate criterion `structure`).

## Census

`scripts/clock_bounds.py --census [--json PATH] [--root DIR]` lists every site and classifies it. It reads gofmt'd Go
and Biome-formatted TypeScript line by line after blanking comments and strings; the formatters' indentation gives the
blocks (function, `select`, `for`, test, `describe`).

**Completeness by construction.** The census starts from the real-clock primitives, not from shapes: every call of a
primitive is a site (Go: `time.Sleep`, `time.After`, `time.Tick`, `NewTimer`/`NewTicker` and their `Reset`,
`AfterFunc`, `time.Now`/`Since`/`Until`, `.Sub(`, `context.WithTimeout`/`WithDeadline` and their `…Cause` forms, the
`SetDeadline` family, `require.Eventually`/`Never`; TypeScript: `setTimeout` and `setInterval`, bare or through
`window.`, `globalThis.` or `self.`, `Date.now`, `performance.now`, `node:timers/promises`, `waitForTimeout`, every
`timeout:` option, `test.setTimeout`, the closing `}, X)` of a test or hook, and the waits that carry a default:
Vitest's `vi.waitFor`, `vi.waitUntil` and `expect.poll` (1 000 ms by default, polling every 50 ms), Playwright's
`expect.poll` (the config's `expect.timeout`, else 5 000 ms) and `toPass`, whose default is 0, that is no bound of its
own: Playwright 1.64.1 takes `options.timeout ?? expectConfig().toPass?.timeout ?? 0`, so a bare `toPass()` is bounded
only by its test's timeout, and the key that declares it is `expect.toPass.timeout`. A wait called with a number as
its second argument is a `wait-timeout-arg` site; with an options object, its `timeout:` is the site; with neither, it
is a `poll-default` site whose bound is the runner's default, or for `toPass` a `pass-default` site with no value,
which only a declared `expect.toPass.timeout` or an explicit `timeout:` can satisfy (none today); under
`vi.useFakeTimers` it is `fake`. An import the census
cannot follow is itself a site of class unattributed: `time` imported under another name or with a dot (`time-alias`),
the timers module imported as a namespace (`timers-namespace`). A site gets a class that is never refused **only on a
positive proof**; anything it cannot prove falls into a refused class. A last pass, the **token-accounting invariant**, checks the result: every
line of the scope that holds a time token (a duration unit, a clock call) is a site, a linked line, a call span or a
resolved declaration; a line that is none of these becomes an `unattributed` site. The gate's `census` criterion
re-checks that invariant from outside the tool on every Go test file and every TypeScript test, spec and e2e module.

**Scope.** Every `_test.go` (both modules) and every Go package only tests import (a fixpoint on the import graph;
today `internal/transport/memnet`, `internal/transport/transporttest`, `protocol/conformance`,
`protocol/internal/testutil`, `third_party/gospake2/integergroup`); every `frontend/**/*.{test,spec}.ts`,
`frontend/e2e/**/*.ts`, and every TypeScript module reachable from a test but not from a product entry (the
`<script type=module src>` of `frontend/*.html`), following relative imports, the workspace alias
(`packages/*/package.json` name → `src/index.ts`), `import.meta.glob` (negations honoured), `new URL(…,
import.meta.url)` and `setupFiles`; the Vite and Playwright configs (for their timeouts, not as reach roots); every
criterion of every `gates/*.toml`. `.d.ts` files are out. Product code is read for one thing only, the bounds tests
hand to it (« Bounds that travel »): the Go packages tests import, and the **shared** TypeScript modules, reached both
from a test and from a product entry; their own sites are the product's and are not reported.

**Bounds that travel.** A helper parameter that reaches a clock site makes that site a `relay` (never refused itself)
and **each call of the helper a site** of the class the helper's site has, with `via <helper>` (`within(t,
100*time.Millisecond, …)` is a liveness site at the call). Go follows `time.Duration` parameters, TypeScript any
parameter, through calls in the same package or file, `alias.Name(` across packages and `.method(`, to a fixpoint,
one-line bodies (`func f(d time.Duration) bool { return g(d) }`) included. The same holds for product code: a Go
product package function (not a method, not a literal) or a function of a shared TypeScript module whose duration
parameter reaches a clock primitive, propagated inside the product to a fixpoint, makes each test call a site
(`r.Settle(10*time.Millisecond)`: misuse at the call; 25 such calls today, `WriteProgress`, `EndChildren`,
`openCsv`). A relay is free only with a resolved call: **a relay no call of the scope reaches** (its callers pass it
as a value, store it, or call it through an interface) is an unattributed site at its declaration
(`relay-uncalled`), so the bound it carries is counted, never lost. A helper that compares a duration parameter with a
non-zero operand makes each call a cost site. An elapsed time returned by a helper makes the helper a relay
(`elapsed-return`) and its callers' comparisons sites.

**Elapsed times.** An elapsed time (`time.Since`, `x.Sub(y)`, `Date.now() - t0`, `performance.now() - t0`, their
`.Seconds()`, `.Milliseconds()` and `float64()` forms) is followed through assignments (tuples by column) and the
names it is assigned to: compared with a bound → `cost` (`upper-`, `lower-`, `band-elapsed`; `expect(took <
100).toBe(true)` and `expect(ms).toBeLessThan(…)` included); compared only by inequality with 0 → `order`; equal to
a value → misuse `exact-elapsed`; only reaching a log or a report call → `measure`; returned → relay; any other use
(appended, passed to an unknown call) → cost `elapsed-unknown`. An `if` on an elapsed time inside a poll loop whose
body fails is that loop's deadline (liveness).

| Class | Kinds (language) | Meaning | Refused when new |
|---|---|---|---|
| liveness | `select-timeout`, `deadline`, `context-timeout`, `io-deadline`, `timer`, `watchdog`, `eventually`, `count-poll` (Go); `option-timeout`, `poll-default`, `wait-timeout-arg`, `set-timeout`, `test-timeout-arg`, `hook-timeout-arg`, `option-testTimeout`, `deadline`, `race-timeout`, `count-poll`, `pass-option`, `pass-default`, `default-test-timeout`, `default-hook-timeout`, `default-expect-timeout` (TS); `cap` (gates) | a bound on waiting for something that must happen | yes, until declared |
| cost | `upper-elapsed`, `lower-elapsed`, `band-elapsed`, `elapsed-unknown` | an elapsed time compared with a bound | yes |
| misuse | `sleep`, `sleep-after`, `absence-by-silence`, `delayed-fault`, `timed-window`, `exact-elapsed`, `ticker`, `time-loop` (Go); `sleep`, `wait-for-timeout`, `delayed-action`, `interval-timer`, `timed-window` (TS) | real time used as a synchronization | yes |
| unattributed | the token (`time.Second`, `Date.now`, …); `relay-uncalled`, `time-alias`, `timers-namespace` | a time token no rule explains; a relay no call reaches; an import the census cannot follow | yes |
| fake | any kind inside a `synctest` bubble, a helper only bubbles call, or under `vi.useFakeTimers` | the clock is virtual | no |
| measure | `elapsed-logged`, `bench` | an elapsed time that only reaches a log or a report; a cost or misuse site inside a Go `Benchmark*` function (rule 2) | no |
| interval | `poll-interval`, `flush` | the step of a loop whose failing deadline is its own site (`link` names it); `setTimeout(…, 0)` | no |
| stub | `hang-stub` | a sleep of ten minutes or more standing for a hang | no |
| relay | `relay-*`, `elapsed-return` | a helper's site whose bound is a parameter, with at least one resolved call; its calls are the sites | no |
| order | `order` | an elapsed time compared only by inequality with 0 | no |
| data | `virtual`, `deadline-clear`, `deadline-now`, `marked` | a time value never waited on: a file that never reads the real clock (« the virtual proof »), `SetDeadline(time.Time{})` or `(time.Now())`, a line marked `clock-data: <why>` | no |

Proofs the never-refused classes need: an `interval` is a sleep whose loop holds a deadline comparison that fails the
test, linked to that deadline's site (a sleep in a loop that only mentions `time.Now()` is misuse); a `time.AfterFunc`
is classified by its body (a body that fails or cancels is a `watchdog`, liveness; anything else a `delayed-fault`,
misuse); a `time.After` arm whose body fails is liveness, a silent timer arm beside a failing arm is an absence by
silence, a silent arm beside only a `ctx.Done()` arm a cancellable sleep; a deadline `time.Now().Add(x)` assigned to
a name is liveness when the loop it bounds fails after it, a `timed-window` misuse when it exits silently.

**The virtual proof**, per file. A Go test file whose blanked text calls no real-clock primitive (no `time.Sleep`,
`After`, `Tick`, `NewTimer`, `NewTicker`, `AfterFunc`, `Now`, `Since`, `Until`, no context deadline, no `SetDeadline`,
no `Eventually`) cannot wait on the real clock itself: its durations are `data` (`virtual`), the values a test of a
pure function of time passes (a TTL compared with a fixed instant). A TypeScript file never gets this proof. The proof
is per file, so it can flip: a file that gains one `time.Now()` turns its `data` tokens into unattributed sites. That
flip is a classifier change confined to that file, and the lint names it (transfer rule T3, « The lint »); a duration
such a file hands to a product function that waits is a relay call, so it is a site whatever the proof says.

**The enclosing test.** Each site names the test that holds it: in Go the top-level `Test…` or `Fuzz…` function, in
TypeScript the title of the `test(…)` or `it(…)` whose body holds the line (parameters spread over several lines
included); a site in a helper, a hook, a `describe` body or a config has none. The table's subjects are checked
against that name (« How a site names its row »).

**Synthetic sites for runner defaults.** A runner default is a bound nobody wrote: when its config key is absent, the
census emits a site at the config's block — Vitest `default-test-timeout` 5 000 ms and `default-hook-timeout`
10 000 ms at `test: {` of `frontend/vite.config.ts`; Playwright `default-test-timeout` 30 000 ms and
`default-expect-timeout` 5 000 ms at `defineConfig(` of each Playwright config. They are liveness sites of slice TB1d;
declaring the key (with its marker) is how TB1d removes them. MR3's cause is one of them.

**Nesting.** Each TypeScript site inside a test gets its enclosing timeout: `test.setTimeout`, the `}, X)` argument,
the test's options, `describe.configure`, `vi.setConfig`, the config's top level (per `testMatch`, e.g. the netsim
config's 300 000 ms), else the runner's default; `test.slow()` multiplies it by 3. A Go site's is the smallest
`-timeout` of the `go test` commands in `mise.toml` (8 min today), else Go's 10 min.

**Freeze-tree numbers** (branch TB1 rebased on main `c2a1b3a9` plus the freeze set; 930 files scanned, 376 of them
holding a site; ≈ 7 s; `gates/TB1r/FREEZE.md`):

| Class | Go | Vitest | Playwright | Total |
|---|---|---|---|---|
| liveness | 364 | 157 | 595 | **1 116** |
| cost | 63 | 38 | 29 | **130** |
| misuse | 162 | 39 | 89 | **290** |
| unattributed | 225 | 10 | 31 | **266** |
| fake / measure / interval / stub / relay / order / data | 677 / 58 / 89 / 22 / 45 / 2 / 412 | 5 / 1 / 45 / 0 / 5 / 0 / 0 | 0 / 1 / 1 / 0 / 5 / 0 / 0 | 1 368 |

Refused classes: 1 802 sites, the ledger's content at the freeze. Among them: 5 synthetic runner defaults; 180 waits
on a runner's default (106 Playwright `expect.poll`, 74 Vitest `vi.waitFor`, `vi.waitUntil` or `expect.poll`); 425
calls of 42 relay helpers, test or product (`via`; 130 liveness, 53 misuse, 11 cost, the rest under fake clocks or
data), 25 of them calls into product functions; no relay without a resolved call; 60 bounds derived from a product
constant; 37 nesting violations (26 Playwright waits of 60 s and 5 of 30 s under the 30 s default test timeout, 3
Vitest waits of 5 s under the 5 s default, 2 Go waits of an hour under `-timeout 8m`, one Vitest wait of 10 min under
5 s). Liveness sites by enclosing test: 854 in 420 tests of 187 files, 262 outside any test (125 Go, 102 Playwright,
35 Vitest: helpers, hooks, `describe` bodies, and 7 in runner configs). Gate caps: 2 552 in 245 gates (639 in gates
without a green manifest; 10 rehearsed by FR1's `--rehearse`).

Top packages (liveness / cost / misuse / unattributed): `frontend/e2e` 475/25/43/27, `internal/transport/p2p`
181/19/87/69, `frontend/e2e/ux` 112/4/46/4, `internal/sidecar` 63/12/11/32, `frontend/src/ui` 48/1/2/0,
`internal/app` 33/2/10/12, `frontend/src/workspace` 33/6/17/2, `internal/invite` 25/2/16/24, `frontend/src/net`
23/2/14/3, `cmd/inkwell` 12/11/13/15, `internal/instance` 4/9/5/31.

Liveness values: 1 080 of the 1 116 sites carry a value, with only 39 distinct values (5 s ×191, 60 s ×162, 10 s
×143, 30 s ×134, 20 s ×107, 1 s ×102, 120 s ×55); the rest are named (`2*probeTimeout`, `reconnectBound`) or a relay's
parameter.

**Precision.** A seeded random sample of 30 sites (seed 20261222, `gates/TB1r/FREEZE.md`), read by hand: 28 right, 2
wrong, both fixed in the freeze set with a unit test first. One, a fake connection's *declaration* `func
(*deadlineBuffer) SetWriteDeadline(time.Time) error` taken as an I/O deadline (17 such sites): a method's
declaration is never a call. Two, a pacing sleep in a benchmark counted as misuse: rule 2 sends clock measurement to
benchmarks, so inside a Go `Benchmark*` function a cost or misuse site is `measure` (`bench`; 5 sites), a liveness
bound stays one.

The sites round 3 added were read by hand too: the 25 product calls are bounds a test hands to the product
(`EndChildren`'s grace, `WriteProgress`'s interval under fake clocks, `openCsv`'s race on the product's default
timeout, a conservative site); the default waits each wait on the runner's default and nothing else.

**TB1r (2026-12-22): the census runs on the CI image's Python.** The census and the lint run under Ubuntu noble's
Python 3.12 in the CI image (`.github/ci-image/Dockerfile`), not the workstation's: the census first called
`glob.translate` (Python 3.13+) to follow `import.meta.glob` patterns, and `lint:clock` failed on candidate run
51014053541 with `AttributeError: module 'glob' has no attribute 'translate'`. The census now carries `glob_regex`,
the same translation written out (`*` and `?` within one segment, a whole `**` segment over any number of segments,
`[...]` classes, hidden names) on its stated domain (normalized patterns, file paths: no empty segment). A truth table
recorded from `glob.translate(recursive=True, include_hidden=True)` (19 patterns x 26 edge-case paths) is checked on
every Python, 3.12 included, and proved equal to `glob.translate` where 3.13+ is present; the tree's 26 patterns over
its 931 frontend paths agree too, and 11 of 12 mutants die (the survivor is equivalent on the domain);
the ledger's sites are unchanged (only its census digest moves). The gate is `gates/TB1r.toml`, the same criteria as
`gates/TB1.toml`, which was frozen on branch TB1 only. Rejected: pinning a newer Python in the image for one script
(every other tooling script targets the image's 3.12), and a shim that adds `glob.translate` at import time (it would
hide the same mistake in the next script). The general guard, a minimum-version check of every tooling script against
the image's Python, is block PV1.

## What the lint guarantees

The lint guarantees, on every tree it runs on, that **no time token in the scope escapes a class**: a new bound is
either declared (a valid row, measured, its value equal at the site), in a never-refused class by a positive proof,
or counted against the ledger, which only shrinks except by a named transfer. It guarantees that a declared bound
nests under its enclosing timeout, that the test holding it (or the config, for a runner default) is among the
subjects it was measured on, and that the table's floors recompute from the evidence.

What it does **not** guarantee is a closed list; each item names why it is out and what bounds it:

1. **Waits on product constants inside product code.** `invite.AskTimeout` waited on inside `internal/invite` is a
   product timeout, not a test bound; the census sees the test's side only where the test passes a duration
   (« Bounds that travel ») or compares one.
2. **Durations handed to product methods.** Product relays are package functions and shared-module functions; a
   duration passed to a product *method* (`srv.Close(5*time.Second)`) is seen only as a token of the test's file —
   unattributed when the file reads the real clock, `data` under the virtual proof — and a bare TypeScript number
   passed to a method is not seen (item 3). A method that waits on it is not followed.
3. **Third-party waiting APIs that take a bare number** (a library's `retry(fn, 3000)`): the number has no time token,
   so only a `timeout:` key, a duration unit or a known primitive makes it a site.
4. **Files the census does not scan**: Svelte templates, shell, Python tooling, `.d.ts`; product files beyond the
   relays above.
5. **The virtual proof's asymmetry**: a Go test file with no real-clock call has its durations as `data`; the proof
   holds for what the file itself waits on, not for a product it calls by method (item 2). When the proof flips, T3
   makes the change visible and reviewed, and admits only the tokens the base already held.
6. **Shapes a line scanner cannot read** — a bound computed across statements and passed through a map, a closure
   stored and called later, reflection: the token-accounting invariant turns each such line into an `unattributed`
   site, so it is counted, not lost, but its class is the conservative one, not the true one.
7. **The statistics beyond their assumptions** (« The floor of a declared bound »): the order-statistic bound holds
   for exchangeable runs; Cantelli's bound below 999 runs uses the sample's mean and deviation, which a heavy tail can
   under-estimate; α is per subject test, not per suite, and the host and contention factors that keep the suite green
   are measured or named, not proven.
8. **A classifier change is reviewed, not proven.** Transfer rules T2 and T3 let a ledger grow when
   `scripts/clock_bounds.py` changes or a file's virtual proof flips; the census criterion's fixture and the unit
   tests pin each kind, and the review of that diff is the guarantee that the change sees more, not less.

## The declared-bounds table

`testdata/clock-bounds.json` (root `testdata/`, ignored by the Go tool; read by the lint only):

```json
{
  "schema": 1,
  "factors": {
    "contention": 2,
    "host": {
      "go": {"value": 1.0, "evidence": "testdata/clock-bounds/host-go.json"},
      "playwright": {"value": 1.31, "evidence": "testdata/clock-bounds/host-playwright.json"}
    }
  },
  "bounds": [
    {
      "id": "e2e-sync-converge",
      "what": "two instances show « Synchronisé » after a join or an edit",
      "value_ms": 60000,
      "floor_ms": 41917,
      "runs": 99,
      "subjects": [
        {"file": "frontend/e2e/sync.spec.ts", "test": "*"},
        {"file": "frontend/e2e/join.spec.ts", "test": "join by link shows Synchronisé"}
      ],
      "measured": {
        "image": "ghcr.io/oioio-space/inkwell-ci@sha256:<64 hex>",
        "cpus": 4,
        "memory_gb": 8,
        "date": "2026-12-28",
        "evidence": "testdata/clock-bounds/e2e-sync-converge.json"
      }
    },
    {
      "id": "ticket-expiry",
      "what": "a ticket is refused once its TTL has passed",
      "value_ms": 660000,
      "floor_ms": 601000,
      "runs": 999,
      "subjects": [{"file": "internal/invite/ttl_test.go", "test": "TestTicketExpiry"}],
      "derived": {"constant": "invite.TicketTTL", "value_ms": 600000},
      "measured": {"…": "as above"}
    }
  ]
}
```

**Evidence schema** (the file `measured.evidence` names; the lint recomputes from it): `{"schema": 1, "image",
"cpus", "runner": "go" | "vitest" | "playwright", "subjects": [{"file", "test", "command", "alone": [ms…], "package":
[ms…]}]}` — the raw durations of each subject, measured alone and inside its package's run.

Rules, checked by the lint (each a `lint-spec` case): `id` kebab-case and unique; `what` given; `value_ms` a positive
integer ≥ `floor_ms`; `floor_ms` equal to the floor the evidence gives; `runs` equal to the smallest series of the
evidence and ≥ 99; `subjects` the evidence's subjects, each a `{file, test}` with the file in the tree and `test` a
test name (Go's top-level `Test…`, a TypeScript test title) or `*` for every test of the file, and **every marked site
covered**: a subject has its file and either `*` or the site's enclosing test (a row shared by many tests lists each
one); `image` a pinned
`ghcr.io/oioio-space/inkwell-ci@sha256:` digest equal to `CI_IMAGE` of `.github/ci-image-pin.env` and to the
evidence's; 0 < `cpus` ≤ 4 (the runner's quota); `date` ISO; the runner's host factor present. The factors:
`contention` ≥ 2; each `host.<runner>` with an evidence of ≥ 21 local and ≥ 21 CI runs of one subject and the CI run's
id, its value ≥ the ratio it gives (rounded up to the hundredth).

A consequence, stated: bumping the image pin invalidates every row until it is re-measured on the new image (the
harness re-runs all rows, « Measuring on the CI image »); the pin changed twice in 20 days (CI4a, CI5), so a bump
carries its re-measure, budgeted as one exclusive night.

**How a site names its row**: a comment `clock-bound: <id>` on the site's line, or on the declaration of the constant
the site uses (`const peerWait = 30 * time.Second // clock-bound: peer-wait`; `export const SYNC_WAIT = 60_000; //
clock-bound: e2e-sync-converge`), resolved by name within the language. The site's bound must equal `value_ms`, as
`protocol/limits_test.go` keeps `limits.json` and `limits.go` equal: the value lives in code for the reader and in
the table for the proof, and the lint keeps them one. Three shapes have their own equality:

- **count-poll**: the bound is count × step (`for i := 0; i < 50; i++ { … time.Sleep(10 * time.Millisecond) }` is
  500 ms); the marker sits on the step's line.
- **derived**: a product constant plus slack (`invite.TicketTTL + time.Minute`): the row has `derived: {constant,
  value_ms}`; the lint resolves the constant in product code and refuses the row if it differs, and the site's bound
  is the constant plus the literal.
- **non-literal**: a bound through a name (`wait`, `closeWait`) resolves to its declaration, which carries the
  marker; a bound that is a helper's parameter is declared at each call (`via`), never inside the helper.

**Where a marked site sits.** A row is measured on tests, so a marked site must sit in a test the evidence measured.
A marked site outside any test is refused — « the site is outside a test: a declared bound sits in a test or a runner
config; a helper takes its bound as a parameter, declared at each call » — except in a runner config, whose sites
(Vitest's `testTimeout`, Playwright's `expect.timeout`) bound every test it runs and need a `*` subject. The 262
liveness sites outside a test today (helpers, hooks, `describe` bodies) are made parameters of their helper, moved
into the test, or lifted into a runner config (a hook's `test.setTimeout`) by TB1c and TB1d.

A marker on a site that is not liveness is refused (a cost is asserted by counts, a misuse removed). `clock-data:
<why>` marks a time value that is data; on a site it is refused.

**The ledger** `testdata/clock-bounds-legacy.json` (`{"schema": 1, "census": <sha256 of scripts/clock_bounds.py>,
"sites": [{"file", "lang", "class", "kind", "expr", "count", "block", "reason"?}]}`) lists today's undeclared sites of
the refused classes, grouped by file, language, class, kind and bound expression, each with the slice that removes it.
Groups, not lines: a line move or a function rename does not reopen a site; a changed bound expression does (touching
a bound means declaring it). The digest ties the ledger to the classifier that wrote it: a classifier change rewrites
the ledger (`--write-ledger`) in the same diff.

## The floor of a declared bound

**Target.** U bounds one subject test: under the conditions it was measured in, the next run of that test exceeds U
with probability at most **α = 10⁻³ per subject test per run**. α is per test, not per row: a row shared by k tests is
measured on each, U is the largest of their bounds, and the row covers each test at α.

**The suite budget, stated.** A CI run executes every subject once. 420 tests hold a liveness site today, so at U
itself the union bound gives ≈ 420 × 10⁻³ ≈ 0.4 expected clock failures per run (≈ 34 % of runs with one, if
independent): **U alone does not keep CI green**. The factors do: the floor is U × h × c, and at twice U Cantelli's
inequality, applied to the same sample (2U − μ = μ + 2λσ, so λ' = μ/σ + 2λ ≥ 2λ and 1 / (1 + λ'²)), gives ≤ 2.5 × 10⁻⁴ per test, ≈ 0.1 per
run over 420 tests, before h; but that figure rests on the same moment estimates as U and is not distribution-free.
A suite-level α of 10⁻³ distribution-free would need each test at α / 420 (Bonferroni), that is the largest of
≈ 420 000 runs per test, or Cantelli's λ ≈ 648, which no budget holds. So the plan states it plainly: **the
distribution-free guarantee is per test; the suite stays green on the measured h and the named c, and a clock-caused
red on CI is a defect**, its row re-measured and its cause found (rule 6), never a retry.

**U, distribution-free.** Each subject's durations are measured in two contexts, alone and inside its package's run
(`-count=N` over the package; the whole Playwright project), and U is the largest of the per-series bounds:

- **N ≥ 999 runs: U = the largest observation.** For exchangeable runs, the next run exceeds the largest of N with
  probability exactly 1 / (N + 1) (the rank of the next run among N + 1 is uniform; Wilks' distribution-free tolerance
  bound); 999 runs give 10⁻³, with no assumption on the shape of the distribution.
- **99 ≤ N < 999: U = max(largest, μ + λσ), λ = √((1 − α) / α) ≈ 31.6** (Cantelli's one-sided inequality: P(X − μ ≥
  λσ) ≤ 1 / (1 + λ²) = α, for any distribution with finite variance). The mean and deviation are estimated from the
  sample, so this is an estimate, not a guarantee (« What the lint guarantees »); it is the price of long subjects.

**h, the host-to-runner factor, measured.** The harness runs on the development host inside the CI image under the
runner's quota (`podman --cpus=4 --memory=8g`); a quota caps the share, not the per-core speed. Per runner (Go,
Vitest, Playwright), one subject is run ≥ 21 times locally and ≥ 21 times in a CI candidate run (its run id kept): h =
max(1, median CI / median local). WC1h § 6 says the host's clean run bounds, but does not equal, CI's rate; E2E4a3
measured one runner 1.27× slower than another; h puts that number in the table instead of in prose.

**c, the contention term, named: c ≥ 2.** The measured contexts do not reproduce `go test -p 4` running packages in
parallel on the same 4 vCPU, nor the parallel mise tasks of `ci:checks:image` beside it; a second CPU-bound job on the
same cores halves a CPU-bound wait's share. c = 2 stands for that, written once in `factors.contention`; the lint
refuses less.

**The floor**: `floor_ms = ⌈U × h × c⌉`; for a derived row `floor_ms = const + ⌈max(0, U − const) × h × c⌉` (the
factors apply to the slack the test adds to the product's constant, not to the constant). `value_ms ≥ floor_ms`; a
row may take more (a shared value), never less.

**The alternative weighed: fixed generous tiers.** Kubernetes' `wait.ForeverTestTimeout` (30 s, « effectively
forever ») and Chromium's `TestTimeouts` (tiny, action, action_max, launcher, scaled by a sanitizer multiplier) give
every wait one of a few generous values; go.dev/issue/61266 fixed a flaky ⅓ s bound by raising it to 10 s (CL 508695,
closed 2023-07-11, no later flake), and go.dev/issue/57594 replaced an arbitrary 1 s by a channel that never becomes
ready. Tiers are simple and work when they are far above the true duration. Measured floors win here for three
reasons: the project's waits span 3 s to 10 min, so a tier either sits far above a short wait (a hang reported
minutes late, a long CI run when a test is truly broken) or too close to a long one (E2E4a's shards, WC1h's 18 s
p99); a tier is still a number nobody checked against this image (the eleven blocks of « Need » each had one); and
the measurement is what proves a tier holds, so the table keeps tiers as values (`value_ms` may be a shared round
value above several floors) with the proof beside them.

## Measuring on the CI image

What exists: WC1h ran `StoppedRendererRetry` 500 times in the CI image under rootless Podman
(`docs/plans/2026-12-21-wc1h-retry-after-resume.md` § 6, runs CI 1 and CI 2): the image of `.github/ci-image-pin.env`
(Ubuntu 24.04.5, Go from the host's toolchain and module cache, read-only), the job's options (`--privileged --init
--ipc=host`), the runner's size (`--cpus=4 --memory=8g`: the public repository's `ubuntu-24.04` runner has 4 vCPU and
16 GB, the project's cap is 8 GB), entry point extracted from `scripts/wc1-ci-image.sh`.

The harness (slice **TB1c**, `scripts/clock_p99.py`) generalizes that run: `podman run` with the same options, then
each subject N times alone and N times inside its package's run with CI's flags, reading each run's duration from the
runner's own report (`go test -json` `Elapsed` of the named test or subtest, Vitest's JSON reporter `duration`,
Playwright's JSON reporter `duration` of the test or of a `test.step`); it writes the evidence file and prints the row
(U, the factors, the floor). The duration of the whole subject bounds every wait inside it from above, so the row is
conservative without instrumenting the wait. It runs through `scripts/heavy.sh --exclusive` on a machine at rest.

**Measurement budget.** A Go subject of ≈ 2 s at N = 999 in two contexts is ≈ 70 min; Go rows take the
order-statistic bound. A Playwright subject of 30–60 s at N = 999 would take days, so e2e rows take N = 99 with
Cantelli (≈ 2–3 h per subject in two contexts), and a long test is measured through the `test.step` (or Go subtest)
that holds the wait, which is shorter. Each slice measures within **one exclusive night per sub-block** (≈ 8 h); a
row whose subjects do not fit is split. The host factor is one candidate run per runner. An image bump re-measures
every row (one night at today's row count).

## The lint

`scripts/clock_lint.py --check [--root DIR] [--base-ledger PATH|none] [--changed FILES]`, `--write-ledger` (it
imports the census, `scripts/clock_bounds.py`, and never changes it); task
`mise run lint:clock`, in `pregate` and in `ci:checks:image` (so in `ci:core`, the push, and the CI's container job).
**Bases**: those `scripts/guard-bases.sh` prints (main or origin/main, and `HEAD~1` on main, so the last commit on main
is judged too; fail-closed when shallow or when neither branch exists); each base's ledger is read with `git show
<base>:testdata/clock-bounds-legacy.json` and its changed files with `git diff --name-only <base>` plus untracked
files; any git error fails closed. A base that has neither the ledger nor the table predates TB1: the lint prints «
predates the ledger » and the ratchet starts with this tree. Exit 0 or 1, one line per problem, `path:line: …` or
`testdata/clock-bounds*.json: …`. ≈ 5 s on the tree.

| Input | Verdict |
|---|---|
| a site of class `fake`, `measure`, `interval`, `stub`, `relay`, `order` or `data`; a gate cap | pass (gate caps are FR1's) |
| a liveness site whose marker (its line or its declaration's) names a valid row, its bound (count × step; constant + slack) equal to `value_ms`, its file among the row's subjects, under its enclosing timeout | pass |
| a liveness, cost, misuse or unattributed site with no marker (a relay call and a runner default included), counted within its ledger group | pass |
| the same, past its ledger group's count (a new site) | refused at `file:line`: liveness → « declare it », cost → « counts or testing/synctest », misuse → « a signal or a fake clock », unattributed → « a site the census knows, or `clock-data: <why>` » |
| a ledger group whose count exceeds the sites found | refused: « remove the migrated entries » |
| a ledger group that grew against a base's ledger | refused: « the ledger only shrinks », except by a transfer rule (T1, T2, T3) |
| a ledger entry whose block is not its slice (class × language; numbered sub-blocks allowed) | refused |
| a ledger whose `census` digest is not this `scripts/clock_bounds.py`'s | refused: « rewrite it with --write-ledger » |
| a marker naming no row; a marked bound different from its row; a marker on a non-liveness site; a derived row whose constant changed; a marked bound at or above its enclosing timeout | refused |
| a marked site whose file and enclosing test no subject covers (`{file, "*"}` or `{file, test}`) | refused, naming the test |
| a marked site outside any test, not in a runner config | refused: « the site is outside a test » (a helper takes its bound as a parameter) |
| `clock-data:` on a site | refused |
| a row or a factor breaking a table rule (id, what, value, floor, runs, subjects, image, pin, cpus, date, evidence, host, contention) | refused, naming the row and the field |
| `guard-bases.sh` fails, a git call fails | refused (fail closed) |

**The transfer rules** (the slices convert sites; the census grows). A ledger group may grow against a base only by
one of three named transfers, each with a `reason` in its entry; any other growth, of any class, is refused:

- **T1, a conversion** (liveness only): a liveness group grows when the cost and misuse groups of the same file
  shrink against that base by at least as much (a sleep that becomes a wait on a signal with a timeout; a timed cost
  that becomes a wait under a deadline).
- **T2, a classifier change** (any refused class: liveness, cost, misuse, unattributed): the base's ledger digest
  differs (this diff changes `scripts/clock_bounds.py`), and the group's file is not in the diff's changed files (the
  census now sees an old site; it did not appear with new code).
- **T3, a flipped virtual proof** (unattributed only): the group's file did not read the real clock at the base (the
  lint reads it with `git show <base>:<path>` and applies the virtual proof), so its durations were `data` there; a
  change that adds a clock read turns them into unattributed sites, which the diff must then carry with a reason.
  The growth is **capped at the tokens that flipped**: the lint classifies the base content as if it read the clock
  (`census(root, as_real={path: base text})`, one more census, run only when a base has a T3 candidate) and each
  group may grow up to that count, no further, so a new duration added in the same diff is refused, not carried along
  with the old ones. Without a reason, past the cap, or when the file already read the real clock at the base, the
  growth is refused.

Each is a `lint-spec` case: `transfer-conversion`, `transfer-no-reason`, `transfer-unbalanced` (T1);
`transfer-classifier`, `transfer-classifier-reason` (a misuse group, so T2 is not liveness-only),
`transfer-classifier-changed-file` (T2); `git-t3-flip`, `git-t3-no-reason`, `git-t3-new-token` (a flipped file that
also gains a token: refused, « up to 1 at the base »), `git-t3-real-at-base` (T3, on real git fixtures).

Biome already has `noPlaywrightWaitForTimeout` (`biomejs.dev/linter/rules/no-playwright-wait-for-timeout`): slice
TB1g turns it on once its 62 sites are gone, so the editor shows the refusal too.

## Slices

Each slice is a block of `PROGRESS.md` with its own gate, written when it starts; each removes its ledger entries, so
`lint:clock` proves it is complete, and the transfer rule lets its conversions hand liveness sites to TB1c or TB1d. A
slice may split into numbered sub-blocks (TB1d1, TB1d2) by package; a site never moves to another class's slice.
Order: the open defect first, then the classes that flake, then the declarations, which need the harness.

- **TB1** (this gate): the rule in `docs/engineering-principles.md`, the census tool, the lint (`scripts/clock_lint.py`), the table (empty, with its
  factors), the ledger (1 802 sites), `lint:clock` in `pregate` and `ci:checks:image`, `test:py` running the census's
  tests.
- **TB1a** (Go cost, 63 sites in 28 files; absorbs TC2): `internal/transport/p2p` 19, `internal/sidecar` 12,
  `cmd/inkwell` 11, `internal/instance` 9, `internal/typst` 6, others. TC2's `TestManifestRewriteCost` asserts bytes
  rewritten per write, its clock kept as a benchmark; delay semantics (`instance`'s backoff bands) move into `synctest`
  bubbles; a bound whose intent is « does not hang » becomes a wait under a deadline, handed to TB1c by T1.
- **TB1b** (TypeScript cost, 67 sites in 26 files): `frontend/e2e` 25, `frontend/src/editor/csv` 15,
  `frontend/src/history` 8; `syncIndicator.cost.test.ts` by counts; `INKWELL_PERF`-guarded timings move to the bench
  suite (`frontend/bench`); the e2e timings (`fm1b5`, `openWith`, `ex0c2`) become measurements reported to OBS1, with
  a declared liveness wait where the test needs one (T1).
- **TB1c** (the harness, then Go liveness and unattributed, 589 sites in 128 files: 364 liveness, 225 unattributed):
  `scripts/clock_p99.py` and the Go host factor first; then shared Go rows declared and used by
  `internal/transport/p2p` (250), `internal/sidecar` (95), `internal/invite` (49), `internal/app` (45),
  `internal/instance` (35) and the rest, relay helpers declared at their calls, the 125 Go liveness sites outside a
  test made parameters of their helper; the unattributed sites become sites
  the census knows or `clock-data`; split TB1c1 (the harness, with the **Python runner first**: the cheapest to
  measure and the one TB2b and TB2c need before any Python test may carry a bound, 2026-12-29,
  `docs/plans/2026-12-29-tb1c1-clock-harness.md`), TB1c2 (the Go runner and the first Go package)…
- **TB1d** (TypeScript liveness and unattributed, 793 sites in 139 files: 752 liveness including the 5 runner
  defaults and the 180 waits on a runner's default, 41 unattributed): first the configs — Vitest's `testTimeout` and `hookTimeout`, Playwright's `timeout`
  and `expect.timeout` declared, MR3's cause — and the Playwright host factor; then shared bounds in one module per
  runner (`frontend/e2e/bounds.ts`, a Vitest one), the 37 nesting violations resolved (a wait shortened or its test's
  timeout raised by a declared row), the 137 TypeScript liveness sites outside a test made parameters, moved into
their test or lifted into a config, then `frontend/e2e` (502), `frontend/e2e/ux` (116), `frontend/src/ui` (48); split TB1d1 (configs and
  Vitest) and TB1d2… (Playwright).
- **TB1e** (Go misuse, 162 sites in 67 files): `internal/transport/p2p` 87, `internal/invite` 16, `cmd/inkwell` 13; sleeps become waits
  on a signal or `synctest`; the 35 absences by silence get an explicit signal (principle 5); the 7 delayed faults are
  injected at a named state (WC1h's rule); conversions hand their new waits to TB1c by T1.
- **TB1f** (Vitest misuse, 39 sites in 21 files): `frontend/src/workspace` 17, `frontend/src/net` 14;
  `vi.useFakeTimers` or an awaited signal.
- **TB1g** (Playwright misuse, 89 sites in 20 files): the 62 `waitForTimeout` become web-first assertions, the sleeps
  and timed windows waits on a state; then Biome's `noPlaywrightWaitForTimeout` is turned on.

Out of the census, filed elsewhere: the netsim judge's timing bounds (audit zone 6, NC2b), `go test -timeout` flags
in mise tasks (the binary's bound, under FR1's caps; read here only as the Go nesting bound). The Python tooling
tests entered the census with TB2a (2026-12-29, `docs/plans/2026-12-29-tb2a-clock-census-python.md`): slices **TB2b** (Python cost
and misuse) and **TB2c** (Python liveness and unattributed), the same rule, `lang: "py"` in the ledger.

## Rejected alternatives

- **Raise the timeouts everywhere, or a global scale factor** (Go's `GO_TEST_TIMEOUT_SCALE`, Chromium's sanitizer
  multiplier): a scale fixes the symptom for every test at once and says nothing about which bound was wrong; a cost
  asserted by the clock stays flaky at any scale; the golden rule forbids it. Fixed generous tiers, its principled
  form, are weighed in « The floor of a declared bound ».
- **p99 × a fixed margin** (this plan's first draft): a p99 from 100 runs rests on one tail observation and states no
  failure probability; the order statistic and Cantelli's bound state one, and the factors are measured or named.
- **Generated constants from the table** (a Go file and a TS module written by a generator): one more generator and
  a cross-tree import from `frontend/` into the Go tree (a Vite resolve change, the FM1b-1 trap); the marker and the
  equality check give the same single owner, as `limits.json` does, with nothing generated.
- **A runtime reader** (`testclock.Get(t, "id")` reading the JSON): a failure mode at run time in every test, and
  the value invisible where it is used.
- **Retry flaky tests** (`retries`, `-count` until green, Google's auto-rerun): hides the cause (E2E3 lists specs that
  pass only on retry); rule 3 removes the cause.
- **A per-line allowlist** (`file:line`): every edit above a site reopens it; groups by bound expression survive
  moves and still reopen a changed bound.
- **A Go `go/ast` analyzer for the Go half** (as `tools/archexec`): exact scopes, but two classifiers for one rule
  (the TypeScript half needs its own) and a compile step in `pregate`; the token-accounting invariant gives the line
  scanner what matters, that nothing is lost, and the gate's `census` criterion pins every kind.
- **Measure on the development machine alone**: it is not CI (WebKitGTK 2.54 against 2.52, 1.27× runner spread,
  E2E4a3); the CI image under its quota is the reference WC1h used, and h carries the rest.
- **Measure on GitHub runners directly**: each run is a candidate CI run (minutes of queue, one runner per job, no
  exclusive machine), and 999 runs per subject do not fit; one candidate run per runner measures h instead.

## Sources

- Go blog, « Testing Time (and other asynchronicities) »: tests that use real time are slow or flaky; use a fake
  clock — https://go.dev/blog/testing-time ; « Go 1.24 synctest » — https://go.dev/blog/synctest ;
  `testing/synctest` (GA since Go 1.25; bubble clock advances only when every goroutine is durably blocked) —
  https://pkg.go.dev/testing/synctest
- Go issue tracker: `time.TestReset`'s hard-coded ≈ ⅓ s upper bound flaked on a loaded builder, raised to 10 s by CL
  508695, closed 2023-07-11 — https://go.dev/issue/61266 ; `ExampleWithTimeout`'s arbitrary 1 s replaced by a channel
  that never becomes ready (CL 460999) — https://go.dev/issue/57594 ; `GO_TEST_TIMEOUT_SCALE` for slow builders, 2×
  chosen — https://go.dev/issue/45216 , https://go.dev/issue/51443 ; `T.Deadline` (Go 1.15) —
  https://go.dev/issue/28135
- Kubernetes, « Flaky tests » (SIG Testing): « Don't use overly tight deadlines (but not overly broad either) »,
  « Do not expect actions to happen instantaneously or after a fixed delay », poll for `wait.ForeverTestTimeout`
  instead of a fixed delay — https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md ;
  `wait.ForeverTestTimeout` (30 s) — https://pkg.go.dev/k8s.io/apimachinery/pkg/util/wait
- Chromium `TestTimeouts` (tiny ≤ action ≤ action_max ≤ launcher, enforced by `CHECK_LE`; sanitizer multiplier) —
  https://chromium.googlesource.com/chromium/src/+/main/base/test/test_timeouts.cc
- Order statistics and distribution-free tolerance bounds: NIST/SEMATECH e-Handbook of Statistical Methods, § 7.2.6.4
  « Tolerance intervals based on the largest and smallest observations » —
  https://itl.nist.gov/div898/handbook/prc/section2/prc264.htm ; Hahn, Meeker, Escobar, *Statistical Intervals*, 2nd
  ed., ch. 5 and app. G (distribution-free intervals from order statistics); S. S. Wilks, « Determination of sample
  sizes for setting tolerance limits », *Ann. Math. Statist.* 12 (1941)
- Cantelli's (one-sided Chebyshev) inequality, P(X − μ ≥ λσ) ≤ 1 / (1 + λ²), sharp —
  https://en.wikipedia.org/wiki/Cantelli%27s_inequality , https://mathworld.wolfram.com/One-SidedChebyshevInequality.html
- Playwright timeouts (test 30 s, expect 5 s, `expect.poll` default 5 s; `toPass` default 0, bounded by the test timeout, key `expect.toPass.timeout`; `test.slow()` triples)
  — https://playwright.dev/docs/test-timeouts , https://playwright.dev/docs/test-assertions ; Biome
  `noPlaywrightWaitForTimeout` — https://biomejs.dev/linter/rules/no-playwright-wait-for-timeout ; Checkly, « Why you
  should never use page.waitForTimeout() » — https://www.checklyhq.com/blog/never-use-page-waitfortimeout
- Vitest: `testTimeout` 5 000 ms and `hookTimeout` 10 000 ms by default — https://vitest.dev/config/testtimeout ,
  https://vitest.dev/config/hooktimeout ; fake timers (`vi.useFakeTimers`, `vi.waitFor` advances them) —
  https://vitest.dev/guide/mocking/timers ; `vi.waitFor` and `vi.waitUntil` (timeout 1 000 ms, interval 50 ms by
  default) — https://vitest.dev/api/vi#vi-waitfor ; `expect.poll` (same defaults) —
  https://vitest.dev/api/expect#poll ; source: `packages/vitest/src/integrations/wait.ts` and
  `packages/vitest/src/integrations/chai/poll.ts` (`interval = 50, timeout = 1000`)
- Fuchsia testing best practices (fake clocks for time-dependent tests; no sleep; run a flake-prone test 100-1000
  times before merging) —
  https://fuchsia.googlesource.com/fuchsia/+show/e669633b7e3f70baf97732fccdfa43f4de4ce64d/docs/contribute/testing/best-practices.md
- Google Testing Blog, flaky tests at Google (2016; reruns as mitigation, not cure) —
  https://testing.googleblog.com/2016/05/ ; « Test Flakiness – One of the main challenges » (2020) —
  https://testing.googleblog.com/2020/12/test-flakiness-one-of-main-challenges.html
- Project: `docs/plans/2026-12-21-patchwork-audit.md` § 4.4; `docs/plans/2026-12-21-fr1-freeze-rehearsal.md` § 4.6
  (branch FR1, `7b98591c`); `docs/plans/2026-12-21-wc1h-retry-after-resume.md` § 6 (branch WC1h, `91227347`);
  `docs/plans/2026-11-16-tc1-fold-cost-by-counts.md`; `protocol/testdata/limits.json` and `protocol/limits_test.go`;
  `scripts/guard-bases.sh`.
