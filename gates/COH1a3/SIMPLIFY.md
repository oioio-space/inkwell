# COH1a3 — /simplify

Scope: the block's diff against main (internal/store/atomic.go and its tests, the mutant catalogue, identity/device.go,
app/preview.go and its test, project/snapshot.go, sidecar/store.go, sidecar/fetch/fetch.go). Four reviewers (reuse,
simplification, efficiency, altitude; Sonnet), then the integrator's (Opus) review of the whole diff.

## Applied

- After a successful link(2) (NoReplace), a failure to remove the temporary name returned an error although the file
  was published: identity would read an installed key as a failure and a retry would meet fs.ErrExist. A temporary
  left behind is harmless; its removal error is no longer returned (altitude).
- The five copies are gone into one owner (`store.Write`): identity's install and syncDir, the PDF export, snapshot
  objects, the sidecar extraction and the build-time fetch.

## Set aside, with the reason

- `store.WriteFile(path, …)` or `WritePath` to own the `os.OpenRoot(filepath.Dir(p))` / `filepath.Base(p)` repeated in
  four callers (reuse, altitude), and `store.WriteFunc(r, name, func(io.Writer) error, o)` to remove the fetch's
  `io.Pipe` and the sidecar's `integrityReader` (simplification, altitude), and deleting `WriteAtomicFrom` with
  `dropSize` (simplification): the frozen gate's `map` requires `store.Write(…)` calls in each copy, `os.OpenRoot` in
  the export, and `WriteAtomicFrom` as a wrapper of `Write`. → COH1c (one entry point shaped by its callers).
- `store.ActiveSyncer`, an exported test seam (altitude): the PDF export's durability test lives in another package and
  must observe the export's own syncs; a `WriteOptions.Syncer` field would add test-only plumbing to `internal/app`.
  Only tests set it, before writing and restored after; no test using it is parallel. Revisit with the entry point
  above → COH1c.
- One `os.OpenRoot` per snapshot object (efficiency): objects are content-addressed and written only when new.
- The fetch's pipe hand-off per 32 KB (efficiency): a build-time path run once per pinned artifact.

## Behaviour noted

- The exported PDF is created with mode 0644 before the umask, where the old code forced 0644 with chmod: a person
  whose umask is stricter now gets a stricter file, which is the operating system's choice for their files (trust
  boundary: local files are the person's and the OS's, 2026-11-14).
- Snapshot temporaries are named `object.<random>.tmp`; the snapshot's `.tmp` filter already skips them.
- The implementation was written before its named tests (the brief asked for TDD); each named test was then shown to
  fail on its mutant (W1-W5 killed), which is the evidence the tests catch the rule.
