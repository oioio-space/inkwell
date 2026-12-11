---------------------------- MODULE AskNameMutants ----------------------------
(* Block PQ1d2c4d, README "AskName": definition overrides of AskName's rule operators (MN1-MN5), and the witnesses    *)
(* (invariants the sound model must violate: the states the properties speak of are reached).                       *)
EXTENDS AskName

On == TRUE
Off == FALSE

\* MN1 (the rule before this block, §8.9.1 of PQ1d2c4c: the name taken when the window opens, served to its end):
\* RenameServes <- Off.
\* MN2 (the pitfall of giving the new name by SetVisible(true, name), which restarts the window's ten minutes):
\* RenameKeepsWindow <- Off.
\* MN3 (the same pitfall while the window is closed: the change of name opens a window nobody opened):
\* RenameMayOpen <- On.
\* MN4 (Hello, with the name, answered outside the window; as AskReason's MR11): HelloNeedsWindow <- Off.
\* MN5 (the joiner's row keeps the name it read first, whatever a new search reads): JoinerUpdates <- Off.

\* Witnesses.
\* A name chosen while the window is open reaches the joiner's row in that same window.
NoRenameShown == ~(visible /\ shownE > openE /\ shown = chosen /\ shown # "")
\* A name cleared while the window is open: the joiner's next search shows the machine ("").
NoClearShown == ~(visible /\ shownE > openE /\ shown = "" /\ chosen = "")
\* A Hello written before a change of name is read after it (allowed: it left before the change).
NoStaleInFlight == ~(rep.k = "hello" /\ rep.e < epoch)
================================================================================
