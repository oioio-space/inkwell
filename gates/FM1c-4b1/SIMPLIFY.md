# FM1c-4b1: review and simplification of the whole diff

Reviewer: a blind Opus session (high effort, security) that wrote neither the rules nor the code, in three rounds; findings
decided and checked by the integrating session, which read the whole code. The code is the prototype of the specification's
author, reviewed line by line, with the tests frozen before it.

Rules first: two blind security reviews (REJECT for three must-fix, then for one), all findings applied before any product
code. Then the final code: ACCEPT, no defect of correctness or security.

## Applied

- **S1, one union of a frontier and its ancestors:** `binder.past` copied `view.past`; it is gone, and `view.past` serves the
  order kept for the keys too. Mutants B3, B6 and the older T7 of PQ1d2a follow the line and are caught.
- **M1 of the second review:** what a departure is worth is remembered by the op, not by its position: an op that comes out of
  order moves every position after it. `List.cuts` keeps it when the order is rebuilt: 320 ms, now 1.0 ms.
- **N1:** the cost of a record stored while the waiting room is full is in the note, for the budgets of FM1c-5.
- **N2:** the comment of `Tick` says when a waiting record is forgotten; one needless format call in a test.
- Older catalogues whose line moved: MK1 and MK5 of TC1, T7 of PQ1d2a, each replayed and caught by its own test.

## Set aside

- `bitset`, `cmpHash`, `ascending` shared between `protocol/trust` and `protocol/policy`: about 20 lines; a third package or
  exported names would cost more.
- The encoding passed from `Apply` to `verify`: microseconds, for one more field.
- The same memory of departures for the whole fold (194 ms to 1.2 ms on a hostile list): another block's code, filed under TR1.
- Parents looked up before their set is built, for a full waiting room: no gain measured, and the cost is bounded.

## mutation protocol/trust

95.39 % on the prototype (352 killed, 17 lived; `MEASURED.md`), two mutants above the floor. The 17 are those that
`gates/FM1c-4a/SIMPLIFY.md` gives reasons for, and none is on a line this block adds; the eighteenth, the order in which waiting
ops take the last places, has its test now. `protocol/policy`: 97.22 %, the two survivors change no answer (`MEASURED.md`).

## Verified

- 51 code mutants of 51 caught, each by its named test. The admission against a naive reference on 8,000 random orders of
  arrival, the bound key on 2,000 random lists; 1.6 million inputs in the decoder; race detector clean.
- Hostile input: counts are checked before any allocation, sizes before the signature; what is kept is bounded (256 waiting
  records of 8 KiB, 1 KiB of ancestors per record). Nothing is stored before the last check.
- Locks are always taken in one order, the journal's then the list's.
- Nothing in the application calls the package yet: FM1c-5 does.
