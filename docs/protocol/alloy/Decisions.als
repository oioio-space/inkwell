-- Admin decisions outside the CRDT: admission A4 and the "standing" rule D1 of ADR 0030 section 2, on the answers of
-- the member list (spec section 4.2, rules SV-1 to SV-6; block FM1c-4a); then what the standing decisions say of a
-- file (spec section 4.4, rules PD-9 to PD-11; blocks FM1c-4b1 to 4b3): the register and the gesture. The third value,
-- `purged`, is in Registry.als until FM1c-14 gives it a record. The member-list fold (ADR 0017, spec section 4.9) is
-- abstracted: an op grants or cuts, and its effect is its standing (`Eff`) under rules 3(a), 3(b) and 4 and seniority,
-- without the exceptions of rule 2, self-cuts nor suspensions (the Go reference of the block draws them). What this
-- model checks is how decisions interact with concurrent revocations. Run: mise run alloy (every `check` must find no
-- counterexample; every mutant must find one).
module Decisions

open util/ordering[Key] as age        -- seniority (rule 1): the founder is first

sig Key {}
one sig Founder in Key {}

abstract sig Op {
  author: one Key,
  past: set Op            -- strict causal past (transitive, acyclic)
}

abstract sig Kind {}
one sig Grant extends Kind {}
abstract sig Cut extends Kind {}
one sig Demote, Remove extends Cut {}

sig MemberOp extends Op {
  kind: one Kind,
  prev: set MemberOp,      -- its ancestors by `Prev`, the only ones the fold knows: `seen` gives none
  target: one Key,
  held: set DecisionOp,    -- the decisions the issuer's device held when it signed: never on the wire
  seen: set DecisionOp     -- `Seen`: the frontier the op carries (ADR 0030, amendment of 0017)
}

-- An issuer that follows SV-1 and SV-2; the others may put anything in `seen`, or nothing.
sig HonestOp in MemberOp {}

sig Node {}                -- a file or a folder
sig Gesture { by: one Key }

abstract sig Sort {}
one sig Trash, Keep, Restore extends Sort {}

sig DecisionOp extends Op {
  members: set MemberOp,   -- `Members`: member-list frontier seen by the author
  sort: one Sort,
  names: set Node,         -- the nodes of a Trash or a Keep
  gesture: one Gesture     -- the gesture a Trash belongs to, or the one that a Restore brings back
}

fact Gestures {
  all d: DecisionOp | d.sort = Restore iff no d.names
  all d: DecisionOp | d.sort = Trash implies d.gesture.by = d.author   -- an id counts with its author's key
}

-- The order ≺ (Lamport, author, hash): total, and a decision comes after what it has seen. An author picks its own
-- place among the decisions it has not seen, by what it signs.
one sig Order { less: DecisionOp -> DecisionOp }
fact Total {
  all disj a, b: DecisionOp | a->b in Order.less iff b->a not in Order.less
  no iden & Order.less
  Order.less.(Order.less) in Order.less
  all d: DecisionOp | (d.past & DecisionOp)->d in Order.less
}

fact CausalOrder {
  all o: Op | o not in o.^past
  all o: Op | o.past = o.^past
  -- a frontier is part of the author's causal past
  all d: DecisionOp | d.members in d.past
  all m: MemberOp | m.seen in m.past
  all m: MemberOp | m.prev in m.past and m.prev.prev in m.prev
}

fact Members {
  Founder = age/first
  all m: MemberOp | m.target != m.author
  all m: MemberOp | age/lt[m.author, m.target]   -- rule 2: an op on a senior counts for nothing, so none is drawn
}

-- A device holds a decision with its ancestors and the member ops it names (admission A2).
fact Holding {
  all m: MemberOp, d: m.held | d.past & DecisionOp in m.held and knownMembers[d] in m.prev
}

-- SV-1 and SV-2: an honest op carries a frontier that covers every decision of its subject that its issuer held. The
-- others follow when they fit in 64 heads: nothing below relies on them.
fact HonestIssuer {
  all m: HonestOp | m.held & author.(m.target) in m.seen + m.seen.past   -- SV-2
}

-- Member ops known at a decision's frontier: the frontier and everything before it (SV-3).
fun knownMembers[d: DecisionOp]: set MemberOp { d.members + d.members.prev }

pred concurrentOps[a, b: MemberOp] { a != b and a not in b.prev and b not in a.prev }

-- The standing ops of the whole list (rule 3): (a) the author is an admin at the op; (b) no standing cut on the author
-- is concurrent to it. Ops go from senior to junior, so this has one solution.
sig Eff in MemberOp {}
fact Standing {
  all m: MemberOp | m in Eff iff (
    adminAt[m.author, m.prev]
    and no c: Eff | c.kind in Cut and c.target = m.author and concurrentOps[c, m])
}

-- Rule 4: a grant that no standing cut of the same key is concurrent to.
pred survives[g: MemberOp] {
  g in Eff and no c: Eff | c.kind in Cut and c.target = g.target and concurrentOps[c, g]
}

-- Rule 4 again: a removal drops the demotion that is concurrent to it. The demotion still stands (it is in `Eff`).
pred kept[c: MemberOp] {
  no r: Eff | c.kind = Demote and r.kind = Remove and r.target = c.target and concurrentOps[r, c]
}

-- SV-5, admin at a frontier: the founder, or granted there by an op that stands and survives in the whole list, with
-- no standing cut there, kept by rule 4, that the grant does not follow.
pred adminAt[k: Key, ms: set MemberOp] {
  k = Founder or some g: ms | {
    g.kind = Grant and g.target = k and survives[g]   -- SV-5
    no c: ms & Eff | c.kind in Cut and c.target = k and kept[c] and c not in g.prev
  }
}

-- SV-4, admission A4: a grant on the key in the past of the frontier, whether it took effect or not.
pred everAdmin[k: Key, ms: set MemberOp] { k = Founder or some g: ms | g.kind = Grant and g.target = k }

-- SV-6: the standing cuts on a key; leaving out those a frontier has seen is the first line of `concurrent`.
fun cutsOn[k: Key]: set MemberOp { { c: Eff | c.kind in Cut and c.target = k } }

-- A member op is concurrent to a decision when neither saw the other (ADR 0030 D1(b)).
pred concurrent[m: MemberOp, d: DecisionOp] {
  m not in knownMembers[d]
  d not in (m.seen + m.seen.past)
}

-- D1: a decision stands.
pred standing[d: DecisionOp] {
  adminAt[d.author, knownMembers[d]]                          -- (a)
  no c: cutsOn[d.author] | concurrent[c, d]                   -- (b)
}

-- ── What the standing decisions say of a file ──────────────────────────────────────────────────

-- PD-10: t stood as far as the author of r knew: no cut in what r names of the member list had missed it.
pred stoodFor[t, r: DecisionOp] {
  adminAt[t.author, knownMembers[t]]
  no c: cutsOn[t.author] & knownMembers[r] | concurrent[c, t]
}

-- PD-10: a Restore acts on the nodes of each Trash record of its gesture that stands, or that it had seen standing.
pred reaches[r, t: DecisionOp] {
  r.sort = Restore and t.sort = Trash
  t.gesture = r.gesture                             -- this gesture only
  standing[t] or (t in r.past and stoodFor[t, r])   -- standing, or seen standing
}

-- PD-9 and PD-10: the nodes a decision is about.
fun about[d: DecisionOp]: set Node { d.names + { n: Node | some t: DecisionOp | reaches[d, t] and n in t.names } }

fun writers[n: Node]: set DecisionOp { { d: DecisionOp | standing[d] and n in about[d] } }

-- PD-11: those that no other one has seen.
fun frontier[n: Node]: set DecisionOp { writers[n] - writers[n].past }

pred trashed[n: Node] { some frontier[n] and no d: frontier[n] | d.sort != Trash }

-- ── Properties ──────────────────────────────────────────────────────────────────────────────────

-- A4 + D1(a): a key never granted (a reader or a writer) cannot make any decision stand.
assert NoEscalation {
  all d: DecisionOp | standing[d] implies
    (d.author = Founder or some g: MemberOp | g.kind = Grant and g.target = d.author)
}

-- Admission A4 refuses no decision that stands.
assert AdmissionIsWider {
  all d: DecisionOp | standing[d] implies everAdmin[d.author, knownMembers[d]]
}

-- An admin cut by another key, writing with a frontier that predates the cut, stays dead when
-- the cut did not see that decision ("un admin retiré qui antidate reste mort").
assert AntedatedStaysDead {
  all d: DecisionOp, c: Eff |
    (c.kind in Cut and c.target = d.author and
     c not in knownMembers[d] and d not in (c.seen + c.seen.past))
    implies not standing[d]
}

-- A cut admin cannot decide through a key it grants without showing it: when every grant on a key is the work of an
-- admin cut by an op that did not see the grant, no decision of that key stands. No cut names the key itself.
assert NoPuppet {
  all d: DecisionOp |
    (d.author != Founder and all g: MemberOp | (g.kind = Grant and g.target = d.author) implies
       some c: Eff | c.kind in Cut and c.target = g.author and concurrentOps[c, g])
    implies not standing[d]
}

-- What an admin decided and the revoker had seen stands
-- ("ce qu'un admin a décidé et que son révocateur avait vu tient").
assert SeenByRevokerStands {
  all d: DecisionOp |
    (adminAt[d.author, knownMembers[d]] and
     all c: Eff | (c.kind in Cut and c.target = d.author)
        implies (c in knownMembers[d] or d in (c.seen + c.seen.past)))
    implies standing[d]
}

-- The honest issuer: a decision taken by an admin, at a frontier that no cut it had received precedes, outlives every
-- cut by an issuer that held the decision. In terms of what the devices held, not of what the ops carry.
assert HeldOutlivesTheCut {
  all d: DecisionOp |
    (d.author != Founder and (some g: knownMembers[d] & Eff | g.kind = Grant and g.target = d.author)
     and (no c: knownMembers[d] & Eff | c.kind in Cut and c.target = d.author)
     and (all c: Eff | (c.kind in Cut and c.target = d.author) implies (c in HonestOp and d in c.held)))
    implies standing[d]
}

-- Once every later decision's frontier contains the cut, the cut key makes nothing new stand, until granted again, as
-- long as no standing cut on it names that decision without its issuer having held it. Without that premise it is
-- false: `DemotedStandsByAnAccomplice`.
assert RevocationEffective {
  all c: Eff, d: DecisionOp |
    (c.kind in Cut and d.author = c.target and c in knownMembers[d]
     and (no g: knownMembers[d] | g.kind = Grant and g.target = d.author and c in g.prev)
     and all x: cutsOn[d.author] | d in (x.seen + x.seen.past) implies d in x.held)
    implies not standing[d]
}

-- Refusal wins (FM-08): a file that a standing decision keeps, or brings back, is not in the trash unless a later
-- decision saw that one. Who signs last, or says so, changes nothing.
assert RefusalWins {
  all k: DecisionOp, n: about[k] |
    (standing[k] and k.sort != Trash and no o: writers[n] | k in o.past) implies not trashed[n]
}

-- A decision that saw every other one on a file decides alone.
assert LaterDecides {
  all d: DecisionOp, n: about[d] |
    (standing[d] and (writers[n] - d) in d.past) implies (trashed[n] iff d.sort = Trash)
}

-- No file is in the trash by the word of people who are all cut by someone who had not seen it, at any date they give.
assert AntedatedTrashesNothing {
  all n: Node |
    (all d: DecisionOp | (d.sort = Trash and n in d.names) implies
       some c: cutsOn[d.author] | c not in knownMembers[d] and d not in (c.seen + c.seen.past))
    implies not trashed[n]
}

-- Bringing back a gesture leaves in the trash what it did not put there: what an earlier gesture had trashed in the
-- same folder, and what another one names since.
assert RestoreLeavesOtherGestures {
  all t: DecisionOp, n: t.names |
    (t.sort = Trash and standing[t]
     and (no k: DecisionOp | k.sort = Keep and n in k.names)
     and (no r, u: DecisionOp | r.sort = Restore and u.sort = Trash and u.gesture = r.gesture and n in u.names))
    implies trashed[n]
}

-- A restoration covers the records of its gesture that were still on their way when it was signed.
assert RestoreCoversWhatIsOnItsWay {
  all r, t: DecisionOp, n: t.names |
    (r.sort = Restore and t.sort = Trash and t.gesture = r.gesture and standing[r] and standing[t]
     and no o: writers[n] | r in o.past)
    implies not trashed[n]
}

-- An author cut since cannot add a file to a gesture that someone brought back, and so undo a later deletion of it.
assert RestoreIsNotWidened {
  all t: DecisionOp, n: t.names |
    (t.sort = Trash and standing[t]
     and (no k: DecisionOp | k.sort = Keep and n in k.names)
     and (all r, u: DecisionOp | (r.sort = Restore and u.sort = Trash and u.gesture = r.gesture and n in u.names)
            implies (not standing[u] and u not in r.past)))
    implies trashed[n]
}

-- Nor does an author whom the restorer knew to be cut by an op that had not seen the record: seeing a dead record gives
-- it no weight.
assert KnownDeadWidensNothing {
  all t: DecisionOp, n: t.names |
    (t.sort = Trash and standing[t]
     and (no k: DecisionOp | k.sort = Keep and n in k.names)
     and (all r, u: DecisionOp | (r.sort = Restore and u.sort = Trash and u.gesture = r.gesture and n in u.names)
            implies some c: cutsOn[u.author] & knownMembers[r] | concurrent[c, u]))
    implies trashed[n]
}

-- A restoration keeps its meaning when what it brought back stops standing after it: by a cut that it did not know.
assert RestoreOutlivesWhatItRestored {
  all r, t: DecisionOp, n: t.names |
    (r.sort = Restore and t.sort = Trash and t.gesture = r.gesture and standing[r] and t in r.past
     and adminAt[t.author, knownMembers[t]]
     and (no c: cutsOn[t.author] & knownMembers[r] | concurrent[c, t])
     and no o: writers[n] | r in o.past)
    implies not trashed[n]
}

check NoEscalation for 6 but 1 Node, 1 Gesture
check AdmissionIsWider for 6 but 1 Node, 1 Gesture
check AntedatedStaysDead for 6 but 1 Node, 1 Gesture
check NoPuppet for 6 but 1 Node, 1 Gesture
check SeenByRevokerStands for 6 but 1 Node, 1 Gesture
check HeldOutlivesTheCut for 6 but 1 Node, 1 Gesture
check RevocationEffective for 6 but 1 Node, 1 Gesture
check RefusalWins for 6 but 2 Node, 2 Gesture
check LaterDecides for 6 but 2 Node, 2 Gesture
check AntedatedTrashesNothing for 6 but 2 Node, 2 Gesture
check RestoreLeavesOtherGestures for 6 but 2 Node, 2 Gesture
check RestoreCoversWhatIsOnItsWay for 6 but 2 Node, 2 Gesture
check RestoreIsNotWidened for 6 but 2 Node, 2 Gesture
check KnownDeadWidensNothing for 6 but 2 Node, 2 Gesture
check RestoreOutlivesWhatItRestored for 6 but 2 Node, 2 Gesture

-- ── Explorations (must be satisfiable) ─────────────────────────────────────────────────────────

-- Alice, made admin, decides; Bob holds the decision and cuts her: the decision stands after the cut.
run AliceDecidesThenIsCut {
  some d: DecisionOp, c: Eff & HonestOp | c.kind in Cut and c.target = d.author and d in c.held and standing[d]
} for 6 but 1 Node, 1 Gesture

-- Two admins cut the same one at the same time, and only one had received its decision: the decision falls.
run OneOfTwoCutsHadNotSeen {
  some d: DecisionOp, disj a, b: Eff & HonestOp | a.kind in Cut and b.kind in Cut and a.target = d.author
    and b.target = d.author and concurrentOps[a, b] and d in a.held and d not in b.held
    and adminAt[d.author, knownMembers[d]] and not standing[d]
} for 6 but 1 Node, 1 Gesture

-- The residual of SV-1: a second cut, by an admin that received the first one but not the decision it covers, makes
-- the decision fall, although the decision came first (each cut answers for what its own issuer held).
run LaterCutHadNotReceived {
  some d: DecisionOp, disj a, b: Eff & HonestOp | a.kind in Cut and b.kind in Cut and a.target = d.author
    and b.target = d.author and a in b.prev and d in a.held and d not in b.held
    and adminAt[d.author, knownMembers[d]] and not standing[d]
} for 6 but 1 Node, 1 Gesture

-- A key cut, then granted again, decides again.
run GrantedAgain {
  some d: DecisionOp, c: cutsOn[d.author] | c in knownMembers[d] and standing[d]
} for 6 but 1 Node, 1 Gesture

-- The residual of SV-5: an admin is demoted, then decides knowing it. An accomplice removes them in an op that does not
-- see the demotion and names the decision. Rule 4 drops the demotion, the removal covers the decision: it stands.
run DemotedStandsByAnAccomplice {
  some d: DecisionOp, disj a, b: cutsOn[d.author] | a.kind = Demote and b.kind = Remove and concurrentOps[a, b]
    and a in knownMembers[d] and b not in knownMembers[d] and d in b.seen - b.held and standing[d]
    and no g: knownMembers[d] | g.kind = Grant and g.target = d.author and a in g.prev
} for 6 but 1 Node, 1 Gesture

-- The sentence that closes the plan: Alice trashes a file, Bob holds her decision and cuts her, the file stays there.
run TrashOutlivesItsAuthor {
  some d: DecisionOp, c: Eff & HonestOp, n: d.names | d.sort = Trash and c.kind in Cut and c.target = d.author
    and d in c.held and trashed[n]
} for 6 but 2 Node, 2 Gesture

-- An earlier gesture and a later one on the same folder, the later one brought back: one file stays, the other returns.
run RestoredGestureAmongTwo {
  some r, t, u: DecisionOp, n: t.names, m: u.names | r.sort = Restore and t.sort = Trash and u.sort = Trash
    and t in u.past and u in r.past and u.gesture = r.gesture and t.gesture != u.gesture
    and trashed[n] and not trashed[m] and standing[r] and standing[u]
} for 6 but 2 Node, 2 Gesture

-- The residual: a standing administrator can still add a file to a gesture that someone brought back.
run WidenedByAStandingAuthor {
  some r, t, u: DecisionOp, n: t.names & u.names | r.sort = Restore and t.sort = Trash and u.sort = Trash
    and t.gesture != u.gesture and u.gesture = r.gesture and u not in r.past and t in r.past
    and standing[r] and standing[t] and standing[u] and not trashed[n]
} for 6 but 2 Node, 2 Gesture

-- The residual of PD-10: the grant of the restored author falls with the one who signed it, so the record counts for
-- nobody any more, and another deletion of the same file holds again.
run RestoredByAGrantThatFell {
  some r, t, u: DecisionOp, n: t.names & u.names | r.sort = Restore and t.sort = Trash and u.sort = Trash
    and t.gesture = r.gesture and u.gesture != r.gesture and t in r.past and u in r.past and standing[r] and standing[u]
    and (some g: knownMembers[t] | g.kind = Grant and g.target = t.author) and not adminAt[t.author, knownMembers[t]]
    and (no c: cutsOn[t.author] & knownMembers[r] | concurrent[c, t]) and trashed[n]
} for 6 but 2 Node, 2 Gesture
