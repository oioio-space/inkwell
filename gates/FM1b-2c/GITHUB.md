# FM1b-2c — candidate run (SB2a1)

Dispatched by `scripts/candidate.sh fm1b-2c 05fe3f6` on 2026-12-15, after two refused pre-push CIs (cover:check on
internal/filelock, then fe:check on the vite alias; both fixed at the root, db0a880 and 05fe3f6).

The first run, 49467281147 (candidate/fm1b-2c), was red on persistence.spec.ts alone: FM1b-2a's lease refuses a
second process over a held folder, which the test did; fixed in the test (9982c84, override db65772). This run is on
candidate/fm1b-2c-2 at db65772.

run: 49473208477
