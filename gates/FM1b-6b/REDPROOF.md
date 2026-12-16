# FM1b-6b — red proof before the freeze

Main cd082d7f, built by `mise run e2e:build` with a temporary probe in `UrlHistory.update`. The probe logged:
- every record already held that a read was about to add again;
- every read that was « whole », or whose doc lacked changes `#seen` had.

It was checked in the binary (`strings bin/inkwell-server`). The probe and the experiment below were removed
afterwards; their copies are in the integrator's archive (`FM1b-6b-probe`).

## Results

| Runs | What ran | Loser | Duplicate read | Page error |
|---|---|---|---|---|
| 5 | `fm1b6b.spec.ts` (FM1b6b-6, 7) | not logged | none | none |
| 6 | the same, loser logged | 6 Bob, 6 Alice | none; whole reads only at a page's first read | none |
| 4 | FM1b6b-6 after four replacements by Alice | 3 Bob, 1 Alice | none | none |
| 10 | the walkthrough's own scenario b (`walk-fm1b6a.spec.ts`, its config) | 10 Alice (the failing orientation never ran) | none | none |
| 6 | FM1b6b-6 with 40 s on the told page before the menu (experiment) | 1 Bob, 5 Alice | none | none |

FM1b6b-6 opened the list from the menu in at least 9 runs where Bob lost (5, 3 and 1 in the logged series), with no
error. The walkthrough met `each_key_duplicate` on 4 of 4 such runs on FM1b-6's binary, and 1 of 1 on c3f3648's. Main
cd082d7f differs from c3f3648 by FM1b-6a alone. All series took 24 to 30 s for fm1b6b.spec.ts (both tests: 29.5 s).

## Conclusions

- The mechanism is proved at the unit level: `A.getChanges(seen, doc)` does not throw for a doc that is not a
  descendant, and a concurrent or older doc leads to a change read twice (plan §1).
- No probed run took that path, and the walkthrough's trigger is **not reproduced** here.
- Found during the code: the snapshots of one document share a backend that `getChanges` and `getAllChanges` read to
  its end. A snapshot read after G moved on, as `#reconcile` does after an await, hands over changes the next read gets
  again (plan §1). The probe measured the probe's own `seenAhead` with the same unbounded call, so the table above
  could not see this case. FM1b6b-1's last case reproduces it, red before the fix.
- The mechanism is fixed in FM1b-6b (`UrlHistory` reads from the frontier its last read reached; FM1b6b-1's last
  case). UX-FM1b6a-2 stays open for FM1b-6c, which confirms on the walkthrough's harness that the list opens when
  Bob's version loses, or else examines the drawer's other keyed lists.
- UX-FM1b5-2: FM1b6b-7 passed on main in all 11 runs. On this machine the bytes land before the list is open, so the
  race is not met. Vitest FM1b6b-3 carries the class (the list must follow Go's answer without a change of its hashes),
  and FM1b6b-7 is the person's-path smoke.
