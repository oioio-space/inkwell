Verdict: **ACCEPT**

- **Correctness** – IV‑2 now consumes only a member’s outstanding ticket when the Redeem is answered with a Welcome; refusals/no‑answer leave it alone. The implementation (`Decide` sets `Consume`, `flow` consumes after decision), specification (§8.2.1), and tests are consistent.
- **Security** – The change eliminates the replay window where an already‑served invitation remained usable by another device for 15 min (cross‑device test passes `Invalid`). Denial‑of‑service resistance improves because a consumed ticket frees a host slot immediately.
- **Completeness** – Spec text added, vectors updated (`lobby‑redeem‑member‑ticket‑outstanding` expects `consume: true`), oracle invariant ensures any Welcome‑on‑Redeem‑with‑ticket consumes, and the integration test (`TestMemberRedeemSpendsTicket`) covers 2×MaxTickets exhaust and cross‑device refusal. No missing edge case.
