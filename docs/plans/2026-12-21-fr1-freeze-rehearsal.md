# FR1: rehearse a gate on its base and on a witness before freezing it

Date: 2026-12-21 (revised after the blind Codex review and the blind Opus review, appendix B). Status: specification
(step 1); no runner, hook or test code in this block yet. Tier: standard (tooling that decides whether every later
gate may be frozen). Gate: `gates/FR1.toml`; fixtures: `gates/inventories/FR1.toml`, pinned by SHA-256 in the gate
(`gates/FR1/*` is git-ignored by `.gitignore:61` and emptied by every gate run; `gates/inventories/` is SB2's home for
data frozen with a gate, decision D7, `.gitignore:63-65`).

## 1. Problem and evidence

The patchwork audit of 2026-12-21 (§§ 1, 2.1, 4.1; integrator's scratch, `patchwork-audit-report.md`) counts 47
gates that supersede another; in 25 of them the superseded gate could never pass on a correct tree. The rule « run
every criterion verbatim before freezing » lives only as prose in `gates/<lot>/FREEZE.md` (34 files); no tool checks it,
and the static rules G-1 to G-4 of `scripts/gate.py` were each added after one incident.

Section 3 reconstructs each of the 25 from its sources (the superseding gate's header, the frozen toml read with
`git show <rev>:gates/<old>.toml`, the supersession commit message, `FREEZE.md`). What the mechanism of § 4 catches
**by machine, before the freeze**, with the default witness obligations (§ 4.4):

- the **base half** (the gate on its frozen tree, without the code): **6** (FM1b-2c2, WC1gr, DEP4r, DEP4p, DEP4s,
  E2E4f2b);
- the **witness half** (the gate on the block's prototype, for every pass or red criterion capped at ≤ 600 s): **11 and a
  half** (DEP3r, E2E3er, EX0c3r, EX0c3s, EX0c3t, FM1b-4f3b2, FM1b-6b2, I18N1ar, I18N1br, PQ1f1b, UX1-0ar, and
  CI4ar's `build-workflow` half);
- so **17 and a half of 25** by default. **3 and a half more** sit in criteria capped above 600 s, which the gate may
  defer (CI3lr `reuse` 900 s, PQ1d2c4br `ask-e2e` 660 s, FM1ar `code-mutants` 1 200 s, CI4ar's `image-smoke` half
  1 440 s): caught only when the integrator witnesses them anyway; FM1ar also by the shape rule (§ 4.6), which is
  prose for review, not a machine check;
- **4 stay out of reach** at freeze time: CI3gr and CI4br (GitHub-runner and `go test -coverpkg` behaviour seen only in
  a CI run), CI3er (a `gate-guard` requirement triggered by overrides the code writes later; `pregate` has run
  `gate.py --base-guard` since 04a27827, 2026-11-14, and still sees it only then), ED1r (a design defect found by
  review; I18N1ar's second defect is of that kind too).

Five of the witness defects were replayed on 2026-12-21 against the historical trees, each with its successor as
control, and five known-good gates gave no false finding (§ 5).

## 2. Research: what others do before relying on a test specification

- **TDD, see it fail for the right reason, then pass.** A new test is run before the code to watch it fail, and the
  failure message is checked; then it is run against code that should satisfy it
  ([Fowler, TestDrivenDevelopment](https://martinfowler.com/bliki/TestDrivenDevelopment.html)). A gate is a test
  of the block: base rehearsal is the first half, the witness the second. The draft had only the first.
- **Pre-registration: outcome-neutral positive controls and pilot data.** Registered Reports freeze the protocol at
  Stage 1, but require prespecified outcome-neutral checks (positive controls, quality checks) showing the method can
  test the hypothesis at all, and accept pilot data as proof of feasibility
  ([Nature Human Behaviour guidelines](https://media.nature.com/original/nature-cms/uploads/ckeditor/attachments/4127/RegisteredReportsGuidelines_NatureHumanBehaviour.pdf),
  [PNAS Nexus guidelines](https://academic.oup.com/pnasnexus/pages/registered-reports-guidelines),
  [AMPPS](https://www.psychologicalscience.org/publications/ampps/registered-report-guidelines)). The 25 defects
  are failures of exactly that check: the frozen method could not yield a pass. The witness is the pilot; base
  criteria expected green are the positive controls.
- **Vacuous selection is an error, not a pass.** pytest exits 5 when no test is collected
  ([pytest exit codes](https://docs.pytest.org/en/stable/reference/exit-codes.html)); `go test -run` that matches
  nothing exits 0 with `[no tests to run]`, which a Go proposal calls easy to miss
  ([golang/go#64500](https://golang.org/issue/64500)); Playwright errors on « No tests found » unless
  `--pass-with-no-tests` ([Playwright CLI](https://playwright.dev/docs/test-cli)). PQ1d2c4b's `--grep '^ASK-1'`
  selected nothing (`playwright test --list` showed 0): only a tree where ASK-1 exists shows it.
- **Timeouts follow measured durations.** Bazel classes tests by size and timeout and offers
  `--test_verbose_timeout_warnings` to flag a timeout far from the measured run, advising timeouts « as tight as
  possible without causing flakiness » ([Bazel test encyclopedia](https://bazel.build/reference/test-encyclopedia)).
  The project's measured precedents: E2E3er 1.6 x, ED1 at least 2 x, WC1g 1.2 x (1 335 s against 1 600 s).
- **Flakes need repetition, not one run.** Google reports that a binary result of a single run is unreliable when
  tests are non-hermetic ([Flaky Tests at Google](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html);
  [SWE at Google ch. 14](https://abseil.io/resources/swe-book/html/ch14.html)). A one-shot rehearsal is therefore
  not a flake detector (§ 6).
- **Where to enforce.** A git pre-commit hook is bypassed by `--no-verify`
  ([githooks](https://git-scm.com/docs/githooks)); enforcement belongs on the side the author cannot skip. Here that
  is the gate runner, executed from the merge-base by `scripts/gate.sh` (the pattern of G-1 to G-4).
- **External behaviour the oracles assumed.** Go 1.22 reports coverage for packages without test files covered by
  `-coverpkg` ([Go 1.22 release notes](https://go.dev/doc/go1.22)), which CI4b's equality did not admit.

## 3. The 25 superseded gates, source by source

Columns: superseded gate (frozen at), superseding gate (commit), the criterion that could never pass and why (quoted
facts from the header and commit), kind (§ 4.1), what catches it before the freeze.

| Old @ freeze | New @ commit | Criterion and cause | Kind | Caught by |
|---|---|---|---|---|
| CI3e @ e1ac12e7 | CI3er @ da2f18b9 | No criterion: the base guard. `gate-guard.py` requires each override's decision document in `raw_results` (`scripts/gate-guard.py:259`); CI3e listed only `gates/CI3e/*`, and the overrides citing the plan were written with the code | K8 runner metadata | not at freeze (no override exists yet); `pregate`'s `gate.py --base-guard` (since 04a27827, 2026-11-14) at the first push after the overrides exist, as before FR1 |
| CI3g @ 1213957e | CI3gr @ 5ff59f6a | `github` required a « Cache saved with key: mise-v2- » line in ci, ci-e2e-1 and netsim; GitHub lets one job per key save (run 46525944135) | K6 external behaviour, CI only | only a CI run of the witness |
| CI3l @ ce5d840b | CI3lr @ 1c444890 | `reuse` watched fe:check's dependency tasks (fe:bindings parses every Go package) and the session's `.claude/`, `.remember/` reads | K5 oracle vs implementation | witness if not deferred (`reuse` 900 s) [FR1] |
| CI4a @ e54ef78d | CI4ar @ fe816560 | `build-workflow`'s ordered search ran over the whole workflow (`on.paths` first); `image-smoke` required dbus-user-session absent, but GTK4 depends on it | K5 | witness: `build-workflow` (30 s); `image-smoke` (1 440 s) if not deferred [FR1] |
| CI4b @ a2ab83f8 | CI4br @ 3e8da3dc | `github`'s package equality refused test-less packages that `-coverpkg` reports passing since Go 1.22 (run 46982001208) | K6, CI only | only a CI run of the witness |
| DEP3 @ 493ab9e5 | DEP3r @ 9c6a17c5 | `lockfile`'s « unrelated line » filter flagged the integrity line of ws's own entry | K5 | witness: **replayed**, § 5 |
| DEP4 @ 03160199 | DEP4r @ 00396f51 | `tests` ran `-race` under go test's default 10 min timeout; `internal/transport/p2p` takes 604 s on main without the bump | K3 invocation differs from the project's | base: expected pass, red (`panic: test timed out`) |
| DEP4r @ 00396f51 | DEP4p, DEP4s @ e974030b | `bench` capped 1200 s « copied from OBS1 without measuring »; the session takes ~25 min | K4 cap below the workload | base: expected pass, killed at its cap; the cap rule (§ 4.5). One rehearsal of DEP4 at 03160199 shows both DEP4 defects |
| E2E3e @ 5f4a7f0e | E2E3er @ 93e918fd | `go-p2p`'s full run capped 480 s; it takes 562 s on main. At the base `set -eu` stops before it (the named OB-6 run fails first), so base rehearsal never times it | K4 hidden by K7 | witness: `go-p2p`'s caps sum to 600 s, so it is witnessed, and the 480 s cap kills the full run there; the shape rule would also expose it on the base |
| E2E4f2 @ de5788f7 | E2E4f2b @ d2f617bf | `e2e-webkit` carried `exclusive = true`; its command never takes the heavy.sh exclusive lock, so the runner fails it even with 9/9 tests green | K2 runner flag vs command | base: the runner's own `problem`, whatever the exit |
| ED1 @ fe5e76c8 | ED1r @ 49ce5750 | ED1-T13's title required the member's name in the homonym suffix; member lists differ per device, so trees diverge (second code review) | K9 design defect | review only |
| EX0c3 @ 238053d6 | EX0c3r @ 3076b6ad | `mechanical`'s NAMED list lacked three test edits the new contract needs, while `no-hard-locations` forbids `formatLanguage`: the two could never both pass | K5 | witness: **replayed**, § 5 |
| EX0c3r @ 3076b6ad | EX0c3s @ c7dc8816 | `fileType` edits in two StatusBar tests and C-7's fixture line missing from NAMED | K5 | witness |
| EX0c3s @ c7dc8816 | EX0c3t @ 99ff3f92 | mountBar's `lang = TYPST` default turns an explicit PLAIN (undefined) into Typst; found with 11 of 12 green | K5 | witness (complete) |
| FM1a @ e0ba7eb5 | FM1ar @ fd65abac | `code-mutants` copied only `frontend/`; the unmutated control run was red because suites read `../../../internal/...` | K7 harness red hidden by expected red | deferrable (1 200 s): witness if not deferred (the control run is red there); shape rule (control as its own criterion, green on base); a loose `red_because` does not catch it [FR1] |
| FM1b-2c @ 1df3f743 | FM1b-2c2 @ f738b4aa | No criterion: G-2 refuses to start the gate (branch FM1b changes `docs/protocol/spec.md`) | K1 static rule | preflight: **replayed**, § 5 |
| FM1b-4f3b @ 993c5e7b | FM1b-4f3b2 @ 41719e60 | `old-anchors` (green on the base, a guard) took UB4 for a Playwright-killed mutant whose anchor stays; it is Go-killed on the SetAside line the design rewrites | K5 | witness: **replayed**, § 5 |
| FM1b-6b @ 34cd6df1 | FM1b-6b2 @ 5e71cc58 | `vitest` refused the « todo » of an unrelated `it.todo` (EXT-09) that `vitest related` reaches from the block's files | K5 (depends on the block's diff) | witness |
| I18N1a @ 7a31bf6a | I18N1ar @ e9a38600 | (1) N-15's exact check forbade the `{$name}` catalog line; (2) I-6's title promised a palette load the palette cannot do | K5 + K9 | witness (1); review (2) |
| I18N1b @ fb0bf284 | I18N1br @ 0e0f43d9 | the named edit of `test-setup.ts` throws in the 28 Node-environment Vitest files (`document` undefined) | K5 | witness |
| PQ1d2c4b @ d09bd82a | PQ1d2c4br @ fcdf0cfd | `ask-e2e`: `--grep '^ASK-1'` selects 0 tests (the title starts with project and file); WebKit does not run on the Fedora host. At the base `ask.spec.ts` is absent, so Playwright fails on « No tests found » first | K2 hidden at the base | witness if not deferred (`ask-e2e` 660 s) [FR1] |
| PQ1f1 @ 96fd1500 | PQ1f1b @ adc3e06d | `go-mutants` mapped L1 and R1 to a reject subtest both mutants still reject | K5 | witness |
| UX1-0a @ a83f8721 | UX1-0ar @ 631dc0fd | `structure` required block « UX1-1 », which `block_ids` can never return; also pinned the step-1 probe's findings instead of the full measure, and `e2e` required an empty `git status` that the block's new files contradict (three defects in the header, all witness-class) | K5 | witness: **replayed** (the first), § 5 |
| WC1g @ 9ae03941 | WC1gr @ 382f2fc7 | `contended` hands `scripts/wc1-webkit.sh` `"$out/walk"` without creating it; the script exits 2 on a missing directory (`wc1-webkit.sh:10` at 9ae03941); the freeze measured the walk by hand | K2 | base: red for another reason than FREEZE.md declared (« failed on a 1 s step bound ») |

DEP4p and DEP4s replace DEP4r together: 25 gates, 24 events.

## 4. Design

One mechanism: **a rehearsal record binds the freeze delta to per-criterion results computed by the tool, and the
gate runner recomputes the verdict from those results before it starts.** Every rule below is a field of that record
or a step of that recomputation.

### 4.1 Failure kinds and what sees them

| Kind | Meaning | Count | Seen by |
|---|---|---|---|
| K1 static rule | the runner refuses to start (G-1..G-4) | 1 | preflight |
| K2 not runnable as written | missing directory, empty selection, host lacks the browser, flag the command does not honour | 3 | base, or witness when the base fails earlier |
| K3 invocation drift | flags differ from the project's canonical run | 1 | base (expected pass) |
| K4 cap below the workload | cap not measured | 2 (+1 hidden, E2E3er) | base or witness, cap rule |
| K5 oracle contradicts the implementation | named-edit lists, anchors, killer tables, exact lists, filters | 12 | witness |
| K6 external behaviour, CI only | GitHub cache, CI coverage output | 2 | a CI run only |
| K7 harness red hidden by an expected red | the harness fails at the base for its own reason | 2 | witness; shape rule (review) |
| K8 runner metadata vs guard | raw_results vs overrides written later | 1 | `pregate --base-guard`, after the overrides exist (unchanged by FR1) |
| K9 design defect | the frozen title is wrong | 2 | review |

### 4.2 The freeze delta

The **freeze delta** D of lot L is the map path → git blob SHA of every path the freeze commit adds or changes against
its parent, except the paths `gate.exempt(path, L)` already treats as bookkeeping or evidence (`gates/L/*` with its
`*.md` reports, `gates/L.json`, the deferred ledger, `PROGRESS.md`, `docs/exigences.md`,
`docs/autonomous-decisions.md`), plus `gates/L.toml` itself. Before the commit exists, D is read from the index
against HEAD; afterwards, from the commit that added `gates/L.toml` on HEAD's history (the freeze commit F). [FR1]

- D is what the rehearsal certifies: the gate, its spec tests, vectors, models and fixtures. Never a whole-tree digest:
  FREEZE.md, REHEARSAL.md and the PROGRESS filing are written after or beside the rehearsal and stay out (review
  finding 5).
- A rebase keeps D's blob SHAs (they change only by a conflict resolution in those paths), so it keeps the record
  valid (§ 4.7): D equality is the whole binding.
- A criterion reads only D and the base: one that reads bookkeeping (`inventory` reads PROGRESS.md) is
  `expect = "after-candidate"`, since its input is written after the freeze.

### 4.3 Declarations in the gate

Each criterion declares `expect`:
- `pass`: green on the base (guards, regression runs, positive controls);
- `red`: red on the base, with `red_because`, a regex that must match the base log and must **not** match the empty
  string (an empty or match-all reason is a finding, review finding 12);
- `after-candidate`: depends on the candidate run, the `/simplify` report or bookkeeping (`github`, `simplify-report`,
  `inventory`): run on the base for **executability only** (no exit 126/127, no harness error class, not killed at its
  cap), its result not judged, since such a criterion may be green on the freeze tree (an `inventory` filed with the
  freeze) or red (no candidate run yet) for good reasons (review 2, finding 4); no `red_because`; never witnessed.

`FREEZE_RULE_BASE` (rule G-5's exemption, the pattern of G-4's `CANDIDATE_RULE_BASE`): FR1's freeze commit as it
lands on main, written in FR1's landing change once the last rebase is done (the implementation commit names the freeze
commit below it; a commit cannot name itself). Every gate present there is exempt, FR1's own included. A block frozen on
a branch whose freeze commit is not in that tree (RDV1 and P2PT3 today) is not exempt: once FR1 lands, its gate starts
only after `gate.py --rehearse <lot> --at <its freeze commit>`; PROGRESS.md says so beside those blocks (review 3,
finding 4). One definition, a commit constant, no legacy list file (review finding 13).

### 4.4 The witness: one per-criterion rule (decision)

The witness is the block's prototype: the block worktree as it stands, uncommitted code included. **Decision:
per-criterion obligations, one rule for `pass` and `red` alike** (review 2, finding 3):

- a criterion whose caps sum to **≤ 600 s is required** on the witness: it must pass there;
- above 600 s it is required too, unless `witness = "deferred"` with a non-empty `witness_reason` and
  `gates/L/REVIEW.md`, the pre-freeze review the method already requires, naming the 12-hex prefix of the toml's
  SHA-256 and the criterion's id; a deferred criterion's defects surface at the first gate run, as today; [FR1]
- **`exclusive` criteria are never witnessed**: a native measurement needs the idle machine and all heavy slots, and
  the base half already measures it once; **`after-candidate`** ones neither (§ 4.3);
- REHEARSAL.md lists every obligation and deferral. [FR1]

Why one rule: the guard class the witness must catch sits in cheap criteria (FM1b-4f3b's `old-anchors`, 20 s; 6 of the
K5 defects in criteria capped at ≤ 30 s), while re-running every `pass` criterion would double a complete-tier gate's
machine time per freeze (E2E3er: caps 6 990 s). Why not a full witness: it would put the whole block, its integration
criteria included (e2e, netsim, long suites), in place before the gate enters history: « freeze after the
implementation » with uncommitted code (§ 7). The integration criteria are where K2 and K4 live, which the base half
sees.

What it costs the method: the cheap criteria (structure checks, named edits, anchors, catalogues, named unit tests)
need, before the freeze, the part of the block they read. For a tooling block such as CG5 that is the whole logic, which
CG5's FREEZE.md already reports as a « Prototype » column; for a UI or network block, the logic without its
integration. Spec-first holds: the gate and its spec tests are written and reviewed first, the witness may only add code
(D stays byte-identical), and a toml changed after a witness finding has a new SHA, which REVIEW.md must name again.

The witness is constrained (review finding 2): D must be byte-identical in the witness (a stubbed spec test or an
edited pinned inventory changes a blob SHA), and `scripts/gate-guard.py --base F*` must pass on it, where F* is the
commit object B + D written with `git commit-tree` (no ref): the same anti-weakening guard the real gate runs. A block
that changes gate machinery or a gate's dependencies therefore writes its guard overrides before the rehearsal, as it
would before its gate.

**Where the witness writes:** exactly where the gate does: `gates/<lot>/` (`INKWELL_PERF_OUT`, and any path a criterion
names), emptied first by `reset_evidence()`, which keeps the `*.md` reports (REVIEW.md, FREEZE.md, REHEARSAL.md). Its
outputs are evidence of no run: the gate empties them again before its first criterion. The base half writes in the
base tree's own `gates/<lot>/`, deleted with the tree.

### 4.5 `scripts/gate.py --rehearse <lot> [--at <freeze commit>]`

1. **Preflight** (one definition, used everywhere): G-1..G-4 as `run()` calls them, the base guard, and, when the lot
   has a record, G-5's record shape (§ 4.8). The fixtures' `mode = "preflight"` is G-1..G-4 only: historical gates
   have no record.
2. **Base half**: every criterion, in gate order, fail-independent, through `run()`'s own `run_until`,
   `criterion_env`, deadline and exclusive-record code, in a scratch checkout of B + D (`git clone --shared
   --no-checkout`, `read-tree`, `git archive`; refs `main` and `origin/main` pinned to B; HEAD the commit F*) at
   `${XDG_CACHE_HOME:-~/.cache}/inkwell/rehearse/<repository>/<lot>/base`: **outside every worktree and repository**,
   since `mise` merges the config files of every parent directory (measured: from that path it reads only the global
   config and the tree's own `mise.toml`), on disk (btrfs here), `mise` trusted for that tree only
   (`MISE_TRUSTED_CONFIG_PATHS`). **Nothing is linked from the worktree** (review 2, finding 1): `fe:install` and
   `sidecar:fetch`, which most criteria depend on, write into the tree they run in, so a link would let the base half
   rewrite the worktree's `node_modules` or sidecars to B + D's versions. Instead:
   - `REHEARSE_INPUTS`, a closed list of git-ignored inputs **copied**: `mise.local.toml`;
   - `REHEARSE_SETUP`: `pnpm install --frozen-lockfile --offline` in the base tree's `frontend/`, from the pnpm store
     only (hard links): **0.5 s** in the base tree and **0.28 s** in a scratch copy, measured on 2026-12-21, whatever
     the lockfile, so the reviewer's « link when the lockfile blobs are equal » condition buys nothing and is dropped.
     `--offline` never reaches the network (`--prefer-offline` downloads on a store miss, past `fe:install`'s age gate:
     review 3, finding 3); a store miss exits 1 (`ERR_PNPM_NO_OFFLINE_TARBALL`, measured with an empty store) and is a
     set-up problem of the base half (« base tree set-up failed »), fixed by one `mise run fe:install` in the worktree;
   - the sidecars and `frontend/bindings` (block FR1c, `docs/plans/2026-12-22-fr1c-rehearsal-sidecars.md`, which
     replaces this bullet's first form: « the criteria's own `sidecar:fetch` rebuilds them », false for rule G-3's raw
     `go test` and for any raw Vitest command): `REHEARSE_SETUP` runs every task `scripts/worktree-prepare.sh` runs in
     a worktree, by the same command (`fe:install` by the offline form above), `mise run sidecar:fetch` (from the user
     download cache, verified against the base tree's own pins) and `mise run fe:bindings`; a test keeps the two lists
     equal;
   - the other generated outputs (`frontend/dist`, `bin/`), which `worktree-prepare.sh` does not make either, are
     rebuilt by the criteria that need them; a criterion that reads one it does not build is a gate defect the base
     half reports.

   Measured on 2026-12-21 (B = 9799211d, D = FR1's freeze set): tree 1.0 s, install 0.5 s, then WK1's `fe` criterion
   (`timeout -k 10 700 mise run fe:check`, Biome, svelte-check, 2 692 Vitest tests, after `fe:bindings` and
   `sidecar:fetch`) **exit 0 in 539.1 s**, including a heavy.sh slot wait while two other heavy jobs ran (WC1h's podman
   reproduction); the tree took 481 MB. Under FR1's cap rule that run would already flag WK1's 700 s cap (539 > 467):
   the measure is exactly what the rule asks to see, on the machine as it is.

   B = HEAD, or the parent of `--at`'s commit.
3. **Witness half**: the required criteria (§ 4.4), in gate order, in the block worktree itself (warm caches, the real
   ignored inputs, where the real gate runs), after the D and gate-guard checks of § 4.4, each logged like a criterion.
4. **Reuse** (review finding 8), as `--resume` does for gates: each result is stored under a key K = SHA-256 of the
   phase, the criterion's id and command, D without `gates/L.toml`, and `resume_context()`'s runner SHA-256s, tool
   versions and `INKWELL_*` environment (review 2, finding 5: a Go, node or typst bump reruns everything), plus for the
   witness phase the witness's `candidate_digest` (without the toml and REHEARSAL.md). A criterion is reused only when
   its result has no finding (review 4, finding 1: a failed result always runs again, so a flake or a slot-starved run
   is never frozen into the record) and its key and the keys of every criterion before it in its phase are unchanged
   (an earlier criterion's output may feed a later one: EX0c3t's `mechanical` reads `frontend`'s report, measured § 5).
   So a toml edit to one criterion reruns it and those after it; a rebase reruns nothing (B is not in the key, § 4.7).
   **Phase deadline:** each phase runs under the gate's `max_minutes`, which counts work only, like the caps (§ 4.6):
   it starts once the base tree is set up, less the work of the reused results, and moves by the slot waits of the
   phase's runs, the one in progress included (review 4, finding 2), up to `max_minutes` of waits in all (Codex
   review 4, finding 1; Opus review 5, finding 2): the extension is credited to a run only up to what is left of that
   allowance, and once a phase's waits pass it, the phase stops with the runner problem `slot-starved: waited N s for
   a heavy slot`. That is a set-up finding (« rehearse again »), never a criterion finding: the criteria not yet run
   in that phase are not reported one by one, and, being a failure, the result is never reused, so the next
   rehearsal runs it again. A starved machine thus ends a rehearsal in bounded time instead of extending it without
   end.
5. **Verdict**, one finding per breach, none hidden by another:
   - preflight: any problem;
   - base: `pass` not green; `red` green, killed at its cap, or its log not matching `red_because`; `red_because`
     matching the empty string; `after-candidate` not executable; any runner `problem` (the exclusive flag) whatever
     the exit (amended by TY1, 2026-12-30: with no measurement record, a red exit is no runner problem when the command
     names `heavy.sh --exclusive`, having stopped before that call);
   - witness: a required criterion not green; D not byte-identical; gate-guard refusing;
   - deferral: any breach of § 4.4; [FR1]
   - caps (§ 4.6): a green run longer than its cap / 1.5, the heavy.sh slot wait subtracted when every cap of the
     command is a `heavy.sh --timeout` cap; a recorded wait longer than the run itself;
   - set-up: a phase stopped `slot-starved` (§ 4.5.4);
   - shape: a `red` criterion whose base log shows a harness error class (`Traceback`, `No such file`, `command not
     found`, exit 126/127) is reported for review, not judged (regex limits, § 6).
6. **Record**:
   - **result logs** in `<git common dir>/inkwell-rehearse/<lot>/<K>.log` (outside every worktree and commit, shared by
     the worktrees, on disk), each ending with one trailer line the runner alone appends after the process exits:
     `rehearse-trailer key=<K> phase=<p> id=<id> exit=<e> seconds=<s> waited=<w> cap=<c> problem=<p>`, where `waited`
     is what `scripts/heavy.sh` wrote to the run's wait file (§ 4.6), never read from the criterion's output;
   - **`gates/<lot>/REHEARSAL.md`**, generated whole by the tool, a ` ```json rehearsal ` block: schema, B, F*, D, the
     toml's SHA-256, the context (runner, tools, environment), the witness digest, per result its phase, id, K and
     log SHA-256, then the findings and notes; host and date;
   - `gates/<lot>/FREEZE.md` stays the human notes, never parsed;
   - **retention**: G-5 needs the logs at every gate start of the lot, so they are kept; `gate.py --prune-rehearsals`
     drops those of lots untouched for 30 days (review finding 15), after which a new gate run of that lot asks for
     `--rehearse --at F` first (§ 4.7). (The draft's « deleted by the first passing run » would have refused the
     second gate run of every lot: found while writing the prototype.)

Why `*.md` under `gates/<lot>/` and not a `FREEZE.json`: `.gitignore:61-62` ignores `gates/*/*` except `*.md`, and
`reset_evidence()` (`scripts/gate.py:52`) empties `gates/<lot>/` but its `*.md` at every gate run. A `*.md` there is
kept, tracked, exempt from G-4 (`gates/<lot>/` prefix) and counted as a report by CG4's `is_report()`: no exception
added anywhere. The record is its own file, not a block inside FREEZE.md, so a hook can refuse hand writes to it
without forbidding the human notes.

### 4.6 Two method lines (`docs/plans/2026-11-08-spec-executable.md`)

- **Shape:** a criterion has one expectation. A regression run green on the base (E2E3e's full `go-p2p` run, FM1a's
  unmutated control) is its own `expect = "pass"` criterion, never a step behind a `set -e` red step.
- **Caps:** every cap is at least 1.5 x the longest green run of that criterion measured three times (base or witness,
  through heavy.sh as the gate runs it); a criterion green in neither half is `unmeasured` in REHEARSAL.md, and the
  gate's manifest flags its first run above cap / 1.5: the block re-splits, a cap is never raised (ED1's rule). A cap
  is a local wall-clock bound; the `github` criterion's cap bounds a poll, not the CI. The three measures are this
  method line, for the author; the tool records and judges one run per half (§ 6).

The tool's cap check (§ 4.5.5) and phase deadline (§ 4.5.4) measure work (review 3, finding 1; review 4, finding 2).
A `heavy.sh --timeout N` cap starts once the slot is held (CA1a), so a run that queued behind other heavy jobs is
judged on `seconds - waited`; an outer `timeout N … heavy.sh` (WK1's `fe`) counts the wait, rightly, since the wait
eats that cap, and so does a command mixing both forms. A cap counts as heavy.sh's own only in the form
`heavy.sh [--exclusive] --timeout N`: another tool's `--timeout` before heavy.sh (`tool --timeout 30 && heavy.sh …`)
is a cap that keeps counting the wait (Opus review 5, finding 3). Without it a rehearsal on this shared machine failed its cap
check for as long as other blocks held the slots (FR1's own `py` once waited ≈ 200 s for a slot against its 30 s cap,
a fixtures replay 405 s). The two runs differ on purpose: a rehearsal shares the machine and discounts the waits (up
to `max_minutes` of them, § 4.5.4), while the real gate runs alone on the machine (CLAUDE.md, « Mémoire »), so it has
no wait to discount and its `max_minutes` and caps count wall-clock time as they always did.

Two limits of the discount (Opus review 6). **Concurrent work:** the credit assumes a criterion does no work beside a
queued heavy.sh; a sibling job working while another heavy.sh of the same criterion queues would have its work
credited as wait. No FR1 criterion has that shape (FR1-6's `parallel` runs two heavy.sh calls that both only queue,
then both work). **CPU contention** is not discounted: only the slot wait is; a run slowed by other jobs on the
machine counts in full. Opus measured `fixtures` at 67.9 s with no slot wait at load average 6, past its 90 s cap /
1.5; such a measure counts like any other, so the cap follows it (105 s, D.4).

**The wait channel** (Codex review 3, Opus review 4). The runner gives each criterion run a fresh file outside the
tree, beside its log under `inkwell-rehearse/`, named by `INKWELL_HEAVY_WAIT_FILE`. The outermost heavy.sh appends
`queued <pid> <epoch µs>` when it starts waiting, then `<pid> <seconds>` once the slot is held, or once it ends
without running (killed in the queue, an exclusive load wait refused with 75: its `cleanup()` closes the line, so no
`queued` line stays open); a shared job writes only when it queued, `--exclusive` always reports its wait (slots and
load). The pid keys each pair, so concurrent outermost calls in one criterion (`a & b; wait`) are tracked apart, and
the runner credits the union of the queued intervals, never their sum, so overlapping waits count once (Opus
review 5, finding 1). Every heavy.sh removes the variable from its child's environment, so a nested heavy.sh and the
capped command never see it. The runner reads the file after the run (the trailer's `waited`), and during the run to
move the phase deadline (a pending `queued` line counts up to now); it never reads the criterion's output, where any `echo` could have lowered a run time (the previous `heavy-wait=` stderr
line did exactly that). A recorded wait longer than the run is a finding. **Scope:** the criterion's own shell, outside
heavy.sh, still sees the variable, so a command written on purpose to append to the file could forge a wait; the
channel is honest for a criterion not purpose-built to forge, the trust boundary of § 4.9 (integrator decision). FR1-6
(`queued`, `outer`, `mixed`, `foreign` with another tool's `--timeout` before heavy.sh, `output` printing a false
`heavy-wait=5`, `forged` appending a 9 s pair to a 0 s run, `parallel` with two concurrent heavy.sh calls whose union
is credited), FR1-7 (a 1.8 s budget against 1.7 s of waits, one longer than the work budget left; then a 0.3 s budget
against a 0.8 s wait: the phase stops `slot-starved`, the next criterion is not run, the result is not reused),
`scripts/heavy_cap_test.py` `test_wait_file` (the real heavy.sh: queued, not queued, exclusive, nested; no child
inherits) and `test_wait_file_closes_every_wait` (two concurrent calls by pid, an exclusive load wait refused with
75, a job killed in the queue); mutants `wait-not-subtracted`, `wait-subtracted-outer`, `wait-any-cap`,
`foreign-timeout-trusted`, `wait-from-output`, `wait-sum-overlap`, `deadline-counts-wait`, `deadline-counts-own-wait`,
`wait-extension-unbounded`.

### 4.7 Rebase, and `--at`

**D equality is the binding** (review 2, finding 2). After a rebase onto a later main, F has a new SHA and a new
parent, D is unchanged, and G-5 accepts the record: the base half showed the gate red for the right reason on a main
without the block, and G-1..G-4 and the base guard run live at the gate's start anyway. A rebase whose conflict
resolution changes a D path changes D, and G-5 refuses: rehearse again (every key carries D, so all reruns). The
draft's ancestor check is gone: it protected nothing, since a record with a non-ancestor B was fixed by a no-op `--at`
that only rewrote B (the base keys never included B).

`--at F` keeps one role: **rehearse a past freeze commit**, B = F's parent and D = D(F), the witness being the current
worktree (D(F) byte-identical there). It serves a gate frozen without a record (a `--no-verify` commit) or whose logs
were pruned, for any gate not exempt by `FREEZE_RULE_BASE`.

### 4.8 Enforcement

- **Rule G-5 in `scripts/gate.py`** (run from the merge-base like G-1..G-4): a gate absent from `FREEZE_RULE_BASE`
  starts only if `gates/L/REHEARSAL.md` parses; its D equals D(F) (F the commit that added `gates/L.toml`, or the index
  before the commit) and its toml SHA the toml's bytes; every log it names is present, hashes as recorded and carries
  its key in the trailer; the keys recompute from the record's inputs and the current toml; and the verdict recomputed
  from the logs (exit, seconds, cap, problem from the trailers, `red_because` against the bodies, the deferral rules
  against the toml and REVIEW.md) has no finding. The record's own findings are never read. Missing logs: refused,
  « rehearse again » (reuse makes that cheap when nothing changed but the logs' disk). `--no-verify` cannot skip it. [FR1]
- **`.githooks/pre-commit`**: when the index adds `gates/L.toml`, `gate.py --check-freeze`, the same check against the
  staged D.
- **`pregate`**: `gate.py --preflight` (§ 4.5.1) on every gate the block adds; on the clean copy `qpush` pushes from,
  which has no logs, G-5 checks the record's shape, D and the toml's SHA only, and says so.
- **Hand writes**: `.claude/hooks/gate-freeze.sh` (which `.codex/hooks/codex-guard.sh` already runs) also refuses,
  committed or not, Write, Edit and MultiEdit of `gates/*/REHEARSAL.md`, and the shell write patterns it already
  matches (`sed -i`, `>`, `>>`, `tee`, `mv`, `cp`, `rm`) aimed at it or under `inkwell-rehearse/`. It strips
  here-document bodies and quoted text before matching (`gate-freeze.sh:24-26`), so a write from `python3 - <<'PY'`
  or `python3 -c '…'` passes it (review finding 14): the hook catches slips through the editing tools and plain
  redirections; G-5's recomputation is what makes a hand-typed record fail (§ 4.9 says which records exactly).

### 4.9 What stays forgeable, and why that is acceptable

FR1 targets mistakes, not cheating. The threat is not an attacker (the trust boundary stops at local files:
`docs/engineering-principles.md`, « Frontière de confiance », 2026-11-14, W64, ADR 0043), but an agent or a hurried
integrator who writes the record instead of running the tool, or reuses one that does not fit.

- **Refused by recomputation** (FR1-13, FR1-17): a record typed by hand without logs (missing logs); a log edited after
  the run while the record keeps its old hash (updating the hash as well is the deliberate act below: G-5 then judges
  the edited log, and a trailer key that does not recompute is refused); a record copied from another gate or
  another freeze delta (its D, toml SHA and keys do not recompute); a green status written over a red log (the verdict
  is recomputed from the logs, the record's findings never read); a stubbed spec test in the witness (D); a gate
  weakened against its freeze in the witness (gate-guard). G-5 does **not** refuse every record written by hand: one
  whose logs a program fabricated on purpose passes (below).
- **Ceremony checks, not proofs** (review 2, finding 7): the REVIEW.md naming of a deferral and the hook. REVIEW.md is a
  hand-written file anyone can write (115 of the 252 gates have one today); requiring the toml's SHA prefix and the
  criterion's id there makes skipping the review a deliberate, visible act in the diff the integrator reads, nothing
  more. The hook stops slips through the editing tools, not a here-document (§ 4.8). [FR1]
- **Out of scope, decided (integrator, 2026-12-21, after Codex review 2, finding 1):** a forgery written on purpose:
  a script that fabricates logs with valid trailers, their SHA-256 and keys, then a matching record, passes G-5. It is
  deliberate cheating, outside the trust boundary; it costs the same effort as editing `scripts/gate.py`,
  `git commit --no-verify` or deleting a hook, which no local mechanism prevents either; and a key-based signature
  (HMAC) would change nothing, since the key would sit in the local files the forger reads. So no mechanism is added
  for it; the text, the criteria, the mutants and the test titles claim only the refusals listed above. opencode has
  no hooks; for it G-5's recomputation holds, which is the part that matters.

### 4.10 Cost per freeze (every later gate), apart from FR1's one-time fixtures

| Part | Expected cost | Evidence |
|---|---|---|
| Base tree | ≈ 1 s and, after the install, 481 MB of disk (`clone --shared`, `read-tree`, `archive`, copy of `REHEARSE_INPUTS`); frontend install 0.5 s; sidecars rebuilt from the download cache inside the criteria | measured 2026-12-21 (§ 4.5.2) |
| Base half, first run | **no extra** over the rule already written (`FREEZE.md`: run every criterion verbatim): red criteria fail in seconds (CG5 4 criteria 36 s, ≈ 29 s of it a heavy.sh slot wait; ORC2 0.1 s; any `structure` ≤ 0.2 s); pass criteria cost their real run (ED1's freeze, by hand: formal 336 + alloy 35 + go 128 + e2e-webkit 134 + netsim 310 + test-py 40 = 983 s); a cold frontend criterion its full run (WK1 `fe` 539 s with a slot wait) | § 4.5.2, § 5, ED1's header |
| Witness half, first run | the required criteria only (caps ≤ 600 s, not exclusive, not after-candidate, plus undeferred longer ones), in the warm worktree: tooling gate seconds to a minute (CG5 13.6 s, ORC2 2.6 s, `old-anchors` 1.6 s, `mechanical` 0.6 s; FR1's own `py` 20 s, `mutants` 92 s, `heavy-cap` 18 s, `fixtures` 42 s); ED1's class: 10 required criteria, 2 110 s of caps as the ceiling, alloy 35 + go 128 + test-py 40 = 203 s of it measured; its exclusive e2e, e2e-webkit and netsim (2 300 s of caps) never twice; E2E3er: 2 680 s of caps as the ceiling instead of ≈ 2 h | caps read from the frozen tomls |
| Deferred criteria | 0 s at the freeze; on the history the deferrable ones are 3 and a half of the 25 (§ 1) | caps read from the frozen tomls [FR1] |
| Repeat after a toml edit | the edited criterion and those after it in gate order, both halves; the others reused | § 4.5.4, FR1-18 |
| Repeat after a rebase | none (D and keys unchanged) | § 4.7, FR1-19 |

Expected totals: **variable by gate**, bounded by the gate itself: at most twice the measured time of the criteria
the rehearsal covers (once on the base, once on the witness for those required there), plus the set-up (≈ 1 s of tree
and 0.5 s of install) and heavy.sh slot waits on a busy machine (Codex review 2, finding 2). Example: WK1's `fe`,
539 s measured on the base, costs up to ≈ 1 080 s plus ≈ 2 s of set-up if it is also required on the witness (it is
not: its 700 s cap is above 600 s, so it may be deferred). A light or tooling gate ≈ 1 min for the first rehearsal and
seconds per edit; a heavy gate its pass criteria once on the base plus its required criteria on the witness (ED1's
class ≈ 983 + ≤ 2 110 s), then minutes per edit, instead of the whole rehearsal per edit and per rebase (review finding
8: 1 to 2.5 h before reuse). [FR1]

**FR1's one-time cost** (its own gate): the 13 fixtures replayed by the prototyped `--rehearse-fixtures`, through the
`fixtures` criterion verbatim, three times on 2026-12-22: 41.3 s, 42.9 s, 42.6 s of work, the slot wait read from the
wait file and left out (each run builds its tree with `build_base_tree`; CG5's 17 s is most of it); cap 90 s ≥ 1.5 x
42.9 s = 64.4 s, which also covers an earlier 59.0 s run whose wait was not recorded (FR1 obeys its own cap rule; the
first three measures, 30.8 to 32.5 s on 2026-12-21, came before this round's code). A first replay waited 405.5 s for a slot before the same ≈ 31 s of work, which the cap does not count.
The throwaway script's tier took 115 to 149 s (slot waits inside); the base tier of an earlier draft is gone (§ 5).

## 5. Fixtures (`gates/inventories/FR1.toml`) and what was replayed

Replayed on 2026-12-21 with a throwaway script in the integrator's scratch (`nc-scratch/fr1/replay.sh`, the clone
procedure of § 4.5.2; `fast-tier.sh`, the whole tier, three passes), the current `scripts/gate.py` for the preflight:

| Fixture | Tree | Result | Seconds | Control (successor or same gate) |
|---|---|---|---|---|
| FM1b-2c preflight | 1df3f743, main 8ec23e04 | G-2: « changes docs/protocol/spec.md but no criterion … » | 0.03 | FM1b-2c2 on the same tree: G-1..G-4 None |
| DEP3 `lockfile`, witness | 700599ee, origin/main 493ab9e5 | exit 1, « lines unrelated to ws changed: … integrity … » | 0.1 | DEP3r `lockfile`: exit 0 |
| FM1b-4f3b `old-anchors`, witness | 3e35b240 | exit 1, « UB4: anchor moved, but no criterion of this gate replays it » | 1.9 | FM1b-4f3b2: exit 0, 602 anchors, 11 moved and replayed |
| EX0c3 `mechanical`, witness | 88563a50, main 238053d6 | exit 1, 7 × « not mechanical (its reverse differs from the merge-base) » | 0.6 | EX0c3t alone: exit 1 only on « vitest passed 0 < 1513 », the `frontend` report it reads: the gate must run in order |
| UX1-0a `structure`, witness | 42f0da91, main a83f8721 | exit 1, « block 'UX1-1' unknown » (33 problems) | 0.2 | UX1-0ar, UX1-0as: no « unknown » block; they fail on pinned findings and a mise.toml named edit against this base, so the pinned main is approximate |
| CG5 py, mutants, replay, structure | base 852b583f; witness 6d8441f4 | base: all red (3 test failures, mutant C not killed, « differs from the run's head », structure list); witness: all green | base 36, witness 14 | known-good |
| ORC2 py, structure | base 2a01f5dd; witness 155e8075 | base red (« missing ORC2-1 », structure list); witness green (20 tests) | 2.7 | known-good |
| GE1, MR4, ED1u `structure` | base fc4ca958, 2540e5ba, 97f70269; witness a5d51dda, cb361ad6, 11e94ef8 | base red with their listed reasons; witness green | ≤ 0.1 each | known-good |

The three passes gave the same results each time. A finding of the replay itself: CG5's FREEZE.md says its base `py`
failed on « missing CG5-1 », but on the freeze commit 852b583f the CG5 tests exist and fail (3 failures): the prose
recorded main before the freeze, not the frozen tree; the record's D and B pin it.

**The contract the tool consumes, prototyped before the freeze** (review 3, finding 2). `gates/inventories/FR1.toml`
is schema 2, read by the prototyped `gate.py --rehearse-fixtures` (FR1-20) and replayed with it, not only by the
throwaway script. Each `[[fixture]]` names a gate frozen at `gate_rev` (its toml read there), `refs` pinned in a
scratch clone (`main`, `origin/main`), and one or more `[[fixture.run]]` with an explicit `phase` (`preflight`, `base`,
`witness`), a `tree` and the `criteria` to run; a base run carries `red_because` per criterion. The overloaded
`expect` of the draft (a string in gates, a dict of regexes here) and its `criterion` / `criteria` / `both` variants
are gone: one run is one phase on one tree. The matching rule is now the one the prototype can honour: a defect is
caught only when some finding's **log body** (for a preflight problem, its text) matches `signature`, so a finding for
another reason does not count (mutant `fixture-signature-ignored`); a witness finding also carries the last lines of its
log (`<id>: required on the witness, exit 1: <excerpt>`). A control passes only without any finding. The replay of each
run goes through the same `execute()` as the rehearsal (`criterion_env`, `run_until`, the exclusive record), in a tree
built by the same `build_base_tree()` (set-up skipped: no fixture criterion reads `frontend/node_modules`), and leaves its
logs under `<git common dir>/inkwell-rehearse/fixtures/`. Three replays of the 13 fixtures with the prototype, through
the `fixtures` criterion verbatim: every fixture as expected, see § 4.10 for the times.

Selection: every fixture is deterministic (static checks and unit suites, no build, no wall-clock race) and the tier
covers K1, K5 and the known-good controls. The previous draft's base tier is dropped (review finding 7): DEP4 `tests`
depended on a run measured once at 604 s against Go's 600 s default (0.7 % margin) behind a 780 s outer cap that also
covers a `-race` build, and WC1g `contended` on a cold `e2e:build` under a 60 s cap, so neither signature is
reproducible. K2, K3 and K4 are covered instead by deterministic synthetic gates inside the named tests: FR1-2 (a
command failing on a missing directory, WC1g's shape), FR1-1 (an expected pass that a too-short internal timeout turns
red, DEP4's shape), FR1-3 and FR1-6 (caps), FR1-4 (an `exclusive = true` criterion without the lock, E2E4f2's shape).

Omitted, with reasons: DEP4r `bench` (1 200 s exclusive), E2E4f2 `e2e-webkit` (≥ 900 s of podman WebKit), E2E3e and
FM1a (their witness runs are 600 s and 1 200 s suites), PQ1d2c4b, CI3l, CI4a, FM1b-6b, I18N1a/b, EX0c3r/s, PQ1f1 (K5
like the five replayed, each needing a build or a 260-900 s suite), CI3g, CI4b (CI only), CI3e (K8), ED1 (K9).

## 6. What rehearsal cannot establish

- That an oracle is meaningful: a criterion green on a poor witness proves only that it can pass. Mutants (already
  required per tier) remain the test of the oracle.
- Defects in what the witness does not implement or a deferral skips: I18N1a's dry run covered `migration` and still
  left two defects; EX0c3t's appeared with 11 of 12 criteria green. [FR1]
- CI-only behaviour (K6) unless the witness is pushed as a candidate run before the freeze; optional, CI minutes.
- Design defects (K9): review.
- Flakes and load: one run per half; a cap respected at rest may be exceeded under the other heavy slot. Repetition is
  a criterion's own business (`--repeat-each`, seeds).
- The three measures of the cap rule (§ 4.6): a method line for the gate's author, recorded in FREEZE.md; the tool
  records and judges one run per half and does not check that three were made (review 3, finding 5).
- `red_because` is a regex: too loose, it accepts a wrong red (FM1ar with `not passed`); the empty-string check, the
  harness-class report and the shape rule narrow this, review closes it.
- That the base half still holds on a much later main: accepted (§ 4.7); D equality is the binding, and G-1..G-4 and
  the base guard run live at the gate's start.

## 7. Alternatives rejected

- **Base-only rehearsal (the first draft):** 6 of 25.
- **A whole-tree digest (the second draft):** breaks on every rebase and on the files written after the rehearsal
  (review findings 1, 5); the freeze delta certifies what the rehearsal tested and nothing else.
- **Full witness (the whole block before the freeze):** § 4.4.
- **Unlimited deferral:** every red criterion deferred gives back base-only rehearsal (review finding 3); hence the
  600 s floor, the reason and the review binding. [FR1]
- **Witnessing every `pass` criterion (the third draft):** doubles a complete-tier gate's machine time per freeze,
  exclusive measurements included, for a class of defect that sits in cheap criteria (review 2, finding 3).
- **Linking `node_modules` and the sidecars into the base tree (the third draft):** the base half's `fe:install` and
  `sidecar:fetch` would rewrite the worktree's installs to B + D's versions; a conditional link (equal lockfile blobs)
  saves 0.5 s (review 2, finding 1).
- **An ancestor check on B, and `--at` as the rebase tool (the third draft):** protected nothing (review 2, finding 2).
- **`gates/<lot>/FREEZE.json`:** ignored by git and erased by `reset_evidence()` (§ 4.5).
- **The freeze check in the Claude/Codex PreToolUse hooks:** misses opencode and people, parses shell text; the check
  is G-5. The hooks only refuse plain hand writes of the record.
- **Signing the record (HMAC, a local key):** § 4.9.
- **A nonce per rehearsal (the second draft):** content keys bind each result to its inputs and allow reuse; a copied
  record with the same inputs is the same result.
- **Historical replays with builds (DEP4, WC1g):** nondeterministic (§ 5).
- **One more static G-rule per incident:** the audit's finding.
- **Allowing amendments of frozen gates (registered-report « deviations »):** worth studying, out of scope.

## 8. Residuals (each in FR1 until filed)

- [FR1] finish § 4 beyond the prototype measured before the freeze (`gates/FR1/FREEZE.md`: `scripts/gate.py`'s
  rehearsal, G-5, `--check-freeze`, `--preflight`, `--prune-rehearsals`, `--rehearse-fixtures`, the heavy.sh wait
  file, the gate-freeze.sh refusals, tests FR1-1 to FR1-20 and `heavy_cap_test.py`'s `test_wait_file`, the 30
  mutants): the pre-commit and `pregate` wiring, the
  two lines of § 4.6 in `docs/plans/2026-11-08-spec-executable.md`, the new-gate skill, `test:py`; the guard overrides
  for the changed gate machinery (`scripts/gate.py`, `scripts/heavy.sh`, the runner tests that now turn G-5 off beside
  G-4); `FREEZE_RULE_BASE` set to FR1's freeze commit as it lands on main, and the PROGRESS.md line for the blocks
  frozen before it (RDV1, P2PT3: `--rehearse --at`).
- [FR1] `gate-guard.py` requires decision documents in `raw_results` (CI3e); consider accepting a `docs/` decision
  that the override already names and the file already holds, which would remove K8 at its root.
- [TC2] unmeasured wall-clock bounds inside tests (audit zone 4) are the same cause one level down; the cap rule covers
  gates only.

## Appendix A. First draft's gate, each criterion run verbatim (2026-12-21, history)

Each command run once with `bash -c` from the worktree root (base = branch FR1 at 9799211d plus these drafts); logs
in the integrator's scratch (`nc-scratch/fr1/gate/`).

| Criterion | expect | Exit | Seconds | Output (first finding) | `red_because` matches |
|---|---|---|---|---|---|
| structure | red | 1 | 0.0 | `FR1 structure: ['scripts/gate.py: no --rehearse mode', …]` | yes |
| py | red | 1 | 0.0 | `missing FR1-1` | yes |
| mutants | red | 1 | 0.1 | `FR1 mutants: catalogue ids/kills [], expected […]` | yes |
| runner-tests | pass | 0 | 18 | 89 tests OK (guard) | n/a |
| fixtures-fast | red | 1 | 0.0 | `FR1 fixtures: no --rehearse-fixtures mode in scripts/gate.py` | yes |
| fixtures-base | red | 1 | 0.0 | same | yes |
| inventory | red | 1 | 4.7 | the plan's `[FR1]` items: FR1 not yet a block of PROGRESS.md | yes |
| github | after-candidate | 1 | 0.1 | `gates/FR1/GITHUB.md names no « run: <id> » line` | yes |
| simplify-report | after-candidate | 1 | 0.0 | (empty: no report) | yes |

The first run of this draft caught one defect of the draft itself, the kind FR1 targets: `fixtures-fast` and
`fixtures-base` exited 2 with no output (`gate.py` rejects an unknown argument silently, `main()` returns 2), so their
declared `red_because` matched nothing; each now checks the mode first and says so. The inventory criterion's reason
was also tightened from « FR1 » to the untagged-item finding.

Static rules, with
`python3 -c "import tomllib,sys;sys.path.insert(0,'scripts');import gate,pathlib; c=tomllib.loads(open('gates/FR1.toml').read()); [print(f,getattr(gate,f)('FR1',c,pathlib.Path('.'))) for f in ('deadline_problem','spec_tests_problem','gate_pkgs_problem','candidate_problem')]"`:
`deadline_problem None`, `spec_tests_problem None`, `gate_pkgs_problem None`, `candidate_problem None`; caps 2 440 s
within `max_minutes = 45`. Fixture file SHA-256 `c30bbf7d…6668e66`, pinned in `fixtures-fast` and `fixtures-base`.

**After the blind Codex review (2026-12-21).** Two findings applied: (1, major) a hand-written record with current
hashes and green statuses passed G-5; the record now binds the run (hashed logs with a tool-written trailer and a nonce,
the verdict recomputed from them, hand writes refused by gate-freeze.sh; § 4.3 step 5, § 4.6, § 4.6.1, named test
FR1-13 and FR1-14, three more mutants); (2, minor) the per-freeze cost is stated in numbers, apart from FR1's one-time
fixtures (§ 4.7). Rerun verbatim after the change: structure (exit 1, 0.0 s, now also « no REHEARSAL.md generator »,
« no run logs », « no log trailer », the gate-freeze.sh refusal), py (exit 1, « missing FR1-1 »), mutants (exit 1,
the 13 expected ids), fixtures-fast (exit 1, « no --rehearse-fixtures mode »), simplify-report (exit 1): each
`red_because` matches; the other criteria are unchanged. G-1 to G-4: None; caps 2 440 s; mutants' 13 inner runs at
15 s each fit its 240 s cap.

Not measured: `fixtures-base`'s 1 200 s cap is an estimate (plan § 5); the witness half of FR1's own rehearsal waits
for the runner it specifies.

## Appendix B. Blind Opus review (verdict REVISE) and the third draft (2026-12-21, history)

Rows 1, 3, 4, 8 and 15 are partly superseded by appendix C (no ancestor check, one witness rule, nothing linked, logs kept).

The reviewer re-derived 12 of the 25 classifications from git and found none wrong; the core (two halves, a record the
tool alone writes, a rule at gate start) stood. Each finding and what this revision does about it:

| # | Finding | Fix (section) |
|---|---------|---------------|
| 1 | Blocker: the record bound the whole tree, so any rebase of the block on a newer `main` broke it | the record binds the freeze delta D (path -> blob SHA of what the freeze commit adds, exempt paths out, the toml in) and the base B; G-5 checks D(F) = D and B an ancestor of F; `--rehearse --at F` reruns the base half on F's parent with the same D (§ 4.2, § 4.7; FR1-8, FR1-19) |
| 2 | The witness was unconstrained: a stubbed spec test made it green | the witness keeps D byte-identical and passes `gate-guard.py --base <B + D>` (a commit-tree object, no ref), else a finding (§ 4.5; FR1-17, mutant `witness-delta-unchecked`) |
| 3 | Witness scope contradictory; deferral an untested bypass | one decision: per-criterion obligations, required by default (§ 4.4) [FR1] |
| 4 | Partial witness vs verdict: decide full or per criterion | per criterion: `deferred` only above 600 s of caps, with a non-empty `witness_reason`, named with the toml's SHA prefix in `gates/<lot>/REVIEW.md`; recorded as deferred, never as passed; full witness rejected (§ 7: CI4a's 1 440 s image smoke, FM1a's 1 200 s mutants); FR1-16 with three mutants [FR1] |
| 5 | Digest scope circular (record inside the digested tree) | follows from 1: the digest is D, which excludes `gate.exempt` paths (`REHEARSAL.md`, `FREEZE.md`, bookkeeping) (§ 4.2) |
| 6 | `inventory` declared red but green on the freeze tree | dropped: `mise run inventory` already runs in pregate; bookkeeping-reading criteria are `after-candidate` by rule (§ 4.3) |
| 7 | `fixtures-base` (DEP4 replay) nondeterministic, cap broke FR1's own rule | base-tier fixtures removed; K2, K3, K4 and the runner flag become synthetic gates in FR1-1..FR1-4 and FR1-6; the remaining tier measured three times (115.0, 149.3, 141.7 s), cap 300 ≥ 1.5 × 149.3 (§ 4.6, § 5) |
| 8 | Cost: a cold clone lacks ignored build inputs; every change re-rehearsed everything | `REHEARSE_INPUTS` (node_modules, sidecar binaries, `mise.local.toml`) linked into the base tree; reuse per criterion keyed on (phase, command SHA, D without the toml, runner SHA, witness digest), prefix-wise in gate order; cost restated (§ 4.5, § 4.10; FR1-10, FR1-18) |
| 9 | Mutants copied only `scripts/`, no control run, not through heavy.sh | copy of `scripts/`, `.githooks/`, `.claude/hooks/`; the unmutated copy runs first and must pass; each run `heavy.sh --timeout -k 5 20`; the kill must be a FAIL of the named test, not an error (`mutants` criterion) |
| 10 | K8 « new » though pregate has run `--base-guard` since 04a27827 (2026-11-14) | CI3e's row says so; K8 is counted as already covered, not as FR1's catch (§ 3) |
| 11 | Machine-catch count overstated | recounted per half: base 6, witness 11.5 by default (17.5 of 25), 3.5 more only if not deferred, 4 out of reach (§ 1) [FR1] |
| 12 | `simplify-report` had an empty `red_because`; `github` matched loosely | both now name their message; FR1-15 refuses any `red_because` matching "" (all seven here checked: none does); `github` keeps G-4's exact command |
| 13 | `FREEZE_RULE_BASE` defined twice | one definition: the `main` commit FR1 lands on, a 40-hex constant in `gate.py` (§ 4.3; `structure` checks the form) |
| 14 | Hook closure overclaimed (heredocs and `python3 -c` pass `gate-freeze.sh`) | § 4.8 says it plainly: the hook stops plain hand writes; the logs' keyed trailers and G-5's recomputation are what bind, and § 4.9 lists what stays forgeable |
| 15 | Weak structure checks; two preflight definitions; whose `.task`; no log retention | `structure` checks exact argv literals, the 40-hex constant, `run()`'s body calling G-5 beside G-4, mise tasks parsed with `tomllib`; preflight = G-1..G-4, one definition (§ 4.5 step 1); the base tree lives in the block worktree's `.task/rehearse/<lot>/base/`; logs deleted at the first passing gate run, `--prune-rehearsals` after 30 days (§ 4.5 step 6) |

**Each criterion of the revised gate, run verbatim** (`bash -c <command>` from the block worktree, 2026-12-21):

| Criterion | expect | exit | s | Last line | `red_because` matches / matches "" |
|-----------|--------|------|---|-----------|------------------------------------|
| structure | red | 1 | 0.0 | `FR1 structure: ['scripts/gate.py: no --rehearse argument', …` | yes / no |
| py | red | 1 | 0.0 | `missing FR1-1` | yes / no |
| mutants | red | 1 | 0.0 | `FR1 mutants: catalogue ids/kills [], expected [...]` | yes / no |
| runner-tests | pass | 0 | 10.3 | `OK` (89 tests; 10.3 s in each of three earlier runs) | n/a |
| fixtures | red | 1 | 0.0 | `FR1 fixtures: no --rehearse-fixtures mode in scripts/gate.py` | yes / no |
| github | after-candidate | 1 | 0.0 | `… gates/FR1/GITHUB.md names no « run: <id> » line …` | yes / no |
| simplify-report | after-candidate | 1 | 0.0 | `FR1 simplify-report: no /simplify report` | yes / no |

Static rules on the revised gate: `deadline_problem None`, `spec_tests_problem None`, `gate_pkgs_problem None`,
`candidate_problem None`; caps 1 240 s within `max_minutes = 30`. Fixture file SHA-256 `8cbb9eb5…dfe740`, pinned in
`fixtures`. Not measured: the `py` and `mutants` caps (the tests and the catalogue do not exist yet; to be measured
three times on the witness before the freeze, by FR1's own cap rule).

## Appendix C. Second blind Opus review (verdict REVISE) and the fourth draft (2026-12-21, history)

Row 6's measures and the « no mode yet » of `fixtures` are superseded by appendix D (the prototype grew).

The reviewer confirmed fixes 1 to 15 and the core mechanism (D, per-criterion results the tool computes, recomputed by
G-5), and asked for two removals and one unification rather than more machinery. Each finding and the fix:

| # | Finding | Fix |
|---|---------|-----|
| 1 | `REHEARSE_INPUTS` linked the worktree's `node_modules` and sidecars into the base tree, so the base half's `fe:install` and `sidecar:fetch` could rewrite them; the base tree sat inside the worktree, where `mise` reads the worktree's config; neither measured | nothing is linked: `mise.local.toml` is copied, the frontend installed into the base tree from the pnpm store (0.5 s measured, so the reviewer's « link when the lockfile blobs are equal » condition buys nothing and is dropped), sidecars rebuilt by the criteria from the download cache; the base tree lives under `${XDG_CACHE_HOME:-~/.cache}/inkwell/rehearse/`, outside every worktree and repository (`mise config ls` there: the global config and the tree's own only); one base run of a criterion that depends on `fe:install` measured: WK1 `fe`, exit 0 in 539.1 s with a slot wait (§ 4.5.2, `gates/FR1/FREEZE.md`); FR1-10 |
| 2 | `--at`, the reuse keys and the ancestor check contradicted each other; the ancestor check protected nothing | D equality is the binding; the ancestor check and `--at`'s rebase role are gone; `--at F` only rehearses a past freeze commit (B = F's parent, D = D(F)) (§ 4.7); FR1-19 rewritten, mutant `ancestor-unchecked` replaced by `at-base-head` |
| 3 | every `pass` criterion was witnessed, doubling a complete-tier gate's machine time; where the witness writes was unstated | one rule for `pass` and `red`: required up to 600 s of caps, deferrable above with a reason and REVIEW.md, `exclusive` and `after-candidate` never witnessed; the witness writes where the gate does, `gates/<lot>/`, emptied by `reset_evidence()` with its `*.md` kept (§ 4.4); FR1-16, mutant `exclusive-witnessed`; cost restated (§ 4.10: ED1's witness ceiling 2 110 s of caps, E2E3er's 2 680 s instead of ≈ 2 h) |
| 4 | an after-candidate criterion green on the freeze tree (inventory) was a finding | judged on the base for executability only (no exit 126/127, no harness class, not killed); no `red_because`, removed from `github` and `simplify-report` (§ 4.3); FR1-15, mutant `after-candidate-judged` |
| 5 | the reuse key omitted the tools and the `INKWELL_*` environment that `--resume` binds | K carries `resume_context()`'s runner, tools and environment, and the criterion's id (§ 4.5.4); FR1-18 (a tool version change reruns all), mutant `key-context-ignored` |
| 6 | FR1's own `py` and `mutants` caps unmeasured, its prototype absent | prototyped in this worktree (uncommitted): the G-5 rule, `--rehearse [--at]`, `--check-freeze`, `--preflight`, `--prune-rehearsals`, the hook refusals, tests FR1-1 to FR1-19, 22 mutants; each measured three times, recorded in `gates/FR1/FREEZE.md`: `py` 6.4, 6.5, 6.5 s (cap 30), `mutants` 148.3, 148.0, 148.1 s, every mutant killed (cap 240, one heavy.sh slot for the whole loop so no inner run waits); `structure` and `fixtures` stay red on the witness until the wiring of § 8 |
| 7 | « a deferral the review never saw: closed » overclaimed | REVIEW.md naming is a ceremony check like the hook, stated as such (§ 4.9) [FR1] |

Found while prototyping, fixed before the measures (`gates/FR1/FREEZE.md`): keys collided for two criteria with the
same command (the key now carries the id); the witness digest included the toml (now left out, as in D's key part);
retention at the first passing run would have refused every second gate run (logs kept, pruned after 30 days); the
mutants' kill rule disqualified a caught mutant when another test errored (now: the named test fails and does not
error); `structure` pinned `freeze_problem`'s exact parameter list.

**Each criterion run verbatim, 2026-12-21.** Base half (B + D outside the worktree): structure, py, mutants and
fixtures exit 1 with their `red_because` matched (none matches ""), runner-tests exit 0 in 10.5 s, github and
simplify-report exit 1, executable. Witness half (the prototype): py exit 0 (6.4, 6.5, 6.5 s), mutants exit 0 (148.3,
148.0, 148.1 s), structure exit 1 on the wiring of § 8 only, fixtures exit 1 (no mode yet). The runner tests with the
prototype: 108 tests OK (runner-tests' 89 plus FR1's 19); `codex_guard_test.py` (the hook changed) and
`formal_cache_test.py` OK. G-1 to G-4: None; caps 910 s within `max_minutes = 20`; fixture SHA-256 `8cbb9eb5…dfe740` pinned.

## Appendix D. Third blind Opus review (verdict REVISE), Codex review 2, Codex review 3 and Opus review 4 (2026-12-21, 2026-12-22)

The Opus reviewer ran every criterion verbatim and G-1..G-4, confirmed the seven round-2 fixes in the code, and found
the core sound and still one mechanism; two findings before the freeze, three minor. Codex review 2 found one major
and one minor; the integrator decided the major one (below). Each finding and the fix:

| # | Finding | Fix |
|---|---------|-----|
| Opus 1 | the cap check counted heavy.sh slot waits that a `heavy.sh --timeout` cap does not count, so a rehearsal on the shared machine failed for as long as other blocks held the slots | `scripts/heavy.sh` prints `heavy-wait=<s>` on stderr when it waited; the runner sums those lines into the trailer's `waited=`; the cap check judges `seconds - waited` when every cap of the command is a `heavy.sh --timeout` cap, and `seconds` otherwise (an outer `timeout … heavy.sh` keeps counting the wait, rightly) (§ 4.5.5, § 4.5.6, § 4.6); FR1-6 (one criterion of each form), mutants `wait-not-subtracted` and `wait-subtracted-outer`; FR1's own `fixtures` now runs under `heavy.sh --timeout` |
| Opus 2 | the fixture contract was frozen and SHA-pinned with no consumer, its matching rule unreachable (signatures of log lines against findings without log text), `expect` overloaded, `criterion` / `criteria` / `both` untested | `--rehearse-fixtures` prototyped and replayed three times before the pin; the inventory is schema 2: explicit `[[fixture.run]]` with `phase`, `tree`, `criteria` and, for a base run, `red_because`, no `expect`; a defect is caught only when a finding's log body matches its signature, a witness finding carries a log excerpt (§ 5); FR1-20 (a wrong signature fails the fixture, controls and both phases at pinned refs), mutant `fixture-signature-ignored`; new SHA `1528afa3…3651a7` pinned |
| Opus 3 | `REHEARSE_SETUP` used `--prefer-offline`, which downloads on a store miss | `pnpm install --frozen-lockfile --offline`; a store miss exits 1 (`ERR_PNPM_NO_OFFLINE_TARBALL`, measured with an empty store) and is a set-up problem of the base half (§ 4.5.2); 0.28 s from the store, measured |
| Opus 4 | `FREEZE_RULE_BASE` was today's main, which refuses FR1 itself; in-flight blocks would be surprised | `FREEZE_RULE_BASE` = FR1's freeze commit as it lands on main, set in the landing change; blocks frozen on branches before it (RDV1, P2PT3) run `--rehearse --at <freeze commit>`, said in PROGRESS.md « Travaux en cours » (§ 4.3, § 8) |
| Opus 5 | « measured three times » read as something the tool checks | § 4.6 and § 6: a method line for the author, recorded in FREEZE.md; the tool judges one run per half |
| Codex 1 (major) | a deliberately fabricated log with a correct trailer, its SHA and a matching record passes G-5 | integrator decision: deliberate fabrication by a purpose-written script is outside the trust boundary (`docs/engineering-principles.md`), costs the same effort as editing `gate.py` or `--no-verify`, and a local key would not change that; FR1 targets mistakes, not cheating. No new mechanism; every overclaim fixed: § 4.8, § 4.9, the gate's header and FR1-13 comment, the mutant catalogue's header, the test docstring and comments, `gate.py`'s and `gate-freeze.sh`'s headers now name exactly what is refused (a hand-typed record without logs, an edited log, a copied record, a green status over a red log) and say a purpose-built forgery is out of scope, with the reason; FR1-13 gained the copied-record case |
| Codex 2 (minor) | the per-freeze cost read as fixed | § 4.10: variable by gate, at most twice the measured time of the covered criteria plus set-up and slot waits; WK1's `fe`, 539 s on the base, up to ≈ 1 080 s plus ≈ 2 s of set-up if also witnessed |

Found while prototyping `--rehearse-fixtures`: the base tree builder took `main` only, where fixtures pin `main` and
`origin/main` apart (DEP3 reads `origin/main`): it now takes the refs to pin; the fixture replay goes through the same
`execute()` as the rehearsal (one place for `criterion_env`, `run_until` and the exclusive record).

Found by FR1's own cap rule while measuring: with FR1-20 the suite grew to 11 s, and `mutants` reran it whole for each
of its 25 mutants: 274.8, 276.1, 279.8 s, then 312.8 s verbatim under load, past a 450 s cap / 1.5. Cause: only the
named test decides a kill. Fix at the root: the control run keeps the whole suite, each mutant runs its named test alone
(`unittest -k` on the method whose docstring starts with the id; a kill id without a test is a finding), every mutant
still killed by a FAIL of its named test. The measures and caps of that round were superseded as the suite grew: the
current ones are in D.3 (after D.2) and `gates/FR1/FREEZE.md`.

**Each criterion run verbatim on the final gate, 2026-12-22.** Base half (B + D outside the worktree): structure, py,
mutants and fixtures exit 1 with their `red_because` matched (none matches ""), runner-tests exit 0 in 11.1 s, github
and simplify-report exit 1, executable. Witness half (the prototype): py exit 0 in 11.3 s, mutants exit 0 in 38.1 s,
runner-tests exit 0 in 11.5 s, fixtures exit 0 in 35.0 s (13 fixtures, none failed), structure exit 1 on the wiring of
§ 8 only, github and simplify-report exit 1, executable. Measures three times each in `gates/FR1/FREEZE.md`.
`codex_guard_test.py` OK (the hook changed). G-1 to G-4: None; fixture SHA-256 `1528afa3…3651a7` pinned (caps and
`max_minutes` of that round superseded, D.3).

### D.2 Re-check: Codex review 3 and Opus review 4 (both REVISE), the integrator's decisions (2026-12-22)

| # | Finding | Decision and fix |
|---|---------|------------------|
| Opus 1 | a reused result could be a failed one: a flake or a slot-starved run stayed in the record | a result is reused only when it has no finding (`result_findings`, the one definition the verdict also uses); a failed result always runs again (§ 4.5.4); FR1-18 (a failing criterion reruns on every rehearsal), mutant `failure-reused` |
| Codex (major), Opus 4 | the wait was read from `heavy-wait=` lines in the criterion's own output, which any `echo` could forge or a nested heavy.sh could inflate | a wait file per criterion run, outside the tree beside its log, named by `INKWELL_HEAVY_WAIT_FILE`; only the outermost heavy.sh writes it (`queued <epoch µs>` when it starts waiting, then the seconds), and every heavy.sh removes the variable from its child's environment; the runner reads the file, never the output; a recorded wait longer than the run is a finding; scope stated in § 4.6: honest for a criterion not purpose-built to forge (integrator decision); FR1-6 (`output` prints a false `heavy-wait=5`, `forged` appends 9 s), mutants `wait-not-subtracted` and `wait-subtracted-outer` kept, `wait-from-output` added |
| Opus 2 | the phase deadline (`max_minutes`) counted slot waits the caps leave out | the deadline counts work only: it starts once the base tree is set up, less the work of reused results, and moves by the waits of the phase's runs, the running one included (a pending `queued` line counts up to now, read at least once a second through `run_until`'s new `extension`) (§ 4.5.4, § 4.6); FR1-7 (0.75 s of work allowed against 2 s of waits, one longer than the whole budget), mutants `deadline-counts-wait` (earlier runs' waits) and `deadline-counts-own-wait` (the running one's). The first prototype wrote the wait only once the slot was held, so a wait longer than the remaining budget still killed the job in the queue: the `queued` line is the root fix, not a margin |
| Opus 3 | « a log edited, with or without the hash updated » overclaimed | § 4.9, FR1-13 and its comment: an edited log is refused while the record keeps its old hash; updating the hash as well is the deliberate act of § 4.9, after which G-5 judges the edited log |
| Opus 5 | no mixed-cap case; the real heavy.sh's signal untested | FR1-6 `mixed` (`timeout 0.3 … && heavy.sh --timeout 0.6 …`: the wait counts), mutant `wait-any-cap` (all -> any); `scripts/heavy_cap_test.py` `test_wait_file` on the real heavy.sh: written when the job queued, absent otherwise, always with `--exclusive`, never by a nested call, the variable inherited by no command; new red criterion `heavy-cap` (red on the base: « missing test_wait_file ») |
| Opus 6 | « --exclusive always reports its wait » unsaid | heavy.sh's header and § 4.6 say it; `test_wait_file` checks it |

`gate.py`, `heavy.sh` and the six runner tests still need their guard overrides at the implementation (§ 8).

**Each criterion run verbatim on the final gate, 2026-12-22 (after D.2).** Base half (B + D outside the worktree):
structure, py, mutants, heavy-cap and fixtures exit 1 with their `red_because` matched (none matches ""), runner-tests
exit 0 in 10.3 s, github and simplify-report exit 1, executable. Witness half (the prototype): py exit 0 in 20.0 s,
mutants exit 0 in 90.9 s (30 killed), runner-tests exit 0 in 10.7 s, heavy-cap exit 0 in 17.5 s, fixtures exit 0 in
31.0 s (13 fixtures, none failed), structure exit 1 on the wiring of § 8 only, github and simplify-report exit 1,
executable. Three measures each in `gates/FR1/FREEZE.md`; the other heavy.sh tests (49) and `codex_guard_test.py` OK.
G-1 to G-4: None; caps 650 s within `max_minutes = 12` (structure 20, py 40, mutants 150, runner-tests 120, heavy-cap
30, fixtures 90, github 180, simplify-report 20); fixture SHA-256 `1528afa3…3651a7` pinned.

### D.3 Re-check: Codex review 4 (REVISE) and Opus review 5 (ACCEPT with minors), the integrator's decisions (2026-12-22)

| # | Finding | Decision and fix |
|---|---------|------------------|
| Codex 1, Opus 2 | the phase deadline moved by every slot wait without bound: a starved machine extended a rehearsal without end | the wait credited to a phase is capped at `max_minutes` (`execute`'s `credit`, what is left of the allowance); once a phase's waits pass it, the run's problem becomes `slot-starved: waited N s for a heavy slot` and the phase stops; it is a set-up finding (« rehearse again »), never a criterion finding, the criteria not yet run are not reported one by one, and, being a failure, it is never reused (§ 4.5.4, § 4.5.5); § 4.6 says a rehearsal discounts waits while the real gate, alone on the machine, does not; FR1-7 rewritten (a 1.8 s budget against 1.7 s of waits passes; a 0.3 s budget against a 0.8 s wait stops `slot-starved`, the next criterion not run, the result rerun by the next rehearsal), mutant `wait-extension-unbounded` |
| Opus 1 | the wait file could not tell concurrent outermost heavy.sh calls apart, a job killed in the queue or refused on load (exit 75) left a `queued` line open, and overlapping waits were summed | lines keyed by the heavy.sh pid (`queued <pid> <epoch µs>`, then `<pid> <seconds>`); `cleanup()` writes the closing line of a job that never ran; the runner credits the union of the queued intervals, never their sum (§ 4.6); FR1-6 `parallel` (two concurrent calls: the union is credited, the sum would read as a wait longer than the run) and `forged` in the pid format; `heavy_cap_test.py` `test_wait_file_closes_every_wait` on the real heavy.sh (two concurrent calls by pid, an exclusive load wait refused with 75, a job killed in the queue: exit 143 and its closing line); mutant `wait-sum-overlap`; the closing line's removal was checked by hand to fail that test |
| Opus 3 | `queue_free` trusted any `--timeout`, another tool's included | the cap counts as heavy.sh's own only as `heavy\.sh\s+(--exclusive\s+)?--timeout …`; FR1-6 `foreign` (`true --timeout 0.3 && heavy.sh --timeout 0.6 …`: the wait counts), mutant `foreign-timeout-trusted` |
| Opus 4 | stale text: the mutants comment of `gates/FR1.toml` (« 25 single tests, not 26 full runs », an overlong line) and D.1's 37.7 s and 60 s cap | the comment gives the current count (one control run plus 33 single tests) and the inner 60 s cap; D.1 points here; the gate's header cites appendix D |

Found by FR1's own cap rule while measuring: the control run of `mutants` runs the whole suite (27.6 s with the new
FR1-6 and FR1-7 cases) under an inner 30 s cap, too close: the inner cap is now 60 s. The suite grew (FR1-6 has eight
rehearsed criteria, 14 s; FR1-7 8 s), so `mutants`, with seven FR1-6 and five FR1-7 mutants, went from about 92 s to
155 to 182 s.

**Each criterion run verbatim on the final gate, 2026-12-22 (after D.3).** Base half (B + D outside the worktree):
structure, py, mutants, heavy-cap and fixtures exit 1 with their `red_because` matched (none matches ""), runner-tests
exit 0 in 22.7 s, github and simplify-report exit 1, executable. Witness half (the prototype): py exit 0 in 443.1 s of
which 415.6 s waiting for a slot behind other blocks' heavy jobs (its wait file, live: `queued 2084281 …`, then
`2084281 415.595290`), so 27.5 s of work; mutants exit 0 in 154.6 s (33 killed); runner-tests exit 0 in 10.7 s;
heavy-cap exit 0 in 28.0 s; fixtures exit 0 in 30.1 s (13 fixtures, none failed); structure exit 1 on the wiring of
§ 8 only; github and simplify-report exit 1, executable. Three measures each in `gates/FR1/FREEZE.md`. G-1 to G-4:
None; caps 800 s within `max_minutes = 14` (structure 20, py 45, mutants 280, runner-tests 120, heavy-cap 45, fixtures
90, github 180, simplify-report 20); fixture SHA-256 `1528afa3…3651a7` pinned.

### D.4 Re-check: Codex review 5 and Opus review 6 (both ACCEPT), two minor fixes (2026-12-22)

| # | Finding | Fix |
|---|---------|-----|
| Opus 1 | the wait credit assumes a criterion does no work beside a queued heavy.sh: a sibling job working while another queues would have its work credited as wait | stated in § 4.6 as a limit of the discount; no FR1 criterion has that shape |
| Opus 2 | CPU contention is not discounted: `fixtures` took 67.9 s with no slot wait at load average 6, past its 90 s cap / 1.5 | stated in § 4.6; that measure counts like any other, so the `fixtures` cap goes from 90 to 105 s (>= 1.5 x 67.9 = 101.9 s), the measure added to `gates/FR1/FREEZE.md` |

Then: G-1 to G-4 None, caps 815 s within `max_minutes = 14` (840 s); `fixtures` run once verbatim through heavy.sh:
exit 0 in 34.4 s, no slot wait, 13 fixtures, none failed (load average 2.5).
