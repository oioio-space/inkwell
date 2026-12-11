------------------------------- MODULE AskName -------------------------------
(***************************************************************************)
(* Block PQ1d2c4d, spec §8.9.1 (Hello: the name served), §8.9.6           *)
(* (Confidentialité), §18; plan docs/plans/2026-12-10-pq1d2c4d-ask-ux.md.  *)
(*                                                                         *)
(* Which name a host's Hello carries, and when. The person opens the      *)
(* window « visible » (10 min in the spec, W ticks here), may close it,    *)
(* and may change the name chosen in the application at any moment, the  *)
(* window open or not. Until this block the host took the name when the   *)
(* window opened and kept it to the window's end (UX-ASK-7: a name chosen *)
(* while visible was served only at the next window, and a name cleared  *)
(* while visible was still served for up to 10 min). The rule now: every  *)
(* Hello carries the name chosen when the host writes it; a change of     *)
(* name neither opens nor extends the window; nothing is served outside   *)
(* the window.                                                             *)
(*                                                                         *)
(* The honest joiner j searches again and again (the « Chercher » button, *)
(* Session.Nearby: one Hello per search) and its row shows the name of    *)
(* the last Hello it read (the machine when the name is empty, here "").  *)
(* A reply built before a change of name may be read after it: it left    *)
(* before the change, and is not stale by this rule (CurrentName judges   *)
(* the name when the Hello is written).                                    *)
(*                                                                         *)
(* Time is a tick: the window has W ticks; Tick and the window's end      *)
(* (Expire) have no fairness, so the window may stay open as long as a    *)
(* behaviour needs (the case the liveness property speaks of); its end is *)
(* covered by the safety properties.                                       *)
(*                                                                         *)
(* Rule operators (overridden by mutants/AskNameMutants.tla):             *)
(* RenameServes, RenameKeepsWindow, RenameMayOpen, HelloNeedsWindow,      *)
(* JoinerUpdates.                                                          *)
(***************************************************************************)
EXTENDS Naturals

CONSTANTS
  Names,      \* the names a person may choose; "" is « no name » (the row then shows the machine)
  W,          \* the window's length, in ticks (10 min in the spec)
  MaxOpens,   \* how many times the person opens the window
  MaxRenames  \* how many times the person changes the name

ASSUME "" \in Names /\ W \in Nat /\ W > 0 /\ MaxOpens \in Nat /\ MaxRenames \in Nat

NoRep == [k |-> "none", n |-> "", e |-> 0]
Unread == "?"  \* the joiner has no row yet (never a name: not in Names)
ASSUME Unread \notin Names

VARIABLES
  visible,   \* the host's window « visible » is open
  left,      \* ticks left before the window ends by itself
  chosen,    \* the name the person has chosen now, in the application
  served,    \* the name the host's lobby holds for its Hello (Go: Host.name)
  opens,     \* windows opened so far
  renames,   \* changes of name so far
  rq,        \* j's Hello in flight: "none" or "hello"
  rep,       \* the reply in flight to j: [k : {"none", "hello", "reset"}, n : the name it carries, e : its epoch]
  shown,     \* the name j's row shows: the name of the last Hello j read, Unread before any, Unread after a reset
  \* Ghosts.
  opened,    \* the window open now was opened by the person (Open), not by anything else
  elapsed,   \* ticks since the window opened
  epoch,     \* changes of name so far, as stamped on each Hello written (the name in force when it was written)
  openE,     \* the epoch when the window open now was opened: a Hello of a later epoch follows a change made while open
  shownE,    \* the epoch of the Hello whose name j's row shows
  leak,      \* a Hello was written while the window was closed
  stale      \* a Hello was written with a name other than the one chosen at that moment

vars == <<visible, left, chosen, served, opens, renames, rq, rep, shown, opened, elapsed, epoch, openE, shownE, leak, stale>>

--------------------------------------------------------------------------------
(* Rule operators: each is a rule of the spec; the mutants override them.    *)

\* §8.9.1 (PQ1d2c4d): a change of name while the window is open is served from the next Hello.
RenameServes == TRUE
\* §8.9.1 (PQ1d2c4d): a change of name does not extend the window (its end stays 10 min after the person opened it).
RenameKeepsWindow == TRUE
\* §8.9.1, §8.9.6: a change of name while the window is closed opens nothing.
RenameMayOpen == FALSE
\* §8.2, §8.9.1, §18: Hello is answered only while the window is open.
HelloNeedsWindow == TRUE
\* The joiner's row shows the last Hello it read (each search reads the host anew).
JoinerUpdates == TRUE

--------------------------------------------------------------------------------
Init ==
  /\ visible = FALSE /\ left = 0
  /\ chosen \in Names
  /\ served = ""
  /\ opens = 0 /\ renames = 0
  /\ rq = "none" /\ rep = NoRep /\ shown = Unread
  /\ opened = FALSE /\ elapsed = 0 /\ epoch = 0 /\ openE = 0 /\ shownE = 0
  /\ leak = FALSE /\ stale = FALSE

--------------------------------------------------------------------------------
(* The person and time.                                                       *)

\* The person opens the window: the host takes the name chosen now (Session.SetVisible(true, name)).
Open ==
  /\ ~visible /\ opens < MaxOpens
  /\ visible' = TRUE /\ left' = W /\ opens' = opens + 1
  /\ served' = chosen
  /\ opened' = TRUE /\ elapsed' = 0 /\ openE' = epoch
  /\ UNCHANGED <<chosen, renames, rq, rep, shown, epoch, openE, shownE, leak, stale>>

\* The window ends: the person closes it, or its time is over (Expire). The host forgets the name (Go clears it).
Shut ==
  /\ visible' = FALSE /\ left' = 0 /\ served' = ""
  /\ opened' = FALSE /\ elapsed' = 0
  /\ UNCHANGED <<chosen, opens, renames, rq, rep, shown, epoch, openE, shownE, leak, stale>>

Close == visible /\ Shut
Expire == visible /\ left = 0 /\ Shut

Tick ==
  /\ visible /\ left > 0
  /\ left' = left - 1 /\ elapsed' = elapsed + 1
  /\ UNCHANGED <<visible, chosen, served, opens, renames, rq, rep, shown, opened, epoch, openE, shownE, leak, stale>>

\* The person chooses another name (the application gives it to the host: Session.SetVisibleName). While the window is
\* open the host serves it from the next Hello, the window's end unchanged; while it is closed nothing changes on the host
\* (the next opening takes the name chosen then).
Rename(n) ==
  /\ renames < MaxRenames /\ n # chosen
  /\ chosen' = n /\ renames' = renames + 1 /\ epoch' = epoch + 1
  /\ IF visible
     THEN /\ served' = IF RenameServes THEN n ELSE served
          /\ left' = IF RenameKeepsWindow THEN left ELSE W
          /\ UNCHANGED <<visible, opened, elapsed>>
     ELSE IF RenameMayOpen
          THEN \* the pitfall: giving the name by SetVisible(true, name), which opens a window nobody opened
               /\ visible' = TRUE /\ left' = W /\ served' = n /\ elapsed' = 0
               /\ UNCHANGED opened
          ELSE UNCHANGED <<visible, left, served, opened, elapsed>>
  /\ UNCHANGED <<opens, rq, rep, shown, openE, shownE, leak, stale>>

--------------------------------------------------------------------------------
(* The joiner j and the host's lobby.                                         *)

\* j searches: one Hello to the host.
JSend ==
  /\ rq = "none" /\ rep.k = "none"
  /\ rq' = "hello"
  /\ UNCHANGED <<visible, left, chosen, served, opens, renames, rep, shown, opened, elapsed, epoch, openE, shownE, leak, stale>>

\* The host writes its reply: Hello with the name it holds, while the window is open; else the stream is reset.
HostHello ==
  /\ rq = "hello"
  /\ rq' = "none"
  /\ IF visible \/ ~HelloNeedsWindow
     THEN /\ rep' = [k |-> "hello", n |-> served, e |-> epoch]
          /\ leak' = (leak \/ ~visible)
          /\ stale' = (stale \/ served # chosen)
     ELSE /\ rep' = [k |-> "reset", n |-> "", e |-> epoch]
          /\ UNCHANGED <<leak, stale>>
  /\ UNCHANGED <<visible, left, chosen, served, opens, renames, shown, opened, elapsed, epoch, openE, shownE>>

\* j reads the reply: a Hello names the row, a reset leaves no row (the device is not visible).
JRead ==
  /\ rep.k # "none"
  /\ IF rep.k = "hello"
     THEN IF JoinerUpdates \/ shown = Unread
          THEN shown' = rep.n /\ shownE' = rep.e
          ELSE UNCHANGED <<shown, shownE>>
     ELSE shown' = Unread /\ UNCHANGED shownE
  /\ rep' = NoRep
  /\ UNCHANGED <<visible, left, chosen, served, opens, renames, rq, opened, elapsed, epoch, openE, leak, stale>>

--------------------------------------------------------------------------------
Next ==
  \/ Open \/ Close \/ Expire \/ Tick \/ \E n \in Names : Rename(n)
  \/ JSend \/ HostHello \/ JRead

\* Fairness: the joiner searches again and the host answers; the person (open, close, rename) and time have none.
Fairness == WF_vars(JSend) /\ WF_vars(HostHello) /\ WF_vars(JRead)

Spec == Init /\ [][Next]_vars /\ Fairness

--------------------------------------------------------------------------------
(* Properties.                                                                 *)

TypeOK ==
  /\ visible \in BOOLEAN /\ left \in 0..W /\ elapsed \in 0..W
  /\ chosen \in Names /\ served \in Names
  /\ opens \in 0..MaxOpens /\ renames \in 0..MaxRenames /\ epoch \in 0..MaxRenames /\ openE \in 0..MaxRenames
  /\ shownE \in 0..MaxRenames
  /\ rq \in {"none", "hello"}
  /\ rep \in [k : {"none", "hello", "reset"}, n : Names, e : 0..MaxRenames]
  /\ shown \in Names \cup {Unread}

\* N1 (§8.2, §8.9.1, §8.9.6, §18): no Hello, so no name, is written while the window is closed.
NothingOutsideWindow == ~leak
\* N2 (§8.9.1, PQ1d2c4d): every Hello carries the name chosen when it is written: a new name from the next Hello, a
\* cleared name no longer.
CurrentName == ~stale
\* N3 (§8.9.1, PQ1d2c4d): a change of name never moves the window's end: it ends W ticks after the person opened it.
WindowNotExtended == visible => elapsed + left = W
\* N4 (§8.9.6, §18: « la fenêtre qu'elle a ouverte »): the window is open only because the person opened it.
OpenOnlyByPerson == visible => opened

\* L1 (§8.9.1, UX-ASK-7): while the window stays open and the name stays the same, a joiner that searches again ends up
\* showing that name.
JoinerSeesName ==
  \A e \in 0..MaxRenames :
    (visible /\ epoch = e /\ shown # chosen) ~> (shown = chosen \/ ~visible \/ epoch # e)
================================================================================
