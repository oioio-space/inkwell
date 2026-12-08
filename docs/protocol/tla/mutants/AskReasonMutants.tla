--------------------------- MODULE AskReasonMutants ---------------------------
(* Block PQ1d2c4c, README "AskReason": definition overrides of AskReason's rule operators (MR1-MR14), and the       *)
(* witnesses (invariants the sound model must violate: the states the properties speak of are reached).          *)
EXTENDS AskReason

On == TRUE
Off == FALSE

\* MR1 (plan: « expiry answers Declined »): T_ask answers Declined, as before this block; the window's end NoAnswer.
ReasonExpiryDeclined(c) == IF c \in {"refuse", "timeout"} THEN "declined" ELSE "noanswer"
\* MR2 (plan: « refusal answers NoAnswer »): every end answers NoAnswer.
ReasonRefuseNoAnswer(c) == "noanswer"
\* MR3 (the window's end answers Declined, T_ask NoAnswer).
ReasonWindowDeclined(c) == IF c \in {"refuse", "window"} THEN "declined" ELSE "noanswer"
\* MR4 (today's code, decide.go: EndDecline, EndTimeout, EndWindow all answer Declined).
ReasonAllDeclined(c) == "declined"
\* MR5 (plan: « memory replays the other reason »).
ReplaySwapped(k) == IF k = "declined" THEN "noanswer" ELSE "declined"
\* MR6 (today's code, flow.go addAsk: the memory answers Decide(StageAnswer, EndDecline), Declined whatever it answered).
ReplayDeclined(k) == "declined"
\* MR7 (plan: « window end remembered »).
KeptWithWindow(c) == c \in {"refuse", "timeout", "window"}
\* MR8 (a stream's end remembered: the withdrawn Ask is answered NoAnswer at the retry).
KeptWithStream(c) == c \in {"refuse", "timeout", "stream"}
\* MR9 (a tempting shortcut once T_ask answers NoAnswer: only a person's refusal is remembered, so a lost NoAnswer puts
\* the people to the question again).
KeptRefuseOnly(c) == c = "refuse"
\* MR10 (the memory answers outside the window): ReplayNeedsWindow <- Off.
\* MR11 (Hello, which carries the name, answered outside the window): HelloNeedsWindow <- Off.
\* MR12 (no T_ask and the window keeps its requests, IV-4 off; as Invitation's MI14): AskTimerOn <- Off,
\* WindowAnswers <- Off.
\* MR13 (IV-5: a joiner with no attempt left never stops): GiveUpOK <- Off.
\* MR14 (a full memory forgets the newest judgement, the one just made, and keeps the oldest: a bounded table that
\* refuses an insert when full). With two devices and Cap 1 this is the observable newest-first eviction.
PutNewestForgotten(m, d, k) == LET w == Without(m, d) IN IF Len(w) >= Cap THEN w ELSE Append(w, <<d, k>>)

\* Witnesses.
\* j's NoAnswer was lost with its stream; its retry reads NoAnswer again, from the memory, the people not asked again.
NoReplayNoAnswer == ~(jout = "noanswer" /\ jread.r)
\* The same for a person's refusal: j reads Declined from the memory.
NoReplayDeclined == ~(jout = "declined" /\ jread.r)
\* An Ask ended by the window waits for the people again in the next window (the window's end is not remembered).
NoAskAfterWindow == ~\E d \in Dev : asks[d] = "waiting" /\ lastEnd[d] = "window"
\* The memory forgets a device to make room (Cap).
NoEvict == ~evict
\* j, forgotten to make room, is put to the people again: allowed (R5's exception), and reached.
NoAskAfterEvict == ~(evict /\ jasked /\ asks["j"] = "waiting" /\ judged["j"] \in Judgements /\ "j" \notin fresh)
================================================================================
