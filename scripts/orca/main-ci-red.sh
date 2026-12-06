#!/usr/bin/env bash
# Orca automation precheck (block ORC1, docs/plans/2026-12-07-orc1-orca-method.md): exits 0 only when the latest
# finished `ci.yml` run on main failed, so the automation's agent starts only when there is a red main to read.
# Any other state (green, running, gh unavailable) exits 1 and Orca records the run as skipped_precheck.
set -euo pipefail
conclusion=$(gh run list --workflow ci.yml --branch main --status completed --limit 1 --json conclusion -q '.[0].conclusion')
[[ $conclusion == failure ]]
