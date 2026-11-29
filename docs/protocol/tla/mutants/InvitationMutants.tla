-------------------------- MODULE InvitationMutants --------------------------
(* Block IV1, README "Invitation": definition overrides of Invitation's rule operators (MI1-MI18), and the        *)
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
\* MI5 (IV-3 off, review finding 1, today's admit): SizeFirst <- Off, signed and consumed before the size check.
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

\* MI19 (IV-2's size check off, review C1): a member gets the Welcome of a list that outgrew 262 144 bytes:
\* MemberSized <- Off.
\* MI20 (IV-2 before 2026-11-29, SHEET-MU: a member's Welcome « without touching tickets »): the ticket it presented stays
\* open and holds a place of the host's table: MemberSpends <- Off.
\* MI21 (IV-2's « a refusal leaves the ticket » off): a member's TooLarge spends the ticket too: MemberSpends <- On.

\* Witnesses.
NoLostWelcome == ~lostWelcome
NoRecovered == ~(lostWelcome /\ jout = "joined")
NoConcurrent == ~\E s, t \in Slots : hst["j"][s] = "check" /\ hst["x"][t] = "check"
NoReplayRefused == ~(\E s \in Slots : repf["x"][s] = "invalid" /\ "j" \in members)
NoDeclined == jout # "declined"
NoSpared == ~spared
NoTooLarge == jout # "toolarge"
NoFailedKept == ~(jout = "failed" /\ ticket = "out")
NoMemberTooLarge == ~("j" \in members /\ jout = "toolarge")
\* A member presents an open re-invitation and its Welcome spends it (a re-invitation is "used" only so): the case MI20
\* breaks is reached.
NoMemberServed == \A i \in RIds : reinv[i] # "used"
\* With the table full (MaxOpen = 1), a person invites again once a member's Welcome spent the open ticket: the place is
\* given back (SHEET-MU's host could no longer invite anyone).
NoInviteAfterSpend == ~\E i, k \in RIds : i < k /\ reinv[i] = "used" /\ reinv[k] # "none"
=============================================================================
