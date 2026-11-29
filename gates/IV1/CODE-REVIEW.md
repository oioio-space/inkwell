**1. Idempotence key** — The authenticated device key (via `KeyOf`, bound by Noise/TLS) is the only identifier used for membership. In `Host.decide`, `s.Member` is set from `h.cfg.List.Role(key) > 0`. A non‑member has role 0, so `s.Member` is false; the decision follows the stranger path. The `requester` helper validates the key and rejects invalid ones, so a non‑member cannot reach the member branch.  
*File:* `internal/invite/flow.go` `decide` and `requester`.

**2. Replay / double admission** — The per‑host admission lock (`deciding` channel of size 1) serialises decisions. A request acquires it, checks the ticket (outstanding), signs and consumes before releasing. A second concurrent request with the same secret will see no ticket when it runs (already consumed) and is refused. Expiry or cancel cannot cause a double admission because the lock covers the whole decision including the consume. No two requests can both sign an Add.

**3. Size cap** — The decision checks `FitsNow` (for members) or `Fits` (for strangers with a valid ticket) before signing. If the check passes, the Welcome after adding the new op is guaranteed ≤ `MaxReply`. The `reply` function has a safety check `len(welcome) > MaxReply` for non‑sign Welcomes, but under the lock the list cannot grow unexpectedly. No oversize Welcome can be sent, and a signed Add never produces an over‑size Welcome.

**4. Retry timing** — `invite.NextAttempt` implements 2‑4‑8 s back‑off, 4 attempts, budget from first send, and an attempt’s own deadline. In `internal/app/invites.go` `attempts` uses these values exactly. The join window (`untilClosed` sentinel) is open while `enter` runs and closed via `defer closeWindow()`; it never outlives the request. IV‑5 and IV‑7 are met.

**5. Supersede** — `lock` increments a per‑key sequence (`queued`). If a newer request arrives before the lock is granted, the older one’s sequence is no longer the newest; after acquiring the lock it releases the token and returns no answer. It never reaches `decide` and cannot sign. The “not yet started deciding” condition is honoured.

**6. 10 s decision deadline** — `decide` checks `s.Elapsed >= DecisionTimeout` before calling `Issue`. Additionally, `issueBefore` (wired via `Wiring.IssueIf`) checks the deadline again on the wiring goroutine just before the signature, returning `ErrLate` if it has passed. Both paths result in `ReasonFailed`; a late commit is impossible.

**7. Purity of the protocol module** — `protocol/invite/decide.go` (`Decide`, `NextAttempt`) is pure: no I/O, no clock, no inkwell imports. The host’s `decide` method only gathers fields and calls `Decide`. No decision rule remains in `internal/invite`; all logic lives in the protocol package.

**8. Mutation survivors equivalence** — All five survivors are semantically equivalent because the mutated check only affects inputs that are already invalid or that produce identical behaviour:
- `len(b) > MaxRequest` → `>=` : 4096‑byte input is never a valid request (max valid is 305), so both reject.
- `len(s) > maxFieldLen` → `>=` : a 255‑byte string is unchanged by slicing `s[:255]`.
- `v > MaxReply` → `>=` : for a length of 262 144 the remaining buffer is insufficient → truncated error in both.
- `r.err == nil` → `!=` : failing to set an error yields a zero length, later decode fails → same error.
- `len(s) < len(textPrefix)` → `<=` : “inkwell1:” produces an empty body that fails version decoding in both.
Each gives the same verdict on every input.

**9. J‑2 behaviour change** — After “Annuler”, the same device is already a member (admitted before the Welcome was lost/cancelled). The re‑issued invitation text re‑applies IV‑2: it gets the Welcome without signing, no ticket consumed. The page’s message “Invitation annulée… demandez une nouvelle invitation” is intended for a new device that cannot use the spent ticket; for the already‑admitted device the join succeeds silently, so it is coherent and safe.

**10. IV‑8 rate limit exception** — The 2 s spacing only applies to “member asks again” Welcomes (IV‑2), not to the admission’s own Welcome. That Welcome is given at most once per admission and is excluded from the rate counter. A member whose admission Welcome was lost can therefore retry immediately and get an answer; subsequent repeated requests are still limited to 128 KiB/s. The bound’s purpose (preventing a Byzantine member from repeatedly pulling the full list) is preserved, and no amplification vector is opened.

---

**Other findings**  
No further defects were identified in the diff. The implementation follows the spec precisely; all gating criteria pass, and the explanatory comments and tests cover the edge cases.
