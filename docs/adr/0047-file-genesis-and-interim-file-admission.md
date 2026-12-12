---
status: accepted
date: 2026-12-03
decision-makers: [Mathieu]
---

# A text file's document has a self-certifying genesis, admitted through the index G before ADR 0034 step 8

## Context and problem

Block ED1 (`docs/plans/2026-12-03-ed1-edit-any-file.md`) gives every text file of a project its own Automerge document,
so that a person can edit a `.csv` or a `.md` with others. Until now only `main.typ` had one: lot G-0a, then G-0b, waiting
on ADR 0031's announcements and step 8 of ADR 0034. Step 8 is ordered after R1 (PT4, `PROGRESS.md`). Three problems
must be settled now, without step 8:
1. **Duplication.** A file already on the disk of two devices, seeded into a CRDT by each, gives two genesis
   changes: concurrent insertions of the same text, which duplicate it (the well-known Yjs pitfall). With one document
   per device, it gives homonyms instead.
2. **Identity.** A peer must be able to tell that the first change of a file document is the one the project means.
   A rival genesis under the same `documentId` (ADR 0031 G11) would otherwise mix two histories.
3. **Admission.** The admitted set of spec §4.10 needs announcements, which are step 8. In the meantime a file document
   must be admitted at a level no weaker than today's variants.

At PT4, ADR 0031's G12 makes every change carry a `ChangeSig` whose actor derives from its author's key. The only
exceptions are G exact and `past(L_d)` (ADR 0031 §2, « Signature d'auteur »). A file genesis built by any adopting
device has no single author, so G12 as written would refuse it.

## Decision drivers

- One source of truth: the text of every shared file is an Automerge document; Go carries opaque bytes (ADR 0011).
- Two devices adopting the same file converge on one document, without an authority (no server) and offline.
- Peers can check a document's identity, with no new attack class compared with `main.typ` and variants today
  (Byzantine writers, user's threat model).
- Forward compatibility: PT4 hardens the admission of every document without migrating file documents.

## Options considered

- **A. A random genesis per adopting device, admitted by ADR 0031 announcements.** This is ADR 0031 as written. It
  needs step 8 now, and two devices holding the same file still produce two documents.
- **B. One authority creates each file's document** (the admin, or the first to publish). There is no server, so
  devices that adopt offline still race, and an absent admin blocks everyone.
- **C. One fixed update shipped to every client** (the Yjs community's fix). It still needs someone to ship the
  update.
- **D. A deterministic, self-certifying genesis** that every device computes from the file itself, in the way ADR 0030
  §3 builds G.

## Decision

Option D. It is the only option that converges without an authority, and its identity is checkable by any peer.

### 1. The file genesis (ED-1)

- **One change:**
  - actor `aF = BLAKE3("inkwell/file-actor/v1" ‖ ProjectID)[:16]`;
  - `seq 1`, `startOp 1`, `time 0`, `deps []`;
  - ops: at the root, `text` (a text object holding the file's text as Go decodes it, UTF-8 with LF) and `origin`
    (the adoption path).
- **Ids:**
  - `documentId = BLAKE3("inkwell/file/v1" ‖ ProjectID ‖ changeHash)[:16]`, where `changeHash` is the hash of that
    change;
  - node id `BLAKE3("inkwell/file-node/v1" ‖ documentId)[:16]`;
  - a folder's node id `BLAKE3("inkwell/dir-node/v1" ‖ ProjectID ‖ dirPath)[:16]`.
- **Determinism.** Same project, path and text give the same bytes, document and node on every device. Two different
  paths with the same text give two documents.
- **Golden vectors** fix the bytes and the ids: `FILE-GENESIS` and `G-GENESIS` in `protocol/vectors`. An Automerge
  upgrade that changes the encoding breaks a test, not a project.
- **`aF` writes once.** No other change may use the actor `aF`. Later edits use the device's actor.

### 2. Anchor, from now on (ED-5)

A change of a file document with `deps []` is accepted only if it is that document's genesis: actor `aF`, seq 1,
startOp 1, time 0, and the derivation above gives the document's id. Any other change is refused (`#rival-genesis`).
This is G11's anchor for file documents, ahead of step 8.

One actor identity (third review, 2026-12-03): an actor Automerge derives from `aF` (a change written at older heads)
is `aF`. A change under it, other than the genesis, is refused too. The genesis is found by its change hash alone, and
the history credits only that change to whoever added the file. A document admitted as a file document stays one,
whatever node of G names it now (admission is sticky): the anchor applies to it from then on.

### 3. Interim admission (ED-4, ED-6, ED-13)

- **The admitted set:**

      admitted = root ∪ G ∪ variants(root) ∪ T ∪ variants(T)
      T        = { url of the first 256 text nodes of materialize(G), in node-id order }

  `variants(T)` (plan §9, K4): the variants each admitted file document lists in its `meta.variants`, read by the one
  reader of variants (`AdmittedSet.refreshVariants`, as for the root). Root and file variants share one budget of 255,
  first come and sticky; past it a variant is not admitted on that device (ED-13's bounded divergence class). One
  level: a variant lists no variants.

  G is the index of ADR 0030 §3, computed by each device and imported with `repo.import(bytes, {docId})`.
- **The node carries the authority, not the genesis.** The genesis carries none, like a blob in ADR 0023. A file
  document counts because a node of G names it, and a writer covered by T10 wrote that node.
- **One path authority, one value test** (third review, 2026-12-03). `materialize(G)` alone gives a node its path:
  - case-folded homonyms;
  - the hex suffix, then a counter;
  - Go's name and tree rules, from the same vectors.
  A path Go would refuse is never materialized nor sent, and a refusal Go reports anyway (per entry, with its reason)
  is a fact: that node is never sent there again (fourth review). A file document's value is `{text: string}`. Any other
  value, a missing `text` included, is refused (never projected, never read as an empty text).
- **Late admission is pulled.** When the set grows, the device `find`s the new documents and calls
  `repo.shareConfigChanged()` (automerge-repo 2.5.6: `find` returns a cached handle without starting a sync).

### 4. The G12 exception, applied by PT4

ADR 0031's G12 gains a third exception, besides G exact and `past(L_d)`: **the file genesis**. A change is exempt from
`ChangeSig` and from actor derivation if and only if it meets all of the following:
- it is in a file document;
- its actor is `aF`, with seq 1, startOp 1, time 0 and deps `[]`;
- its derivation gives the document's `documentId`.

The exception lifts no other rule:
- coverage (T10) still applies, through the heads a writer attests;
- every later change, including any later change by `aF`, falls under G12 as usual;
- a second change by `aF` is refused.

PT4 decides whether ADR 0031's `node` announcement replaces the interim node pointer; this exception holds either way.

### Consequences

- **Good:**
  - Concurrent adoption of the same file converges without an authority.
  - A rival genesis is refused from ED1 on.
  - File documents need no migration at PT4.
  - Go stays free of Automerge.
  - The admitted set is identical on every device.
- **Bad:**
  - The genesis encoding is tied to the pinned Automerge version. Two app versions that encode differently produce
    homonyms, though no bytes are lost.
  - Until the structural guard (ADR 0030 §4, PT4), a writer can delete G nodes, the same class as deleting `main.typ`'s
    text. History recovers it.
  - At most 256 text nodes until G-0c.
- **Neutral:**
  - The genesis time is 0, so history shows « ajouté par » with the claim of the actor that created the node in G:
    the actor comes from the node map's object id (« counter@actor », through `authorActor` for a change made at
    older heads), and the claim is in the message of the change that writes the node, as every history claim (X-20).
    A text node carries no `by` (ADR 0023's field): a writer could name anyone in it.

### Confirmation

- Vectors `FILE-GENESIS` and `G-GENESIS`.
- Vitest ED1-V1, ED1-T1 (the actor after the genesis), ED1-T5 (rival genesis), ED1-T6 (late admission) and ED1-T12
  (bounds).
- TLA+ `FileDocs`: the mutants `NoAnchor`, `RandomGenesisActor`, `GenesisActorReused` and `NoPull`.
- Alloy `Tree.als`: `OneNodePerFile`.
- The gate `gates/ED1.toml`, whose spec criterion requires this ADR.

## More information

- Amended by ADR 0050 (2026-12-12): files found in the folder are published at discovery, not only on a first edit;
  its Consequences and spec §4.10.1's privacy statement change accordingly.
- Amends ADR 0031 §2 (G12 exceptions; applied at PT4).
- Brings forward ADR 0030 §3 (G built now).
- Amends ADR 0023 (homonym suffix with the id's hex; accepted for text nodes).
- Spec `docs/protocol/spec.md` §4.10 and §9.4.
- Sources:
  - automerge-repo 2.5.6: `Repo.d.ts` (`import`: two documents with the same id must share their history);
    `dist/Repo.js:398` and `:749-750`;
  - Yjs, duplicated initial content: https://discuss.yjs.dev/t/initial-offline-value-of-a-shared-document/465 and
    https://morizbuesing.com/blog/initializing-a-yjs-document-with-a-common-value;
  - Ink & Switch pushwork, one document per file: https://github.com/inkandswitch/pushwork;
  - Keyhive's `idFactory(heads)`, already cited by ADR 0030.
- Re-examine if Automerge offers a stable, versioned change encoding, or if PT4's announcements make the pointer
  admission redundant.
