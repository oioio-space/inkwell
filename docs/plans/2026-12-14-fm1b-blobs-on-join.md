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
| FM1b-2a | complete | The projection write of spec §14 point 8 (recheck, then an exchange that keeps the replaced file), **one primitive for text and blobs**: `Project.WriteProjectionAt`, `Project.WriteBack` (ED-7) and `Project.WriteBlob` (BN-10) all move to it. Code gap G4. Design §8.2. | `gates/FM1b-2a.toml`: each of the three writers refuses an edit made while it streams (recheck) and keeps an edit made after the recheck under a suffixed, opted-out name, reported to the webview (« moved » banner); a crash at any step is settled at the next open from a write-ahead mark (model `ProjectionWrite`, kill tests); the native exchange is used on Linux, the fallback (rename into `.inkwell/swap/`, then publish without replacing) never loses a byte and never checks-then-renames; the Windows recovery table and executor and the error classification are tested on Linux; Windows and macOS compile. |
| FM1b-2b | complete | Arrival: holders asked writer first (G2), the stored length checked against the node's size and a size fault never asked again (G3), a held path is not a written one (G5), `SetAside` for a blob (G6), the ED-14 banner for one blob node (« Garder le mien », « Prendre la leur »). Design §8.3. | `gates/FM1b-2b.toml`: named Go and TS tests per rule, one code mutant per model mutant (`AnyFirst`, `StoredSizeUnchecked`, `HeldLatches`, `ReplaceHers`, `OverwriteOutside`); a forged slice from the writer is refused and the file arrives from another holder, byte-identical. |
| FM1b-2c | complete | End to end: two instances with png, pdf and csv; a replacement; « Prendre la leur » through the app; the impaired netsim scenario (PC1b); the candidate GitHub run (SB2a1). Design §8.4. | `gates/FM1b-2c.toml`: the joiner's bytes equal the source's (BLAKE3 and SHA-256) on Chromium locally and on WebKit in the candidate run; scenario 8 variant `blobs` passes strict on two seeds; the candidate run is green with the native-exchange tests passed on its file system. |
| FM1b-3 | standard | [FM1b] Text residuals of FM1a2 §4: OP1-E3 with the document held unpublished (test hook); a failing `flush` brings the view back from the « claim » stage (`#publish` has no `finally`). | Two named tests, each with a mutant that removes its fix. |
| FM1b-4 | standard | Measures: lukechampine vs zeebo on `Sum256` paths (benchstat, paired); FM1a SIMPLIFY items (discovery cost in a big folder with FM1a-B1, refusal format, FD-4). | benchstat result written down, gain or « kept »; each item closed or filed. |

### 3.1 Code gaps (found by the model and review round 1; the spec keeps only the rule)

| Id | Rule | Today (function) | Block |
|---|---|---|---|
| G1 | BN-3, FD-4 | `Files.PutBlob` calls `Project.Claim`, which checks the bytes only, not the free claim (owned, opted-out, removed path; pending until the node is written; resumed by node id) | FM1b-1 |
| G2 | BN-7 | `Service.pick` orders holders by faults, unanswered requests and PeerID; it does not know the writer of the `content` | FM1b-2b |
| G3 | BN-9 | `Service.Fetch` returns as soon as `Has` holds, without comparing the stored length to the node's size (model: mutant `StoredSizeUnchecked`) | FM1b-2b |
| G4 | §14 point 8, BN-10 | `Project.WriteBlob` hashes the disk before copying, then `WriteAtomicFrom` renames over the path (`store` publish): no recheck, the replaced file is lost (mutants `NoRecheck`, `PlainRename`); `Project.WriteProjectionAt` and `Project.WriteBack` have the same window over `store.WriteAtomic` | FM1b-2a |
| G5 | BN-8 | `Files.materialize` returns nil on `ErrExternalEdit`, so `Files.fetch` marks the hash done, and only a change of paths in `Files.SetTree` clears it: after « Prendre la leur » the copy is never written (mutant `HeldLatches`) | FM1b-2b |
| G6 | BN-5, ED-14 | `Project.SetAside` refuses a path Go owns and decodes the file as text: it needs the claimed-blob case (check by the recorded hash, no decoding; the path passes to the node) | FM1b-2b |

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
(`docs/autonomous-decisions.md`, 2026-12-14, choice 2), that is after FM1b-2c. (b) `blob:` keys reach code that parses URLs: FM1b1-T10 and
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

## 8. FM1b-2 — arrival of binary files, and one projection write (design, 2026-12-14; FM1b-2a review round 1 answered)

Rules BN-5, BN-7 to BN-10, §14 point 8, ED-7, ED-14; code gaps G2 to G6 (§3.1). All three sub-blocks are on branch FM1b,
each committed before the next starts (method v2, rule 1); FM1b-1 and FM1b-2 merge to main together, after FM1b-2c's
gate and a green candidate run (CLAUDE.md pitfall SB2a1: the block depends on the file system).

### 8.1 Split, and why

One gate for all of FM1b-2 would hold two complete-tier halves (Go and TS tests, mutants, the suite) plus the e2e and
netsim: with the caps measured on this tree (each gate's header) it sums to about 100 minutes, past the 45 of method v2.
The block splits along its seams, each with its own gate under 45 minutes:

- **FM1b-2a**, the primitive (G4). It changes how every projection reaches the disk, text included, so it is proven
  alone, before arrival relies on it;
- **FM1b-2b**, arrival (G2, G3, G5, G6) and the ED-14 banner for one blob node;
- **FM1b-2c**, the end-to-end proof: two instances, netsim, the candidate run.

### 8.2 FM1b-2a — one projection write (spec §14 point 8)

**Research** (sources in §8.7). `renameat2(RENAME_EXCHANGE)` swaps two existing names atomically, also across two
folders of one mount; both must exist (`ENOENT` otherwise), a file system that lacks the flag answers `EINVAL`
(`ENOSYS` before Linux 3.15), and two mounts answer `EXDEV`. It exists on ext4 (3.15), btrfs and tmpfs (3.17), xfs
(4.0), f2fs, ubifs, overlayfs, vfat (6.0); not on NFS, exFAT, CIFS, nor on a FUSE server without `rename2`. macOS's
`renameatx_np(RENAME_SWAP)` is the same swap; `ENOTSUP` where the volume lacks `VOL_CAP_INT_RENAME_SWAP` (APFS and
HFS+ have it; exFAT, MS-DOS and SMB volumes do not). Windows has no atomic exchange. `ReplaceFileW`'s documentation
says, word for word:
- 1175, `ERROR_UNABLE_TO_REMOVE_REPLACED`: « The replaced file could not be deleted. The replaced and replacement files
  retain their original file names. »
- 1176, `ERROR_UNABLE_TO_MOVE_REPLACEMENT`: « The replacement file could not be renamed. If *lpBackupFileName* was
  specified, the replaced and replacement files retain their original file names. Otherwise, the replaced file no
  longer exists and the replacement file exists under its original name. »
- 1177, `ERROR_UNABLE_TO_MOVE_REPLACEMENT_2`: « The replacement file could not be moved. The replacement file still
  exists under its original name; however, it has inherited the file streams and attributes from the file it is
  replacing. The file to be replaced still exists with a different name. If *lpBackupFileName* is specified, it will
  be the name of the replaced file. »
- any other code: « If any other error is returned, such as ERROR_INVALID_PARAMETER, the replaced and replacement
  files will retain their original file names. In this scenario, a backup file does not exist »;
- and « The backup file, replaced file, and replacement file must all reside on the same volume. » The replaced file
  is opened with `FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE`, so an editor holding it open without
  `FILE_SHARE_DELETE` makes the call fail with 32 (`ERROR_SHARING_VIOLATION`), nothing moved.

Codes 2 (`ERROR_FILE_NOT_FOUND`) and 3 (`ERROR_PATH_NOT_FOUND`) are not listed, so they fall under « any other »
(nothing moved); when the path is absent, they are BN-10's « deleted since the recheck »: published without
replacement. In Go, `golang.org/x/sys/unix` has `Renameat2`, `RenameatxNp`, `RENAME_EXCHANGE` and `RENAME_SWAP`;
`golang.org/x/sys/windows` has no `ReplaceFileW`, so it is bound through `windows.NewLazySystemDLL("kernel32.dll")`.
Prior art swaps directories or configuration files (cilium, snapd, DataDog's installer, msgvault, which pins the
directory descriptor and compares the displaced file before it retires it); `google/renameio` only replaces, and
exports nothing on Windows (« not possible to reliably write files atomically »). None keeps a file a third party wrote
in the last window, and none survives a crash between the swap and the cleanup: msgvault leaves its backup, renameio
its temporary. Write-ahead marks are the classic answer (the owned record's `nodeWritten` mark already is one, FD-4):
the mark names what is in flight, so a restart settles it from the record alone, without a walk of the folder.

**Where the code goes.**
- `internal/store/atomic.go`: `Write` splits into `Prepare(r, tmp, src, o) error` (create `tmp` with `O_EXCL`, stream,
  `o.Check`, `fsync`, close; `tmp` removed on error) and the existing publication; `Write` becomes `Prepare` then
  publish, unchanged for its other callers. One temporary-file writer.
- **The project lease** (`.inkwell/lease`). Inkwell's per-project state (the owned records and their marks, the swap
  folder, the store) assumes one writer process per project folder, and nothing enforced it (ADR 0037 residual F16:
  another profile with the same Docs folder, → OI3). The swap design depends on it, so FM1b-2a takes the lease:
  `project.Open` and `project.Create` open `.inkwell/lease` (`O_RDWR | O_CREATE`, `0600`: an exclusive `flock`
  emulated over NFS needs a file open for writing; close-on-exec as every Go descriptor) and take an exclusive, non-blocking kernel lock on it before reading any record or settling anything: `flock(LOCK_EX
  | LOCK_NB)` on Linux and macOS, `LockFileEx(LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY)` on Windows. Once
  locked, the opener checks that the locked file is still the one at the path (`os.SameFile` of the descriptor's
  `Stat` and the path's `Lstat`: device and inode, or volume serial and file index on Windows); if not, the file was
  replaced between the open and the lock, and the opener closes it and answers `ErrProjectBusy` (the classic check of a
  lock file that can be unlinked; never a retry loop). `Create` takes the lease before it writes anything, and `Open`
  before the records load. The lock is held by the `Project` until `Project.Close` (the file kept in the value, never
  closed earlier nor left to a finalizer), and a crash releases it. Held elsewhere (`ErrHeld`): `ErrProjectBusy`,
  nothing read or written; `cmd/inkwell`'s start-up logs it and exits with its own code, never retrying (OI3 gives it
  the person's message, « ce dossier est déjà ouvert »). A file system that refuses locks (`ENOLCK`, `EOPNOTSUPP`; on
  Windows `ERROR_NOT_SUPPORTED` and `ERROR_INVALID_FUNCTION`, which a share without byte-range locks answers, as WSL's
  9P share does [Realm Core RCORE-977]; rustc's Windows flock treats it the same): the open is refused with
  `filelock.ErrNoLock`, as R18 refuses an unlockable profile (fail closed; the other choice, opening without
  projection writes, would still leave the store and records with two writers); the start-up logs it on its own line
  with its own exit code. **A replaced lease file.** POSIX lets another program rename a fresh file over
  `.inkwell/lease` while it is held; a later opener then locks the fresh file, and no check on the opener's side can
  see the holder (SQLite documents the same hazard for a database renamed while open, and its Unix VFS refuses writes
  once the file has moved, `SQLITE_READONLY_DBMOVED`). So the holder checks too: before each mark, and before each
  settlement, under `p.mu`, `os.SameFile` of the held file and the path's `Lstat`; on a difference it answers
  `ErrLeaseLost`, writes nothing more, and the bridge answers it as `StatusError` (OI3 gives it its message). A window
  remains between that check and the exchange; it needs a program replacing a file inside `.inkwell/`, which is the
  person's or the system's own act (trust boundary of 2026-11-14), and is risk (k) of §8.7. On Windows, Go opens files
  without `FILE_SHARE_DELETE`, so the rename over a held lease file is refused. The two lock calls
  exist today, unexported, in `internal/instance` (ADR 0037); they move to a new package `internal/filelock`
  (`TryLock(f) error`, `ErrHeld`, `ErrNoLock`), which `internal/instance` and `internal/project` both use.
- `.inkwell/swap/` (new folder, `0700`, created at open, after the lease): every temporary and every displaced file of
  a projection write, named by 26 random base32 characters (`rand.Text()`). Never in her folders, so nothing is ever
  listed, watched, claimed or shown there, and a name's length never depends on hers. The exchange and the renames go
  between this folder and the path's folder, each through `openDir` (one descriptor per folder, inside `p.root`;
  `renameat2`, `renameatx_np` and `ReplaceFileW` take two folders of one volume).
- The owned record (`owned.go`) gains the **swap mark** `swap: {temp, aside, next, point}`: the two swap names, the
  SHA-256 of the new bytes, the new sync point. `decodeOwnedRec` refuses a name that is not 26 base32 characters, two
  equal names, a bad hash; vectors in `testdata/owned.json`.
- `internal/project/projection.go` (new): `writeProjectionLocked(rel string, src io.Reader, want expect, check
  func(int64) error, point []byte) error`, the caller holding `p.mu`; `settleSwapLocked(rel string)`;
  `judgeLocked(name, want) (inkwells bool)`; `keepLocked(name, rel) (kept string)`. `expect` says what the file at `rel` must be for Inkwell
  to replace it: absent, or bytes whose SHA-256 is `sum`.
- `exchange_linux.go` (`unix.Renameat2(..., unix.RENAME_EXCHANGE)`), `exchange_darwin.go` (`unix.RenameatxNp(...,
  unix.RENAME_SWAP)`), `exchange_windows.go` (`ReplaceFileW` with the `aside` name as backup, flags
  `REPLACEFILE_IGNORE_MERGE_ERRORS | REPLACEFILE_IGNORE_ACL_ERRORS`), `exchange_other.go` (`errNoNative`).
  `exchange_unix.go` (`linux || darwin`): `exchangeErr` maps `EINVAL`, `ENOSYS`, `ENOTSUP`/`EOPNOTSUPP` to
  `errNoNative`, `ENOENT` to `fs.ErrNotExist`, `EXDEV` to `ErrNoSafeReplace`, anything else returned.
- `replacefile.go` (no build tag): `replaceRecovery(code uint32) recovery`, the pure table of the Windows outcomes;
  `recoverReplace(r recovery, ops swapOps) error`, the executor over an interface (`renameNoReplace`, `remove`, `judge`,
  `keep`, `lstat`); and `replaceArgs(replaced, replacement, backup string) ([3][]uint16, error)`, which encodes the
  three names as UTF-16 (`unicode/utf16`) and refuses an empty backup: with a NULL backup, 1176 means « the replaced
  file no longer exists ». All three are tested on Linux, the executor with a fake that can fail any step;
  `exchange_windows.go` only builds the call from `replaceArgs`, calls the system and hands the code to them.
- `safe.go`: `renameNoReplace` becomes strict: the native no-replace rename, else a link then an unlink, else
  `ErrNoSafeReplace`; the last resort `Lstat` then `Rename` (today's lines 126-129) is removed for every caller (FD-7's
  set-aside, the claims' moves): it was a check-then-rename, the race the whole point exists to close.
- Reporting: `WatchOptions.OnDisplaced func(rel, kept string)`. The primitive and the settlement queue `(rel, kept)`
  under `p.mu`; the public writers and `WatchWith` deliver the queue after `p.mu` is released (the sink may call back
  into the project). `StoreServer.WatchOptions(log)` returns the options the watcher needs (`OnListed`,
  `OnDisplaced`), and `cmd/inkwell` passes them instead of building its own: one road for a kept name, text or blob.
  `StoreServer.NotifyDisplaced` pushes `StatusDisplaced` (payload `rel 0x00 kept`), kept pending like
  `NotifyExternal` and sent again to a new connection until `OpAckDisplaced(rel)`. `GoStorageAdapter.ts` decodes it,
  `files.svelte.ts` sets `#moved` (the existing « moved » banner: « her file is now at X »), and acknowledges when the
  banner ends, that is when the kept name leaves the listing (the rule the banner already follows, BN-2). No write
  answer changes.
- `projHooks` (test seam, nil in production, like `watchHooks`): `afterPrepare`, `afterMark`, `beforePublish`,
  `afterPublish`, `beforeKept`, `exchange`, `rename`, `link`, so a test acts as the editor in each window, forces any system answer, or kills the
  process.
- Callers: `WriteProjectionAt`, `WriteBack` and `WriteBlob` lose their own disk checks and `store.WriteAtomic*` calls;
  each builds its `expect` and calls the primitive, which also writes the final record.
- `internal/bridge`: `ErrNoSafeReplace` answers `StatusError` and a log line, never `StatusEditedOutside` (which
  would make the webview read, merge and write again, forever). Linux reaches it (a mount point inside the project
  gives `EXDEV`), so its own i18n code and the file's banner come with FM1b-2b (§8.3); FM1b-2a answers
  `CodeInternal`.

**Order of operations** (under `p.mu`):
0. a record of `rel` that carries a swap mark is settled first (below);
1. **check**: `p.regular(rel)` (a regular file with one link, or absent); the state must match `want`, else
   `ErrExternalEdit` (`fs.ErrNotExist` for WriteBack's « file gone » case, as today); `mkdir` the parent;
   `store.Prepare` into `swap/T`, hashing on the way (`next`; the blob's BLAKE3 checked as today); then, if `rel`
   exists, the **mark** `{T, A, next, point}` is saved in `rel`'s record (atomic, and its `fsync` returns
   before step 2: a mark that a power loss could lose would leave an unmarked displaced file, which the settlement
   removes; model mutant `ExchangeBeforeMarkDurable`);
2. **recheck**: the same predicate on `rel`, read again. A mismatch removes `swap/T`, clears the mark and returns
   `ErrExternalEdit`: the writer's rule applies (ED-7's merge for a text, a held path for a blob);
3. **publish**:
   - `rel` absent at the recheck: `renameNoReplace(swap/T, rel)`; `fs.ErrExist` (she created it meanwhile) removes
     `swap/T` and returns `ErrExternalEdit`;
   - `rel` present: exchange `swap/T` and `rel`; the displaced file is now `swap/T`. `fs.ErrNotExist` (deleted since
     the recheck) goes to the absent case. `errNoNative` goes to the **fallback**: `renameNoReplace(rel, swap/A)`, then
     `renameNoReplace(swap/T, rel)`. If the second fails, whatever the error (`ErrExist`, `EACCES`, `EIO`),
     `renameNoReplace(swap/A, rel)` puts the old file back; if the path was taken meanwhile (`ErrExist`), `swap/A` is
     judged (step 4) and `ErrExternalEdit` returned; if the put-back fails too, `swap/A` stays under the mark, never
     removed, the error names it, and the next write of `rel` or the next open settles it;
   - Windows: `ReplaceFileW(rel, swap/T, swap/A)`; `recoverReplace(replaceRecovery(code))`: success → judge `swap/A`;
     1175, 1176, 32, 5 and other codes → nothing moved, `swap/T` removed, the mark cleared, the error returned; 1177 →
     `renameNoReplace(swap/A, rel)` puts her file back, then as the fallback's put-back; 2 and 3 → `rel` absent:
     published without replacement, `rel` present: nothing moved; 1 (`ERROR_INVALID_FUNCTION`) and 50
     (`ERROR_NOT_SUPPORTED`) → the fallback;
   - no exchange, no native no-replace rename, no link: `ErrNoSafeReplace`, nothing moved, her file in place;
   - then `fsync` of `rel`'s folder and of the swap folder;
4. **judge the displaced file**, without following links: `Lstat`; a regular file with one link, opened `O_NOFOLLOW`
   and checked to be the same inode, whose SHA-256 equals `want`, is Inkwell's: removed. Anything else (other bytes, a
   symbolic link, a fifo, which is never opened, a file with two names, a folder) is hers, and goes to a visible name
   in `rel`'s folder, by `moveAsideLocked` (strict, under the FD-7 opt-out rule), trying in order:
   `SuffixedName(rel, keptTag, n)` for n = 1..99; `SuffixedName(rel, keptTag + " " + 8 random base32 characters, 1)`;
   then, when none fits or is free (`SuffixedName` gives "" when the extension leaves no room under `MaxNameLen` or
   the folder's path under `MaxPathLen`), the **fallback name** `inkwell-kept-<8 random base32><ext>`, the extension
   kept only if the name still fits, drawn again on a collision (decision of 2026-12-14, choice 18). The fallback is
   at most 21 bytes plus the extension; where it would pass `MaxPathLen` in `rel`'s folder, it is taken in the
   nearest folder above where it fits (the project folder always does: /simplify of FM1b-2a). Every candidate,
   the fallback included, goes through the same checks (`ValidatePath`, listed, not a name Go owns), so a kept name
   is always a valid listed path and its opt-out rule stays within `maxRuleLine`. `(rel, kept)` is queued for
   `OnDisplaced`.
   Her bytes never stay in the swap folder by design: only an I/O error on every attempt leaves them there, under the
   mark, and the error is returned; the next settlement tries again;
5. only once her file is at its visible name and that folder is synced, the record takes `next` and `point`, and the
   mark is cleared, in one atomic record write (model mutant `ClearMarkBeforeKept`).

**Settlement of a mark** (`settleSwapLocked`, at open for every marked record, and before any write of a marked path).
The lease makes the holder the only writer of the records and of the swap folder, so every mark it finds is its own
or a dead process's: the settlement needs no owner, and no record is ever rewritten by another process's memory.
Each of `rel`, `swap/T`, `swap/A` is classified, without following links: absent, `next` (Inkwell's new bytes), `old`
(the record's hash: Inkwell's previous bytes), or hers (anything else).
- `rel` holds `next`: the write is rolled forward: the record takes `next` and `point`. Only bytes equal to the mark's
  hash are ever recorded as Inkwell's; her edit after the exchange is `rel` holding hers, and stays hers (an outside
  edit, found as today).
- Each swap file: `next` → removed; `old` → put back at `rel` without replacement if `rel` is absent, else removed; hers
  → put back at `rel` if absent, else kept (step 4) and reported.
- The mark is cleared last, so a crash during the settlement settles again, to the same end.
- At open, a swap file no mark names can only be a temporary written before its mark (a displaced file exists only
  after the mark): Inkwell's bytes, removed.
- After the exchange, if she deletes `rel` and Inkwell then crashes, the settlement finds `rel` absent and the old
  file in the swap folder: it is put back. Her deletion is undone, no byte is lost; she deletes again if she meant it
  (kill subtest `after-exchange-then-deleted`).
- A crash after publishing to an absent `rel` (no mark: nothing was displaced) and before the record write leaves
  Inkwell's new bytes at `rel`, unrecorded. Nothing is lost; at reopen they are a file Inkwell does not own, so the
  next write of `rel` answers `ErrExternalEdit` and the writer's rule applies (ED-7's merge of a text that equals the
  document; BN-10's adoption of a file that already holds the node's bytes) (kill subtest `after-publish-absent`).

**Correctness.** Safety is `NeverOverOutsideEdit` and `OutsideEditNeverLost` of `BlobArrival` and of the new
`ProjectionWrite` model (and `NoClobber` of FileDocs for text): every byte sequence that was at `rel` at any instant of
the write is, at its end and after any crash and settlement, either at `rel`, or Inkwell's own (equal to the record or
the mark), or at a reported kept name. Step 2 catches what lands before the recheck; the exchange makes the displaced
inode an object step 4 can still read, where a rename would have unlinked it; the mark makes every displaced file
reachable after a crash from the records alone. What remains: an editor that writes through a descriptor after step 4
judged the inode writes into a removed file (same as any atomic save, and as today) [accepted ADR 0020].

**Model.** `docs/protocol/tla/ProjectionWrite.tla` (agent `formal-modeler`, step 1 of « fini », before the code). It
has one Inkwell process per project folder; the project lease enforces that assumption on local file systems and on
Windows (a second opener is refused before it reads anything, a holder whose lease file was replaced stops writing),
so the model need not have two writers; on network mounts it holds only as far as PL1 shows (« Platform proof »). One
path, the editor writing at any instant (bounded), the application crashing at any step and restarting with the
settlement (bounded), each rename able to fail (`ErrExist` when the path is taken, an I/O error), the exchange present
or not; configuration `ProjectionWriteWin` replaces the exchange by `ReplaceFileW`'s documented outcomes. Properties:
`OutsideEditNeverLost` (her latest bytes are always at `rel`, at a visible kept name, or in the swap folder under a
mark),
`RecordIsInkwells` (the record never holds her bytes), `SettledAfterOpen` (after an open, no mark and an empty swap
folder, unless a rename keeps failing). Mutants: `NoRecheck`, `PlainRename`, `RemoveUnjudged`, `ReplacingFallback`,
`JudgeOnExistOnly`, `NoMark`, `SettleRemovesHers`, `BlindRollForward`, `NoSettle`, `Win1177NothingMoved`,
`ClearMarkBeforeKept`, `ExchangeBeforeMarkDurable`; witnesses:
a crash after the exchange, a file kept by the judge, a file kept by the settlement, a put-back. The gate's `tla`
criterion lists the expected verdicts; the names are settled with the model.

**Tests.** The gate's `go-named` criterion lists the 32 new Go tests and what each asserts; the crash tests
re-execute the test binary and end it with `os.Exit` inside the hook (no cleanup of Go's `defer` runs, as in the store's
`TestKillDuringWrite`), then open the project again. Vitest `FM1b2a-T1` to `T3` cover the push, the banner and the
acknowledgement; two wire vectors (`storestream.json`) fix `StatusDisplaced` and `OpAckDisplaced`.

**Cost.** Per write of an existing path: one more small record write with `fsync` (the mark) and one more folder
`fsync`; a blob copy reads the file at `rel` three times (check, recheck, judge), SHA-256 at ~2 GB/s with SHA-NI: about
150 ms for 100 MiB, once per version written. A text is at most a few MiB. `internal/project` is not in HOT_PATHS;
FM1b-4 measures it with the other blob paths if ML1 shows it. A settlement at open costs nothing without a mark (the
records are loaded anyway), one listing of `.inkwell/swap/`, and one `TryLock` for the lease.

**Platform proof.** Linux: every test natively (ext4 on CI, btrfs or tmpfs locally), the native exchange and the crash
settlement included (`TestProjectionUsesNativeExchange`, `TestProjectionKilledMidWrite`; also checked on the
candidate run, gates/FM1b-2c.toml). macOS and Windows: the code compiles (`GOOS=darwin`, `GOOS=windows`: `go vet` and
`go test -c`); the call sites are checked on the code without comments (criterion `cross`); `exchangeErr`,
`replaceRecovery`, `recoverReplace` and `replaceArgs` are pure or run over a fake, and are tested on Linux, every
failure of a recovery rename included, and a call without a backup name refused; the fallback they reach is the one the Linux tests force through the hook. CI has no macOS
or Windows runner and R1 ships Linux only (`docs/autonomous-decisions.md`, 2026-11-21, WC1). Unproven until PL1's
native runs (→ PL1), each to become a native test there:
- that `ReplaceFileW` answers its documented codes, and 2, 3, 32 and 5 in the cases above, on NTFS and ReFS; that
  1177 leaves the replaced file at the backup name; and that the call `exchange_windows.go` builds always passes the
  non-empty backup name of `replaceArgs` (checked on Linux by `replaceArgs`'s test and `cross`, natively in PL1);
- the sharing violations of Windows editors that hold a file open, and Windows network shares;
- `RENAME_SWAP` and `RENAME_EXCL` on APFS, HFS+, exFAT, MS-DOS and SMB volumes; on a macOS volume with neither, nor
  links, a write fails with `ErrNoSafeReplace` (closed, nothing moved), shown by FM1b-2b's banner (Linux reaches the
  same error through a mount point inside the project, so the banner is proven there);
- the project lease: `LockFileEx` between two processes, and the rename over a held lease file refused; `flock` over
  NFS (Linux >= 2.6.12) and over SMB (Linux >= 5.5) is emulated with per-process `fcntl` byte-range locks on the whole
  file (flock(2), « NFS details », « CIFS details »), so two opens in one process do not conflict there and the
  in-process stand-in of the tests proves nothing: two real processes, and two machines, must be run; and mounts where
  locks are only local to one machine (CIFS with `nobrl`, some FUSE servers), where two machines would both get the
  lease. On those mounts the lease does not make the model's single-writer assumption true until PL1 shows it; it is
  a named PL1 residual (→ PL1), not a claim of this block;
- folder `fsync` on Windows (the store's `SyncDir` there) and `F_FULLFSYNC` on macOS.

**Review round 1** (2026-12-14, blind Opus and DeepSeek: REJECT). Answered above: the displaced file and the temporary
live in `.inkwell/swap/` under a write-ahead mark, settled at open and before the next write, with kill tests and the
mutants `NoSettle`, `NoMark`, `BlindRollForward`; the 99 names end in a random-labelled kept name, reported; the
fallback is strict (no check-then-rename anywhere: `cross` and P13); every failure after the fallback's first rename
puts the old file back or judges it (P15); the judge reads without following links (P16); a blob's kept name reaches
the webview by the same push as a text's (P19, R1, R2); the Windows table has 2 and 3, the documentation is quoted,
the executor's own failures are tested; vitest refuses any skip outside a three-title allowlist; the spec requires the
folder `fsync`; the earlier mutants on the rewritten files are replayed (`old-mutants`). Set aside, with its reason:
the reviewers' « return `ErrExternalEdit` when neither a native no-replace rename nor a link works »: the writers answer
`ErrExternalEdit` by reading, merging and writing again, which on such a file system would loop; the write fails with
`ErrNoSafeReplace` instead, her file in place.

**Review round 2** (2026-12-14, blind Opus and DeepSeek: REJECT; the last round, so its majors were settled as a
design decision, not patched). Her bytes never stay in the swap folder by design: a fallback name that always fits,
and the mark cleared only once her file is at a visible name (choice 18; `TestKeptNameFallbackWhenNoneFits`,
`before-kept-move`, mutants P28, P29 and the model's `ClearMarkBeforeKept`). A settlement that finds her file in the
swap folder with the path taken keeps it at a visible name (`TestSettleKeepsHersWhenPathTaken`, P27, mirroring
`SettleRemovesHers`). The mark's `fsync` returns before the exchange (`TestProjectionSyncsFileThenDirectory` sees it
before `beforePublish`; P26, `ExchangeBeforeMarkDurable`). Two instances on one folder: per-owner swap folders under a
kernel lock (choice 19, superseded in round 3 by the project lease, choice 20). `cross` bans
every replacing rename (`Rename(`, `Renameat(`, `Renameat2` with flags 0, `MOVEFILE_REPLACE_EXISTING`) in
`internal/project` and `internal/store`, outside the store's own `publish` and `quarantine`, and any store writer on
`p.root`. `ErrNoSafeReplace` gets its banner in FM1b-2b, not PL1 (choice 16). `ReplaceFileW` never runs without a
backup name (`replaceArgs`, P30; its native run → PL1). A deletion after the exchange, then a crash, is undone, and a
crash after publishing to an absent path leaves Inkwell's bytes there unrecorded: both stated above, both kill
subtests.

**Review round 3** (2026-12-14, blind Opus: REJECT on choice 19; the third round, settled as a design decision,
choice 20). Per-owner swap folders did not make two processes safe: the marks live in the owned records, which each
process rewrites from its own memory, so a second process could erase the first's mark, and the dead-folder rule would
then remove her bytes; a foreign mark held stale in memory would make every later write answer `ErrExternalEdit`, a
merge loop. The root cause is that per-project state assumes one writer process and nothing enforces it (ADR 0037's
F16). FM1b-2a takes the project lease (above), back to one swap folder; `TestProjectLeaseRefusesSecondOpener`,
`TestProjectLeaseReleased`, `TestProjectLeaseUnsupportedRefusesOpen`, `TestStartupProjectBusyNotRetried`, mutants P31,
P32 and C1. P9 now kills a chain that skips the random-labelled name.

**Review of the lease** (2026-12-14, blind Opus: ACCEPT; DeepSeek: REJECT on one point Opus raised as minor, the
lease file's identity). Answered above: the opener's identity check (`replaced-before-lock`, mutant P33) and, since an
opener cannot see a holder whose file was replaced, the holder's check (`TestProjectLeaseLostStopsWrites`, P34); the
lease before the records load and before `Create` writes (P31b, P31c, `concurrent-create`); held for the project's life
(`held-for-life`, P35); `ErrNoLock` at start-up on its own line and code (C2) and `ERROR_INVALID_FUNCTION` mapped to it;
the network mounts named a PL1 residual (→ PL1); the spawn restart's release of the lease (R-8 of the PC1 plan).

### 8.3 FM1b-2b — arrival (G2, G3, G5, G6) and the banner for one blob node

- **G2, BN-7.** The webview names the writer of each blob node's `content`: the winning op of key `content`
  (`A.getConflicts`, greatest `counter@actor`), mapped back by `authorActor` and to its device by the history's
  `DeviceClaim` (`frontend/src/store/fileIndex.ts`, `contentAuthorOf`; unknown → none). `#tree()` sends it; the tree
  entry gains an optional author (flag `1 << 1`, then a length-prefixed peer id; `internal/bridge/tree.go`, fuzzed by
  `FuzzDecodeTree`); `project.TreeEntry.Author`; `blob.Ref.Authors` holds the authors of every path of that hash (one
  fetch per hash); `Service.pick` puts the eligible authors (up, allowed, not banned, not `missing`, not skipped) first
  in each round, then the others in today's order. Spec BN-7 says « un auteur des nœuds de cette empreinte » (draft
  below).
- **G3, BN-9.** `Service.Fetch` compares (with the existing `Store.Size`) a stored blob's length with `ref.Size` before returning, and
  answers `ErrSizeMismatch` (the node's fault). `Files.fetch` keeps a size fault per version (`Ref`): never asked again,
  never written, listed in `BlobStatus.SizeFaults`, one security log line naming the author. Today a mismatch goes to
  `retryBroken` and is asked again: also fixed. The display of a size fault and of the arrival quota (PRJ-11) waits for
  the arrival progress display, FM1c, where `BlobStatus` first reaches the webview (draft spec sentence below).
- **G5, BN-8 (a held path is not a written one).** `Files.done` (per hash) becomes `written map[string]blob.Ref` (per path and
  version) and `held map[string]blob.Ref`. A hash is due while one of its paths is neither written for that version
  nor held; a held path is not retried at each wake-up (no busy hashing) and is released only by `Files.SetAside`, by a
  new version or path, or by « Garder le mien ». `materialize` reports a held path once through the store stream's
  `NotifyExternal(rel)`, the push an outside edit already uses.
- **G6, BN-5.** `Project.SetAside` on a path the tree lists as a blob: no decoding; the disk's SHA-256 must equal `sum`,
  the hash of the bytes Go showed as held; the file moves aside under the FD-7 rule; Go drops its record and the claimed
  mark: the path passes to the node, and `Files.SetAside` releases it, so the copy is written (model `DueAgain`). A file
  that already holds the node's bytes answers `AsideNotHers` (adopted, nothing moved).
- **The banner.** New store op `BlobState(rel)` → `{state: held | visible | absent | none | unsafe, sum, claimed}`, computed under
  `p.mu` from one read (BLAKE3 against the node, SHA-256 against the record). On `NotifyExternal` for a blob node's path
  the webview asks it and, if held, raises ED-14's banner for one node (`FileBanner` kind `held`, the `TwoVersions`
  component, the same two actions as homonyms): « Prendre la leur » → `setAside(path, ASIDE_TAG, sum)` → the « moved »
  banner; « Garder le mien » → `putBlob(path, {replace: nodeId})`: Go accepts a replacement claim only for a held path
  (`ClaimBlob` with `replace`), the webview writes `content` alone (BN-3's replacement, `type` never rewritten), then
  `Referenced`, then settles. The new wording goes through the ux-walkthrough with FM1b-1's « au-delà du quota du
  projet » before the merge (§8.5).
- **A write the folder cannot make safely** (FM1b-2a's `ErrNoSafeReplace`: neither a no-replace rename nor a link,
  or a mount point inside the project, `EXDEV`). The bridge answers `StatusError` with its own i18n code,
  `unsafe-folder` (fr and en text in the catalogue), and the webview raises a banner on that file (`FileBanner` kind
  `unsafe`): the folder does not allow a write without risking her change, and the file did not change. The write is
  not retried until the document changes. `TestStoreServerNoSafeReplaceCode`, `FM1b2b-T8`, mutants R2 and `unsafe`.
- **A forged slice.** `TestForgedSliceFromAuthorRefused` (internal/app, memnet): the author is asked first and forges a
  slice; the slice is refused, the fault is the author's, the bytes come from the other holder, and the copy equals the
  source by BLAKE3 and SHA-256. This is the exit criterion's « forged slice refused » on the arrival path; the e2e
  cannot forge without a test hook in the product.
- **A path displaced twice before the acknowledgement** (FM1b-2a code review, note 7; gate review round 1, minor 4).
  `StoreServer.displaced` (Go) and `#moved` / `#notices` (webview) are keyed by the path, so a second `StatusDisplaced`
  for one path replaces the first: its banner is lost and the acknowledgement of one ends both. Keying by the kept
  name is not enough either: a kept name can serve again (her kept file gone, the acknowledgement in flight, a new
  displacement to the same name), and the late acknowledgement would end the new notice. So each notice carries a
  sequence number Go assigns (u32, per `StoreServer`, never 0): the payload of `StatusDisplaced` (12) becomes the
  number (big-endian), the path, a 0 byte, the kept name; `OpAckDisplaced` (26) keeps the path as its Key and carries
  the number as its Data (4 bytes; anything else is malformed; an unknown number ends nothing). Go keeps the notices
  by number and sends them all again to a new connection; the webview keys its « moved » banners by the kept name (a
  SetAside banner, K7, too) and remembers each notice's number for its acknowledgement. The two wire vectors change
  accordingly; FM1b-2a's `TestStoreServerDisplacedPendingUntilAck` and FM1b2a-T2 acknowledge by number, and FM1b-2a's
  mutant R1 is replayed against the edited test (gate criterion `old-mutants`). `TestStoreServerDisplacedTwiceBeforeAck`
  (`same-path`, `kept-name-reused`), FM1b2b-T9, FM1b2b-T10; mutants R3, R4, `movedbypath`, `ackseq`.
- **ErrNoSafeReplace on the arrival** (gate review round 1, major 1). Today `Files.materialize` returns the error and
  `Files.fetch` puts the hash in `failed` for `retryBroken` (5 min): the write is retried for ever and nothing tells
  her. `materialize` treats it as it treats a held path: the path is `unsafe` for that version (`Files.unsafe
  map[string]blob.Ref`), never retried until a new version or path, announced once through `NotifyExternal`; the
  store's `BlobState` answers « unsafe » for it (`Files.BlobState` over the project's), and the webview raises the
  file's « unsafe » banner, the one of a text write (FM1b2b-T8). Tests reach the error through a `Files.writeBlob`
  seam (the project's `WriteBlob` in production, like `Files.now`). The mark lives in memory: a restart tries the write
  once again. `Files.BlobState` overrides the `Project.BlobState` that `Files` embeds (the project knows nothing of
  « unsafe »), and the store server reaches it through the `Tree` interface `cmd/inkwell` wires to `Files`; the state
  is pinned on the wire by the vector « blob state: unsafe » (gate review round 2, major).
  `TestArrivalUnsafeFolderNotRetried` (`not-retried`, `new-version`, `restart`), `TestStoreServerBlobStateThroughFiles`,
  `TestStoreServerBlobState`, FM1b2b-T11; mutants A8, A9, R5, `unsafeblob`.
- **« Garder le mien » across a restart** (gate review round 1, major 2). The sequence is `putBlob` with replace
  (Go's pending claim, with the node it replaces, in the owned record), the change of `content` in G, `Referenced`,
  then the settlement. A restart after the claim: `PendingClaims` returns it with the replacement, the path stays
  held, and the arrival never writes it; the webview resumes from there (FD-4). A restart after the change of
  `content`, before the settlement: the copy due at the path is her bytes, which `WriteBlob` adopts with no write;
  the claim stays pending until the settlement. `TestKeepMineResumesAfterRestart` (`after-putblob`,
  `after-content-change`); mutant P8 (the replacement not saved with the pending claim).
- **Not in FM1b-2b: the shared acknowledged-notice helper** (FM1b-2a `/simplify`, reuse 8, set aside « until the next
  notice type lands »). FM1b-2b adds no notice type: a held or unsafe path rides the existing `NotifyExternal` push,
  its state read by `OpBlobState`, and note 7 renumbers an existing notice. The helper moves on to FM1c, where `BlobStatus` first reaches the webview (→ FM1c).
- **Op numbers.** `OpBlobState` is 27, right after `OpAckDisplaced` (26); no new status (a held path is announced by
  `StatusExternal`, its state read by the op).

### 8.4 FM1b-2c — end to end

- `frontend/e2e/fm1b.spec.ts`, two real instances joined by invitation, no test hook, no fixed wait:
  FM1b2-E2E-1, Alice's folder holds `logo.png`, `report.pdf` (blobs) and `data.csv` (a text type in the registry,
  `tables`, so it travels as a document; LF, UTF-8 without BOM, so its projection is byte-identical): Bob joins, his
  three rows show, « Synchronisé », and his three files equal Alice's by SHA-256 and BLAKE3 (`@noble/hashes`, read from
  both disks); FM1b2-E2E-2, Alice replaces `logo.png` while Bob is connected: one node, Bob's file takes the new bytes;
  FM1b2-E2E-3, Bob changes his `logo.png` outside Inkwell, Alice replaces it: Bob sees the banner, « Prendre la leur »
  puts his bytes at the suffixed name and Alice's at `logo.png`.
- Netsim (PC1b): scenario 8 gains the variant `blobs` (`NETSIM_VARIANTS=blobs`): Carol hosts, Alice and Bob join;
  in mesh mode the relay is Alice and Bob's only path, so `topology.sh relay-down` cuts them; the pass waits until
  Bob's links lose Alice (<= 60 s, clause C2's bound), then Alice drops a png and a 4 MiB pdf in her folder. Clauses:
  B1, Bob's and Carol's copies equal Alice's (BLAKE3 and SHA-256); B2, Bob holds both within 120 s of the publication
  and his links, read every second until then, never show Alice (the author is unreachable, so the bytes came from
  Carol: BN-7 step 2 on a real impaired network); B3, no instance logs `blob: peer misbehaved` or `blob: peer
  dropped`. The result file carries the measures (`blobs.relayDownBeforePublish`, `aliceGoneMs`, `publishMs`,
  `aliceLinkSamples`, `samples`, `securityEvents`), read by the gate. Two seeds, strict (gate review, 2026-12-15).
- The candidate run (SB2a1): `scripts/candidate.sh fm1b-2c`; its CI must be green, its Go JSON (`go-test-json-checks`
  and `go-test-json-tier-n`, where internal/app runs) must show `TestProjectionUsesNativeExchange`,
  `TestProjectionFallbackWithoutExchange`, `TestProjectionKilledMidWrite` and `TestForgedSliceFromAuthorRefused` passed
  on the runner's file system, and its WebKit e2e shards must show FM1b2-E2E-1 to 3 passed once each (WebKit is CI's
  e2e browser).
- First candidate run (49467281147, 2026-12-15): red on `persistence.spec.ts` only. That test started a second
  process over a folder whose instance still ran, which FM1b-2a's lease now refuses (exit 5, by design). The test now
  runs its own instance, asserts the refusal, then restarts once the first is gone (commit 9982c84). The base guard
  read the moved poll as a raised timeout; it is unchanged (10 s), recorded in `gates/guard-overrides.json`.

### 8.5 Not a gate criterion

- **ux-walkthrough before the FM1b-1 + FM1b-2 merge** (definition of done, step 4): FM1b-1's « au-delà du quota du
  projet » (FD-8 banner), FM1b-2b's banner for one held blob and its « unsafe-folder » banner, and the « moved »
  banner now also raised by a kept displaced file (FM1b-2a); then a short session with the owner (SEQ, R14), grouped in her next wave; a pending
  session blocks R1, not main.
- the full `mise run formal` (`done` step 4; FM1b-2a's gate runs its one new model, `ProjectionWrite`), the full
  `fe:check` (`done` step 4 and CI), gremlins on `protocol/*` (FM1b-2 touches no `protocol/` package).

### 8.6 Spec changes (drafts, French; each gate's `spec` criterion requires its own)

FM1b-2a, §14 point 8, whole (it replaces the current point 8; the `spec` criterion requires its key sentences and the
absence of « ailleurs un renommage de l'ancien fichier sous un nom temporaire puis du nouveau ; », « et le bandeau
d'ED-14 le dit. » and « copie des octets dans un fichier temporaire du même dossier »):

> 8. **Écriture d'une projection dans le dossier du projet** (fichier texte, ED-7, ou copie visible d'un blob, BN-10 ;
>    **FM1b-2**, une seule primitive pour les deux). L'éditeur de la personne est un autre processus : `p.mu` ne
>    l'arrête pas, et aucun système de fichiers ne compare un contenu au moment d'un renommage. Le remplacement du
>    point 1 se fait donc en quatre temps, et une panne à n'importe quel instant se solde à la réouverture :
>    1. contrôle de l'empreinte du fichier au chemin, puis copie des octets dans un fichier temporaire du dossier de
>       travail d'Inkwell (`.inkwell/swap/`, sur le système de fichiers du projet, jamais dans un dossier de la
>       personne), `fsync` ; si le chemin existe, une **marque
>       d'échange** (les noms du dossier de travail, l'empreinte des nouveaux octets, leur point de synchronisation)
>       est consignée dans l'enregistrement du chemin, `fsync` compris, avant toute publication ;
>    2. **nouveau contrôle** de l'empreinte au chemin, juste avant la publication : si le fichier n'est plus celui
>       qu'Inkwell a écrit (ou absent), rien n'est publié, le temporaire est retiré, la marque effacée, et l'écriture
>       suit la règle de son type (fusion d'ED-7 pour un texte, fichier tenu de BN-10 pour un blob) ;
>    3. publication par un **échange qui garde le fichier remplacé** : `renameat2(RENAME_EXCHANGE)` (Linux),
>       `renameatx_np(RENAME_SWAP)` (macOS), `ReplaceFileW` avec un nom de sauvegarde, jamais vide (Windows).
>       Ailleurs, ou quand le système de fichiers ne sait pas échanger (`EINVAL`, `ENOTSUP` : NFS, exFAT, SMB, un FUSE
>       sans `rename2`), un renommage **sans remplacement** de l'ancien fichier vers le dossier de travail, puis du
>       nouveau au chemin ; si le second échoue, quelle qu'en soit la raison, l'ancien fichier est remis au chemin
>       sans remplacement, ou, si un fichier y est apparu, jugé comme au temps 4. Un renommage sans remplacement est
>       natif (`RENAME_NOREPLACE`, `RENAME_EXCL`, `MoveFileEx` sans `MOVEFILE_REPLACE_EXISTING`) ou un lien suivi d'un
>       retrait ; sans l'un ni l'autre, rien n'est publié et l'écriture échoue, le fichier en place. `ReplaceFileW`
>       n'est pas atomique : chacun de ses échecs documentés laisse l'ancien fichier sous son nom ou sous le nom de
>       sauvegarde, qu'Inkwell remet au chemin sans remplacement ou juge comme au temps 4. Un fichier supprimé depuis
>       le nouveau contrôle est publié sans remplacement. `fsync` du dossier du chemin et du dossier de travail ;
>    4. **jugement** du fichier remplacé, lu sans suivre de lien : un fichier ordinaire à un seul nom dont l'empreinte
>       est celle consignée est supprimé ; tout autre chose (contenu différent, modification arrivée entre 2 et 3 ou
>       écrite dans l'ancien fichier encore ouvert, lien symbolique, tube, fichier à plusieurs noms) n'est pas le
>       fichier d'Inkwell : il est gardé sous un nom suffixé local, exclu (FD-7), et le bandeau « déplacé » le dit
>       (§4.10.1). Si aucun nom suffixé n'est libre ou ne tient, il est gardé dans le même dossier sous `inkwell-kept-`
>       suivi de huit caractères aléatoires, et de l'extension quand elle tient. Il ne reste jamais dans le dossier de
>       travail : la marque n'est effacée qu'une fois le fichier sous un nom visible. Aucun fichier n'est supprimé
>       avant d'avoir été comparé. Un nom `inkwell-kept-` qui passerait dans ce dossier la longueur maximale d'un
>       chemin est pris dans le dossier parent le plus proche où il tient (la racine du projet au pis) : un nom gardé
>       est toujours un chemin valide et listé. L'enregistrement prend alors la nouvelle empreinte, et la marque est
>       effacée.
>
>    **Reprise après une panne.** À l'ouverture du projet, et avant toute écriture d'un chemin marqué, chaque marque
>    d'échange est soldée : des octets au chemin égaux à l'empreinte de la marque sont consignés comme ceux d'Inkwell,
>    et aucun autre ; dans le dossier de travail, les nouveaux octets sont supprimés, et tout autre fichier est remis
>    au chemin sans remplacement si le chemin est vide, sinon supprimé s'il est l'ancien fichier d'Inkwell, et gardé
>    sous un nom visible et signalé dans tout autre cas ; la marque est effacée en dernier. Un chemin que la personne a
>    vidé après l'échange reçoit donc l'ancien fichier : sa suppression est défaite, aucun octet n'est perdu. Un
>    temporaire qu'aucune marque ne nomme ne porte que des octets d'Inkwell et est supprimé.
>
>    **Un seul processus par projet.** Les enregistrements, leurs marques et le dossier de travail n'ont qu'un
>    écrivain : à l'ouverture, avant de rien lire ni écrire, Inkwell prend un verrou noyau exclusif sur
>    `.inkwell/lease` (`flock`, `LockFileEx`) et vérifie que le fichier verrouillé est celui du chemin ; le verrou est
>    gardé jusqu'à la fermeture, une panne le libère. Un second processus (un autre profil) est refusé sans rien lire
>    ni écrire, et un système de fichiers qui refuse les verrous refuse l'ouverture. Si `.inkwell/lease` est remplacé
>    pendant que le projet est ouvert, Inkwell n'y écrit plus rien.
>
>    Aucun octet de la personne n'est ainsi détruit par une projection.

The TLA+ README gains a « ## ProjectionWrite » section (the model of §8.2, « Model »).

FM1b-2b:
- §4.10.2, first sentence: « (image, PDF, CSV gardé en octets : `storage: "blob"` au registre des extensions) »
  becomes « (image, PDF : `storage: "blob"` au registre des extensions ; un CSV est du texte, `storage: "text"`) ».
- §4.10.2, scope: « **FM1b-2** implémente BN-5 et BN-7 à BN-10 (arrivée). » becomes « **FM1b-2** implémente BN-5 et
  BN-7 à BN-10 (arrivée) ; l'affichage des états « faute de taille » et « confirmation » vient avec la progression des
  binaires (FM1c). »
- BN-7, step 1: « d'abord à l'**auteur** du `content` : » becomes « d'abord aux **auteurs** du `content` des nœuds de
  cette empreinte (un tirage par empreinte) : pour chacun, ».
- BN-5: « met de côté son fichier revendiqué (contrôle par l'empreinte consignée, sans décodage ; la propriété du
  chemin passe au nœud) » becomes « met de côté son fichier revendiqué (contrôle par l'empreinte SHA-256 des octets que
  Go a montrés tenus, `BlobState`, sans décodage ; la propriété du chemin passe au nœud) ».
- §14 point 8, step 3, after « sans l'un ni l'autre, rien n'est publié et l'écriture échoue, le fichier en place. »
  (FM1b-2a): « Un bandeau du fichier le dit : le dossier ne permet pas d'y écrire sans risquer une modification de la
  personne, et le fichier n'a pas changé. »
- §14 point 8, after « et le bandeau « déplacé » le dit (§4.10.1). »: « Chaque fichier gardé a son propre bandeau
  « déplacé », même quand un chemin est déplacé deux fois avant que la page l'ait vu ou qu'un nom gardé sert de
  nouveau : chaque avis porte un numéro, et la page accuse réception de chacun par ce numéro. »

FM1b-2c: none. Each sub-block adds its `CHANGES.md` entry (« # Bloc FM1b-2a : », « # Bloc FM1b-2b : »).

### 8.7 Risks

- (a) The primitive changes every text write: FM1b-2a's gate runs the writers' existing tests as guards, keeps the old
  catalogues' anchors replayable, and replays the 15 earlier mutants on the files it rewrites (`old-mutants`).
  `renameNoReplace` turns strict for every caller: their tests are guards (`TestSetAsideOptsOut`, the claims' tests in
  `go-suite`).
- (b) A kept file appears as a new, opted-out file: FD-12 wakes a discovery pass, which must not publish it (FD-7);
  `TestProjectionExchangeKeepsReplacedFile` checks the opt-out.
- (c) Windows `ReplaceFileW` keeps the replaced file's creation time, ACL and short name on the new one: harmless for a
  projection, and the right identity for the person's file manager.
- (d) Hashing three times per blob copy (§8.2, « Cost »).
- (e) The tree wire gains a field (FM1b-2b): Go and the webview ship together, so no negotiation; the vectors and
  `FuzzDecodeTree` cover the new form.
- (f) Windows and macOS never run natively before PL1 (§8.2, « Platform proof »).
- (g) Found while measuring (2026-12-14): on 4059053 `mise run e2e:build` failed. FM1b-1's vite alias
  `"@noble/hashes"` (`frontend/vite.config.ts`, for its code-mutants copy) also caught `bs58check@3.0.1`'s
  `require("@noble/hashes/sha256")`, which @noble/hashes 2.4.0 does not export. The coordinator fixed it on branch FM1b
  (caebf20: the alias applies only under `process.env.VITEST`; `vite build` passes, 7 s), a fix of FM1b-1;
  FM1b-2a's gate keeps `e2e:build` as a guard, and the FM1b-2 mutant runners also link
  `packages/protocol/node_modules` (`docs/autonomous-decisions.md`, 2026-12-14, FM1b-2 choice 6).
- (h) `.inkwell/swap/` must be on the volume of the path: a project folder with a mount point inside it gets `EXDEV`
  there, and its writes fail closed with `ErrNoSafeReplace`, her file in place, where today's temporary beside the file
  worked. Accepted: such a folder is rare, and a temporary beside her file is what review round 1 found unrecoverable;
  `TestExchangeErrClassification` fixes `EXDEV`'s mapping, and FM1b-2b's banner tells her (choice 16).
- (i) The lock calls move from `internal/instance` to `internal/filelock` (choice 20): ADR 0037's instance lock is
  rewired. Its lock tests are FM1b-2a guards (`TestClaimFirstIsPrimary`, `TestClaimSecondIsNotPrimary`,
  `TestClaimReleasedByCrash`, `TestClaimNoLock`, `TestSecondLaunchTouchesNothing`), and `cross` compiles both
  packages for Windows and macOS.
- (j) With the lease, a second `Open` of a live project in the same process fails too (a lock is per open file). The
  app opens one project per process (`app.OpenProjectIn`, the only caller), and a project change restarts the process
  (N-12); a test that opens a folder twice without closing it would now fail, which `go-suite` (the reverse closure of
  `internal/project`) shows.
- (k) A program that replaces `.inkwell/lease` between the holder's check and its exchange, while a second Inkwell
  opens the folder, gives two writers for that one write. It needs a foreign program writing inside Inkwell's own
  folder at that instant; the holder stops at its next check (`ErrLeaseLost`). Accepted (local files are the person's
  and the system's, 2026-11-14); Windows refuses the rename outright.

Sources: rename(2) and renameat2 flags, https://man7.org/linux/man-pages/man2/rename.2.html; vfat exchange,
https://lkml.iu.edu/hypermail/linux/kernel/2206.1/03294.html (commit da87e1725ae2); macOS rename(2), renamex_np,
https://keith.github.io/xcode-man-pages/rename.2.html; ReplaceFileW,
https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-replacefilew; google/renameio,
https://github.com/google/renameio; flock(2) (NFS and CIFS emulation),
https://man7.org/linux/man-pages/man2/flock.2.html; SQLite, a database file renamed while in use,
https://www.sqlite.org/howtocorrupt.html (§2.5) and https://www.sqlite.org/rescode.html#readonly_dbmoved; LockFileEx
answering ERROR_INVALID_FUNCTION on WSL's share, https://jira.mongodb.org/browse/RCORE-977, and rustc's Windows flock,
https://fuchsia.googlesource.com/third_party/rust/+/HEAD/compiler/rustc_data_structures/src/flock/windows.rs; Go prior art (GitHub code search « unix.RENAME_EXCHANGE »): cilium
`pkg/endpoint/directory.go`, canonical/snapd `osutil/rename_linux.go`, DataDog/datadog-agent
`pkg/fleet/installer/config/exchange_linux.go`, kenn-io/msgvault `internal/config/edit_exchange_linux.go`;
golang.org/x/sys v0.50.0 (`unix.Renameat2`, `unix.RenameatxNp`, `RENAME_EXCHANGE`, `RENAME_SWAP`; no `ReplaceFileW`
in `windows`); Automerge conflicts, https://automerge.org/docs/reference/documents/conflicts/.
