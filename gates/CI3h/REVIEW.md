# CI3h — blind review before the freeze (Opus, 2026-12-01; light tier)

Checklist: does the fix remove the cause (slow mirror downloads at job time) rather than hide it; apt-archive caching
correctness (dpkg state, staleness, key, `--no-download`, partial hits); Playwright browser cache; can each criterion
pass while the rule is broken, is each red for the right reason, is the github criterion achievable; security.

Findings (8, all applied before the freeze; the plan's « Review » section gives each change):

1. High — the browser cache key did not name the browser (e2e WebKit and netsim Chromium shared one key).
2. High — the github criterion could not pass with one branch per run (a cache is scoped to its branch): the hit run
   is dispatched on the miss run's branch after it ends.
3. High — an exact key keyed on the image version sent every .deb back through the slow mirror at each new image:
   restore-keys without the image version, update then `--download-only` reusing matching debs, autoclean before save.
4. Medium — later apt calls read other lists than ci-apt.sh: `APT_CONFIG` exported for the job; dbus-user-session in
   the GTK list.
5. Medium — recommends undecided: one transaction with `--no-install-recommends`, as Playwright; the candidate run
   proves nothing is missing.
6. Medium — the budget was checked between phases only: each apt call runs under `timeout` with the remaining budget.
7. Low — step order unchecked: the apt step precedes mise-tools, and build-iproute2.sh in netsim.
8. Low — release.yml and sandbox-probe.yml keep the uncached path: out of scope, block CI3i.

Checked against Playwright 1.64.1's source: `install-deps --dry-run` runs `apt-get install -s --no-install-recommends`
and exits 1 naming the missing packages; the `lists` criterion parses the real dependency table.
