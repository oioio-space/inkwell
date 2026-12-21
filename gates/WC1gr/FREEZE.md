# WC1gr freeze

WC1gr supersedes `gates/WC1g.toml` (frozen 2026-12-20, freeze notes in `gates/WC1g/FREEZE.md`).

Why: the full gate of WC1g on 2026-12-21 failed `contended` before any walk ran. Its command hands
`scripts/wc1-webkit.sh --native-only "$out/walk"` a directory it never creates, and the script refuses any evidence
directory that does not exist (`scripts/wc1-webkit.sh:10`, since 64d1ec0d, 2026-11-21): « Expected an existing
absolute evidence directory », exit 2, then the check fails on the missing `native.jsonl`. The WC1g freeze measured
the contended walk by hand (two runs at 25 %, each red on a 1 s step bound) instead of running the criterion's
command as written, so the defect went unseen.

Only change: `mkdir -p "$out" "$out/walk"`. The report paths move to `gates/WC1gr/` and the candidate check names
WC1gr; every other byte of the criteria is WC1g's (checked by a diff after mapping the two names back). The reports
are WC1g's, carried over; `GITHUB.md` names WC1g's green candidate run 50706418724, on this exact tree (only the new
gate's own files and bookkeeping differ, exempt under rule G-4).

Red on base: as recorded for WC1g (lost, bounds and contended red on the base for the right reason); the fix only
lets the contended command reach the walk. G-1 to G-4: no problem.
