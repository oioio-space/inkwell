# MB2 — caps measured before the freeze

Machine: the project's usual dev machine, criteria run verbatim from gates/MB2.toml (the long ones detached, logs in
the scratchpad). Witness: the uncommitted MB2 tree (model + spec + gate) on base 46411276. Base: the same tree with
the witness files stashed (spec.md, CHANGES.md and the gate kept, as the freeze commit will carry them).

| Criterion | Measured (witness) | Measured (base, red) | Cap (>= 1.5 x) |
|---|---|---|---|
| spec | < 1 s, exit 0 | — (passes on the base too: the freeze carries spec.md) | 20 s |
| tla | 290 s, exit 0, 101 « ✓ IV1 » lines | 257 s, exit 1 | 1200 s |
| structure | < 1 s, exit 0 | < 1 s, exit 1 | 20 s |
| tooling | 3 s, exit 0 | — (passes on the base) | 120 s |
| protocol | ~25 s within the 320 s tla+tooling+protocol batch, exit 0 | — (passes on the base) | 300 s |
| lint | run by pregate on this tree (`mise run lint`), ~120 s | — | 600 s |
| inventory / github / simplify-report | after-candidate | — | 60 / 180 / 20 s |

Sum of caps: 20 + 1200 + 20 + 120 + 300 + 600 + 60 + 180 + 20 = 2520 s <= max_minutes 45 (2700 s).

## Red on the base, measured (2026-12-23)

- `tla` exit 1, first lines of the output:
  `MB2 tla: no IV1MemberAskNoSupersede run violating SupersededSilent` and
  `MB2 tla: 100 IV1 runs instead of 101` (the base's tla-check.sh lists 100 runs; every one of them green).
- `structure` exit 1:
  `MB2 structure: ['Invitation.tla: no Enqueue(d, s)', "Invitation.tla: Enqueue is not called by exactly the Redeem
  and member's-Ask branches", 'Invitation.tla: no SupersededSilent invariant', …]` (every pinned literal absent).
