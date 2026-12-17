# FM1b-4b — keystrokes kept for her file are never orphaned nor dropped

Tier: standard (`docs/plans/2026-12-17-fm1b4-split.md`). Gate `gates/FM1b-4b.toml`, frozen before the code. Source:
the FD-4 residual of `gates/FM1a/SIMPLIFY.md` (→ FM1b-4b). Second version, after round 1 of the blind review (REJECT: the same
cause on three more paths, a crash window, an id a peer's document can share), amended after round 2 (a copy that
took in her save during a claim, §2 « The base ») and round 3 (Codex: the base written apart from the change).

## 1. The defect, with its proof

FD-4 / FD-6 / FD-11 send keystrokes that no document may keep back to her file through `#backToFile` (ED-8 merge,
then ED-7's hash check, four attempts), which returns what four refusals left. Three mechanisms lose them
(`files.svelte.ts` on main 1e4b7ea7):

- **L1, looked up by the current bytes.** A kept or crash-left copy is found again by the genesis of the file's
  *current* bytes: `#recoverAtStart` → `#recoverLeft` (738-740, 1961-1975) and the restart publication `#itemOf`
  (1925). If the file changed since, the id differs: the copy stays marked forever, its keystrokes orphaned.
- **L2, « tried » counted as « written ».** `#recoverLeft`, `#abandon` (1462-1464), the restart `abandon` closure
  (1938-1944) and `optOut` (2140-2142) call `#backToFile`, ignore what it returns and drop the document: a fourth
  refusal deletes the keystrokes.
- **L3, where the refused text is kept.** `#keepTyped` / `#storeTyped` keep it as an Automerge document under the
  genesis of the last bytes read: a peer holding the same bytes derives the same id (ED-1), so her keystrokes can
  sit under the id of a peer's document (FD-11); and the re-keying store has a crash window.

Root cause, one for the three: kept keystrokes have no record of their own. They live as a document whose identity
is derived from file bytes, so finding, keeping and dropping them all depend on bytes that move.

## 2. Design: one outbox of kept keystrokes

- **The record.** `[KEPT, id, h]` → `{path, read, text}` (UTF-8 JSON, in the storage alone, never a document, never
  loaded by the repo): `text` is what her file should hold instead of `read`. `id` is the document the keystrokes
  came from, `h` the SHA-256 of that document's heads at that moment. The namespace is never a document id: no
  peer's document can share it (L3).
- **`#returnToFile`**, the one way back of every path (L2): `#backToFile` on the live document, as before (what she
  types during the attempts is written too); what four refusals left becomes a record, the repo flushed first so the
  stored copy has the record's heads, *before* the caller drops anything. `#abandon`, the restart `abandon`, `optOut`
  and `#keepTyped` (a detached document, as before) call it; `#storeTyped` goes.
- **The base.** A copy is not always its genesis plus keystrokes: when a claim or a write-back merges her file's
  text in (`mergeOutside`, ED-8), the copy holds her save too. Those two merges tag their changes
  (`inkwell:outside`, a change message the history ignores): the copy's own history, written with the change itself,
  says which text of her file it took in last (its text at the tagged changes no tagged change follows), and a copy
  is retired with that text as `read`, else the genesis text. With the genesis as base, her save would be merged
  twice. Rejected: recording those heads in the mark, a second write a crash can separate from the change (round 3,
  Codex).
- **The start (`#recoverAtStart`).** First the copies: each marked copy (and, once per device, each unmarked one the
  scan finds) is identified by its own genesis, the text at its one change without dependencies, checked against
  its id (L1). One whose file is listed, neither owned nor opted out, and still holds the genesis bytes stays for
  FD-4's publication pass; every other becomes a record, then is removed. Then the records: each is written back by
  the same merge (base `read`, typed `text`); written, it is removed; refused again, it is rewritten in place.
- **Crash windows.** Record, then drop: a crash leaves both; a copy whose heads name an existing record is already
  kept and is only removed, even when its file would send it to FD-4's pass. A crash after a write and before the record's removal: at the next start the file
  already holds `text`, and the record is removed without a write (idempotent, nothing typed twice).
- **Bounds (residuals).** A copy or record whose file is no longer listed (renamed, deleted) waits: its rule belongs
  with the replicated deletion → FM1c. A crash between a successful write-back of a copy and its drop, or of a record
  and its removal, with a save of hers in between, merges the keystrokes twice (the copy case as before this block)
  → FM1c.

Research: the take-back is a three-way merge whose base must be the text the edits were made against, never the
current file (Khanna, Kuber, Pierce, « A Formal Investigation of Diff3 », FSTTCS 2007,
https://www.cis.upenn.edu/~bcpierce/papers/diff3-short.pdf); « keep until acknowledged » with an idempotent replay is
the transactional outbox (https://microservices.io/patterns/data/transactional-outbox.html) and its idempotent
consumer (https://microservices.io/patterns/communication-style/idempotent-consumer.html). Rejected: re-keying the
kept document to the genesis of the last bytes read (L3), and keeping it as an Automerge document at all (plain
records in their own namespace need no repo and no id derivation).

## 3. Proof (the gate)

| Test | Layer | Proves | Mutant (code-mutants) |
|---|---|---|---|
| FM1b4b-1u | Vitest, `ed1kit`, two starts | keystrokes kept after four refusals reach her file at the next start although it changed again meanwhile; no record, copy or mark left | `bycurrent`: the record replayed with the current bytes as base |
| FM1b4b-2u | Vitest, three starts | a take-back refused four times at start keeps the keystrokes (one record); the following start writes them | `dropall`: a refused take-back removes the record |
| FM1b4b-3u | Vitest, one start | a marked crash-left copy whose file changed since goes back by its own genesis | `copycurrent`: the copy looked up by the current bytes |
| FM1b4b-4u | Vitest, two starts | « Ne pas synchroniser » while every write-back is refused: the open copy's keystrokes are kept, the next start writes them | `abandondrop`: `#returnToFile` ignores the refusal |
| FM1b4b-5u | Vitest | refused keystrokes while the last bytes read are a peer's admitted genesis: nothing stored under a document id, the peer's document never holds them | `underdoc`: the record stored as a document under its id |
| FM1b4b-6u | Vitest, one start | a crash between the record and the drop: the next start writes the keystrokes once | `twice`: the stale copy kept as a second record |
| FM1b4b-7u | Vitest, two starts | a copy that took in her save during a claim, then a crash: her save once in her file, with the keystrokes | `genesisbase`: a copy retired against its genesis; `untagged`: the claim's merge not told in the copy's history |

FM1a-T6s checked the old place of the kept text (a document under the genesis of the last bytes read, L3): its
check moves to the record, its claim (in the storage alone, never in the repo, taken back at the next start) stays.
Plus: FM1a-T6s, OP1r-R1 to R4 and every Vitest dependent of `files.svelte.ts` green; Biome, svelte-check; the
`/simplify` report.
