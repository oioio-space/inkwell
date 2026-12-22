# MQ2 — reviews

## Specification

Reviewer: Codex gpt-6-luna (high, rounds 1 and 2) and Claude Opus 5.5 (high, rounds 1 to 4), blind, as Orca workers
(Codex then ran out of quota until 2027-01-16: method v2 « When Codex is absent », standard tier keeps the blind Opus
review)

Round 1, both REVISE. Codex: a lexical search for exempt-path readers cannot prove a skipped task never reads them.
Opus, 11 findings, one blocking: G-4 failed open on any error of the plan; also keep lint:actions and scan the
published commits with gitleaks before a candidate push, keep govulncheck, refuse swallowed failures, test a failing
task, check CLAUDE.md step 8, typed interfaces, guards that always hold, rehearsed caps.

Round 2 (a runtime inotify watcher): Codex REVISE (stat and git-object reads unobserved); Opus REVISE (go build's VCS
stamping trips it on every run; disproportionate). Round 3 (per-task declarations on the CI1/CI3b keys, a
differential criterion): Opus REVISE on proportionality: the main-push gain is the netsim alone. Round 4 (the lean
rule): a proven main push runs the existing ci:core when the CI1 selector says skip on each proving head..tip, so
only the netsim is skipped; candidate pushes run ci:publish. Opus ACCEPT; Codex's last point is answered for the
decision by MQ2-6 (the selector's verdict is a pure function of paths, every exempt path inert) and the residual on
the netsim's own verdict is CI1's existing one, rerun by main's GitHub run. The step-8 change was confirmed by the
owner on 2026-12-22.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker

Round 1, REVISE: no path lets untested code reach main (G-4 first, exceptions refuse, row 3 drops only the netsim,
the task is validated before `mise run`, the gitleaks range is quoted right), but an import-time crash of the plan
exited 1, which the hook read as a G-4 refusal (a candidate push refused instead of running the full CI). Nits: plan
wording on other remotes, the promised type hints, stale candidate.sh comments, qpush's plan= field. Applied: an
excepthook installed first makes every uncaught exception exit 2 (scripts/prepush_plan_crash_test.py), plus the nits
and simplify S1/S2. Round 2: each fix verified, criteria replayed (named-tests and the crash test 8 OK, regression
132 OK, mutants A B C E F G killed, scan:secrets:pushed rc 0 on HEAD and 1 on an empty range). Nit N1 applied by the
integrator: Ctrl-C during the plan exits 130 and aborts the push instead of starting the full CI.

Verdict: ACCEPT

Correction to the frozen plan (§ « ci:publish », code review nit 2), recorded here because the plan is frozen: the
gitleaks range excludes what `origin` already has, so a candidate push (candidate.sh always pushes to `origin`) is
scanned exactly, but a push to another remote would skip commits `origin` has and that remote lacks; such a push is
not a candidate push, and ci:core keeps the full-history scan:secrets. The plan's « wider, never narrower » is wrong
for that case.
