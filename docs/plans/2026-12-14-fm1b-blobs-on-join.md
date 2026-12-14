# FM1b — a joiner receives the project's binary files (2026-12-14)

Block FM1b of `PROGRESS.md` (« binaires BLAKE3 à l'arrivée », N5, ADR 0023, a criterion of R1). Rigour: **complete**
for FM1b-0 to FM1b-2 (an automatic write by the application on several devices, `docs/engineering-principles.md`
§ 0), standard for FM1b-3 and FM1b-4.

## 1. State (surveyed 2026-12-14, code read, not docs)

Go already has the whole byte path, unused:

- `internal/blob/store.go`: `Put` hashes through Bao (16 KiB groups) and keeps the outboard tree; limits 100 MB per
  file, 2 GB per project.
- `internal/blob/service.go`: `Fetch` asks connected peers one after another and checks every slice
  (`bao.DecodeSlice`). A peer with 3 bad slices is skipped for 10 min, and only referenced blobs are served.
- `internal/app/files.go`: `SetTree` derives the wanted list, `pump` fetches smallest first, and `materialize` writes
  the visible copy only from verified bytes, never over a file edited outside Inkwell.
- The wire, `/inkwell/bulk/2.0.0`, is specified in spec §8.1 with vectors and fuzzers.

What is missing is all in the webview and in the project graph G:

- a G node has no hash or size (`frontend/src/store/genesis.ts`);
- `#tree()` sends text entries only;
- nothing calls `PutBlob` or sends `Referenced`;
- discovery marks every blob-type file « not shared, reason blob » (`frontend/src/workspace/discover.ts`).

So a joiner receives the texts and no png, pdf or csv bytes. Spec §4 defers the G blob node to this block. No TLA+ or
Alloy model mentions blobs.

## 2. Decisions (research: iroh-blobs DESIGN.md, bao-tree, the Bao spec, p2panda-blobs; sources in §6)

1. **Keep `bulk/2.0.0`.** Its 16 KiB-group Bao is the scheme iroh-blobs uses. Bitswap names DAG blocks, not a file's
   BLAKE3 hash. Following iroh, verified chunks only go from absent to present, so later multi-holder downloads
   commute.
2. **One scalar for the content.** A blob node carries `content: "blake3:<hex>:<size>"`, written in one change with
   the file's type. Automerge resolves concurrent writes key by key (last writer wins). Separate hash and size keys
   could pair A's hash with B's size: a permanent, false size fault. Two concurrent replacements of one file go
   through the existing « set aside » rule (ED-14).
3. **Finding holders.** Ask the node's author first, then probe the other connected peers (at most 64). HAVE
   announcements are not needed now.
4. **Type authority.** The node's type in G is authoritative. The local extension registry decides only at
   publication, which closes FM1a's « extensions differ per device » risk for bytes.
5. **BLAKE3 library.** Keep lukechampine: it is the only Go library with Bao, with arm64 NEON since 1.5. The Go
   audit's « zeebo vs lukechampine on `BenchmarkPut` » is moot as stated, because `Put` hashes through Bao. FM1b-4
   measures only the plain `Sum256` paths.
6. **Synchronised indicator.** « Synchronisé » keeps its meaning for texts. Blobs report through the existing
   `BlobStatus`, which FM1c's progress display reuses.

## 3. Sub-blocks, in order

| Block | Rigour | What | Exit criterion (machine-checked) |
|---|---|---|---|
| FM1b-0 | complete | Spec §4: the G blob node (fields, who may write it, malformed cases), the holder search, and the arrival state machine (node seen → fetch → verify → visible copy, with an outside edit and holders coming and going). G vectors. `BlobArrival.tla` with mutants. | `mise run formal` green, every mutant caught; the draft vectors (`docs/plans/drafts/fm1b/blobnode.json`) well formed, each case citing its BN rule; they cannot run yet, since no decoder exists (running them in Go and TS moves to FM1b-1). Properties: a visible copy is written only from verified bytes, once per path, never over an outside edit, and no byte of the person is ever lost; a forged size is a fault of the node. |
| FM1b-1 | complete | Publication: discovery of a blob-type file calls `PutBlob` and writes the node; `#tree()` sends blob entries; `Referenced` is derived from G. Code gap G1 below. | The draft vectors moved to `protocol/vectors/blobnode.json`, unchanged, and passing in Go and TS (decoders `blob_content`, `blob_node_id`); a Go test that `referenced(h)` holds after discovery; mutants of each step caught. |
| FM1b-2 | complete | Arrival end to end, two instances: png, pdf, csv. The projection write of spec §14 point 8 (recheck, then an exchange that keeps the replaced file), **one primitive for text and blobs**: the text writes (`Project.WriteProjectionAt`, `Project.WriteBack`, ED-7) and `Project.WriteBlob` (BN-10) all move to it. Code gaps G2 to G6 below. | The joiner's bytes equal the source's (BLAKE3 and SHA-256); the `e2e:netsim:impaired` scenario passes (PC1b); a forged slice is refused. |
| FM1b-3 | standard | [FM1b] Text residuals of FM1a2 §4: OP1-E3 with the document held unpublished (test hook); a failing `flush` brings the view back from the « claim » stage (`#publish` has no `finally`). | Two named tests, each with a mutant that removes its fix. |
| FM1b-4 | standard | Measures: lukechampine vs zeebo on `Sum256` paths (benchstat, paired); FM1a SIMPLIFY items (discovery cost in a big folder with FM1a-B1, refusal format, FD-4). | benchstat result written down, gain or « kept »; each item closed or filed. |

### 3.1 Code gaps (found by the model and review round 1; the spec keeps only the rule)

| Id | Rule | Today (function) | Block |
|---|---|---|---|
| G1 | BN-3, FD-4 | `Files.PutBlob` calls `Project.Claim`, which checks the bytes only, not the free claim (owned, opted-out, removed path; pending until the node is written; resumed by node id) | FM1b-1 |
| G2 | BN-7 | `Service.pick` orders holders by faults, unanswered requests and PeerID; it does not know the writer of the `content` | FM1b-2 |
| G3 | BN-9 | `Service.Fetch` returns as soon as `Has` holds, without comparing the stored length to the node's size (model: mutant `StoredSizeUnchecked`) | FM1b-2 |
| G4 | §14 point 8, BN-10 | `Project.WriteBlob` hashes the disk before copying, then `WriteAtomicFrom` renames over the path (`store` publish): no recheck, the replaced file is lost (mutants `NoRecheck`, `PlainRename`); `Project.WriteProjectionAt` and `Project.WriteBack` have the same window over `store.WriteAtomic` | FM1b-2 |
| G5 | BN-8 | `Files.materialize` returns nil on `ErrExternalEdit`, so `Files.fetch` marks the hash done, and only a change of paths in `Files.SetTree` clears it: after « Prendre la leur » the copy is never written (mutant `HeldLatches`) | FM1b-2 |
| G6 | BN-5, ED-14 | `Project.SetAside` refuses a path Go owns and decodes the file as text: it needs the claimed-blob case (check by the recorded hash, no decoding; the path passes to the node) | FM1b-2 |

### 3.2 Found on main while drafting FM1b-1's gate (2026-12-14)

- **Stale mutant anchors → FM1b-4.** On main 8ec23e0, `frontend/src/workspace/ed1.mutants.toml` M4 matches 0 times,
  and `internal/project/ed1.mutants.toml` G1 matches 2 times and G4 0 times. These mutants no longer mutate what they
  claim to. `lint:mutants` checks only `scripts/netsim/mutants.toml`. The root fix is one check that every catalogue's
  anchors match exactly once; the three anchors are then re-pointed.

## 4. Inputs settled here

- **« Published, then deleted from the folder by another program »** (FM1a4 §3): its own plan sends it to the
  replicated deletion of U13, so it moves to **FM1c**; PROGRESS said FM1b. Decision in `docs/autonomous-decisions.md`.
- **A↔B name swap** (ED1): already FM1c.
- **Unicode version check at start-up** (ED1): dropped by ED1 on purpose (its plan: no engine API exposes the
  version, and Go's refusal makes a mismatch harmless). Closed with that reason. [done]
- **File shared only at first edit** (ED1 UX-1-1, UX-4-1): fixed for text by FM1a; FM1b-1 does it for blobs.

## 5. Risks

- **Size of a project's binaries:** a joiner's first arrival may carry up to 2 GB. Smallest-first ordering and the
  existing confirmation above 2 GB bound it. Progress display → FM1c.
- **A holder leaves mid-transfer:** the partial download resumes from another holder (`partial.go`); FM1b-0 models
  this.
- **Time for people (W111):** a text is usable at once, and a binary shows its arrival state instead of blocking the
  editor.

## 6. Sources

- iroh-blobs design: https://docs.rs/crate/iroh-blobs/0.99.0/source/DESIGN.md
- bao-tree: https://docs.rs/crate/bao-tree/latest
- Blob store design challenges: https://iroh.computer/blog/blob-store-design-challenges
- BLAKE3 hazmat API: https://iroh.computer/blog/blake3-hazmat-api
- p2panda-blobs: https://lib.rs/crates/p2panda-blobs
- Bao spec: https://github.com/oconnor663/bao/blob/master/docs/spec.md
- zeebo/blake3: https://github.com/zeebo/blake3; lukechampine/blake3: https://github.com/lukechampine/blake3

## 7. FM1b-1 — publication of a binary file (design, 2026-12-14, review round 1 applied)

Gate: `gates/FM1b-1.toml` (draft, before code). Rules BN-1 to BN-4, BN-6, FD-1 condition 9, FD-3, FD-4; code gap G1.

**Where the code goes.**
- `protocol/blob/content.go` (module `protocol`, beside `hash.go`): `Content{Hash, Size}`, `ParseContent` (the BN-1
  grammar in one hand-written pass, no regular expression; each error carries its vector reason), `Content.String`,
  `Content.SizeFault` (BN-9's offline rule), `NodeID(project, content, path)` (BN-2); decoders `blob_content` and
  `blob_node_id` in `protocol/conformance`; `FuzzParseContent` (accepted implies `String()` gives the input back).
- `frontend/packages/protocol/src/blobnode.ts`, next to `fileids.ts`, whose ids `genesis.ts` imports: the same grammar
  and id (the package has no Automerge). `frontend/src/store/fileIndex.ts`: `blobContentOf(node)` accepts only an
  `A.ImmutableString` (in Automerge 3 a plain JS string is collaborative text, which BN-4 refuses), so `nodesOf` drops a
  malformed blob node with one log line; `materialize` places blob nodes in the text nodes' namespace (one homonym
  rule), keyed `blob:<node id>`, never an `automerge:` URL: `admittedUrls`, `documentIdsOf`, `derivedFileIds`, find
  and bind skip them, and ED-13 counts text nodes only; `writeNodes` creates a node's four keys in one change, at most
  1024 blob nodes per change, a pass's text nodes in the first; `referencedOf(G)`. `workspace/urlHistory.ts` also
  records each blob node made in G, by node id, with its actor: FD-1 condition 9 and FD-4's removal test read it.
- `workspace/discover.ts`: a blob-type file is discoverable (FD-1 conditions 1 to 5 and 9); reason `blob` goes,
  `quota` comes. `workspace/files.svelte.ts`: `PubItem` becomes a text-or-blob union, so `#publishFile` stays the
  one FD-4 sequence; `#tree()` adds the placed blob nodes (not a size-fault one); `#reconcile` sends `Referenced`
  whenever its set changes, the first reconciliation after a start included; `#resume` takes blob identities.
  `store/GoStorageAdapter.ts`: `putBlob`, `setReferenced`, refusal `quota`.
- Go. `internal/project`: `ClaimBlob(rel, sum, identity)` replaces `Claim`, whose only caller is `PutBlob`. Under
  `p.mu`, in this order: opted out → refused; a pending claim of rel with this identity → the owned check is skipped (the
  resume), with another → `ErrClaimInFlight`; else owned → `ErrOwned` (today `claimLocked` tests owned first, so a resume would
  be refused); absent → `fs.ErrNotExist`; bytes not `sum` → `ErrExternalEdit`; retired with unchanged bytes →
  `ErrRetired`. Accepted: the file marked hers (`claimed`: a peer's version never replaces it, BN-5) and the claim
  pending. `owned.go`: a `claimedDoc` holding `|` must be `<32 hex>|<content ParseContent accepts>`.
  `internal/app`: `FilesOptions.Project` (the list's ProjectID, given in `node.go`); `Files.PutBlob`: a pre-check
  under the same lock (an opted-out file is never hashed), then hash and store, then `ClaimBlob` with the identity
  `NodeID(project, content, rel)|content`, then servable (`recent`, 1 h); `Files.SettleClaim` drops `recent` for a
  blob claim settled with no node. `internal/bridge`: `ErrProjectQuota` → `RefusedQuota` (byte 7); the wire vectors
  `storestream_fm1a.json` gain it and a blob identity in `MarkNodeWritten`, `SettleClaim` and `PendingClaims`.

**Claim identity.** `claimedDoc = "<node id>|blake3:<hex>:<size>"`, at most 121 bytes (`MaxClaimedDoc` 128). The node
id is the identity: a replacement keeps it and changes `content`, a move changes the path, so neither can be derived
again. `content` only checks the bytes. Go computes the identity; the webview computes the same from `PutBlob`'s
answer and uses it for `MarkNodeWritten` and `SettleClaim`, so a difference fails closed (`RefusedNoClaim`).

**Order at publication** (one pass, FD-3; FD-4 steps 1 to 3 with BN-3): (1) `PutBlob(path)`, a refusal publishes
nothing; (2) the webview builds `content` and the identity; (3) `MarkNodeWritten`; (4) a node id G's history shows
removed, before or during the pass, is never written: settle `retired`; (5) the change(s) of G; (6)
`SetReferenced(referencedOf(G))`; (7) the tree with its blob entries; (8) `SettleClaim(attested)`, after (6). Go
serves the blob from (1), as BN-3 says; peers learn its hash only at (5).

**Crash and restart.** The next pass's `#resume` reads `PendingClaims` and, for a blob identity, looks the node id up
in G, never the path, without G's history. Node in G → settle `attested`, whatever its `content` and path now: a
peer that replaced or moved it published it (BN-3); her file keeps her bytes, claimed, and arrival holds it under
ED-14's banner (BN-5, BN-8, FM1b-2). Absent, not marked → `PutBlob` again: same bytes → Go accepts the same identity,
steps 3 to 8; other bytes → `ErrClaimInFlight`, no file → `fs.ErrNotExist`, which the bridge answers `NotFound` and
`putBlob` returns as `absent`: the claim settles `retired`, nothing is deleted (FM1b1-T4, mutant `absentfile`), other
bytes are a new file for the next pass. Absent, marked → never written again: `released` if this device's actor made
that node and G no longer holds it, else `retired`. `recent` does not survive a restart: `Referenced`, re-derived from G
at the first reconciliation, takes over; Go's GC removes only blobs unreferenced for 30 days.

**Spec changes (before the freeze, required by the gate's `spec` criterion).** BN-3: the identity sentence above and
« a node with that id in G settles the claim, whatever its `content` » replace « reprise par l'identifiant de son nœud
(BN-2), là où FD-4 reprend un texte par `claimedDoc` »; FD-3: « tous ses nœuds s'écrivent dans **une** modification de
G » becomes text nodes in one change, blob nodes in changes of at most 1024 (BN-6), the first carrying the text nodes;
« Preuves »: the vectors in `protocol/vectors/`; CHANGES entry « Bloc FM1b-1 ».

**Risks.** (a) Arrival runs through today's `SetTree` path with G2 to G6 open: hence FM1b-1 merges with FM1b-2
(`docs/autonomous-decisions.md`, 2026-12-14, choice 2). (b) `blob:` keys reach code that parses URLs: FM1b1-T10 and
mutant `urlkey`. (c) Resume re-hashes a file (at most 100 MiB) per pending claim: crash only. (d) A claim refused after
hashing (an opt-out set meanwhile) leaves an unreferenced, never served blob until the GC. (e) The first
`SetReferenced` ever sent enables the GC (`known`): only blobs unreferenced for 30 days go. (f) `FilesOptions.Project`
must be the open project's id: `TestPutBlobIdentity` checks the identity against `NodeID`. (g) FD-1 condition 9 by
node id misses a removed node that was moved first (its id was made at the old path): FM1c, with the replicated removal.

Sources: Automerge 3 strings and `ImmutableString`
(https://automerge.org/docs/guides/migrating-from-automerge-2-to-automerge-3/,
https://automerge.org/docs/reference/documents/; checked on the pinned 3.5.0: a scalar reads back as
`ImmutableString`, text as a JS string); check-then-act under one lock (CWE-367,
https://cwe.mitre.org/data/definitions/367.html); Go native fuzzing (https://go.dev/doc/security/fuzz/); hash and
size as a blob's identity (iroh-blobs DESIGN.md, §6).
