-- The all-hybrid member list (round 3): ADR 0048, spec section 4.11 (block PQ1c). The user's decision (2026-12-06):
-- every list is hybrid from its genesis; classical ops and lists are refused. A device's identity is its Ed25519
-- key (its PeerID) plus its ML-DSA-65 key, both carried by the op that admits it (the genesis for the creator, an Add
-- for the others), signed by the admin that admits it. Rules of spec 4.11.3:
--   R-0 an op without a composite signature (op v1 or v2) is refused;
--   K-1 an op is verified under boundKey(past(o), author): the key carried by the STANDING admissions of the author in
--       its causal past that no standing Remove of the author follows; all the same, else (or with none) refused;
--   K-2 an Add of K carrying another key than boundKey(past(add), K) is refused; a standing Remove of K clears it,
--       so K may be re-admitted under a new ML-DSA key (B2).
-- Standing (spec 4.9 rule 3) is abstracted by rule 3(b) for removals: an op stands in a set of ops unless a Remove of
-- its author in that set precedes it or is concurrent to it (a removed admin's ops are inert).
-- Signatures are abstracted by who can make an op: the ML-DSA half only the holder of that key; the Ed25519 half
-- only the key's device, or the quantum adversary when it exists. Admins may carry any key in an Add (a mistaken or
-- stale invitation); the properties assume only that each device's first admissions carry its own key. The fold of
-- spec 4.9 is abstracted (a stored op counts).
-- Run: mise run alloy (every check must hold, every run must be satisfiable, every mutant must be caught).
module KeyBinding

sig Key {}
abstract sig Agent {}
sig Device extends Agent { key: one Key }
lone sig Quantum extends Agent {}
fact OneDevicePerKey { all k: Key | one key.k }

sig PQ { holder: one Agent }                  -- an ML-DSA-65 key; only its holder makes its half

abstract sig Op {
  author: one Key,
  past: set Op,                               -- strict causal past (transitive, acyclic)
  maker: one Agent,
  signedPQ: lone PQ                           -- the ML-DSA half; none: a classical op (v1/v2)
}
sig Other extends Op {}                       -- SetRole, Suspend, Resume
sig Remove extends Op { removed: one Key }
abstract sig Admission extends Op { subject: one Key, carried: one PQ }   -- exactly one key per admission
sig Add extends Admission {}
lone sig Genesis extends Admission {}

fact CausalOrder {
  all o: Op | o.past.past in o.past and o not in o.past
  all g: Genesis | no g.past and g.subject = g.author and (all o: Op - g | g in o.past)
}

fact Unforgeable {
  all o: Op | o.maker in key.(o.author) + Quantum            -- the Ed25519 half
  all o: Op | some o.signedPQ implies o.signedPQ.holder = o.maker   -- the ML-DSA half
}

pred concurrent[a, b: Op] { a not in b.past and b not in a.past and a != b }
-- o stands in s: no Remove of its author in s precedes it or is concurrent to it.
pred stands[o: Op, s: set Op] { no r: Remove & s | r.removed = o.author and (r in o.past or concurrent[r, o]) }
-- boundKey(s, k): the keys that the standing admissions of k in s carry, unless a standing Remove of k follows them.
fun boundIn[s: set Op, k: Key]: set PQ {
  {a: Admission & s | a.subject = k and stands[a, s]
     and no r: Remove & s | r.removed = k and stands[r, s] and a in r.past}.carried
}

-- Storage, decided on the op and its stored past only.
sig Stored in Op {}
fact Storage {
  all o: Op | o in Stored iff (
    o.past in Stored
    and (no o.signedPQ implies some none)                                  -- R-0: no classical path (v1/v2 refused)
    and (some o.signedPQ implies (
      (o in Genesis implies o.signedPQ = o.carried)
      and (o not in Genesis implies one boundIn[o.past, o.author] and o.signedPQ = boundIn[o.past, o.author])  -- K-1
      and (o in Add implies no boundIn[o.past, o.subject] - o.carried))))  -- K-2
}

-- The device of k was admitted with its own key: every admission of k that stands in the whole list carries a key
-- that k's device holds (a re-admission after a Remove may carry a new one, B2).
pred admittedHonestly[k: Key] {
  all a: Admission & subject.k | stands[a, Op] implies a.carried.holder = key.k
}

-- ── Properties ──────────────────────────────────────────────────────────────────────────────────

-- K-1, K-2, R-0 (spec 4.11.3): every stored op in the name of a device admitted with its own key was made by that
-- device, even with a quantum adversary: it can forge Ed25519, never the bound ML-DSA half.
assert NoImpersonation {
  all o: Stored | (admittedHonestly[o.author] and (all a: Admission & o.past & subject.(o.author) | stands[a, Op]))
    implies o.maker = key.(o.author)
}

-- B1 (spec 4.11.3): a removed admin cannot bind a key to anyone: every stored op is verified under a key that an
-- admission of its author standing in the op's past carries.
assert RemovedAdminBindsNothing {
  all o: Stored - Genesis | some a: Admission & o.past |
    a.subject = o.author and a.carried = o.signedPQ and stands[a, o.past]
}

-- R-0 (spec 4.11.3): no classical op is ever stored.
assert NoClassical {
  no o: Stored | no o.signedPQ
}

-- K-2 (spec 4.11.3): along any causal chain, the stored admissions of a device carry one ML-DSA key.
assert OneKeyPerDevice {
  all disj a, b: Admission & Stored | (a.subject = b.subject and a in b.past and stands[a, b.past]
      and no r: Remove & b.past | r.removed = a.subject and stands[r, b.past] and a in r.past)
    implies a.carried = b.carried
}

check NoImpersonation for 5
check NoClassical for 5
check OneKeyPerDevice for 5
check RemovedAdminBindsNothing for 5

-- ── Explorations (must be satisfiable) ─────────────────────────────────────────────────────────

-- The residual of spec 4.11.6: an admin that binds a key the device does not hold (a mistaken invitation) lets that
-- key's holder sign in the device's name, until the device is removed.
run MisboundKeySigns {
  some o: Stored - Admission | o.maker != key.(o.author)
} for 5

-- Two concurrent admissions of a device with different keys: an op of the device that sees both is refused.
run ConflictRefused {
  some o: Op - Stored, disj a, b: Add | a.subject = o.author and b.subject = o.author and a.carried != b.carried
    and a + b in o.past and a not in b.past and b not in a.past and o.past in Stored
} for 5

-- B2: a device removed, then re-admitted under the same PeerID with a new ML-DSA key, signs under the new one.
run ReadmittedWithNewKey {
  some disj a, b: Add & Stored, r: Remove & Stored, o: Stored - Admission |
    a.subject = b.subject and r.removed = a.subject and a in r.past and r in b.past and a.carried != b.carried
    and o.author = a.subject and b in o.past and o.signedPQ = b.carried
} for 5

-- The honest flow: a genesis, an Add carrying the newcomer's key, and an op of the newcomer.
run HonestFlow {
  no Quantum
  some a: Add & Stored, o: Other & Stored | o.author = a.subject and a in o.past
} for 5
