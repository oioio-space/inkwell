# E2E4e — pre-freeze review

Reviewer: blind Opus (standard tier; Codex out until 2027-01-06, the agy quota and Grok credits out), two rounds, on
the plan `docs/plans/2026-12-16-e2e4e-claims-seen-at-attach.md` and `gates/E2E4e.toml`, with the code and the specs
they target.

## Round 1

- Major: seeding every claim held at attach would make an earlier session's own claim count as `mine` at once, so
  PRV-108, E2E3j-E1 and the `actor()` helpers of offline.spec.ts and UX-X04b.spec.ts could stop waiting before this
  session's claim lands. Applied: own claims held at attach are not recorded (`mine` keeps meaning this session's);
  the proof that each session writes its own claim is stated in plan §2; E2E4e-4 and the mutant `seedmine`.
- Minor: the root cause rests on that rule too (now stated); netsim's report would read an attach time as a write time
  (applied: `atAttach` in `ClaimSeen` and in the report); a handle not ready at attach (applied: seeding on
  `whenReady`, E2E4e-5, mutant `noready`).
- Nits: inner mutant caps above the outer one (applied: 45 s × 7 inside 330 s); `hash` unchecked (applied: E2E4e-2);
  no netsim run (stated in plan §2: a report reader, its one-field change checked statically).

## Round 2

- No major finding; findings 1 to 6 resolved.
- Minor: the netsim static check depended on separators (applied: separators and whitespace removed before the
  comparison; tried on the planned edit, green, and on the unchanged file, red).
- Nit: no test of « nothing after stop » (applied: in E2E4e-5, mutant `afterstop`).
