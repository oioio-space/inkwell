# NI5 — a relayed session moves to an open direct connection, however many moves are abandoned

Complete tier: a rule of the protocol between peers (`docs/engineering-principles.md` §0, closed list). Block filed
on 2026-12-14 from red `main` run 49176054304 (`434888d`; first seen on 2026-12-12, `candidate/ci5`, run
48935374284).

## 1. Symptom

Netsim scenario 8, variant `reader`, seed 20800: clause C3 phase 2 does not converge. Alice's 20 tokens reach nobody
while the relay is down. Evidence from the CI artefacts (`netsim-traces` of run 49176054304):

- `linkstep` of alice→carol and carol→alice: `kind=LinkDirect conn=""` from +20 s until the relay comes back
  (161 s). `conn=""` with `LinkDirect` means a direct connection exists but the session stream is not on it
  (`links.go` `probeLink`). No `linkfigure` on the alice–carol link at all. The webview metric `quality` stays
  `null`.
- A green run of the same seed: `conn=<direct conn>` at the same +20 s, `linkfigure` from +36 s.
- Alice's webview drops carol's frames ("bridge: dropped frame: invalid peer message") from the circuit's death
  (relay down + ~31 s, QUIC idle) for ~21 s.

The scenario waits for the metric `path == direct`, which is the kind of the connection, not where the session
runs. So the relay-down phase starts with the session still on the circuit.

## 2. Cause, with its proof

**Where the session moves.** `maybeUpgrade` (`stream.go`) starts a move of the session onto a direct connection.
Only one-shot events call it:
- a new non-circuit connection (`onConn`);
- the end of `openOut`;
- the end of a retirement;
- the policy's single nudge 15 s after a DCUtR call that succeeded (H-13, `protocol/directup/policy.go`).

`moveOut` abandons the move on any `openAcked` error, silently: no log, no retry.

**What the spec allows.** §8.7.4 abandons a move ("passage au direct") on:
- a failure, a refusal or a violation;
- 15 s without an ACK, even after a capacity refusal;
- a membership refusal.

The session then stays where it is, with no event, and nothing in §8.6 or §8.7 brings it back to a move:
- with two circuits, nobody calls DCUtR (H-3, H-15), so there is no nudge;
- after the one nudge of H-13, only another successful call nudges again;
- with a direct connection open, the peer is no longer relayed, so the ladders stop.

Every cause above is transient by nature: a path still settling, a fresh connection whose link proof or identify is
late, the peer's stream budget. One lost move then leaves the session on a circuit until the circuit dies. With a
dead relay that is ~30 s with no traffic, then a session restart (rule L, PeerDown then PeerUp).

**Missing rule.** The protocol lacks a liveness rule: "a session on a circuit while a direct connection to the peer
is open eventually runs on a direct connection, unless failures never stop".

**The stuck state, proven in code and in simulation.** With two circuits to the peer (one dialled each way), the
upgrader's step runs `resolveDuplicate` every second (`upgrade.go`). Its rule is "off the duplicate onto the other
circuit, unless a direct connection is there: the session moves to it anyway (`maybeUpgrade`), and one move at a
time". It therefore does nothing once a direct connection exists. `maybeUpgrade` only runs at the one-shot events
above, and with two circuits nobody calls DCUtR (H-3, H-15), so no H-13 nudge comes either. A single abandoned or
skipped move leaves both sessions on their circuits for good: two circuits kept, a direct connection unused. That is
the red run's signature: `conn=""` on both sides for 140 s.

Reproduction (`natNet`, synctest), with the two test hooks `SetFailCircuitMove` (every H-15 move fails, so both
circuits stay) and `SetFailUpgrade` (only the first direct move of each side fails). On today's code:
- seeds 3 and 7: both sessions stay relayed for the 3 minutes observed, with circuits `in=1 out=1`;
- seed 0: the duplicate was resolved first, and the DCUtR calls of a single circuit nudged the move.
When the relay then goes dark, each side announces PeerDown then PeerUp (rule L), and half the frames of the next
minute are lost (`TestMoveRelayDiesAfterRetries`, red on 18 of 20 seeds).

The case of a single circuit is milder but has the same shape. The move is retried only through DCUtR calls that
succeed, each followed by one H-13 nudge, so retries draw on the punch budget (12 calls per hour). They stop when
that budget, or the application's activity (H-17), runs out.

**Still unknown, and how the block removes it.** Which transient cause abandoned the first move in run 49176054304
is not known, because the error is swallowed. Six local runs (seeds 20800-20805) moved at once. The block logs every
abandoned move (`p2p: move abandoned`: direct or H-15, elapsed time, reason with the remote's refusal code and the
error, connection), as H-21 requires. Logs of move starts, skips and DCUtR calls were tried during the diagnosis and
dropped at `/simplify` (no rule needs them; Info noise on every peer). The netsim builds route the node's log to
the instance log, so the next occurrence names its cause. H-21 does not depend on that cause: any transient one is
retried.

## 3. Prior art (research-first)

- The libp2p DCUtR specification (`relay/DCUtR.md`) moves no stream. After a punch, new streams go direct.
  Long-lived streams "will have to be recreated in the new connection once the relay connection is closed". An
  application that wants its session direct must move it itself, and must survive that move failing.
- iroh keeps trying the direct path for as long as the connection lives, with backoff, and falls back to the relay
  in between (docs.iroh.computer/concepts/holepunching; iroh 1.0 `patchbay` tests wait for relayed→direct).
- Kept: retry with a capped exponential backoff and ±25 % jitter, the shape already used by the dial loop (`dial.go`
  `jitter`) and the HP1 ladders. A move is not a DCUtR call: it opens one stream on a connection that is already
  open, so it takes no punch token (H-4 to H-11).
- Set aside:
  - a fixed number of attempts (ant-quic's `max_attempts: 5`), which brings back the stuck state after the last
    attempt;
  - closing the circuit to force P-17, which would turn a working relayed session into a restart (rule L) and fight
    H-15's duplicate rule.

## 4. Rule H-21 (spec §8.6, new paragraph; §8.7.4 points to it)

> **Session sur la connexion directe (règle H-21, bloc NI5).** Tant que le flux de la session vers un pair passe par un
> circuit alors qu'une connexion directe à ce pair est ouverte, le nœud DOIT tenter d'y déplacer la session (passage au
> direct, §8.7.4) : à l'arrivée d'une connexion directe, à la fin d'une ouverture ou d'un retrait, et, après chaque
> passage abandonné (vers une connexion directe, ou vers le circuit gardé de H-15, pendant lequel une arrivée de
> connexion directe n'a pu lancer le sien), de nouveau : le k-ième passage abandonné depuis la dernière remise à zéro
> est suivi d'un essai après 1 s · 2^(k−1) (plafond 30 s, ± 25 %), jusqu'à ce que la session soit directe ou
> qu'aucune connexion directe à ce pair ne reste ouverte ; un pair oublié ou un nœud fermé n'arme plus d'essai. Il
> tient au plus un passage en cours par pair. Le compte k revient à zéro quand une nouvelle connexion directe arrive,
> que la session devient directe ou qu'elle change de flux. Un passage n'est pas un appel DCUtR (H-4 à H-11) : il ne
> prend aucun jeton. Le nœud consigne chaque passage abandonné avec sa classe (délai, refus, capacité, adhésion,
> connexion perdue). Raison : libp2p ne déplace aucun flux (spécification DCUtR : les flux durables sont à recréer) ;
> un passage perdu laissait la session sur le circuit jusqu'à sa mort (environ 30 s sans trafic, puis le redémarrage de
> la règle L), rien ne le relançant avec deux circuits (H-15) ni après l'unique relance de H-13 (bloc NI5, exécution
> 49176054304). Coût borné : au pire un flux ouvert et réinitialisé toutes les 30 s par pair, sur une connexion déjà
> ouverte ; ce plafond borne aussi un pair qui commet une violation à chaque passage (refus, adhésion invalide) :
> passé les cinq premiers essais (1, 2, 4, 8 et 16 s), il n'obtient du nœud qu'un flux toutes les 30 s.

The text above is the spec's, verbatim (after the first review round).

The H-13 line keeps its one immediate move after a successful call and adds « puis H-21 ».

## 5. Model (complete tier)

New module `docs/protocol/tla/SessionMove.tla`, small and separate from `DirectUpgrade.tla`, whose `direct` variable
merges "connection" and "session".

**State, per peer pair (one side modelled):**
- circuit open or closed;
- two circuits, the one H-15 keeps and its duplicate;
- direct connections (count, new arrivals);
- where the session runs (`circuit` / `direct` / `none`);
- a move in flight (to the direct connection, or the H-15 move to the kept circuit, which starts only while no direct
  connection is open);
- a retirement of the old stream in progress (its end triggers a move);
- `m`, and a countdown to the next attempt;
- an abstract clock;
- events emitted.

**Environment:**
- moves fail or succeed: any failure is allowed, and with `FailFinite` only finitely many happen;
- direct connections arrive or close;
- the circuit dies;
- the session reopens elsewhere (P-17).

**Properties:**
- **S1 `OneMove`**: at most one move in flight;
- **S2 `MoveSilent`**: a move, abandoned or not, emits no event;
- **S3 `Paced`**: between two attempts started without a reset, the gap is at least the backoff's lower bound
  (`0.75 · 1 s · 2^m`, capped);
- **S4 `NoMoveWithoutDirect`**: no attempt starts unless the session is on a circuit and a direct connection is open;
- **L1 `EventuallyDirect`**: under `FailFinite`, if a direct connection stays open and the circuit stays alive,
  then eventually the session is direct (`<>[]` form on the stable condition).

**Mutants** (`mutants/SessionMoveMutants.tla`, each must be caught):

| mutant | breaks |
|---|---|
| `OneShot` (no attempt after an abandoned move, today's code) | L1 |
| `NoBackoff` (retry at once) | S3 |
| `NoReset` (a new direct connection does not reset m) | `ResetOnNewDirect` |
| `TwoMoves` (no in-flight guard) | S1 |
| `MoveEvent` (an abandon emits PeerDown) | S2 |
| `RetryWithoutDirect` (the timer fires after the direct connection closed and still opens) | S4 |
| `CircuitNoRetry` (an abandoned H-15 move arms no timer) | L1 |
| `NoRetireTrigger` (the end of a retirement starts no move) | L1 |

`ResetOnNewDirect` is an action property: the attempt caused by a new direct connection starts within the
immediate bound.

Both new mutants came from the first review round. `CircuitNoRetry`'s trace: a direct connection arrives during the
H-15 move, its trigger is dropped, the move is abandoned and nothing else retries. `NoRetireTrigger` is a separate
defect the timer does not cover: the stream change before a retirement stops the timer, so a trigger dropped during
the retirement (the direct connection that carried the session closes, the session reopens on a circuit) is lost.
Assumptions left unproven: a retirement takes no time; H-15's 1 s recheck is fair but untimed; the peer's own H-15
move and the closing of the duplicate are left to `DirectUpgrade`.

## 6. Code (`internal/transport/p2p`)

- `peerState` gains the move backoff exponent `moveFails` and a `moveTimer`. `moveOut(direct)`, on failure:
  - logs it at Info (`p2p: move abandoned`, with `direct`, the elapsed time, the peer's refusal class, the connection
    and the error);
  - increments `moveFails` (k);
  - arms `moveTimer = time.AfterFunc(jitter(min(1s<<(k-1), 30s)), …maybeUpgrade)`.
- On success, a new direct connection (`onConn`) or a session change, it resets `moveFails` and stops the timer.
- `settleLocked` and `Close` stop the timer. No retry is armed for a closed node or a forgotten peer, and the
  timer's callback checks `n.closed` under the lock before it touches the host.
- `maybeUpgrade` is unchanged as the single entry point; its guards already enforce S1 and S4.
- The H-15 retained-circuit move (`moveOut` with a named circuit) arms the same timer when abandoned: a direct connection
  that arrived while it ran was skipped (`maybeUpgrade` sees `upgrading`), and nothing else would bring it back.

## 7. Tests

Go simulations (`natNet`, synctest, `forSeeds` with 20 seeds) and internal tests of the node's handlers, each the
cheapest layer that keeps the defect's class (rule 16):

- **H21-T1 `TestMoveRetriesUntilDirect`**: the first 3 moves fail. The session is direct within 1+2+4 s · 1.25
  + 15 s (open budget) of the direct connection. Neither side sees an event, and frames in flight arrive in order.
- **H21-T2 `TestMovePaced`**: every move fails for 5 min. Started attempts per peer stay between 12 (the schedule's
  upper edge) and 19 (its lower edge, 18, plus the one immediate H-13 move): the node keeps trying, paced.
- **H21-T3 `TestMoveResetOnNewDirect`** (internal test of the node's `onConn`): with five abandons counted and a timer
  armed, a new direct connection resets the count and stops the timer, and a new circuit does not. A first draft
  checked the schedule in a whole simulation, but there the one-shot triggers start moves of their own and hid the
  missing reset (mutant G3 survived, 2026-12-14). The two direct connections of a punch, and the H-13 nudge, came
  within 2 s.
- **H21-T4 `TestMoveRelayDiesAfterRetries`**: the NI5 reproduction above. With two circuits held, the first direct
  move of each side fails. The relay goes dark 60 s after the direct connection: no PeerDown on either side, and at
  least 55 of 60 frames per direction after it.
- **H21-T5 `TestMoveRetryAfterAbandon`** (internal test of `moveOut`): an abandoned move arms the schedule, the move
  to the direct connection and the H-15 move to the kept circuit alike; a closed node or a forgotten peer arms
  nothing. A simulation would not do: two circuits, the only case with an H-15 move, did not form on 3 of 20 seeds
  (trial of 2026-12-14).
- Close with the timer armed is not tested in a simulation. A pending `time.AfterFunc` is no goroutine, so
  synctest would not see it, and the test would be vacuous. The timer's callback goes through `maybeUpgrade`, whose
  `n.closed` guard is covered by `TestUpgradeCloseDuringAttempt`.
- **Netsim**: scenario 8, variants `editor` and `reader`, seeds 20800 and 20801 (`NETSIM_EXPECT=strict`).

Go mutants (gate):
- **G1**: no retry after an abandoned move (main's behaviour) → T1, T4 and T5 fail;
- **G2**: a fixed 1 s wait instead of the backoff → T2 fails (a zero wait would spin forever under synctest instead of
  failing);
- **G3**: no reset in `onConn` → T3 fails;
- **G4**: only a move to the direct connection is retried, not the H-15 move → T5 fails.

## 8. Residuals

- **NI6** → NI6: after a rule-L restart, alice's webview kept dropping carol's frames as not announced for ~21 s. That fits
  the 20 s retry of `#schedulePending`, so the first arrive or welcome after the restart was lost. Not proven: the
  Go logs carry no session events. With H-21 this scenario no longer restarts, but a real relay loss with a direct
  path would. Next step: a Vitest reproduction with two adapters, PeerDown/PeerUp on both sides with skew, and
  frames in flight. Measure time to re-announce against the 15 s of C3.
- → NI6: the scenario's precondition reads the connection kind (`path`), not where the session runs. The webview's `quality`
  is no proxy for it: a trial on 2026-12-14 (seed 20808) saw `quality` null for 90 s on every direct link, B-C included,
  whose session had moved. The link metrics carry no field for the session's connection. With H-21 the session follows
  the direct connection within seconds, so the scenario's assumption holds. Exposing the session's path to the webview
  is left to → NI6.
