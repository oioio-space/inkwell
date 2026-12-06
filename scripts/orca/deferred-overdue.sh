#!/usr/bin/env bash
# Orca automation precheck (block ORC1, docs/plans/2026-12-07-orc1-orca-method.md): exits 0 only when the weekly
# audit of deferred gate obligations (method v2, rule 6) fails, so the automation's agent starts only when an
# obligation is overdue.
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1
! python3 scripts/gate.py --deferred >/dev/null 2>&1
