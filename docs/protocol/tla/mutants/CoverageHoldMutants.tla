------------------------ MODULE CoverageHoldMutants ------------------------
(* MUTANTS (README.md, CoverageHold, block NI2a): broken coverage-hold and   *)
(* ATTEST_WANT rules the model must reject. Each mutant config overrides one *)
(* name of CoverageHold with one of these (TLC definition override,         *)
(* "Name <- Mutant"); the sound module is never edited. Witness and residual *)
(* configs use the sound definitions and name a property the sound model    *)
(* must violate.                                                            *)
EXTENDS CoverageHold

\* M-DropUncovered: today's code (coverage.ts filter): an uncovered change is
\* stripped at once; with one lost attestation and no resend (sent_hashes), NI-2.
DropsInstead == FALSE

\* M-NoWant: the hold without the want: it fixes reordering, not loss.
NoWantOn == FALSE

\* M-ReleaseEarly: a held message is released before its changes are covered.
ReleaseAny(e, cv, rv) == TRUE

\* M-NoExpiry: a held message waits for ever, wanted every 15 s.
NeverExpired(e) == FALSE

\* M-ServeUncapped: every ATTEST_WANT is answered, whatever its rate.
ServeAlways(n) == TRUE

\* M-WantUncapped: every due want is sent, whatever the count in the period.
WantAlways(n) == TRUE

\* M-OutOfOrder (AH-4): a covered frame is delivered while an older one of its pair waits.
NeverBehind(p, d) == FALSE

\* M-HoldUnbounded: every uncovered message is held, with no bound.
AlwaysFits(p, d) == TRUE

\* M-RevokeLeavesHold (plan, review point 1): a revocation forgets the signer's
\* attestations but leaves what only it covered in the hold until the expiry.
KeepsHold == FALSE

\* M-NoRejudge: an attestation is kept but the hold is judged only at the next period.
NoRejudgeOnAttest == FALSE

\* M-NoHistoryRequest: an expiry refuses and sends no history-request: past three
\* losses within one wait the change is never sent again (rule H's trigger missing).
NoHistoryOnExpiry == FALSE

\* M-HistoryUncapped: a history-request at every expiry, whatever the last one's age.
HreqAlways(p, d) == TRUE

\* M-RegainNoRestart (FM1b-4m1): a right given back starts no session again: what was refused is never sent again.
NoRestartOnRegain == FALSE

\* M-EqualCaps: the serving cap equal to the want cap (64 and 64 per 15 s).
ServeAtWantCap(n) == n < WantCap
==============================================================================
