# FM1b-4j1 — repo vectors (draft, step 1, 2026-12-20; revised after Codex pre-freeze round 1)

Spec: §9.5 (presence messages closed, PF-1 to PF-5, the set H, the reason table of PF-5), §9.4 AH-1, §9.2.3; CDDL
`cddl/repo.cddl` (`heartbeat`, `goodbye`, `update`, `snapshot`, `snapshot-state` closed; `node-id`). H's normative
list: `protocol/testdata/presence-h.json` (generator `protocol/cmd/presence-h/main.py`, Unicode 16.0.0, 20 ranges,
4 235 code points; SHA-256 of the JSON `820c491db36e436dec493d8d5bd5ffaae7ea5e535a678e6f8a05c8d3c8dce4d8`; U+FE0E and
U+FE0F kept out of H by the integrator's decision of 2026-12-20). ADR 0052. Plan: `docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md` §4.

## 0. Where they live

Memory rule « freeze keeps main green »: today's Go reference refuses every `file` case, keeps presence messages
open and knows no `known` context, so these cases would turn `TestCorpus` red at step 3 on main. The freeze commit
leaves `protocol/vectors/repo.json` and `protocol/cmd/repo-vectors/main.cjs` untouched; these tables are the frozen
content. At the code step the generator gets them (never JSON by hand): decoder `repo_message`, `status:
"proposed"`, `enforce: "step-3"`, built with the generator's `add`, `eph` and `base` helpers; the gate's
`vectors-match-draft` pins the generated ids, verdicts and `expect` (reasons included) to these tables.
`presence-h.json` sits in `protocol/testdata/` (as `limits.json`), not in `protocol/vectors/`: both corpus loaders
read every `*.json` there as a vector file, and the TS one fails on a file without `vectors`.

Generator changes the cases need (its decoder is the oracle, rewritten from §9.5, not from the Go code):

- `presence()`: the four messages closed (`heartbeat`/`goodbye` = `{type}`, `update` = `{type, channel, value}`,
  `snapshot` = `{type, state}`); `state` closed over `name`, `file`, `anchor`, `head`; `file` matches
  `/^[0-9a-f]{32}$/`; `name` ≤ 128 UTF-8 bytes, no code point of H; it throws the PF-5 reason, first applicable in the
  table's order, then values in the order `name`, `file`, `anchor`, `head`.
- H: read from `protocol/testdata/presence-h.json` (`ranges`), tested by code point
  (`for (const c of s) c.codePointAt(0)`), never by `\p{…}`. The H edge vectors of § 3 are **generated from the
  list** (every range's endpoints, and both neighbours not in H), not typed.
- context: an optional `known` (boolean, default `true`); when `known === false` and the document is not admitted,
  `sync`, `request` and `doc-unavailable` are accepted with `expect.undecided = true` (AH-1), every other type is
  refused « document not in the admitted set ». The vector's `context` copies `known` only when it is set, so the 50
  existing vectors keep their bytes and context.
- own keys only: `__proto__` built with `JSON.parse('{"__proto__": …}')` (an object literal sets the prototype).

**Exhaustive H tests (gate checks them, not vectors).** Both implementations' unit tests iterate **every** code point
0..0x10FFFF (surrogates U+D800-DFFF skipped: not valid in UTF-8 text) and assert that their predicate equals
membership in `presence-h.json`'s ranges: Go `protocol/repo` `TestPresenceNameSetAll`, TS
`frontend/packages/protocol/repo.fm1b4j.test.ts` `FM1b4j-N2`. A test also re-runs `main.py` on the archived UCD files
and compares its output with the committed JSON when the files are present (`~/inkwell-archive/unicode-16.0.0/`,
SHA-256 `39d35161f2954497f69e08bdb9e701493f476a3d30222de20028feda36c1dabd` for `DerivedCoreProperties-16.0.0.txt`,
`ff58e5823bd095166564a006e47d111130813dcf8bf234ef79fa51a870edb48f` for `UnicodeData-16.0.0.txt`).

Constants: `N = "0123456789abcdef0123456789abcdef"` (the node of the G9 vectors), `ctx` as today (`admitted:
[DOCID]`), `eph(payload)` as today (sessionId `s1`, count 1). `snap(state)` = `eph({__presence: {type: "snapshot",
state}})`; `upd(ch, v)` = `eph({__presence: {type: "update", channel: ch, value: v}})`; `pres(p)` =
`eph({__presence: p})`. « accept » expects the usual `ephemeral` fields (sessionId, count, data_len).

## 1. `file` (PF-1, PF-2) — 12

| id | input | verdict | reason |
|---|---|---|---|
| presence-file-update | `upd("file", N)` | accept | — |
| presence-file-snapshot | `snap({name: "Béa", file: N, anchor: "12", head: "12"})` (four keys) | accept | — |
| presence-file-snapshot-max | `snap({name: "x"×128, file: N, anchor: "a"×64, head: "h"×64})` (data_len 352) | accept | — |
| presence-file-path | `upd("file", "main.typ")` | reject | `presence.file` |
| presence-file-snapshot-path | `snap({name: "Alice", file: "main.typ"})` (M1's state) | reject | `presence.file` |
| presence-file-m1-cborx | M1: `data` = automerge-repo 2.5.6's own encoding (`cbor-x`, `tagUint8Array: false, useRecords: false`) of `{__presence: {type: "snapshot", state: {name: "Alice", file: "main.typ"}}}` | reject | `presence.file` |
| presence-file-m1-node | same encoder, `file: N` | accept | — |
| presence-file-31 | `upd("file", N.slice(1))` | reject | `presence.file` |
| presence-file-33 | `upd("file", N + "0")` | reject | `presence.file` |
| presence-file-upper | `upd("file", N.toUpperCase())` | reject | `presence.file` |
| presence-file-empty | `upd("file", "")` | reject | `presence.file` |
| presence-file-not-text | `upd("file", Uint8Array(16))` | reject | `presence.file` |

## 2. Closed presence maps (PF-5, CDDL) — 17

| id | input | verdict | reason |
|---|---|---|---|
| presence-heartbeat-extra-key | `pres({type: "heartbeat", x: 1})` | reject | `presence.key` |
| presence-goodbye-extra-key | `pres({type: "goodbye", x: 1})` | reject | `presence.key` |
| presence-update-extra-key | `pres({type: "update", channel: "name", value: "Béa", x: 1})` | reject | `presence.key` |
| presence-snapshot-extra-key | `pres({type: "snapshot", state: {name: "Béa"}, x: 1})` | reject | `presence.key` |
| presence-snapshot-five-keys | four keys of `presence-file-snapshot` + `x: "1"` in `state` | reject | `presence.key` |
| presence-snapshot-unknown-key | `snap({name: "Béa", x: "1"})` (one bad key: the whole message, never the key) | reject | `presence.key` |
| presence-snapshot-proto-key | `snap(JSON.parse('{"name":"Béa","__proto__":"x"}'))` | reject | `presence.key` |
| presence-snapshot-critical | `snap({name: "Béa", "!x": 1})` | reject | unknown must-understand key (inner payload) |
| presence-snapshot-empty | `snap({})` | accept | — |
| presence-snapshot-no-state | `pres({type: "snapshot"})` | reject | `presence.state` |
| presence-snapshot-state-array | `pres({type: "snapshot", state: []})` | reject | `presence.state` |
| presence-type-unknown | `pres({type: "cursor"})` | reject | `presence.type` |
| presence-type-absent | `pres({channel: "name", value: "Béa"})` | reject | `presence.type` |
| presence-update-unknown-channel | `upd("cursor", "1")` | reject | `presence.channel` |
| presence-update-no-value | `pres({type: "update", channel: "name"})` | reject | `presence.name` |
| presence-anchor-65 | `upd("anchor", "a"×65)` | reject | `presence.anchor` |
| presence-head-not-text | `snap({head: 12})` | reject | `presence.head` |

Plus one outside presence: **proto-key-ignored** — `sync` with an own key `__proto__: 1` (open map): accept, as
`sync` (key ignored, D14). Counted in § 5.

## 3. `name` (PF-4, UTF-8 lengths) — 13 + 72 generated

All are `upd("name", s)` unless said.

| id | `s` | bytes / UTF-16 units | verdict | reason |
|---|---|---|---|---|
| presence-name-128-ascii | `"x"×128` | 128 / 128 | accept | — |
| presence-name-129-ascii | `"x"×129` | 129 / 129 | reject | `presence.name.len` |
| presence-name-128-emoji | `"😀"×32` | 128 / 64 | accept | — |
| presence-name-129-euro | `"€"×43` | 129 / 43 | reject | `presence.name.len` (the app's UTF-16 count accepted it) |
| presence-name-128-euro-split | `"€"×42 + "xx"` | 128 / 44 | accept | — |
| presence-name-empty | `""` | 0 | accept | — |
| presence-name-zwj | `"👩‍💻"` (U+1F469 U+200D U+1F4BB) | 11 | accept | — |
| presence-name-zwnj | `"می‌خواهم"` (U+200C inside) | — | accept | — |
| presence-name-vs16 | `"❤️"` (U+2764 U+FE0F, emoji presentation: kept out of H) | 6 | accept | — |
| presence-name-vs15 | `"❤︎"` (U+2764 U+FE0E, text presentation: kept out of H) | 6 | accept | — |
| presence-name-vs17 | `"a\u{E0100}b"` (variation selector supplement, « emoji smuggling ») | 6 | reject | `presence.name.h` |
| presence-name-rlo | `"a\u202Eb"` | — | reject | `presence.name.h` (Trojan Source) |
| presence-name-snapshot-h | `snap({name: "a\u200Bb", file: N})` | — | reject | `presence.name.h` (whole snapshot, PF-5) |

**Range edges of H, generated from `presence-h.json`** (`s = "a" + cp + "b"`): for every range `[lo, hi]`, `lo` and
`hi` refused, id `presence-name-h-<HEX>`, reason `presence.name.h`; `lo − 1` and `hi + 1` accepted when they are in
0..0x10FFFF, not surrogates and not in H, id `presence-name-ok-<HEX>`. On the 16.0.0 list that gives 33 refused and
39 accepted (72), which the gate recomputes from the JSON (U+FE0D is refused there, U+FE0E accepted); for the record:

- refused: 0000 001F 007F 009F 00AD 034F 061C 115F 1160 17B4 17B5 180B 180F 200B 200E 200F 202A 202E 2060 206F 3164
  FE00 FE0D FEFF FFA0 FFF0 FFF8 1BCA0 1BCA3 1D173 1D17A E0000 E0FFF;
- accepted: 0020 007E 00A0 00AC 00AE 034E 0350 061B 061D 115E 1161 17B3 17B6 180A 1810 200A 200C 200D 2010 2029
  202F 205F 2070 3163 3165 FDFF FE0E FEFE FF00 FF9F FFA1 FFEF FFF9 1BC9F 1BCA4 1D172 1D17B DFFFF E1000.

U+0000 is valid one-byte UTF-8 text in CBOR: the profile does not refuse it, H does.

## 4. Undecided (AH-1) and context — 8

Context `{from, me, admitted: [], known: false}` unless said.

| id | input | verdict | expect / reason |
|---|---|---|---|
| undecided-sync | `sync` | accept | as `sync` + `undecided: true` |
| undecided-request | `request` | accept | idem |
| undecided-doc-unavailable | `doc-unavailable` | accept | idem |
| undecided-ephemeral | `upd("name", "Béa")` | reject | document not in the admitted set |
| undecided-history-page | `history-page`, `changes: [CHANGE], last: true` | reject | idem (D10) |
| undecided-history-request | `history-request`, `have: [], max: 4194304` | reject | idem |
| undecided-known | `sync`, `known: true`, `admitted: []` | reject | idem (same as `not-admitted`) |
| undecided-admitted | `sync`, `known: false`, `admitted: [DOCID]` | accept | as `sync`, `undecided: false` |

## 5. `documentId` (D9) and other near-misses of the app copy — 7

| id | input | verdict | reason |
|---|---|---|---|
| doc-id-not-base58 | `sync` with `documentId: "0OIl"` (outside base58), context `admitted: ["0OIl"]` | reject | documentId |
| doc-id-65 | `documentId` of 65 base58 characters, admitted | reject | documentId |
| doc-id-64 | 64 base58 characters, admitted | accept | — |
| history-page-empty-change | `history-page`, `changes: [Uint8Array(0)], last: true` | reject | changes (D11) |
| history-page-not-bool | `last: 1` | reject | last |
| present-state-extra-key | `__present` state + `z: 0` (D7, a second closed map) | reject | `__present` |
| proto-key-ignored | `sync` + own key `__proto__: 1` | accept | — |

## 6. Count

12 + 17 + 13 + 72 + 8 + 7 = **129** new `repo_message` vectors, all `enforce: step-3` (the 72 H edges are generated
from `presence-h.json`). Red today: Go's `TestCorpus` at step 3 refuses the `file` and `known` cases and accepts the
extra keys of closed presence maps; TS binds them once the step source is single (FM1b4j-S1).
