module LinkProof

-- Block PQ1f, spec §8.8, ADR 0049: the link proof. Each end of a TLS 1.3 connection signs, with the composite of its
-- ML-DSA-65 key and its Ed25519 identity (§3.5), the connection's channel binding (RFC 9266 tls-exporter), its own TLS
-- role and the two identities the connection presents. The verifier accepts the peer's proof only if it carries this
-- connection's exporter, the peer's role, these identities, and the key it expects for the peer's identity (the key
-- bound in a member list, or the one a ticket pins).
--
-- Threat: a quantum adversary forges any Ed25519 signature, so it can present any identity on a connection it ends
-- (TLS authenticates by Ed25519 only, §1.4.3); it cannot make an ML-DSA-65 signature under a key it does not hold.
-- It relays, replays and reflects proofs at will. TLS 1.3 without resumption gives each connection its own exporter.

sig Id {}
abstract sig Agent {}
sig Device extends Agent { id: one Id, pq: one PQ }   -- an honest device: its Ed25519 identity and its ML-DSA key
lone sig Quantum extends Agent {}                      -- the adversary
sig PQ { holder: one Agent }                           -- an ML-DSA-65 key; only its holder signs under it

fact Keys {
  all d: Device | d.pq.holder = d
  all disj a, b: Device | a.id != b.id
  all k: PQ | k.holder in Device implies k = k.holder.pq
}

sig Exporter {}
abstract sig Role {}
one sig Client, Server extends Role {}
fun other[r: Role]: Role { Role - r }

sig Conn {
  ends: Role -> one Agent,    -- the real TLS endpoints
  claims: Role -> one Id,     -- the identity each end presents (forged when the end is the adversary)
  exp: one Exporter
}

fact TLS {
  all disj c, d: Conn | c.exp != d.exp                                    -- TLS 1.3, no resumption: one exporter each
  all c: Conn | c.ends[Client] != c.ends[Server]
  all c: Conn, r: Role | c.ends[r] in Device implies c.claims[r] = c.ends[r].id   -- an honest end presents its own id
}

sig Proof { maker: one Agent, key: one PQ, role: one Role, pexp: one Exporter, ids: Role -> one Id }

fact Signing {
  all p: Proof | p.key.holder = p.maker                                   -- the ML-DSA half: only the key's holder
  all p: Proof | p.maker in Device implies
    (p.key = p.maker.pq and some c: Conn | c.ends[p.role] = p.maker and p.pexp = c.exp and p.ids = c.claims)
}

-- The key a verifier expects for an identity: the device's own (bound in a member list, or pinned by a ticket).
fun expected[i: Id]: set PQ { (id.i).pq }

-- The end at role r of connection c accepts proof p as the proof of its peer.
pred accepts[c: Conn, r: Role, p: Proof] {
  p.pexp = c.exp                                -- EXP: this connection's exporter
  and p.role = other[r]                         -- ROLE: the peer's role
  and p.ids = c.claims                          -- IDS: the identities of this connection
  and p.key in expected[c.claims[other[r]]]     -- KEY: the key expected for the identity the peer presents
}

-- §8.8.6: a proof an honest end accepts was made by the real peer of the connection, the device whose identity it
-- presents: no relay, no replay, no reflection, no proof under another key.
assert NoImpersonation {
  all c: Conn, r: Role, p: Proof | (c.ends[r] in Device and accepts[c, r, p])
    implies (p.maker = c.ends[other[r]] and p.maker.id = c.claims[other[r]])
}

check NoImpersonation for 4

-- Explorations: two honest devices prove themselves to each other; a relaying adversary holds a real proof that the
-- verifier refuses.
run HonestPair {
  some c: Conn, p, q: Proof | c.ends[Role] in Device and accepts[c, Client, p] and accepts[c, Server, q]
} for 4

run RelayRefused {
  some disj c, d: Conn, p: Proof | c.ends[Client] in Device and c.ends[Server] in Quantum
    and d.ends[Client] in Quantum and d.ends[Server] in Device and c.claims[Server] = d.claims[Server]
    and p.maker = d.ends[Server] and p.pexp = d.exp and not accepts[c, Client, p]
} for 4
