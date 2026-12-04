# Prior-art audit of the webview code (2026-12-04)

Request W92 (2026-12-04, CLAUDE.md « Research-first »): for each homemade piece of `frontend/src`, look for an existing
solution that would do better (more reliable, faster, less code), with sources. Constraints respected: ADR 0002/0011
(CRDT in the webview, Automerge + automerge-repo), ADR 0009 (Wails streams), ADR 0018/0030/0031 (Byzantine peers,
write enforcement), ADR 0026 (CSV grid), ADR 0028 (huge files), coherence map `docs/architecture/coherence.md` §7.
Read-only audit; package facts from the npm registry on 2026-12-04.

## Ranked findings (by gain)

| # | Piece (what it does) | Best alternative (licence, state) | Verdict | Gain | Cost / risk |
|---|---|---|---|---|---|
| 1 | `package.json` deps `@automerge/automerge-codemirror` 0.2.0 and `codemirror` 6.0.2 | none needed: **no import** outside tests (`amPatches.ts` vendors the patch translation; `codemirror-lang-typst` depends on `@codemirror/*`, not on `codemirror`); `cbor-x` is imported only by `admission.test.ts` | REMOVE the two; move `cbor-x` to devDependencies (still installed by automerge-repo) | smaller SBOM and Dependabot/grype surface; `amVendor.test.ts` already guards the vendoring | minutes; nil |
| 2 | `history/words.ts`: own Myers + regex tokenizer `[\p{L}\p{M}\p{N}…]+` for word diffs (DIF-01…03) | `diff` (jsdiff) 9.0.0, BSD-3, active: `diffWords` with `intlSegmenter` (fixed in 8.0.3/8.0.4), `maxEditLength`, `timeout` | ADOPT-PART: word level via jsdiff + `Intl.Segmenter`; keep move detection and `inner` letters | **bug class removed**: a Chinese/Japanese/Thai sentence is one regex « word » (Han/kana/Thai are `\p{L}` with no spaces), so one changed character marks the whole sentence; `editor/stats/words.ts` already counts words with `Intl.Segmenter` → one notion of « word » (coherence §7); ≈ 90 lines out | 1 day; risk: DIF tests' expected splits change; segmenter output differs per engine (jsdiff README: polyfill for identical results) |
| 3 | `store/merge.ts` `lineRegions` (`sameLines` LCS table when n·m ≤ 10⁶, else patience anchoring, else one coarse region); also used by `versions.ts`, `planRewrite`, `growthPieces` | jsdiff `diffArrays` on lines (Myers O(ND), `maxEditLength`/`timeout`); `@codemirror/merge` `diff` (already a dep, char-level only, `scanLimit`/`timeout`, `precise` flag) | ADOPT-PART, measured: Myers for the middle, keep patience as the fallback past the budget | O(ND) instead of O(n·m) (up to 4 MB `Uint32Array` + 10⁶ steps per call today); fewer coarse regions on large files with few unique lines → finer merges with peers' typing and finer locked-zone `skip`; one diff engine for merge, history and words (#2) | 1–2 days; **risk high-ish**: regions feed `integrate`, locked zones (ADR 0022) and the K5 merge vectors; must keep the « n lines replaced by n lines → one region per line » split; prove with benchstat-style paired runs (CLAUDE.md « Performance mesurée ») |
| 4 | CSV: two parsers, Papa Parse 5.7.1 (`papaIndex.ts`, worker, first index) and `records.ts` `scanAll`/`scanRecord` (incremental index, cells) | either alone; `scanAll` already produces the same `starts`/`cols` | ADOPT-PART (reverse): run `scanAll` in the worker and drop `papaparse`, **if** it holds ADR 0026's budget (132 MB index ≤ 3 s); else keep Papa and add a fast-check equivalence property | one dialect for opening and editing: today agreement is checked on two fixed samples (`papaIndex.test.ts`), and malformed quotes (text after a closing quote, kept by `records.ts`) are where two lenient parsers usually part; one runtime dependency less | ½ day + perf run; risk: slower open on huge files (measure) |
| 5 | Presence: `editor/presence.ts` and `ui/sheet/presence.ts` (both wrap automerge-repo `Presence`) | automerge-repo `Presence` is already the library; the duplicate is ours | ADOPT-PART internal: one `presenceSession` (start/stop with `closePublisher`, people list, cursor decoding with `getCursorPosition`), two renderers (CM6 layer, grid) | ≈ 60 duplicated lines; one place for the K1 file filter and the try/catch on unknown cursors | ½ day; low |
| 6 | `history/csvdiff.ts` `delimiterOf` (most frequent on first lines) | `editor/csv/dialect.ts` `findDelimiter` (most regular table) | ADOPT-PART internal: call `findDelimiter` | one delimiter rule (coherence §7: one owner per notion); history and sheet never disagree on a file | 1 h; low |
| 7 | Write enforcement and admission: `net/coverage.ts` (`splitChunks` parses Automerge chunk headers), `admission.ts`, `scope.ts`, `WailsNetworkAdapter.ts` | automerge-repo 2.6.0-alpha.3 (2026-11-27) hardens malformed peer messages and adapter teardown; Keyhive « ARK » `@automerge/automerge-repo-keyhive` (alpha, Aug. 2026: access control + E2EE); per-commit author provenance « begun » (July 2026) | KEEP; WATCH 2.6 stable and ARK | none now: our threat model is full Byzantine writers with Go-signed heads (ADR 0018/0030/0031); ARK is alpha with its own trust model; 2.6 hardening is defence in depth to take when stable (our `minimumReleaseAge` would already allow it) | re-evaluate at 2.6 stable; ADR needed before any swap |
| 8 | Search engine `editor/search/*` (modes, accent folding with offset map, worker killed after 200 ms, project search with Automerge cursors) | `@codemirror/search` (in-editor only, main thread, no folding map, no project scope); `re2js` 2.10.0 (MIT, linear-time RE2 port) | KEEP | `@codemirror/search` covers ≈ a third of SRC-01…22; `re2js` would remove the worker kill but drops look-around/backreferences people type in regex mode; worker kill already bounds ReDoS | — |
| 9 | Sheet grid `ui/sheet/Grid.svelte` (virtual rows/columns, ≈ 50 lines of windowing) | RevoGrid (rejected in ADR 0026, measured); SVAR `@svar-ui/svelte-grid` (MIT, Svelte 5, claims « tens of thousands » of rows, object model); `@tanstack/svelte-virtual` 3.13.58 (MIT, headless) | KEEP | object-model grids contradict « the text is the only source » and the 500 000-row budget; TanStack Virtual would replace only the fixed-height windowing math (~40 lines) for a dependency | — |
| 10 | `editor/amSync.ts` + vendored `amPatches.ts` | `@automerge/automerge-codemirror` 0.2.0 (last publish 2026-04) | KEEP (vendored) | upstream plugin cannot chunk large pastes (ADR 0028 D3) nor defer typed edits to the paint; no `exports` map; vendoring is already the minimal adoption | — |
| 11 | Blame `history/track.ts` + `pieces.ts`, `analysis.worker.ts` | no Automerge attribution API in 3.x (author provenance only begun, July 2026); apps replay history themselves (e.g. a Quarto PR) | KEEP; WATCH provenance | — | — |
| 12 | Heading conflict repair `history/normalize.ts` (X-04) | Automerge marks (span formatting) do not model `=`/`#` runs typed as text | KEEP (spec HW-1…) | — | — |
| 13 | `store/merge.ts` `fileWinsMerge` (30-line diff3 where the file wins) | `node-diff3` 4.0.0 (MIT, 2026-11) `diff3Merge` | KEEP | the real three-way merge is Automerge's own (`changeAt` at the sync point, then merge); this is only the « Garder ma version » overlay, smaller than an adapter | — |
| 14 | `GoStorageAdapter.ts`, `store/protocol.ts`, `tree.ts` | automerge-repo IndexedDB/NodeFS adapters | KEEP (ADR 0020: storage lives in Go) | — | — |
| 15 | `net/simnet.ts` (test network with Go enforcement and partitions) | automerge-repo `MessageChannelNetworkAdapter` / dummy adapters | KEEP | they have no attestations, revocation or partitions | — |
| 16 | `store/names.ts` (Go path rules ported, shared vectors) | none (Go side is the owner) | KEEP (coherence §7, « Nom et chemin valides ») | — | — |
| 17 | `perf/native*.ts` (task hooks, frame timing on WebKitGTK) | Long Animation Frames, Event Timing | KEEP | not in WebKit/Safari (caniuse, WebKit bug 270913) | — |
| 18 | i18n: `messageformat` 4 + `isolatingString` (strips embeddings, UAX #9) + pseudo-locales on the MF2 AST | `messageformat` `bidiIsolation` (isolates, does not strip); `pseudo-localization` 3.1.3 (string-level) | KEEP | the library is already used; string-level pseudo-localization would break placeholders | — |
| 19 | `ux/checks.ts` (WCAG contrast with alpha compositing, boxes) | axe-core (already a dev dep via `@axe-core/playwright`) | KEEP | axe reports text contrast but leaves composited backgrounds « incomplete » and does not cover non-text contrast (1.4.11) | — |
| 20 | `ui/banners/banners.svelte.ts`, `syncIndicator.ts`, `store/syncPoint.ts` (cyrb53 fingerprint), workspace files/open requests | none fitting: spec-bound state machines (L-8, SI1 TLA+ model) and local, non-adversarial fingerprint | KEEP | — | — |

## Notes

- **Where homemade is justified.** Most of the webview is protocol-bound (Byzantine peers, signed heads, admitted
  set, shared Go vectors) or budget-bound (ADR 0028). No off-the-shelf automerge-repo adapter, grid or search panel
  carries those guarantees; replacing them would move the proof, not remove it.
- **Where it is not.** The real gains are (a) dead dependencies, (b) the diff stack: three hand-written diffs
  (`words.ts` Myers, `merge.ts` LCS + patience, `csvdiff.ts`) and two tokenizations of « word », with a concrete CJK
  defect, and (c) two CSV parsers that must agree. (b) and (c) are also coherence §7 items (one owner per notion);
  they belong to a coherence block (COH1a/COH1b area) with a gate: DIF and K5 vectors unchanged or re-justified,
  paired performance runs for #3 and #4.
- **Not claimed.** jsdiff bundle delta and Myers speed-up on our files were not measured here; #3 is a hypothesis to
  prove with paired runs before adoption. The CJK defect in #2 was checked by running the tokenizer regex in Node:
  `我们今天去公园散步` and `ฉันไปโรงเรียน` each come out as one token; a failing DIF test comes first.

## Sources

- jsdiff: https://github.com/kpdecker/jsdiff, release notes (intlSegmenter fixes 8.0.3/8.0.4)
  https://fastly.jsdelivr.net/npm/diff@8.0.3/release-notes.md; npm `diff` 9.0.0 (BSD-3-Clause).
- `@codemirror/merge` diff options (`scanLimit`, `timeout`, `precise`): https://npmjs.com/package/@codemirror/merge,
  https://cdn.jsdelivr.net/npm/@codemirror/merge@6.12.1/CHANGELOG.md
- node-diff3: https://github.com/bhousel/node-diff3 (npm 4.0.0, MIT).
- Automerge monthly notes (Keyhive ARK alpha, automerge-repo 2.6 alphas, author provenance):
  https://automerge.org/blog/2026-july/, https://automerge.org/blog/2026-august/; Keyhive:
  https://www.inkandswitch.com/project/keyhive/
- automerge-codemirror: https://github.com/automerge/automerge-codemirror (npm 0.2.0, MIT).
- SVAR grid: https://svar.dev/svelte/datagrid/; TanStack Virtual (Svelte):
  https://tanstack.com/table/latest/docs/framework/svelte/guide/virtualization.md; RevoGrid in ADR 0026.
- re2js: https://github.com/le0pard/re2js (npm 2.10.0, MIT).
- Long Animation Frames support: https://caniuse.com/wf-long-animation-frames, https://bugs.webkit.org/show_bug.cgi?id=270913;
  Event Timing position request:
  https://lists.webkit.org/archives/list/webkit-dev@lists.webkit.org/thread/PVTRQKAZIF4EOZPRC6OCCASRJ6DFWAK4
- pseudo-localization: npm 3.1.3 (MIT). Papa Parse: https://www.papaparse.com (ADR 0026).
