# PQ1d2c5 — a scoped stream runs only on a link proven under the key now expected (draft spec)

Block PQ1d2c5 (complete tier, security), step 1. Plan: `docs/plans/2026-12-07-pq1d2c-switch.md` « PQ1d2c5 ». Facts of
today's code: `current-state.md` (this folder). Model: `docs/protocol/tla/LinkEligibility.tla` (README « LinkEligibility »).
Vectors: `vectors.md`. Tests and mutants: `tests-and-mutants.md`.

## 1. The defect, in one event order

1. A connection to identity P comes up while P has no expected key (a stranger at the host; the host of a ticket the
   joiner has not redeemed yet, reached by the nearby probe). Its proof verifies (§8.8.3 rules 1-2); rule 3 has nothing
   to compare: the proof only says « the far end of this connection holds key K ».
2. The expectation for P appears: P is admitted under bound key K' (§4.11.3), or the joiner pins the host's key (§8.3).
3. libp2p reuses the open connection (`BasicHost.Connect` returns at once when connected; `Swarm.NewStream` takes
   `bestConnToPeer`), and today's gates check « connected and admitted (PeerID) » and « link proven », never K = K'
   (`stream.go` `startOpenLocked`, `inbound.go` `acceptInbound`; `Options.ExpectKey` is read once, at the start of each
   connection's proof, `linkproof.go` `runProof`).

With K ≠ K' (a quantum adversary that forged P's Ed25519 identity on that connection), the project streams, or the
joiner's Redeem with its secret, go to the adversary. §8.9.2 already closes this for one stream (a member's lobby
request on a link not proven under its bound key is reset); every other scoped stream is open.

## 2. Terms

- **Scoped stream**: every `/inkwell/*` stream except `/inkwell/linkproof/1.0.0`. Kinds: *lobby* (`/inkwell/lobby/2.0.0`,
  open to a stranger when no key is expected) and *project* (`/inkwell/sync/2.0.0`, `/inkwell/bulk/2.0.0`, the
  netsim filler): to a member only. The link probe (`/inkwell/linkprobe/1.0.0`) is not a project stream (decision
  logged in `docs/autonomous-decisions.md`): it passes the key comparison of R-E1, not the member condition.
- **Expectation** `E(P)` of identity P, now: the key the open list binds to P (`liée(liste stockée, P)`, §4.11.3) if P
  is a member, and the key a join under way pins for P (§8.3), both when both apply (§8.8.3 rule 3). `E(P)` admits key
  K when K equals every expected key; an empty `E(P)` admits any proven key. One function decides it, at the proof
  and at every gate (today `linkproof.Expect` + `ErrUnexpectedKey` in `Verify`; to be exposed as `Expect.Admits(key)`).
- **Proven key** `key(c)`: the ML-DSA-65 key the peer proved on connection c, stored with c and dropped with c
  (`linkState.key`, keyed by `network.Conn`).

## 3. State machines

Per connection c (to identity P = c's remote PeerID):

```
down ──connect──► proving(snapshot = E(P) at start, or later) ──proof ok, admitted by snapshot──► proven(key)
                     │                         └─ proof fails / not admitted / D_proof ─► closed
                     └─ loss ─► closed
proven(key) ──E(P) changes to E'── E' admits key ──► proven(key), openings owed again (R-E4)
            │                    └ E' does not admit key, or P removed ──► closed with its streams (R-E3)
            ├─ scoped stream (out, in, or held then served) ── gate R-E1 ──► open | refused
            └─ loss ─► closed (its proven key is forgotten; a reconnection starts at down, R-E5)
```

Per identity P: `E(P)` = (bound key or none, pin or none); it changes on list change (admission, removal, re-admission
under another key after a removal, K-2), on pin set (join start) and on pin drop (join end). It never changes without
re-judging P's proven connections in the same step (R-E3).

The eligibility of (c, kind) is never stored: it is computed at each gate from `key(c)` and the current `E(P)`. What is
stored is per connection (`key(c)`) and per identity (`E(P)`); pooled connections share neither (the plan's risk).

## 4. Rules (normative in the proposed §8.8.10; model rule operators in brackets)

- **R-E1 (gate) [`Gate`, `KeyOn`, `KeyOK`].** A scoped stream is opened, or accepted, on connection c only if c's own
  proof verified and `E(P)` **now** admits `key(c)`; a project stream also needs P to be a member now. The key compared
  is c's own, never one proven on another connection of P (a direct link, a circuit, an earlier connection), never a
  PeerID alone. A refusal for the key closes c (the peer is not, or no longer, who P is expected to be). A refusal for
  membership is sent only on a connection whose key passed: the stream is reset with code `NotMember` (`0x494B0001`) and
  nothing is closed. The opener that reads that code parks the opening: it closes nothing, starts no timer, and
  announces `PeerDown` if no acknowledged session remains. It opens again only when (a) `E(P)` changes (R-E4), (b) it
  accepts a project stream from P, or (c) a new connection to P arrives (P-17). A parked opening ends when the peer's last
  connection closes or when it is re-armed; it holds nothing else. A wake-up (a) or (b) received while the opening is still waiting for its answer cancels the parking that its refusal would cause: the opening is made again at once, once (`docs/plans/drafts/pq1d2c5/not-member.md`).
- **R-E2 (inbound, held) [`InGate`, `HeldGate`; the hold is explicit in the model: `Arrive`, then `Serve`].** An inbound stream, and one held behind the proof (§8.8.2), passes the same gate
  when it is served, under `E(P)` at that moment, never the snapshot the proof started with: a proof may end after
  `E(P)` changed.
- **R-E3 (re-judgement) [`Keeps`, `ShutConn`].** When `E(P)` changes, every proven connection of P whose key `E(P)`
  no longer admits is closed with its streams, in the same step: one lock covers `E(P)`, the proven keys of P's
  connections and the gates, so no stream is opened or served, and no byte read after the change is delivered, on a
  connection the new expectation refuses. The node owns `E(P)` (`Node.Expect(peer, Expect)`, decision logged in
  `docs/autonomous-decisions.md`): the update, the close of every refused connection, and every per-stream gate
  (R-E1, R-E2), which reads `E(P)` **at serve time**, take the same lock (`lpMu`); a gate never reads an expectation
  that its connection's re-judgement has not run against. `TestRejudgeAtomicWithGates` proves it; the model states it
  as its requirement and mutant M9 (update, then a separate close, gates reading the new `E(P)`) fails S3
  `DeliveredBound` and S1. A connection whose key it admits is **kept** (no reconnection). A removal closes every
  connection of P (`Node.Drop`, unchanged). The close is not a violation (§6.1): an honest peer can meet it (a ticket
  that pins a key the host no longer holds); it is counted apart from key refusals (`rejudge_closed`) and logged as
  « lien non prouvé ».
- **R-E4 (openings owed) [`Retrigger`].** Every kept connection is offered again what P's new status allows: a peer
  admitted while connected gets its session at once, without waiting for a connectedness event it already spent.
- **R-E5 (one proof per connection) [`SkipProof`].** Every connection proves itself: a reconnection, a second path, a
  circuit, a hole-punched direct connection. No state keyed by PeerID (peerstore, address book, an earlier verdict)
  stands for a proof; a proven key leaves with its connection.
- **R-E6 (relay servers) [`NoProof`; slot `rs`, mutant M15].** A connection that needs no proof (to a configured circuit relay server, §8.8.2) carries no
  scoped stream, whatever the status of its PeerID: « needs no proof » never reads as « proven ». Two guards hold it,
  each tested: such a connection is not proven (`TestRelayServerConnCarriesNoScopedStream`, M15), and it has no proven
  key, which no expectation admits, the empty one included (`TestNilProvenKeyNeverBound`, `TestExpectAdmits`, M16).
  The one exception is the link probe (§8.8.x): on such a connection, the node may open the probe in the Relay role
  only, outbound, to measure the relayed path. It never answers a probe there, and it ignores the Member role there.
  The probe carries no project data, so the rule above still holds for every scoped stream (Scope unit tests,
  `TestRelayServerConnCarriesNoScopedStream`).

Reconnect: IV-5 and §8.6 redial as after any loss; the new connection proves itself under `E(P)` at its start and
passes the gates under `E(P)` at each stream. The joiner sets the pin **before** it connects (today's
`invites.join`), so a pre-pin connection to the real host is kept (its key matches) and one to an impostor is closed
in the pin's step; `Connect` then dials a fresh connection.

Relay case: a circuit is TLS end to end with its far end (§1.4.3) and proves itself; a direct connection and a
circuit to the same PeerID each have their own proven key. A circuit ended by an adversary that presents P's identity
is closed at the admission or pin that its key fails, even while P's direct connection is honest (mutant M2).

## 5. Design choice: compare the stored key, not « reconnect and reprove »

The plan's wording is « a pre-existing connection with no such proof must reconnect, complete link proof, and then be
checked ». The rules above keep a pre-existing connection whose stored proven key matches, and close the others. Same
safety, better liveness and cost:

- **Safety is equal.** §8.8.3 rule 3 is a comparison made after the signature check; the signature binds `key(c)` to
  this connection's RFC 9266 `tls-exporter` value, unique to the connection ([RFC 9266 §2](https://www.rfc-editor.org/rfc/rfc9266.html);
  unique channel bindings name « a channel uniquely in time », [RFC 5056 §2](https://www.rfc-editor.org/rfc/rfc5056.html)).
  Comparing the stored `key(c)` with today's `E(P)` gives the verdict a fresh proof on c would give: same exporter, same
  key, same comparison. TLS Exported Authenticators make the same split: an authenticator is bound to its connection's
  handshake context, valid for that connection, and fails on any other ([RFC 9261 §5.2.2](https://www.rfc-editor.org/rfc/rfc9261.html)).
  What must never be reused is a proof across connections (R-E5; RFC 5056 §8.1 warns precisely against reusing a
  binding for a re-established channel).
- **Authorization is per access, under the current policy.** NIST SP 800-207 tenets 3 and 4: access « granted on a
  per-session basis », « determined by dynamic policy »; it warns against « implied trustworthiness » where a first
  authentication validates « all subsequent resource requests »
  ([SP 800-207 §2, §2.1](https://nvlpubs.nist.gov/nistpubs/SpecialPublications/NIST.SP.800-207.pdf)). R-E1 is that: the
  link is authenticated once (the proof), authorized at every stream (the gate) and at every policy change (R-E3).
- **The literal reprove has a liveness hole.** Refusing a matching connection « until it reconnects » strands the
  peer: nothing closes the connection, `Connect` returns the open one, no redial happens (model mutant M7 violates
  `JoinerServed`). Closing it instead costs a TLS handshake and an ML-DSA proof per connection for every admission, for
  no gain. Re-proving on the same connection (a second proof stream, as Exported Authenticators allow) adds nothing
  either: the key cannot change on a connection, and §8.8.4 resets a second proof stream.

Alternatives considered: (a) reconnect every connection proven before the expectation (the plan's literal reading):
liveness hole or extra handshakes, as above; (b) a verdict cached per connection at proof time (today): the defect;
(c) a proven key cached per PeerID (« the peer proved K »): mutants M2 and M4; (d) the rules above. Recommended: (d).
This choice is to be recorded in `docs/autonomous-decisions.md` and reviewed with the spec before the gate freeze.

## 6. Spec text change (needed; marked for separate review, ADR 0034 frozen-contract process)

§8.8 states rule 3 at proof time only, and §8.9.4 draws the joiner's connection as proven « sous l'épingle »; neither
says what an expectation that appears or changes after the proof does to the connection. §4.11 needs no change (the
bound key is used as defined). Proposed text (French, the language of `spec.md`), **for separate review**:

> **§8.8.3, dernier paragraphe, remplacé par :** La clé prouvée est attachée à la connexion ; les couches au-dessus
> (salon, liste des membres) la lisent là, jamais dans un message qu'elles reçoivent ensuite. La règle 3 vaut à la
> preuve **et** à chaque flux, sous l'attente du moment (§8.8.10).
>
> **§8.8.10 Portée d'une connexion prouvée (normatif, bloc PQ1d2c5).** Un flux `/inkwell/*` autre que
> `/inkwell/linkproof/1.0.0` (dit *de portée*) n'est ouvert ou servi sur une connexion que si sa preuve a été vérifiée
> et que la clé prouvée sur **cette** connexion satisfait l'attente **courante** pour l'identité du pair (règle 3 :
> clé liée s'il est membre, épingle d'une arrivée en cours, les deux s'il y a lieu ; sans attente, toute clé prouvée
> pour le salon seulement) ; un flux de projet (synchronisation, vrac) exige en outre que le pair soit membre. Un flux tenu pendant la preuve (§8.8.2) est jugé quand il est servi, sous l'attente de ce moment.
> Quand l'attente d'une identité change (admission, retrait, nouvelle admission sous une autre clé, épingle posée ou
> levée), chaque connexion prouvée de cette identité dont la clé ne la satisfait plus est fermée avec ses flux, dans
> le même pas que le changement (le changement, ces fermetures et le jugement de chaque flux, fait au moment où il
> est servi, sous un même verrou) : aucun flux n'y est ouvert ni servi, et aucun octet lu après le changement n'en
> est livré ; une connexion dont la clé la satisfait est gardée, sans nouvelle preuve, et ce que le nouveau statut du pair
> permet (sa session) lui est offert aussitôt. Ce n'est pas une violation (§6.1). Une preuve vaut pour sa connexion
> seule : une connexion nouvelle (reprise, autre chemin, circuit, montée en direct) se prouve, et rien de ce qui est
> tenu par PeerID n'en tient lieu ; une connexion sans preuve (vers un relais, §8.8.2) ne porte aucun flux de portée.
> Modèle : [tla/LinkEligibility.tla](tla/LinkEligibility.tla) (`StreamBound`, `HolderExpected`, `HonestServed`,
> `JoinerServed`) ; vecteurs : `linkproof.json`, décodeur `link_scope`.
>
> **§8.8.5, résiduel (1), remplacé par :** (1) une connexion prouvée avant que l'attente n'existe ne porte rien que
> l'attente courante refuse (§8.8.10, bloc PQ1d2c5).
>
> **§8.8.8, ajout :** décodeur `link_scope` (`proposed`, portée `transport`) : `events`, un script par identité
> (`connect`, `proof_end`, `change`, `open`, `attempt`, `lose`), chaque pas avec son verdict attendu ; exécuteur de
> référence `protocol/cmd/vectors/linkproof_test.go` (`TestLinkScopeVectors`).
>
> **§8.9.4, ligne « rejoint », remplacée par deux branches :**
> ```
> rejoint :  connexion nouvelle ──► preuve de l'hôte sous l'épingle (§8.3) ? non ──► fermée, échec de transport (IV-5)
>            connexion ouverte avant l'épingle ──► sa clé prouvée gardée = l'épingle (comparaison, aucune preuve
>                                                  nouvelle, §8.8.10) ? non ──► fermée ; connexion nouvelle (ligne 1)
>              └── oui (l'une ou l'autre) ──► envoi ──► en-tête ──► …
> ```

§8.9.2 rule 2 stays as written: it is the lobby's instance of §8.8.10 and keeps its own vector (`#rq-member-unbound-link`).

## 7. Open questions (review of 2026-12-07: questions 1-3 decided, `docs/autonomous-decisions.md`)

1. *(Decided: `Node.Expect` owns the expectations; R-E3 above.)* Atomicity of R-E3: the spec asks one step for « expectation changes » and « mismatched connections closed ». Today
   the expectation lives in `internal/app` (`expectations`, read through `Options.ExpectKey`) and the gates in
   `internal/transport/p2p`. Recommended: the node owns `E(P)` (a setter, `Node.Expect(peer, Expect)`, called by the
   list wiring and the join), so expectation, proven keys and gates share `lpMu`; the alternative (callback plus a
   `Node.Rejudge(peer)` call) leaves a window where an open stream delivers after the change.
2. *(Decided: counted apart from key refusals.)* Is the re-judgement close counted? Proposed: logged « lien non prouvé », not a violation, not a refusal count.
3. *(Decided: not a project stream; key comparison only.)* The link probe.
4. Several open projects per runtime (not today): `E(P)` would then require every bound key (§8.8.3 rule 3 « pour
   chacun »); the model has one expectation per identity, which already covers a conjunction.
5. *(Decided 2026-12-08: § 8.)* The netsim readout (see `tests-and-mutants.md` §4): which existing channel exposes the
   per-connection counters.

## 8. Netsim readout: source of truth

The netsim figures are environment hypotheses, but they must come from the node, never be written beside it. Their one
source is a set of per-peer counters of `transport.Link` (`internal/transport/link.go`), kept by the node where the
events happen (`internal/transport/p2p`, under `lpMu`):

| Counter (`transport.Link`) | Counts, for that peer |
|---|---|
| `KeyRefused` | scoped streams refused for the key (R-E1; `scoped_refused_key`) |
| `RejudgeClosed` | connections closed by a re-judgement (R-E3; `rejudge_closed`, counted apart, decision 2026-12-07) |
| `ScopedConns` | live connections that have carried a scoped stream |
| `ScopedUnbound` | of those, the ones whose proven key the current expectation does not admit (0 by S1) |
| `DialsAfterPin` | connections the node dialed since the peer's pin was set |
| `ConnectedBeforePin` | a connection was up when the pin was set |

They travel the way every link figure already does: `transport.Link` → `bridge.PeerLink` → `linkEntry`
(`internal/bridge/linksnotice.go`) → the Links notification → the frontend's link list (`window.__inkwellLinks`), which
`frontend/e2e/netsim.spec.ts` reads (`links(p)`). The readout `<run>-linkscope.json` copies, for each instance, the
link entries it read and their sums; the gate recomputes the sums from the entries. `TestLinksNotificationCarriesLinkScope`
proves the Go hop (each counter reaches its same-named wire field, one for one); `TestRejudgeCloseCountedApart` proves
the counters count the right events. Cost to review: the Links wire layout (`protocol/bridge/links.go`, spec Annex A.1,
21 fixed figures) gains six figures; that is a change of the bridge protocol, with its own vectors, in this block.
