-------------------------- MODULE InvitationMutants --------------------------
(* Block IV1, README "Invitation": definition overrides of Invitation's rule operators (MI1-MI22), and the        *)
(* witnesses (invariants the sound model must violate: the states the properties speak of are reached).          *)
EXTENDS Invitation

On == TRUE
Off == FALSE

\* MI1 (IV-2 off, today's code: Host.redeem takes the ticket first): a member's Redeem is checked against the ticket,
\* so the retry after a lost Welcome finds it consumed and gets Invalid (the NS8 witness, 10/10).
IdemTicketOnly(d, s) == FALSE
\* MI2 (IV-2 off for Ask, today's code: Serve answers Ask only while visible): a member's Ask after the window gets
\* no answer.
MemberAskVisibleOnly(d) == d \in members /\ visible
\* MI3 (IV-5 off, today's app: enter drops the host on the first error): RetryOnLoss <- Off.
\* MI4 (IV-3's lock off): the decision acts on what the handler read before another decision signed.
ViewSnapshot(d, s) == snap[d][s]
\* MI5 (retired 2026-12-07, PQ1d2c2b: the size check of IV-3 is gone with the 1.0.0 Welcome; no refusal for size remains).
\* MI6 (IV-3 off, today's redeem: take, then Issue): TakeAtSign <- Off, the ticket consumed when the signature fails.
\* MI7 (IV-4 off, review finding 2, today's natural end of the window): WindowDeclines <- Off.
\* MI8 (IV-4 off, review finding 2: the handler's context is the node's, not the stream's): StreamWithdraws <- Off.
\* MI9 (defect 2, today's app: the joiner's window is a fixed 2 min and its sweep closes the exchange):
\* JWinMayEnd <- On, JSpares <- Off.
\* MI10 (IV-7 off, IV-6 kept: a fixed window that spares the exchange): JWinMayEnd <- On.
\* MI11 (IV-6 off on the host: its sweep closes a stranger whose Ask was declined before the reply is written):
\* HostSpares <- Off.
\* MI12 (IV-7's timing off: the joiner's 150 s run from before its connection, the host's 120 s from the read):
DeadlineWhileHeld(s) == hst["j"][s] = "ask"
\* MI13 (IV-5: a joiner that can neither retry nor reconnect never stops): GiveUpOK <- Off.
\* MI14 (IV-4 off: no T_ask and the window keeps its requests): AskTimerOn <- Off, WindowDeclines <- Off.
\* MI15 (the rejected remedy: the replay keyed by an in-memory record of the consumed ticket, not by membership; lost
\* at a restart and when the ticket would have expired):
IdemRecord(d, s) == View(d, s).member /\ holder = d /\ record
\* MI16 (IV-3's supersede off: the older undecided handler of a dead stream signs after the retry was refused):
\* Supersedes <- Off.
\* MI17 (IV-3's decision bound off: the joiner gives up while the host still decides an accepted Ask):
\* DecisionBounded <- On.
\* MI18 (IV-1 off: the secret is accepted again once used or expired):
ViewAnyTicket(d, s) == [member |-> d \in members, ticket |-> TRUE]

\* MI19 (retired 2026-12-07, PQ1d2c2b: no size check remains, the member's Welcome is bounded by the list's own bound).
\* MI20 (IV-2 before 2026-11-29, SHEET-MU: a member's Welcome « without touching tickets »): the ticket it presented stays
\* open and holds a place of the host's table: MemberSpends <- Off.
\* MI21 (retired 2026-12-07, PQ1d2c2b: a member's request has no refusal left to spend a ticket).
\* MI22 (MB2, IV-3's supersede off for a member's Ask: the older Ask that waits for the admission lock is still answered
\* after a newer one of the device): Supersedes <- Off, on the Ask flow.

\* Witnesses.
NoLostWelcome == ~lostWelcome
NoRecovered == ~(lostWelcome /\ jout = "joined")
NoConcurrent == ~\E s, t \in Slots : hst["j"][s] = "check" /\ hst["x"][t] = "check"
NoReplayRefused == ~(\E s \in Slots : repf["x"][s] = "invalid" /\ "j" \in members)
NoDeclined == jout # "declined"
NoSpared == ~spared
NoFailedKept == ~(jout = "failed" /\ ticket = "out")
\* A member presents an open re-invitation and its Welcome spends it (a re-invitation is "used" only so): the case MI20
\* breaks is reached.
NoMemberServed == \A i \in RIds : reinv[i] # "used"
\* With the table full (MaxOpen = 1), a person invites again once a member's Welcome spent the open ticket: the place is
\* given back (SHEET-MU's host could no longer invite anyone).
NoInviteAfterSpend == ~\E i, k \in RIds : i < k /\ reinv[i] = "used" /\ reinv[k] # "none"

\* PQ1d2b (spec §8.3, §8.8.3, §8.9, §4.11.7), on InvitationPQRedeem.cfg, InvitationPQAsk.cfg, InvitationPQByz.cfg:
\* MP1 (§8.3 pin off): the Redeem joiner accepts the host's link under any key: PinCheck <- Off.
\* MP2 (§8.9, the joiner's key swapped by the relay q in the Ask flow): the fingerprint compared aloud covers the
\* Ed25519 identity only (the four words of today's internal/identity), so a person cannot see the swapped key:
FPEdOnly(d) == TRUE
\* MP3 (§8.8.3 rule 3, §8.9): the host binds the request's key field, unchecked against the link's proof:
\* KeyOK <- AnyKey, BindKey <- RequestKey.
AnyKey(d, s) == TRUE
RequestKey(d, s) == rk[d][s]
\* MW1 (§4.11.7 off): the joiner goes on past a refused object: AbortOnRefused <- Off.
\* MW2 (§4.11.7 off): the joiner keeps a list whose Add of it carries another key: OwnKeyChecked <- Off.
\* MW3 (§8.9's per-object deadline off): a stream that stops holds the joiner for ever: ObjectDeadline <- Off.

\* PQ1d2b witnesses.
\* j's connection was intercepted, the pin refused it, and j joined on a direct one (L1 under the relay).
NoPinRefusedJoin == ~(mitm = 1 /\ jout = "joined")
\* The relay's Ask under j's identity reaches a person, who declines it (fingerprints differ).
NoMitmDeclined == ~(jout = "declined" /\ jpath = "mitm")
\* The host resets a request for its key (x naming j's public key, or a member's link not proven under its bound key).
NoKeyReset == ~keyReset
\* j stops a Welcome at a refused object; j refuses a Welcome whose Add of it carries another key; j cuts a stream that
\* stopped.
NoAbort == jout # "badreply"
NoBadKey == jout # "badkey"
NoStallCut == ~cut
=============================================================================
