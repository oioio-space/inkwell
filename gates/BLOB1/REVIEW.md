**No major finding.** The hand-off correctly lifts the ordering bug without unbounded resource use or starvation beyond the existing slot guarantees. The analysis below covers the design as shown.

---

### 1. DoS: resource leaks, slot pinning, starvation

**No unbounded expansion.** The new per-peer `load` struct enforces:

- `slots ≤ 2`, `sending ≤ 2` → at most two reads (each up to 1 MiB) and two in-flight sends per peer.
- `len(next) ≤ sending` → at most as many waiting `Want` values as sending slots, i.e. ≤ 2 small structs per peer.
- `v.serving ≤ MaxServing` (global) and `l.slots ≤ 2` (per peer) remain the only gateways to a new slot; a hand-off does **not** create a new slot.

A peer that reads very slowly (`send` blocks) holds its own slots, but cannot exceed its share. Other peers are only affected when the global limit is reached, and then the share rule and BUSY apply as before. The hand-off does **not** let a peer exceed 2 concurrent service units, nor does it let the server accumulate unlimited goroutines or buffers.

**One minor observation** about the busy limit (pre-existing, unaffected by the hand‑off): the implementation uses a concurrency cap of 32 BUSY replies globally, not 32 per peer per minute as the spec asks. An attacker who keeps a slot in `sending` can hand‑off requests without ever being told BUSY, but total throughput stays bounded by the two slots; this does not create a new DoS vector.

---

### 2. Correctness

**Counter integrity**

- `v.serving`, `l.slots`, `l.sending` are incremented and decremented strictly under `v.mu` and only in the paths that hold/return a slot. A hand‑off does not modify them; the slot is reused later without re‑counting.
- The busy counter is decremented after `send` regardless of failure, so it cannot drift upward (unbounded increment) – if `send` fails, the next request still sees an accurate cap.

**Map entry lifecycle**

- A load is removed from `v.servingBy` only when `l.slots` reaches 0, which can happen only after all `next` entries have been drained and the slot released. The pointer to `l` held by the `serveSlot` goroutine keeps the struct alive; no use-after-delete.

**Concurrent access**

- `handle` runs synchronously on the `Recv` loop, so only one invocation per peer at a time. `serveSlot` runs in its own goroutine but takes `v.mu` for every mutation of `l`. The hand‑off check `len(l.next) < l.sending` and the following `append` are atomic with respect to `serveSlot`' modifications, avoiding a lost waiter.
- The interleaving that caused the original bug (client sees reply and sends a new `Want` before the slot’s goroutine finishes) is now handled by the hand‑off: the slot is kept in `sending` and the new request attaches to it, so it is served even though the original goroutine hasn’t returned.

**No lost or duplicated answers**

- Every waiting request is appended to `l.next` and later popped by `serveSlot`; the slot never ends while `next` is non‑empty. Context cancellation makes `send` return an error, but the loop still serves the queued requests and finally releases the slot.
- A request that cannot be handed off receives a BUSY (or silence after the cap), so no silent drop.

**Edge case when both slots are reading (not yet sending)**  
If a peer has two slots in the reading phase (`sending == 0`), a new `Want` does **not** match the hand‑off clause and correctly receives BUSY (or silence). This matches the requirement that the server not serve requests for which no reply has been sent yet.

---

### 3. Spec conformance with §8.1 and §10.6

- **§8.1 Appariement / outstanding requests** – The server does not track outstanding requests; the hand‑off does not change that. A conforming client keeps at most 2 requests in flight; the server’s per‑peer slot limit of 2 matches this. The hand‑off ensures that a request that finds the peer’s slots all in `sending` can wait without being told BUSY, which preserves the invariant that a peer never sees BUSY because its own answered request is still counted.
- **§10.6 Plafonds partagés, part fixe** – The table entry “demandes de vrac servies : 2 par pair, `max(8, 2 × n)` au total” is satisfied: per‑peer 2, global `MaxServing`. The hand‑off does not allow a peer to exceed its share; it merely re‑uses a slot that is already assigned to that peer, which is consistent with “un principal sous sa part est toujours admis”.
- **BUSY semantics** – The server sends BUSY when neither a free slot nor a hand‑off is possible, with a concurrency limit (pre‑existing). The hand‑off does **not** produce spurious BUSY for conforming requesters.

No spec violation introduced by the hand‑off.

---

### Minor notes

1. **`l.next` capacity growth** – The slice backing `l.next` can grow if a peer repeatedly hand‑offs more than the per‑sending limit, but it is bounded in length and is discarded when the load is deleted. Not a DoS concern.

2. **Busy round‑trip overhead** – When a request cannot be handed off, a BUSY reply is sent in a separate goroutine. If many such BUSYs are generated concurrently, the total goroutine count is capped by `maxBusyReplies`. This is unchanged by the patch.

3. **Absence of request‑deduplication** – The server does not prevent a client from sending two concurrent `Want`s for the same `(hash, offset)`. This is a client‑side spec requirement, not enforced, but the hand‑off imposes no additional risk: duplicates would be queued or get BUSY equally.

*Line references* are to `internal/blob/service.go` after the fix, as quoted. The concrete interleaving that previously caused “slot not released” is documented in the ROOTCAUSE and is fixed by the hand‑off; no new interleaving breaks correctness under the described concurrency model.
