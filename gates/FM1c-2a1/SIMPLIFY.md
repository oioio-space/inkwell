# FM1c-2a1: /simplify report

Reviewer: Claude Opus 5.6 (two blind Orca reviews of the code: REJECT 1 M 4 S 10 N, then ACCEPT 1 S 4 N), then the
integrating session, which applied the last S, read the changes and replayed the checks below. The code was written by
a Sonnet worker from a reference implementation. The specification had five blind Opus reviews before it (four REJECT
on the rules, one on a last case of the waiting return), its last round read by the integrating session. Angles of the
code reviews: the rules FO-1 to FO-10, BN-3 and FD-4, reuse, simplification, efficiency, altitude, mutants of the
reviewer's own, changed tests, landed gates.

## Applied

- **The page that closes chooses nothing** (altitude, FO-3, FD-4). It had to pick a document while it could no longer
  wait, hence a time bound, a fallback document and one exception per case, each of which lost text in turn. It now
  writes a record of the existing outbox, which the next start gives back to the file.
- **A return aims at a document, never at a path** (altitude, FD-4): `#aimOf` is the one place that says where the text
  goes; a file renamed or removed while the text waits no longer strands it or sends it into another file.
- **One reading of G per pass** (efficiency): one `Dirs` per discovery pass and `#removed` memoized by materialization.
  Longest block for 9,800 nodes and 300 unshared images: 2,348 ms, then 20 ms (X1 counts the readings, no clock).
- **A file judged again at each pass is not read again** (efficiency, BN-3): `StoreBlob` answers from what it stored
  while the file's state is trusted, and does not serve its bytes for a further hour.
- **A resumed claim serves its bytes** (BN-3): the blob is marked after the claim succeeded.
- **The view judges the nominal path** (FO-9): a file moved into another folder, or whose folder was renamed, is no
  longer said gone; a homonym deleted outside Inkwell still is.
- **An endless search in `#make`**: a rank judged by G and refused by admission came back for ever; both now ask G.
- **Reuse and size**: the outbox record and its safety copies live in `workspace/outbox.ts`; `atGenesis` is the one
  walk to a genesis; `storeFile` and `refuseOptedOut` are the shared first steps of the two requests; `renameNode`
  replaces a constructor trick; the map of stored contents is a field, not a global.
- **Tests for promises left without proof**: the reviewer's five surviving mutants and three landed ones (`A2`,
  `unheld`, `keeplate`) each have a test; twelve landed mutants and `FM1a4-ResumeRetires` follow their rule to its new
  line, `A5` is retired (Go derives no node id any more).
- **Baseline of unused functions**: `blob.NodeID` and `blob.NodeIDAt` belong to the public protocol module and its
  vectors; the application no longer calls them, since the webview chooses the id.

After the merge (2027-01-01): B4's large text is 256 KiB instead of 1 MiB. Alone it took 1.2 s, with ten busy cores
4.5 s, and it timed out at 5 s in the push. It now takes 0.3 to 0.6 s alone and 1.2 s with ten busy cores.

## Set aside

- The climb to the parents shared by `Dirs` and `materialize`: two short loops with different stops.
- A module for the rank search, and the option `FilesOptions.Project`, read by tests only → COH1e.
- The early judgement of `#make` has no test of its own; the publication judges again and is the guard.
- `followNode` opens a file without a document again at each rename → FM1c-3.
- The landed criteria that name `A2`, `unheld` and `keeplate` under their old tests stay red if replayed: those mutants
  are now killed by the tests of this block. Landed gates are not edited.

## Verified

- Every mutant of the block is killed (76 for the webview, 16 for Go), and the gate's criteria passed on the witness
  during the rehearsal (`REHEARSAL.md`).
- The moved netsim mutant `FM1a4-ResumeRetires` is caught by FM1a-E2E-6.
- Mutation of `protocol/blob`: efficacy 97.7 %.
- `internal/app` is a hot path, but no function a benchmark covers changes (relay, status, tree); CI's regression check
  judges them.
- UX walkthrough: `docs/ux/walkthrough-2027-01-01-fm1c2a1.md`, no defect of severity 3 or 4, no word lost.
- Not proved: a real screen reader, a real reload in the desktop webview, and the nine older defects of FM1b-4m.
