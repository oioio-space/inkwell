# DW1 — state of the base at the freeze

Base: `main` 540bf478. Measured on this machine, the walk under a CPU quota (`systemd-run --user --scope -p
CPUQuota=…`), evidence in the integrator's archive (`scratch/walk-local/`, `scratch/dw1/`):

- two cores: 5 whole walks, 0 red (≈ 141 s each);
- one core: 5 whole walks, 1 red, `FullDiskRetry`, « GTK view state = 12, expected mask 2 » (≈ 230 s each);
- one core: `FullDiskRetry` alone, 20 runs, 0 red (243 s); the close cases then `FullDiskRetry`, 5 runs, 0 red (404 s);
- CI run 50021514903, first attempt: `FullDiskRetry`, « timed out waiting for durable »; the rerun green.

`structure` replayed: red, six reasons (no release in the disk fault, no release after the banner, no
`durable-failed` in `seed` or the probe, neither script reads its new variable). G-1, G-2, G-3: no problem.

## Review

Blind Opus, two rounds (`gates/DW1/REVIEW.md`). Round 1 REJECT (four majors), round 2 REJECT on one major, the first
close's held write (the typed key's throttled save held before the close, the close's flush queued behind it): taken
as written by the reviewer, « a write is held now » (`fault-held` counted from the last release), and the two minors.
No third round (method v2, rule 3): the fix is the reviewer's own, checked against the code by the integrator.
