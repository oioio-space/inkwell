# DEP3 — /simplify review

Reviewer: Opus (integrator session), 2026-12-02

Scope: `frontend/pnpm-lock.yaml`, ws's resolution (4 lines).

## Applied

- `pnpm update --depth Infinity ws`: the lockfile resolves ws 8.23.0 within happy-dom's `^8.21.0`; no override, no
  direct dependency added, no range changed.

## Set aside

- A `pnpm-workspace.yaml` override pinning ws: unneeded, the dependent's range already admits the fix; an override
  would outlive the advisory and hide future resolutions.
- Moving happy-dom to a newer release: its latest (21.0.4) is the one in use.

## Verified

- `pnpm why ws`: one version, 8.23.0, through happy-dom only; grype on the regenerated SBOM passes `--fail-on high`.
