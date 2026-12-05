------------------------ MODULE InvitationCodeMutants ------------------------
(* Block PQ1e, README "InvitationCode": definition overrides of InvitationCode's rule operators (MC1-MC11), the    *)
(* equivalent variants that must still hold (EQ1-EQ2), and the witnesses (invariants the sound model must violate: *)
(* the states the properties speak of are reached; WitnessMitm is the residual of §8.4.6).                        *)
EXTENDS InvitationCode

On == TRUE
Off == FALSE

\* MC1 (§8.4.2 V off): version 1 is accepted, and served as v1 was: the ticket in the clear under K.
CompatibleV1(v) == v \in {1, 2}
\* MC2 (§8.4.2 T and psk off): the joiner opens any Sealed made for its key, from whichever exchange.
BindsKeyOnly(x, s) == x.pk = JPk(s)
\* MC3 (§8.4.2, « the ticket before Key »): the host sends the ticket in the clear as soon as it accepts V_r:
\* ClearOnVersion <- On.
\* MC4 (§8.4.1, a nameplate reused): a new offer keeps the first offer's code.
CodeReused(s, o) == <<s, 1>>
\* MC5 (§8.4.3 « NE DOIT PAS sceller avant d'avoir accepté V_r » off): the host reads Key while it waits for V_r.
KeyEarly == {"wver", "wkey"}
\* MC6 (§8.4.3 off on the joiner): after its Abort the joiner keeps reading: JAbortEnds <- Off.
\* MC7 (§8.4.3 off on the host, audit a): after its Abort (a timeout among others) the host keeps reading:
\* HAbortEnds <- Off.
\* MC8 (audit b off, the text before it): the host sends Abort at its phase "0" after Sealed: LateAbort <- On.
\* MC9 (§8.4.4 « phase en double avec un autre corps » off): the host seals again on a later Key.
KeyAgain == {"wkey", "wdone"}
\* MC10 (§8.4.3 timer off): the joiner never gives up: JTimerOn <- Off.
\* MC11 (§8.4.3 « gardé et lu à son tour » off): a numbered phase that arrives early is dropped: KeepEarly <- Off.

\* EQ1 (pk left out of T): the Sealed is still sealed to the joiner's key, so nothing changes (symbolic model).
TranscriptNoPk(code, K, pk) == [np |-> code, mh |-> K.mh, mr |-> K.mr, pk |-> <<>>]
\* EQ2 (psk left out, the text before audit c): T alone still binds the exchange (symbolic model).
BindsNoPsk(x, s) == x.pk = JPk(s) /\ x.T = Transcript(jcode[s], jK[s], JPk(s))

\* Witnesses.
\* The residual of §8.4.6 (audit d): SPAKE2 broken during the exchange, the attacker stands in the middle, holds the
\* ticket, and the joiner ends with the ticket as if nothing happened: it does not detect the attack.
NoUndetectedMitm == ~\E s \in Ses : AttKnows(s) /\ js[s] = "done" /\ jtk[s] = s
\* A Sealed made by another session's host for this joiner's key reaches it while it waits for Sealed (C7 is not vacuous).
NoForeignSealed == ~\E s \in Seats :
  /\ js[s] = "wsealed"
  /\ \E m \in JMb(s) : m.b.t = "enc" /\ m.b.p.tag = "sealed" /\ m.b.p.x.hs \notin {0, s} /\ m.b.p.x.pk = JPk(s)
\* A v1 client is refused (C3 is not vacuous).
NoV1Refused == ~\E s \in Ses : jkind[s] = "v1" /\ habort[s]
\* The attacker's guess (its own pake) fails at the host (C5's guess is reached).
NoGuessFailed == ~\E s \in Ses : hK[s].mr = ASym /\ hs[s] = "err"
\* A Sealed for the joiner exists after it aborted (C2's joiner side is not vacuous).
NoSealedAfterJoinerAbort == ~\E s \in Ses : jabort[s] /\ <<s, JPk(s)>> \in sealedFor
================================================================================
