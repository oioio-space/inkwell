# PQ1d2c4c, code review

Free model via opencode (cross-family), 2026-12-09, on the code diff after the smoke. Ten findings: one accepted
(fixed), nine rejected with evidence. The reviewer's reasoning is not trusted by default: each claim was checked.

## Accepted

| # | Finding | Change |
|---|---------|--------|
| 3 | `ASK-4` compares the nameless row to Node's raw `os.hostname()`, but Go cleans the machine name (`identity.MachineName`, `invite.CleanName`: letters, digits, space and `-_.[]`, 40 code points; « machine » when empty). | `frontend/e2e/ask.spec.ts`: a helper `machineName()` ports the §8.9.1 rule and the test expects the cleaned hostname; the title is unchanged. |

## Rejected

| # | Finding | Evidence |
|---|---------|----------|
| 1 | Race in `await`: a person's answer overrides T_ask or the end of the window; the model says « T_ask first ». | The comment of the model compares T_ask with the end of the window, not with a person's answer. A person's answer that arrives with the timer wins by the drain in `Host.await` (`internal/invite/flow.go`, « a person answered before the timer or the stream: that came first »), which predates the block, is commented, and agrees with IV-4 « the first of these causes ». |
| 2 | `reader.take` does not advance on overrun and leaves bytes. | `take` records the error (`truncated`) on the first overrun, and `done()` returns `r.err` before it looks at the bytes left, so any overrun is a decode error, never a reply. Proved by the vectors `rp-hello-name-overrun` (name length 255, 254 bytes follow) and `rp-refused-short`, and for bytes left over by `rp-hello-trailing`, `rp-refused-trailing`, `rp-hello-over-long`; all reject in the Go reference and in the independent runner (`vectors-go`). |
| 4 | `hello()` reads `visible` and `name` under the lock, then decides without it. | The snapshot is the intended semantics: a Hello answers the window as it was when it was read; a close that follows ends the Asks, not a Hello already answered. Reading under the lock is what keeps `visible` and `name` consistent (now one helper, `visibleName`). |
| 5 | A peer can send 255 valid bytes that clean to more than 40 code points. | The joiner cleans to 40 code points whatever arrives (`CleanName`, §8.9.1; vector `rp-hello-name-255`: 255 bytes accepted, shown as 40 code points); the 255 bytes only bound the framing. |
| 6 | `MaxReply = 769` is far above a Refused (2 bytes). | 769 is the spec bound (1 + 3 × 256, §8.9.1: the largest Hello); the reply is length-checked against it, then decoded by kind, and a Refused with bytes left is malformed (`rp-refused-trailing`). The mutant G11 and `rp-hello-max` keep the bound. |
| 7 | `remember` purges expired entries before evicting, so it can evict active ones. | Purge then evict keeps the 64 newest live judgements, which is the spec (« les plus anciens oubliés d'abord »): expired entries are not judgements any more. `TestDeclineMemoryForgetsOldest`, mutant G17, and the model property `OldestForgottenFirst`. |
| 8 | No test catches the `await` race. | As #1: there is no race to catch; the order is the one of the pre-existing drain, and the controlled-time tests (`TestAskEndReasonOnTheWire`, `TestAskReasonModel`) prove each cause. |
| 9 | `DecodeRequestV2` leaves bytes unconsumed on a truncated request. | As #2: it shares `reader` and `done()`, so a truncated request is `ErrMalformed`; the request vectors of `lobby2.json` cover it. |
| 10 | `WelcomeDeadline` relies on an explicit `int64` cast. | Correct as written: the cast is what prevents the overflow at 16 MiB, and `protocol/invite/welcome2_test.go` exercises the function. |
