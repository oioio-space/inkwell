--------------------------- MODULE AskMutualMutants ---------------------------
(* Block PQ1d2c6, README "AskMutual": definition overrides of AskMutual's rule operators (MA1-MA10), and the      *)
(* witnesses (invariants the sound model must violate: the states the properties speak of are reached).          *)
EXTENDS AskMutual

On == TRUE
Off == FALSE

\* MA1 (plan: « joiner admitted without comparing »): CheckOn <- Off.
\* MA2 (plan: « words derived from an unproved key »): the words of a key a message claims, not of the proven one.
KeyClaimed(c) == Claimed(c)
\* MA3 (plan: « host's words from Hello instead of the proven key »): the words of the connection the Hello came over.
WordsOfHello(c, h) == h
\* MA4 (plan: « mismatch not stopping »): StopOnMismatch <- Off.
\* MA5 (only the first attempt compares; IV-5's retries reuse its verdict): RecheckOnRetry <- Off.
\* MA6 (§8.9.3 step 8 absent): Step8On <- Off.
\* MA7 (words on the Ed25519 identity alone, v1's fingerprint): a forged identity shows the host's words.
WordsIdOnly(id, key) == <<id, "any">>
\* MA8 (the host's person admits without comparing the joiner's words): HostCompares <- Off.
\* MA9 (the Ask is written, then the words compared: the name and key reach the look-alike): WriteFirst <- On.
\* MA10 (the comparison and the write on two connections: the words of the stream's connection are compared, the Ask
\* is written on another connection under the same identity, e.g. one picked again by peer): any live connection.
WriteOther(c) == {d \in Avail : d.id = c.id}

\* Witnesses.
\* A look-alike or a forger holds the joiner's connection: the attack is reached (and AV-1 stops it).
NoImpostorReached == ~(jc.ep \in {"F", "Q"})
\* A retry lands on the forger after the host answered the first attempt, and is stopped.
NoRetryOnForger == ~(tries > 1 /\ jc.ep = "Q" /\ jst = "stopped" /\ CH \in asked)
\* The verified host's list binds its identity to another key, and step 8 stops it.
NoStep8Stop == ~(jst = "stopped" /\ jc.ep = "H" /\ JReq \in hadmit)
\* A mistyped entry stops the Ask.
NoTypoStop == ~(entered = Typo /\ jst = "stopped")
================================================================================
