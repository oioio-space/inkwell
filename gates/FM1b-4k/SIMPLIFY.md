# FM1b-4k: review and simplification of the whole diff

Reviewer: a blind Opus session (medium effort) that wrote neither the rules nor the code, in two rounds; findings decided and
checked by the integrating session. The code was written by a Sonnet session from a prototype of the specification's author.

Rules first: two blind reviews of the specification (REJECT twice, four then one must-fix), all applied before any product
code. Then the code: REJECT for one must-fix, then ACCEPT.

## Applied

- **M1, FO-4:** an ending takes a file for the one shown only if it is also the current one. Without it a file she clicked away
  from during the refusal stayed held and was doubled later (A18, mutant `ClickedStillShown`).
- **S1:** a file bound meanwhile leaves the pending view of its path; an extra document stayed loaded (A19, `HeldKeepsPending`).
- **S2:** her standing and the sealed list tell the files through one setter, `#rightsMoved` (W4, W5).
- **S3:** three rules had no test: the safety copy of a late key leaves (A20), a closed text collects what the editor held (P4),
  the editor's presence leaves (E1). One mutant each.
- **N1, N3, N4:** a build that threw can be asked again (P7); two loops skip an edit ended meanwhile; the mark of a built document
  stops with its view.
- **Simplification:** one loop in `release` instead of two opposite filters; a listener returns what to run afterwards instead
  of taking a callback; the unreachable `throw` of `resolve` and the dead parameter of `#rankText` are gone.
- **Walkthrough (UX-FM1b4k-2):** the waiting banner is a blocking state, first about the file shown, except for a person the
  list no longer names, whose way back stays first (D6, `WaitingHidden`).
- Anchors of five older mutants follow the code (`pending`, `keepdoc`, `K9`, `keepstays`, `FM1a2-NoReadyMark`), each replayed and caught.

## Set aside

- `Promise.withResolvers` in `#backFrom`: three lines less, but nothing else uses it and the oldest WebKit must have it.
- Merging `#document` with `#builds`, or `#left` with `#released`: they count and hold different things.
- The `placed` return of `open`: a run shows it cannot hold a pending view of the same path.
- V20, a banner left after a close that is given up: the next change removes it, and it needs a return that ends during the close.
- Older defects found on the way (caret after « Ne pas synchroniser », rights given back, table focus, first click ignored, seed
  888): filed in `PROGRESS.md`, block FM1b-4m, none made worse here.

## Verified

- Probes of the three reviews replayed on the final code: no key lost or doubled.
- Mutation: 43 mutants of 43 caught on the webview; no package of `protocol/*` is touched, so gremlins has nothing to run.
- Interface: `docs/ux/walkthrough-2027-01-01-fm1b4k.md`, five scenarios, no word lost.
- Typing path: one property read more per key once a document is there; a pass filters the few views that left.
