# FM1c-4b: signed decisions, core

Rules PD-1 to PD-14 of `docs/protocol/spec.md` § 4.4; plan `docs/plans/2026-12-31-fm1c-files-split.md`, D1 and D2; ADR
0030, amended on 2027-01-02. A file leaves everyone's project only by a decision that an administrator signed. This
block says what a decision is, who accepts it and what it says of a file. Carriage, storage and the bridge are FM1c-5;
the effect on a file is FM1c-6a.

## Three lots

One design, reviewed here once; three lots, one after the other, each green alone. Each rule of § 4.4 names its lot.

- **FM1c-4b1**, the decision and its admission (PD-1 to PD-8, « Attente »): main reads a decision, and stores it or
  refuses it as every device does. Nothing signs one yet, and nothing says what it does.
- **FM1c-4b2**, what the journal says, and signing (PD-9 to PD-14): a verdict per file, a gesture and its restoration,
  the budget, and the sentence that closes the plan.
- **FM1c-4b3**, the shared vectors and the TypeScript reference, which also answers the four questions of § 4.2 that
  FM1c-4a left to Go: the same answers in two languages, no new rule.

The bytes cannot drift from one lot to the next: 4b1 pins one signed record of each form, with its fields and its hash,
in `protocol/policy/testdata/records.json`. The generator that wrote it is 4b3's, drafted from the text of § 4.4 and
blind to `protocol/policy`; 4b3 checks that it still writes the same file. The drafts of 4b2 and 4b3 are in
`docs/plans/drafts/fm1c4b/`.

## API

```go
// protocol/policy: pure, imports protocol, protocol/sig and protocol/trust only.             FM1c-4b1
func Decode(b []byte) (Record, error)
func Encode(r Record) []byte
func (r Record) Hash() Hash
func New(list *trust.List) *Journal
func (j *Journal) Apply(r Record) ([]Record, error)  // r and those that waited for it; ErrWaiting is not a refusal
func (j *Journal) Retry() []Record                   // after the member list changed
func (j *Journal) Tick()                             // once per period: forgets what waited for two
func (j *Journal) Records() []Record                 // each after its parents
func (l *List) BoundKeyAt(key ed25519.PublicKey, frontier []Hash) []byte  // protocol/trust: K-1 at a frontier

// FM1c-4b2
func (j *Journal) Ruling(n NodeID) Ruling            // Undecided, Trashed (By), Kept (Contested)
func (j *Journal) Rulings() map[NodeID]Ruling
func (j *Journal) Settled(n NodeID, req RequestID) (Hash, bool)
func (j *Journal) Progress(g Gesture) (named, total int)
func (j *Journal) Standing(h Hash) bool
func (j *Journal) Missing() []Hash                   // decisions that a cut names, and that are not here yet
func (j *Journal) Heads(subject ed25519.PublicKey) []Hash  // the list's trust.DecisionHeads
func (j *Journal) Budget(key ed25519.PublicKey) Budget
func (j *Journal) Decide(s trust.CompositeSigner, k Kind, id GestureID, items []Item) ([]Record, error)
func (j *Journal) Restore(s trust.CompositeSigner, g Gesture) (Record, error)
func (l *List) FrontierFor(key ed25519.PublicKey) []Hash  // protocol/trust: the member ops a decision names
```

**Why two more questions to the member list.** `InPast`, `EverAdmin`, `AdminAt` and `CutsOn` say who may decide; none
gives the key that verifies the signature, nor the ops to name.

- `BoundKeyAt`. `BoundKey` answers for the list of today, and forgets whoever was removed: a device that gets the
  removal before the decision would refuse what the others stored (mutant J1). A caller cannot rebuild the key from the
  admissions in the past either: one signed by an administrator already removed there is void and binds nothing (B2),
  and only the fold of that past, inside `trust`, can tell. It is the walk that K-1 already makes for an op.
- `FrontierFor`, in 4b2 only. A decision names 64 member ops at most. Someone removed can add 65 antedated ops, all dead
  and each a head: `Frontier()` then gives more than a decision can name, and nobody could decide any more
  (`TestPastSixtyFourMemberHeads`). `trust` already chooses 64 parents for its own ops so that the signer's grant is
  among them; this exports that choice. 4b1 does not need it: who may wait is judged on the list of today.

`Budget` gives `Trash`, `Keep`, `Sealed`, `OtherAdmin`, `OtherPerson`: the facts behind D1's four messages. `Missing`
gives a fact that no verdict shows: a cut makes a decision fall, and names another one that this device lacks. With it,
the first may stand again (case `RemovalBeforeTheDecisionItNames`).

## Table of cases

Tests named without `Test` are 4b1's (TestFM1c4b1…); the others, drafted, are 4b2's: `TestCases`, one subtest per
line, unless named.

Alice decides « trash » on a file; Bob founded the project.

| Case | The file |
|---|---|
| Bob keeps it at the same time | kept, contested: a refusal wins |
| Bob keeps it having seen her; then Carol trashes it having seen both | kept, then in the trash |
| Alice signs « trash » and « keep », neither seeing the other (equivocation) | kept, as any two concurrent decisions |
| Alice signs the same content twice | in the trash; two records, one effect, both counted in her budget |
| Alice removed, suspended, demoted, or gone by herself, by an op that saw the decision | stays in the trash |
| The same, by an op that had **not** seen it; then Alice resumed | comes back either way; her next ones stand |
| Bob cuts her having seen it, then Carol cuts her without | comes back: each cut answers for its own issuer |
| Alice, gone, signs a second departure that names nothing | comes back: limit 2 of FM1c-4a |
| Removed, she signs with the frontier of before | no effect |
| Removed or suspended, she knows it | her device signs nothing; forged, refused or without effect |
| A member op or a predecessor has not arrived (`Waiting`) | the decision waits, two periods, then may come again |
| The same by a stranger, a writer, someone suspended, a forger (`WaitingBound`) | told to wait, nothing is kept |
| Never an administrator; another project's decision (`Admission`) | refused |
| Bob restores her gesture | its files only: what an earlier gesture trashed stays |
| The same, while records of the gesture are on their way | covered too; `Progress` says « 1 of 2 » meanwhile |
| Alice, removed since, adds a file to the restored gesture | no effect: another deletion of that file holds |
| The same before Bob restores it, who knows that she is removed | no effect either: having seen it gives it no weight |
| Her decision falls after Bob restored it; Carol had trashed the file too | stays kept: a restoration keeps its sense |
| The one who made her an administrator is removed, which voids her grant | in the trash again, by Carol's: accepted, ADR 0030, point 7 |
| A removal of hers was void when Bob restored it, and stands again since | the same |
| Her removal arrives before a decision that it names | comes back, then leaves again; `Missing` says so meanwhile |
| 70 or 200 decisions of hers, none seeing another (`TestEachGestureIsUndoneByOneDecision`) | one « keep » or one restoration brings the file back, whether she is removed or not; one « trash » puts it back |
| The same number of « keep » | cannot be trashed while she is there, unless other decisions gather them; once removed, one « trash » |
| A kind from a newer program | stored, relayed, no effect; what follows it is stored |
| A version or an algorithm from a newer program (`DecodeRefuses`) | ignored without sanction |
| Another form of the same record: order, duplicate, both lists, zero request (`DecodeRefuses`) | malformed |
| Alice's 993rd; her 1,025th (`TestBudget`, `AuthorCap`) | she can still keep; refused by everyone |
| The journal full (`Sealed`, `TestBudgetOfTheJournal`) | it still answers; « sealed », nobody else is named |
| Two devices sealed by different last decisions (`TestSealedApart`) | differ for ever |
| Two faults in one record, or one and a sealed journal (`Sealed`) | the first in the order of § 4.4; the seal last |
| A gesture of more records than are left, to her or in the journal | nothing is signed |

**What a hostile administrator can do.** Trash everything: one decision undoes each gesture, however many concurrent
records carry it, and removing the author first stops the next ones. Keep everything: one « trash » undoes up to 64
concurrent refusals of a file. Past that nobody can trash it (`ErrCrowded`, nothing is signed) until another decision
has gathered 63 of them, or the author is removed: a removal covers 64 heads at most, so one « trash » can then see
what is left of theirs. Add files to a gesture of their own, before or after someone restored it, as long as they are
an administrator for the one who restores: a later « trash » wins. Seal the journal: 8,192 signatures, or eight keys of
1,024. Nothing undoes that before compaction (FM1c-14); editing and membership go on, and devices that took different
last decisions stop agreeing on those. Nothing is destroyed while nothing purges.

**Dead records.** A decision that does not stand was looked for in every rule, since PD-10 had given one some weight.
PD-11 and PD-12 count standing decisions only; a dead one carries the ancestors that the device did hold, which is the
truth, and its clock, which only orders equals. SV-2 puts the standing decisions of the subject first. PD-14 had the
same fault: a restoration named the dead records of its gesture too, and a hundred of them took the 64 places of the
one that stands; it names the standing ones (`TestRestoreNamesWhatStands`). PD-8 does count dead records, on purpose: a
bound that depended on who stands would change with the list.

**TR2**, filed, not solved here: an administrator who left comes back through a second key that they alone promoted.
Decisions of that key stand, since `AdminAt` says it is an administrator. Removing that key stops it, like any other.

## Caps and cost (i7-1370P)

| Cap | Reason | Cost at the cap |
|---|---|---|
| 8,192 bytes per record | 292 files, 146 with requests; 40 and 20 with 64 and 64 heads | verify or sign 0.4 ms |
| 1,024 per author, in the record's own past | a bound on use, same everywhere | 8 MiB sent, 26 held, 299,008 files |
| 992 for a « trash » | the last 32 can still refuse and restore; the issuer's rule | |
| 8,192 in the journal | 1 KiB of ancestors per record | whole fold 45 ms, 1,000 member frontiers, up to 120 cuts each |
| 256 waiting, two periods | as for member ops | 2 MiB |

The worst that could be built, each with its run (`gates/FM1c-4b1/MEASURED.md`):

| Worst case | Cost | What was done |
|---|---|---|
| `BoundKeyAt` after 1,000 changes of role of one member | 1.4 to 2.3 ms | nothing: `sweep` compares them two by two |
| The same, an administrator gone and back 500 times | 1.0 to 1.9 ms | nothing |
| The first question after a member op out of order, on that list | 320 ms, now 1.0 ms | the verdict of each self-cut outlives the rebuilt order: it depends on the ancestors of its op alone |
| A hostile full journal read from the disk | about 22 s: 8,192 times 2.3 ms, and the signatures | the need of FM1c-5, below |
| A good record stored, 256 waiting that each name 63 known parents and a missing one | 0.89 ms, 0.26 with none waiting | nothing: it lasts two periods |
| `Rulings`, 1,146,880 files and 4,096 concurrent restorations | 2.7 s, now 0.36 s; 0.59 s if each file is named twice | the files that one record alone names share its answer; two sets reused (4b2) |
| `Rulings`, 4,096 dead decisions, 800 member ops on their authors, 4,096 restorations that saw them | 0.36 s | each cut is looked up once per fold (4b2) |

An ordinary full journal loads in about 4 s on one core, by calculation. Parallel verification, as in `trust.LoadAll`,
helps the signatures and not the walk, which holds the list's lock. Two more hostile costs were found and removed in
the first round: each cut's `Seen` is resolved once per fold, not once per decision; and naming who kept a file, among
7,168 concurrent restorations of one gesture, took 12 s, so `Ruling.By` names only who trashed it and `Settled` who
answered a request.

## Choices, and what was set aside

1. **The cap is counted in a record's past.** Counted on arrival, as the plan reads, an author who signs two chains
   past 1,024 makes two devices keep different halves, and every decision that names the other half waits for ever. The
   price: one hostile key can seal alone. It already could, with keys promoted by antedated ops, which A4 admits.
2. **An unknown kind is stored without effect**, where a member op's is malformed: FM1c-14 adds three. Refused, it would
   take with it everything that names it.
3. **A restoration covers what stands, or what it had seen standing.** Standing only: a signed act would change meaning
   when a third person is cut. Any record seen: an administrator already removed adds other people's files to an old
   gesture, and the one who restores it brings them back. Any record: a removed author would widen it afterwards too.
4. **Two lists of nodes** rather than one with a flag, or a zero request: one form, and 16 bytes per plain file.
5. **The bound key comes from K-1 at the frontier**, not from the current list, which forgets a removed member's key.
6. **`Registry.als` stays** for `purged`; kept and trashed are checked with standing and gestures in `Decisions.als`.
7. **A record gets the same answer everywhere**: the order of the checks is a rule, the seal last, so a sealed journal
   still tells a forgery. Only a malformed record is a violation, as for a member op (§ 4.11.5); the peer's rate bounds
   the cost of the others.
8. **Only a « trash » can be crowded out.** A refusal wins over what it has not seen, so it never needs to name
   everything; and a « trash » has to see the refusals, not the other deletions.
9. Set aside: the text entries of § 4.4 (81 bytes per file); a deletion of a folder that covers what it holds (D2); a
   cap on « trash » checked on reception (a wire rule that protects only its author); a reserve for the whole journal.

## Prior art

- [Matrix, state resolution 2.1](https://matrix.org/docs/spec-guides/state-res-2.1/): a state is replayed from
  nothing, not from what the receiver had; taken. Its order by power level, then date, is set aside: a date is free.
- Keyhive, [convergent
  capabilities](https://raw.githubusercontent.com/inkandswitch/keyhive/main/design/convergent_capabilities.md): a
  revocation may record the content heads it retains, which is `Seen`; taken.
- [p2panda-auth 0.7.1](https://docs.rs/crate/p2panda-auth/0.7.1): a removal voids concurrent actions; taken. That it
  also voids what depends on them is set aside: Bob's decision does not fall because he had read Alice's.
- [Willow](https://willowprotocol.org/specs/data-model/index.html) and
  [Meadowcap](https://willowprotocol.org/specs/meadowcap/index.html): the newest timestamp wins, and the pages describe
  no revocation; set aside, since an author chooses its dates.
- [Autobase 7.28.1](https://cdn.jsdelivr.net/npm/autobase@7.28.1/README.md): one linear order, replayed when it changes,
  made final by a quorum of indexers; set aside, a project has no quorum.
- The register is the multi-value register ([arXiv 1806.10254](https://arxiv.org/abs/1806.10254)): keep the writes that
  no other write has seen; « kept wins » is ours.

## What the next blocks rely on

- **FM1c-5**: `Heads` is the source for `trust.WithDecisions`. The list asks it before it locks itself; `Journal`
  queries the list under its own lock and never issues a member op. Call `Retry` after the list changes, `Tick` once
  per period, and ask again for what `ErrWaiting` answered. Persist what `Apply`, `Retry` and `Decide` return, before
  relaying it. `ErrMalformed` is a violation: the connection is closed (§ 6.1). Every other error is ignored without
  sanction and counted in the peer's rate, `ErrBadSignature`, `ErrUnknownAuthor`, `ErrBadLamport` and `ErrSpent`
  included, as § 4.11.5 says for a member op. Budgets per peer, and parallel verification at load, are there. A need,
  measured above: the walk of `BoundKeyAt` dominates a hostile load. Keep its answer per author and frontier, which
  never changes once the frontier is stored, or do not verify again what this device already verified.
- **FM1c-6a**: remove a file only on `Trashed`, from Go's own fold. A verdict can come back when a later cut had not
  received the decision: nothing may be destroyed on it. While `Missing` is not empty, do not put a file back on the
  disk because its ruling stopped being `Trashed`: the removal of its author may have come before a decision that it
  names. Wait at most two periods: a cut can name a decision that nobody has. An honest device names each node it can
  see in the folder.
- **FM1c-6b**: a file comes back when its ruling is no longer `Trashed`, whatever the reason; there is no event to miss.
- **FM1c-7**: `Budget` gives the facts, not the sentences. Another device of the same person is not « un autre
  administrateur »; a suspended person is not « une autre personne ».
- **FM1c-14**: `mode`, `main` and `purged` get kinds 4 and above, with PD-3's rule for a body out of form, and only
  after the decision `format`, since they change what this version answers. Compaction reconciles two sealed journals
  that hold different decisions; nothing is purged on the answer of a sealed journal before that.
