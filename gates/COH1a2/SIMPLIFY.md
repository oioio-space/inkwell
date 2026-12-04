# COH1a2 simplify notes

Scope: rename `app.Admission` to `app.Membership` (`Admit` to `Allows`, `NewAdmission` to `NewMembership`) in
`internal/app`, plus four glossary rows.

- Reuse: nothing new added; the type keeps its fields and methods, only names and comments change.
- Applied: doc comments say "membership" where they meant the policy; `TestAdmit` became `TestAllows`; the error
  strings of the tests name `Allows`.
- Discarded: renaming `p2p.Options.Admit` (a func field of the transport, a connection-admission hook, D7) and
  `protocol/admit` (public, ADR 0034); renaming the TS `Admission` class (message admission, other owner).
- Discarded: comments that say "admission" for a guest's join in flight (`attest.go`, `enforce_test.go`): the
  protocol meaning, unchanged.
- Efficiency: no runtime change; no benchmark needed (not on a hot path edit).
