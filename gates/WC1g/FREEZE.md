# WC1g freeze

Gate gates/WC1g.toml frozen on 2026-12-20, after three passes of the specification review (gates/WC1g/REVIEW.md).

Red for the right reason:
- lost: TestWalkWaitLost and TestWalkWaitLate do not exist, and the `-run` pattern of scripts/wc1-webkit.sh does not
  run them (checked: the target pattern passes, the grouped `WalkWait.*` variant fails);
- bounds: about 25 per-step duration literals in cmd/inkwell/wc1_native_test.go; walkBudget,
  gnomeQueryEndSessionReply and the goodbye-cause check are missing;
- contended: on this tree, both measured runs at CPUQuota=25% failed, each on a 1 s step bound;
- simplify-report: no reports; github: no candidate run.

Passable: the contended walk's cost was measured (425 s before the first test, about 455 s per walk, so 1 335 s
against 1 600 s); GNOMELogout's 1 s gnome-session contract held in 8 of 8 quota runs. G-1 to G-4: no problem.
Deadline 2 420 s within 45 min.
