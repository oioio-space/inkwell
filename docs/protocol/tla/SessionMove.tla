---------------------------- MODULE SessionMove ----------------------------
(* Block NI5 (docs/plans/2026-12-14-ni5-session-move-liveness.md §5), rule   *)
(* H-21 (spec §8.6, « Session sur la connexion directe »), with the move     *)
(* (« passage au direct ») of spec §8.7.4 and its state table in §8.7.5: a   *)
(* session whose stream runs on a circuit while a direct connection to the   *)
(* peer is open keeps trying to move onto the direct connection, with a      *)
(* capped exponential backoff, at most one move at a time, silently.         *)
(*                                                                            *)
(* One side of one peer pair. DirectUpgrade.tla merges "direct connection"   *)
(* and "session on it" into one variable; here they are apart: the number of *)
(* open direct connections (nd), two circuits named by their H-15 role       *)
(* (cK, the circuit H-15 keeps; cD, the duplicate it closes), and where the  *)
(* session's stream runs (sess: "keep", "dup", "direct", or "none" while it  *)
(* is opened again, P-17). The environment opens and closes direct           *)
(* connections, kills circuits and opens new ones, picks where an opening    *)
(* lands, and makes each move succeed or fail (refusal, capacity,            *)
(* membership, 15 s without an ACK, lost connection: every class of §8.7.4   *)
(* is one abandon here). With FailFinite only MaxFails moves that could      *)
(* succeed fail; without it any number do.                                   *)
(*                                                                            *)
(* Two kinds of move share the one in-flight slot (« au plus un passage en   *)
(* cours par pair »): a direct move (maybeUpgrade, H-21) and the H-15 move   *)
(* off the duplicate onto the kept circuit (resolveDuplicate), which starts  *)
(* only while no direct connection is open. A direct connection arriving     *)
(* while either is in flight cannot start its own move (its trigger is       *)
(* dropped); H-21 therefore retries after an abandon of either kind (k       *)
(* counts both), and a successful move is followed by the retirement of the  *)
(* old stream, whose end triggers a direct move.                             *)
(*                                                                            *)
(* Time (Lamport, "Real Time is Really Simple", MSR-TR-2005-30; countdown    *)
(* timers instead of a clock so the state space stays finite): Tick is one   *)
(* unit. due is the move timer (-1 off; 0 means a move is due now, and Tick  *)
(* waits until it is taken or dropped, so an immediate trigger takes no      *)
(* time); age is the time a move has been in flight, and Tick waits once it  *)
(* reaches Budget (the open and ACK budget of §8.7.4: a move ends in time).  *)
(* A retirement takes no time (Tick waits for its end): the old stream is    *)
(* closed once its buffered writes are out, not modelled.                    *)
(* Scale: Base stands for 1 s, CapT for the 30 s cap, Budget for 15 s.       *)
(*                                                                            *)
(* Triggers of a direct move, all through one entry point (maybeUpgrade,     *)
(* which refuses while a move is in flight or a retirement runs): a new      *)
(* direct connection, the end of an opening, the end of a retirement, and    *)
(* the retry timer after an abandon. The entry point checks the same guards  *)
(* whatever the trigger; byTimer only records whether the due move comes     *)
(* from the retry timer, so that one mutant can break the timer's path alone *)
(* (RetryWithoutDirect). The H-15 move's own trigger is H-15's recheck of    *)
(* the two circuits (weakly fair, untimed).                                  *)
(*                                                                            *)
(* Backoff: the k-th abandon since the last reset arms the timer for         *)
(* Base * 2^(k-1), capped at CapT, jittered by +-25 % (integer bounds:       *)
(* ceil(0.75 B) .. floor(1.25 B)).                                           *)
(*                                                                            *)
(* Ghost variables (history, never read by the rules): need, the lower bound *)
(* of the wait before the next direct attempt (Paced); imm, the time left    *)
(* for the attempt a new direct connection owes (ResetOnNewDirect); viol,    *)
(* the safety observations that failed on some step (empty in the sound      *)
(* model).                                                                    *)
(*                                                                            *)
(* Each rule is a named operator, so that a mutant overrides exactly one     *)
(* (mutants/SessionMoveMutants.tla); the sound module is never edited.       *)
EXTENDS Naturals, Integers, FiniteSets

CONSTANTS
  FailFinite,    \* finitely many failures of moves that could succeed (liveness); FALSE: any number (safety)
  MaxFails,      \* with FailFinite, moves that could succeed and still fail
  InitDirect,    \* direct connections open at the start: a subset of Nat
  InitDup,       \* the duplicate circuit is open at the start (H-15): a subset of BOOLEAN
  MaxDirect,     \* direct connections open at once
  MaxArrivals,   \* new direct connections
  MaxCloses,     \* direct connections that close
  MaxCircDeaths, \* a circuit dies (relay down, QUIC idle)
  MaxCircOpens,  \* a new circuit opens after one died
  Base,          \* the first backoff, 1 s
  CapT,          \* the backoff cap, 30 s
  Budget         \* a move's open and ACK budget, 15 s

ASSUME /\ Base >= 1 /\ CapT >= Base /\ Budget >= 1 /\ MaxDirect >= 1
       /\ InitDirect \subseteq 0..MaxDirect /\ InitDup \subseteq BOOLEAN

VARIABLES
  cK,        \* the circuit H-15 keeps is open
  cD,        \* the duplicate circuit is open
  nd,        \* open direct connections to the peer
  sess,      \* where the session's stream runs
  moves,     \* direct moves in flight
  hmove,     \* an H-15 move (duplicate -> kept circuit) is in flight
  retiring,  \* the old stream of a successful move is being retired
  m,         \* abandons since the last reset (H-21's k), saturated at MCap
  due,       \* move timer: -1 off, else the time left (0: due now)
  byTimer,   \* the due move comes from the retry timer (not a new connection or the end of an opening or retirement)
  age,       \* time the move in flight has run
  up,        \* the peer is announced (PeerUp emitted, no PeerDown since)
  fails, arrivals, closes, cdeaths, copens,  \* environment budgets
  need,      \* ghost: lower bound of the wait before the next direct attempt (S3)
  imm,       \* ghost: -1, or the time left for the attempt a new direct connection owes
  viol       \* ghost: safety observations that failed

vars == <<cK, cD, nd, sess, moves, hmove, retiring, m, due, byTimer, age, up,
          fails, arrivals, closes, cdeaths, copens, need, imm, viol>>

Min(a, b) == IF a < b THEN a ELSE b
Max(a, b) == IF a > b THEN a ELSE b
RECURSIVE Pow2(_)
Pow2(k) == IF k = 0 THEN 1 ELSE 2 * Pow2(k - 1)

\* The backoff of the k-th abandon since the last reset (k >= 1), and its jitter bounds.
Backoff(k) == Min(Base * Pow2(k - 1), CapT)
Lo(k) == (3 * Backoff(k) + 3) \div 4
Hi(k) == (5 * Backoff(k)) \div 4
\* k saturates where the backoff reaches its cap.
MCap == CHOOSE n \in 1..CapT : Backoff(n) = CapT /\ (n = 1 \/ Backoff(n - 1) < CapT)
\* The longest a new direct connection waits for its attempt: a move in flight ends within Budget (a retirement
\* after it takes no time), then the first backoff after a reset.
ImmBound == Budget + Hi(1)

OnCircuit(s) == s \in {"keep", "dup"}
Busy == moves > 0 \/ hmove

-----------------------------------------------------------------------------
(* Rules (H-21). Each is overridden by exactly one mutant.                   *)

\* S1: at most one move in flight per peer, of either kind (« au plus un passage en cours par pair »).
OneInFlight == ~Busy
\* S4: an attempt needs the session on a circuit and a direct connection open; checked when the move is due,
\* the retry timer included (« jusqu'à ce que ... aucune connexion directe à ce pair ne reste ouverte »).
TimerRecheck == nd > 0
\* S3: after the k-th abandon the timer waits Base * 2^(k-1), capped, +-25 %.
RetryDelays(k) == Lo(k)..Hi(k)
\* ResetOnNewDirect: a new direct connection resets k.
ArrivalReset(k) == 0
\* L1: an abandoned direct move is retried (« après chaque passage abandonné, de nouveau ... »).
RearmOnAbandon == TRUE
\* L1: an abandoned H-15 move is retried too (« ou vers le circuit gardé de H-15 »).
RearmOnCircuitAbandon == TRUE
\* L1: the end of a retirement triggers a direct move (« à la fin ... d'un retrait »).
RetireKick == TRUE
\* S2: an abandon emits no event (§8.7.4: « session inchangée, aucun événement »).
AbandonEmitsDown == FALSE

StartGuard == OneInFlight /\ ~retiring /\ OnCircuit(sess) /\ (IF byTimer THEN TimerRecheck ELSE nd > 0)
CanSucceed == OnCircuit(sess) /\ nd > 0
CanSucceedH == sess = "dup" /\ cK

\* imm after a step: the wait it tracks ends once the session leaves the circuits or no direct connection is open.
ImmNext(i, s, n) == IF OnCircuit(s) /\ n > 0 THEN i ELSE -1

-----------------------------------------------------------------------------
Init ==
  /\ cK = TRUE
  /\ cD \in InitDup
  /\ nd \in InitDirect
  /\ sess = "none"
  /\ moves = 0
  /\ hmove = FALSE
  /\ retiring = FALSE
  /\ m = 0
  /\ due = -1
  /\ byTimer = FALSE
  /\ age = 0
  /\ up = FALSE
  /\ fails = 0 /\ arrivals = 0 /\ closes = 0 /\ cdeaths = 0 /\ copens = 0
  /\ need = 0
  /\ imm = -1
  /\ viol = {}

\* Time passes; it waits while a move is due, while a retirement runs and while a move has used its whole budget.
Tick ==
  /\ due # 0
  /\ ~retiring
  /\ ~Busy \/ age < Budget
  /\ due' = IF due > 0 THEN due - 1 ELSE due
  /\ age' = IF Busy THEN age + 1 ELSE age
  /\ need' = Max(need - 1, 0)
  /\ imm' = Max(imm - 1, -1)
  /\ viol' = IF imm = 0 THEN viol \cup {"ResetOnNewDirect"} ELSE viol
  /\ UNCHANGED <<cK, cD, nd, sess, moves, hmove, retiring, m, byTimer, up, fails, arrivals, closes, cdeaths, copens>>

\* A due direct move starts (maybeUpgrade, guards true). It takes no punch token (not a DCUtR call).
StartMove ==
  /\ due = 0
  /\ StartGuard
  /\ moves' = moves + 1
  /\ age' = 0
  /\ due' = -1
  /\ byTimer' = FALSE
  /\ imm' = -1
  /\ viol' = viol \cup (IF need > 0 THEN {"Paced"} ELSE {})
                  \cup (IF OnCircuit(sess) /\ nd > 0 THEN {} ELSE {"NoMoveWithoutDirect"})
                  \cup (IF Busy THEN {"OneMove"} ELSE {})
  /\ UNCHANGED <<cK, cD, nd, sess, hmove, retiring, m, up, fails, arrivals, closes, cdeaths, copens, need>>

\* A due direct move whose guards are false is dropped (maybeUpgrade returns).
Drop ==
  /\ due = 0
  /\ ~StartGuard
  /\ due' = -1
  /\ byTimer' = FALSE
  /\ UNCHANGED <<cK, cD, nd, sess, moves, hmove, retiring, m, age, up, fails, arrivals, closes, cdeaths, copens,
                 need, imm, viol>>

\* H-15 (resolveDuplicate): with both circuits open, the session on the duplicate and no direct connection, the
\* session moves to the kept circuit; one move at a time.
StartH15 ==
  /\ cK /\ cD /\ sess = "dup" /\ nd = 0
  /\ OneInFlight /\ ~retiring
  /\ hmove' = TRUE
  /\ age' = 0
  /\ viol' = IF Busy THEN viol \cup {"OneMove"} ELSE viol
  /\ UNCHANGED <<cK, cD, nd, sess, moves, retiring, m, due, byTimer, up, fails, arrivals, closes, cdeaths, copens,
                 need, imm>>

\* The direct move's stream is ACKed: it replaces the session's stream, with no event; k resets, the timer stops
\* and the old stream is retired.
MoveOK ==
  /\ moves > 0
  /\ CanSucceed
  /\ moves' = moves - 1
  /\ sess' = "direct"
  /\ retiring' = TRUE
  /\ m' = 0
  /\ due' = -1
  /\ byTimer' = FALSE
  /\ need' = 0
  /\ imm' = -1
  /\ UNCHANGED <<cK, cD, nd, hmove, age, up, fails, arrivals, closes, cdeaths, copens, viol>>

\* The H-15 move's stream is ACKed: the session runs on the kept circuit (a new stream: k resets, the timer stops),
\* and the old stream is retired.
H15OK ==
  /\ hmove
  /\ CanSucceedH
  /\ hmove' = FALSE
  /\ sess' = "keep"
  /\ retiring' = TRUE
  /\ m' = 0
  /\ due' = -1
  /\ byTimer' = FALSE
  /\ need' = 0
  /\ UNCHANGED <<cK, cD, nd, moves, age, up, fails, arrivals, closes, cdeaths, copens, imm, viol>>

\* An abandon of either kind (§8.7.4/§8.7.5: stream reset, session unchanged, no event); H-21 retries it.
Abandon(couldSucceed, rearm) ==
  /\ ~FailFinite \/ fails < MaxFails \/ ~couldSucceed
  /\ fails' = IF FailFinite /\ couldSucceed THEN fails + 1 ELSE fails
  /\ m' = Min(m + 1, MCap)
  /\ IF rearm THEN due' \in RetryDelays(Min(m + 1, MCap)) /\ byTimer' = TRUE
              ELSE due' = -1 /\ byTimer' = FALSE
  /\ up' = IF AbandonEmitsDown THEN FALSE ELSE up
  /\ need' = Lo(Min(m + 1, MCap))
  /\ viol' = IF up' # up THEN viol \cup {"MoveSilent"} ELSE viol

MoveFail ==
  /\ moves > 0
  /\ moves' = moves - 1
  /\ Abandon(CanSucceed, RearmOnAbandon)
  /\ UNCHANGED <<cK, cD, nd, sess, hmove, retiring, age, arrivals, closes, cdeaths, copens, imm>>

H15Fail ==
  /\ hmove
  /\ hmove' = FALSE
  /\ Abandon(CanSucceedH, RearmOnCircuitAbandon)
  /\ UNCHANGED <<cK, cD, nd, sess, moves, retiring, age, arrivals, closes, cdeaths, copens, imm>>

MoveEnd == MoveOK \/ MoveFail \/ H15OK \/ H15Fail

\* The old stream is closed; the end of a retirement triggers a direct move.
RetireEnd ==
  /\ retiring
  /\ retiring' = FALSE
  /\ IF RetireKick THEN due' = 0 /\ byTimer' = FALSE ELSE UNCHANGED <<due, byTimer>>
  /\ UNCHANGED <<cK, cD, nd, sess, moves, hmove, m, age, up, fails, arrivals, closes, cdeaths, copens, need, imm, viol>>

\* A new direct connection: k resets (ArrivalReset), the timer stops and a direct move is due now.
DirectArrives ==
  /\ arrivals < MaxArrivals
  /\ nd < MaxDirect
  /\ arrivals' = arrivals + 1
  /\ nd' = nd + 1
  /\ m' = ArrivalReset(m)
  /\ due' = 0
  /\ byTimer' = FALSE
  /\ need' = 0
  /\ imm' = IF OnCircuit(sess) THEN ImmBound ELSE -1
  /\ UNCHANGED <<cK, cD, sess, moves, hmove, retiring, age, up, fails, closes, cdeaths, copens, viol>>

\* With no connection left the peer goes down (rule L).
NoConnLeft(k, d, n) == ~k /\ ~d /\ n = 0

\* A direct connection closes; if it carried the session, the session is opened again (P-17).
DirectCloses ==
  /\ closes < MaxCloses
  /\ nd > 0
  /\ closes' = closes + 1
  /\ nd' = nd - 1
  /\ \E lost \in BOOLEAN :
       /\ lost => sess = "direct"
       /\ (sess = "direct" /\ nd = 1) => lost
       /\ sess' = IF lost THEN "none" ELSE sess
  /\ up' = IF NoConnLeft(cK, cD, nd - 1) THEN FALSE ELSE up
  /\ imm' = ImmNext(imm, sess', nd - 1)
  /\ UNCHANGED <<cK, cD, moves, hmove, retiring, m, due, byTimer, age, fails, arrivals, cdeaths, copens, need, viol>>

\* A circuit dies; a session on it is opened again (P-17).
CircuitDies ==
  /\ cdeaths < MaxCircDeaths
  /\ \E c \in {"keep", "dup"} :
       /\ IF c = "keep" THEN cK ELSE cD
       /\ cK' = (cK /\ c # "keep")
       /\ cD' = (cD /\ c # "dup")
       /\ sess' = IF sess = c THEN "none" ELSE sess
  /\ cdeaths' = cdeaths + 1
  /\ up' = IF NoConnLeft(cK', cD', nd) THEN FALSE ELSE up
  /\ imm' = ImmNext(imm, sess', nd)
  /\ UNCHANGED <<nd, moves, hmove, retiring, m, due, byTimer, age, fails, arrivals, closes, copens, need, viol>>

\* A new circuit after one died, in the role left free.
CircuitOpens ==
  /\ copens < MaxCircOpens
  /\ \E c \in {"keep", "dup"} :
       /\ ~(IF c = "keep" THEN cK ELSE cD)
       /\ cK' = (cK \/ c = "keep")
       /\ cD' = (cD \/ c = "dup")
  /\ copens' = copens + 1
  /\ UNCHANGED <<nd, sess, moves, hmove, retiring, m, due, byTimer, age, up, fails, arrivals, closes, cdeaths,
                 need, imm, viol>>

\* An opening ends on an open connection the environment picks (NewStream's choice): the session changes
\* stream, so k resets; on a circuit a direct move is due now (end of an opening).
OpenEnd ==
  /\ sess = "none"
  /\ cK \/ cD \/ nd > 0
  /\ \E s \in (IF cK THEN {"keep"} ELSE {}) \cup (IF cD THEN {"dup"} ELSE {}) \cup (IF nd > 0 THEN {"direct"} ELSE {}) :
       /\ sess' = s
       /\ due' = IF OnCircuit(s) THEN 0 ELSE -1
  /\ byTimer' = FALSE
  /\ up' = TRUE
  /\ m' = 0
  /\ need' = 0
  /\ imm' = -1
  /\ UNCHANGED <<cK, cD, nd, moves, hmove, retiring, age, fails, arrivals, closes, cdeaths, copens, viol>>

Env == DirectArrives \/ DirectCloses \/ CircuitDies \/ CircuitOpens

Next == Tick \/ StartMove \/ Drop \/ StartH15 \/ MoveEnd \/ RetireEnd \/ OpenEnd \/ Env

\* Time passes, a due move is started or dropped, H-15 rechecks, a move ends within its budget, a retirement and
\* an opening end. The environment's actions are finitely many and need no fairness.
Fair == /\ WF_vars(Tick) /\ WF_vars(StartMove) /\ WF_vars(Drop) /\ WF_vars(StartH15) /\ WF_vars(MoveEnd)
        /\ WF_vars(RetireEnd) /\ WF_vars(OpenEnd)

Spec == Init /\ [][Next]_vars /\ Fair

-----------------------------------------------------------------------------
(* Properties.                                                                *)

TypeOK ==
  /\ cK \in BOOLEAN /\ cD \in BOOLEAN
  /\ nd \in 0..MaxDirect
  /\ sess \in {"keep", "dup", "direct", "none"}
  /\ moves \in Nat
  /\ hmove \in BOOLEAN /\ retiring \in BOOLEAN
  /\ m \in 0..MCap
  /\ due \in -1..Hi(MCap)
  /\ byTimer \in BOOLEAN
  /\ age \in 0..Budget
  /\ up \in BOOLEAN
  /\ need \in 0..Lo(MCap)
  /\ imm \in -1..ImmBound
  /\ sess = "keep" => cK
  /\ sess = "dup" => cD

\* S1 (H-21, « au plus un passage en cours par pair »): never two moves in flight, of either kind.
OneMove == moves + (IF hmove THEN 1 ELSE 0) <= 1 /\ "OneMove" \notin viol
\* S2 (§8.7.4, §8.7.5, H-21): a move, abandoned or not, emits no event.
MoveSilent == "MoveSilent" \notin viol
\* S3 (H-21): between an abandon and the next direct attempt with no reset in between, the wait is at least
\* 0.75 * Base * 2^(k-1), capped (measured from the abandon, so also from the previous start).
Paced == "Paced" \notin viol
\* S4 (H-21): a direct attempt starts only with the session on a circuit and a direct connection open.
NoMoveWithoutDirect == "NoMoveWithoutDirect" \notin viol
\* H-21 reset: after a new direct connection with the session on a circuit, a direct attempt starts within the
\* move in flight's budget plus the first backoff (k reset), unless the session leaves the circuits or no direct
\* connection is left first.
ResetOnNewDirect == "ResetOnNewDirect" \notin viol

\* L1 (H-21): under FailFinite, if a direct connection is eventually always open, the session eventually
\* always runs on a direct connection (the circuits may live or die).
EventuallyDirect == <>[](nd > 0) => <>[](sess = "direct")
=============================================================================
