# MR1 — reviews of the plan and the gate before the freeze

Reviewer: blind Opus (standard tier: blind Opus with a checklist), read-only, no tests run.

## Round 1 — REJECT

1. major: `lockfile` normalised only `vite@X.Y.Z`; the importer's `specifier:`/`version:` and the dependents' `vite:`
   lines would differ with a correct bump. Fixed: the criterion parses package keys and the importer, no textual diff.
2. major: « nothing else moves » was false: vite 8.3.7+ asks `rolldown ~1.2.18` (bindings, oxc types, the wasm32
   binding's runtime). Fixed: measured with `pnpm install --lockfile-only` on a copy; allowlist of moved packages;
   plan corrected with each package's date.
3. minor: the package.json check did not check the new line. Fixed.
4. minor: `build` before any install. Fixed: after `fe-check` (whose `fe:install` is `--frozen-lockfile`).
5. minor: evidence in `.task/` (ignored). Fixed: `gates/MR1/`.
6. minor: e2e caps unmeasured. Fixed: measured on main, 65 s and 31 s; caps 450 s and 300 s.
7. minor: the helper's timing argument holds; optional app marker. Recorded and set aside in the plan, with the reason.
8. minor: the helper criterion matched tokens in comments. Fixed: comments stripped, `waitForFunction` required.
9. checked: 8.3.8 past the age rule, red-for-the-right-reason, E2E4h filed in `PROGRESS.md`.

## Round 2 — ACCEPT

The new parse reads every key of both lockfiles (170 and 177); main fails, the candidate passes; every moved package
is allowed and past 7 days. Minors taken: the added versions pinned in the criterion; the `@emnapi` prereleases named
in the plan; « ~1.2.18 » reworded to the resolved 1.2.19.
