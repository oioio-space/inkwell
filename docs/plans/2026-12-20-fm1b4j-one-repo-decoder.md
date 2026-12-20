# FM1b-4j — one decoder of peer repo messages, the protocol module's

Tier: **complete** (bytes from a peer, §3). Born in FM1b-4f4 (`docs/plans/2026-12-17-fm1b4f4-admission-bounds.md`
§3.5); takes over findings 3 and 9 of `docs/reviews/2026-11-14-ultrareview-admission-invite.md` (block AD1, whose
row keeps findings 4, 8 and 10). Base: main 3e35b240. Gates: `gates/FM1b-4j1.toml`, `gates/FM1b-4j2.toml` (to freeze).
Status: draft, for the integrator and the cross-family review of the spec and the gates before the freeze. Every
fact in §0 is read from the code (file:line on 3e35b240); the M-items are replayed as red tests before the freeze
(the machine was busy, nothing was run for this draft).

## 0. Measured before design

**Two decoders of one schema.** Production calls only the app's copy: `parsePeerMessage`
(`frontend/src/net/admission.ts:139-210`, with `admitEphemeral` :95-134, `presenceValue` :78-91, and the `__present`
reader `parseWire`, `frontend/src/present/wire.ts:57-99`), from one site, `WailsNetworkAdapter.ts:577`. The reference
`decodeRepoMessage` (`frontend/packages/protocol/src/repo.ts:159-270`) and its Go twin `repo.Decode`
(`protocol/repo/message.go:68-296`) run only in conformance (`protocol/conformance/reference.go:213`,
`frontend/packages/protocol/reference.ts:406`). A third decoder lives in the vector generator
(`protocol/cmd/repo-vectors/main.cjs:85-170`). Go transports these bytes opaquely (ADR 0011); no Go app code decodes them.

| # | Point | App copy | Reference (TS = Go) | Vector today |
|---|---|---|---|---|
| D1 | presence channel `file` | accepted, `validFilePath` (admission.ts:43-48, :82-83) | refused: `channel` knows `name`, `anchor`, `head` (repo.ts:102-106, message.go:257-271); CDDL `snapshot-state` closed | none |
| D2 | snapshot keys | up to the four known | ≤ 3 (repo.ts:117, message.go:282) | none |
| D3 | snapshot with one bad key | key dropped, map **re-encoded** with `encodeCBOR`, rewritten bytes forwarded (:116-130) | message refused, as spec §1 (table « clé ou valeur d'une map CBOR fermée → message jeté ») says | none |
| D4 | `name` | ≤ 128 UTF-16 units, no `\p{Cc}\p{Cf}\p{Cs}` (:30-36) | ≤ 128 UTF-8 bytes, no character rule | `presence-update` |
| D5 | `anchor`, `head` | ≤ 64 UTF-16 units | ≤ 64 UTF-8 bytes | — |
| D6 | key beside `__presence` | accepted (:104, no count) | refused (repo.ts:248) | `presence-extra-key` |
| D7 | `__present` maps | open: `parseWire` ignores extra keys | closed (`hasKeys`, repo.ts:125-157) | `present-extra-key` |
| D8 | must-understand `!` keys (N14), outer and inner | not checked | refused (repo.ts:94-100, :161, :246) | `compat-critical-key`, `presence-inner-critical` |
| D9 | `documentId` | any string of 1-64 UTF-16 units (:76, :175) | base58, 1-64 (repo.ts:194) | — |
| D10 | undecided (AH-1) | `sync`, `request`, `doc-unavailable` **and `history-page`** held (:178 excludes only `ephemeral`) | no notion: not admitted = refused; spec AH-1 names three types | none |
| D11 | `history-page` | array ≤ 256, `last` boolean (:182-187) | each change a bstr ≥ 1 byte; an empty page must be last (repo.ts:215-230) | `history-page-*` |
| D12 | `history-request` | refused as invalid (:170-172) | decoded (repo.ts:199-213) | `history-request-*` |
| D13 | unknown `type` | invalid (« invalid peer message ») | ignored, no sanction (N14) | `compat-unknown-type` |
| D14 | a `__proto__` key | whole message refused (`plain`, :63-69) | an ordinary own key (cbor.ts:98-99), ignored in an open map | — |
| D15 | failure | returns `undefined`, never throws | throws `InvalidRepoMessage` | — |

Equal since FM1b-4f4: the handshake (both call `parseDocumentUrl`). Not codec, stays in the adapter: `announced`
(§9.3 epochs), the budgets (`Admission.ephemeral`, :348-357), the hold (AH-3). The app's other callers of
`parsePeerMessage` are tests (`admission.test.ts`, `admission-memory.test.ts`, `admission.fm1b4f4.test.ts`);
`validFilePath` is also the sender's guard (`App.svelte:37`, `:393`).

**Who sends `file`, and what for.** Every inkwell presence carries it in its initial state, so in **every snapshot**:
the root's presence (`App.svelte:385-417`, `{name, file: path}`, K1 « where each person is », read by
`workspace.hearNames` → `peerFiles` → `PeopleDialog.svelte:131`), the text editor (`editor/presence.ts:31-32`) and the
sheet (`ui/sheet/presence.ts:29-30`), which also use it to skip cursors of a person on another file
(`editor/presence.ts:53`, `ui/sheet/presence.ts:51`). automerge-repo 2.5.6 sends the whole local state in a snapshot
(`dist/presence/Presence.js` `broadcastLocalState`, :167-170), so with the cursors it holds four keys. Consequence:
**the protocol's own reference refuses every presence snapshot inkwell sends** (D1, D2); folding the app onto it
unchanged would hide every person's name and place from anyone who joins after them (only later `update`s pass).
The channel came with lot L2 (d42a73e9, 2026-11-03) and ED1; AD1's disposition (2026-11-14) already decided that it
enters the public spec, which never happened.

**Defects of the app copy itself** (beyond the divergence):

- **E1 an oversized path hides the whole person.** `file` may be 1024 bytes but `data` ≤ 1024: with `name` 128, `anchor`
  and `head` 64, the snapshot exceeds the bound from a path of 704 bytes (CBOR arithmetic: 321 + path bytes); both
  decoders then refuse it, name included (`admission.test.ts:144` encodes this).
- **E2 a name with a zero-width joiner is refused** (M2 to replay). `setName` (`workspace.svelte.ts:1578`) only trims
  and cuts at 40 units; U+200D (ZWJ, in every emoji sequence such as « 👩‍💻 ») is `Cf`, so peers drop her `update`
  and strip her name from snapshots: she shows nameless.
- **E3 `\p{Cf}` depends on the engine's Unicode version** (WebKitGTK, Chromium, Node and Go each ship their own
  tables): one name can be valid for one peer and not another, a parser differential by construction.
- **E4 the place of an unshared file leaks** (M4 to replay): the root presence announces `file.path` for any file
  shown, an excluded (opted-out) one included; its name reaches every peer.

**Why step-3 vectors need `INKWELL_PROTOCOL_STEP=3` in TypeScript.** Two sources for one number: Go defaults to
`CurrentStep = 3` (`protocol/conformance/conformance.go:17-28`), the TS runner to 1
(`frontend/packages/protocol/conformance.test.ts:17`, and an empty value gives 0); finding 9 of the 2026-11-14 review,
never fixed. At step 3 the TS `reference()` (`reference.ts:452-575`) has no entry for 21 decoders; seven of them are
`enforce: step-3`, so 68 vectors fail « unsupported » (counted on the corpus, scope `transport` excluded):
`fingerprint_entry` 18, `fingerprint_indices` 6, `fingerprint_v2` 4, `fingerprint_wordlist` 1 (29, implemented in TS
but in a separate runner, `fingerprint.test.ts`), and `attestation_v2+verify` 17, `trust_op_v3+verify` 16,
`trust_list` 6 (39, Go-only reference, `reference.go:46-48`). Blocks worked around it file by file:
`blobnode.test.ts:39` pins step 3, `url.test.ts:47` runs « whatever INKWELL_PROTOCOL_STEP says », FM1b-4f4's A1/A2
bind the handshake vectors directly. Effect: the 50 `repo_message` vectors (all `step-3`) bind TS only at the
caller's choice, ADR 0034 P-VEC (« tous les vecteurs dont `enforce` ≤ étape courante passent en Go **et** en
TypeScript ») is silently broken, and no vector ever ran through the app's copy. Root cause, one: the step and the
decoder registry are not single-sourced, so « unsupported » hides behind a lower default instead of failing.

M-items, replayed red before the freeze: **M1** the snapshot automerge-repo encodes for `{name: "Alice", file:
"main.typ"}` through `decodeRepoMessage` → refused (`__presence`); **M2** E2 through the adapter; **M3** cost of a
refusal that throws (D15) on FE1's 50 000 invented ids (`admission.test.ts:258`), paired and interleaved with today's
copy; **M4** E4 with an opted-out file; **M5** whether a per-document presence ever carries a `file` other than that
document's own path.

## 1. Spec decision: presence gains `file`, as a node id (spec §9.5, CDDL, French, before the code)

Dropping the channel would remove K1 (the people list's place, ED1-K1e) and the sheet's cursor filter: not an option.
Two ways to add it:

| | **A. `file` = the G node id of the file shown (recommended)** | B. `file` = its project path |
|---|---|---|
| Wire rule | the node-id grammar the protocol already owns (§4.10, `fileids.ts`), fixed small size | a path grammar the spec does not own (§4.10 defers to Go's `internal/project/names.go`) |
| Size (E1) | snapshot ≤ about 400 bytes whatever the path | needs a bound ≤ 640 bytes and the sender to omit longer paths |
| Unicode (E3) | ASCII, no table | NFC and hidden characters: version-dependent tables |
| Privacy (E4) | an unshared file has no node: nothing announced | announces any path shown |
| Rename | the place follows the node | stale until re-announced |
| Cost | senders look up the node id, receivers resolve it through their G (`files.svelte.ts` index) | none beyond the bound |

Rules (to write in §9.5 and `repo.cddl`): `snapshot-state = { ? name, ? file, ? anchor, ? head }`, closed;
`channel-pair` gains `( channel: "file", value: node-id )`. **PF-1** `file` names the G node of the file the person
shows; absent = unknown (no longer « the entry »: the entry has its node, `mainNodeId`). **PF-2** a file without a node
is not announced. **PF-3** a receiver that does not know the node shows the person online without a place. **PF-4**
`name` holds no code point of the closed set H, listed in §9.5 as ranges (Cc; the bidirectional controls U+061C,
U+200E-200F, U+202A-202E, U+2066-2069; the other default-ignorable `Cf` of Unicode 16.0), **except ZWJ and ZWNJ**
(U+200C-200D, PRECIS CONTEXTJ); the sender applies the same predicate (exported by `@inkwell/protocol`) before it
announces, stripping H from the name it sends. **PF-5** a closed-map violation (unknown key, bad value) drops the
whole message (existing table, now also what the app does: D3 goes). Lengths stay UTF-8 bytes (D4, D5).

What the person sees: names and places as today for shared files, also for someone who joined later (fixed against
the reference); an emoji name shows (E2); a person on an unshared file appears online without its name (E4); after a
rename the place follows. Peers of an older build drop the new snapshots (pre-R1: no released build, protocol still a
draft; recorded, not mitigated).

**Owner or autonomous?** Autonomous: no item of the closed list (nothing irreversible or public — the protocol is a
draft before R1 —, no spending, no promised guarantee retired; E4 adds one). AD1's 2026-11-14 decision already put
`file` in the spec; this block picks its form. Recorded in `docs/autonomous-decisions.md`; option B stays the
fallback if the review finds a blocker in A (question Q1).

AH-1 is applied as written: `history-page` is not held (D10). The admission verdict moves into the protocol module
(below); `AdmissionHold.tla` is type-agnostic, so fewer held kinds are a subset of its behaviours (formal-modeler
confirms, no model change). Point 9 of `docs/protocol/README.md`: the decoder is stateless; its model is the parser
differential of ADR 0051, extended to the repo schema by a short new ADR (0051 is scoped to the URL grammar).

## 2. Design

**One core per language, two façades.** In `@inkwell/protocol` (`src/repo.ts`) and `protocol/repo`:

```ts
type Verdict = "admitted" | "refused" | "undecided";           // spec §9.4 step 2, AH-1
interface RepoContext { from: string; me: string; admitted: (id: string) => boolean; known?: boolean }
type RepoParse =
  | { kind: "message"; message: RepoMessage; undecided: boolean }
  | { kind: "ignored"; type: unknown }                           // N14
  | { kind: "invalid"; reason: RepoReason };                     // stable codes = the vectors' expect.reason
export function parseRepoMessage(bytes: Uint8Array, ctx: RepoContext): RepoParse; // never throws
export function decodeRepoMessage(...)                           // = parseRepoMessage, throws on "invalid" (API kept)
export function presenceName(s: string): string                  // PF-4 for senders
```

`admitted` becomes a predicate (the app's `admittedFn`, the scope); a `Set` caller passes `s.has`. Go mirrors it
(`Context.Admitted func(string) bool`, `Context.Known`, `Message.Undecided`, `Result.Reason`). `parseWire` is replaced
by the reference's typed `__present` reader (exported), `wire.ts` keeps the types and `MARKER`.

**The app.** `parsePeerMessage` shrinks to an adapter: `announced` check, then `parseRepoMessage`, then the
`Handshake` shape; `presenceValue`, `admitEphemeral`, `HIDDEN_CHAR`, `validPresenceName`, `validFilePath` (the
sender's guard becomes « has a node id ») and the re-encoding go, so `encodeCBOR` leaves the receive path (AD1 finding
8 no longer reachable from a peer). `#drop` reasons become the reference's codes, plus `ignored` (D13) and
`history-request not served` (D12: nothing answers one today, the app only sends them, `WailsNetworkAdapter.ts:855`;
→ question Q3). Senders: `App.svelte`, `editor/presence.ts`, `ui/sheet/presence.ts` announce the node id; receivers
(`hearNames`, the sheet and editor filters) compare node ids and resolve paths through the index.

**Conformance, single-sourced.** `protocol/vectors/step.json` (`{"current_step": 3}`) is the one step: Go keeps the
`CurrentStep` constant and a test asserts it equals the file; TS reads the file; both parse `INKWELL_PROTOCOL_STEP`
alike (empty or malformed → current step). `reference.ts` becomes a `decoder → check` table run by the one runner; the
fingerprint checks move into it from `fingerprint.test.ts`; the per-file pins (`blobnode.test.ts:39`, `url.test.ts:47`)
go. A completeness test: every decoder of the corpus (non-`transport`) has an entry or sits in `PENDING_TS`, a ledger
of `{decoder, block}`; an entry whose decoder is gone from the corpus or now implemented fails (the WebKit test262
staleness trap, both ways). The ledger holds the three hybrid decoders → FM1b-4j3, so everything else binds TS at
step 3 now: strictly stronger than today.

**Split** (gate caps, §4): **FM1b-4j1** spec, CDDL, vectors, both references, step source, registry and ledger (the
app keeps its copy, main stays green: the app still accepts what it sends); **FM1b-4j2** the app folded, senders and
receivers on node ids, e2e and netsim; **FM1b-4j3** (standard, test code only) the 39 hybrid vectors in the TS
reference from the spec text, as PQ1d2c4a did for the fingerprint, ledger emptied.

## 3. Tier: complete

Every byte here comes from a peer and decides what reaches the `Repo` and the screen (`docs/engineering-principles.md`
§ 0); D3 forwards bytes the app wrote itself; D10 changes what is held under AH-3's reset bound.

## 4. Proof (rule 16: the cheapest layer that holds each class), red first

- **Vectors** (`protocol/cmd/repo-vectors/main.cjs`, its own decoder as oracle; `enforce: step-3`): `presence-file-*`
  (update, four-key snapshot accepted; a path, a 33-byte id, five keys refused), `presence-name-*` (128 and 129 bytes,
  U+202E refused, ZWJ accepted, one vector per range edge of H), `presence-bad-key-whole` (PF-5),
  `undecided-{sync,request,doc-unavailable}` accepted with `expect.undecided`, `undecided-{ephemeral,history-page}`
  refused, `history-page`/`present` near-misses of D7 and D11, the M1 snapshot bytes. Red: Go's runner at step 3.
- **TS** `frontend/packages/protocol/repo.fm1b4j.test.ts`: **FM1b4j-S1** step from `step.json`, empty env → current
  (red: 0); **-R1** registry completeness and ledger staleness (red: 21 missing); **-N1** `presenceName` strips H only;
  **-P1** fast-check, seeds 1-6: `parseRepoMessage` never throws, verdict = `decodeRepoMessage`'s.
- **App** `frontend/src/net/admission.fm1b4j.test.ts`: **FM1b4j-A0** M1 through today's reference (red: refused);
  **-A1** the adapter delivers exactly what the reference accepts, holds exactly its `undecided`, generated messages of
  every type, seeds 1-6 (red on D3, D6-D11, D14); **-A2** delivered ephemeral bytes are the received bytes (red: D3);
  **-A3** M2's emoji name reaches the people list; **-A4** M4's opted-out file announces nothing (FM1b-4j2).
- **Go** `protocol/repo`: `TestPresenceFile`, `TestPresenceNameSet`, `TestUndecided`; `FuzzRepoMessage` seeded with the
  new vectors; gremlins `protocol/repo` and `protocol/conformance` ≥ 95 % (« fini » step 5).
- **Mutants** (catalogues through `scripts/code_mutants.py` and `scripts/go_mutants.py`, each killed by its named
  test): `file` channel dropped, five keys allowed, ZWJ refused, H range edge off by one, `history-page` undecided,
  ephemeral undecided, bad key filtered instead of refused, TS step default back to 1, a registry entry removed, the
  adapter calling a local decoder (also refused by Biome `noRestrictedImports` of `decodeCBOR` in `src/net`).
- **E2E** (FM1b-4j2): ED1-K1e (`e2e/ed1.spec.ts:136`), `remote-caret.spec.ts`, `sheet.spec.ts` presence, `present.spec.ts`
  unchanged and green; the netsim scenario of synchronization (`e2e:netsim:impaired`), the adapter being on its path.
- **Structure**: no `presenceValue`, `admitEphemeral`, `HIDDEN_CHAR`, `parseWire` body in the app; one step source;
  §9.5 and `repo.cddl` carry PF-1..PF-5; `CHANGES.md` entry; ADR present.

Gate sketches (caps to measure on the base before the freeze, idle machine; a measure past half its cap splits):
FM1b-4j1: structure 60 + vectors-regen 240 + go-protocol 320 + go-fuzz 120 + vitest-protocol 240 + code-mutants 400
+ go-mutants 480 + types 120 + inventory 60 + simplify-report 20 = 2 060 s ≤ 2 700 s (max_minutes 45). FM1b-4j2:
structure 60 + vitest-net 300 + types 120 + code-mutants 300 + e2e-presence 600 + netsim 900 + inventory 60 +
simplify-report 20 = 2 360 s ≤ 2 700 s. Old mutants whose anchors move (`admission.ts`, FM1b-4f4 A-catalogue)
re-pointed or retired with their reason in `SIMPLIFY.md`; Opus replays against the new suite those the old tests killed.

## 5. Out of scope

AD1 findings 4 (per-author quota), 8 (`encodeCBOR` and `undefined`; off the receive path after FM1b-4j2), 10
(duplicated helpers); answering `history-request` (Q3); GREASE of unknown presence keys; a project-path grammar in the
spec (→ COH1a); the presence budget (OB-3).

## 6. Questions for the review

- **Q1** A over B: is a node id always at hand for the file shown (a variant, a file mid-publication)? M5 decides
  whether per-document presences need `file` at all.
  *Answer (read from the code on 3e35b240, 2026-12-20): derivable for every file that has a node, not a blocker.*
  K1's `file.node` (`workspace/current.ts:15`, filled from `FileDocs.nodeAt`, `workspace.svelte.ts:326`) covers
  today only bound text documents (`files.svelte.ts:1027-1029` walks `#bound`); FM1b-4j2 widens it, no new state:
  - entry `main.typ`: never in `#bound` (`#tree` writes it apart, `files.svelte.ts:2888`); its node is
    `mainNodeId(rootUrl)` (`store/genesis.ts:149`, spec §4.10), pure from the root URL;
  - variant: `#variants` is keyed by the path of the file it was forked from (`workspace.svelte.ts:292-302`) and
    `currentFile` keeps that path (`current.ts:71-75`): the file's own node, PF-1;
  - binary file: `nodeAt` misses it, but `#blobByPath` holds its placed node (`files.svelte.ts:3042`, `Placed.node.id`);
  - sheet view: a bound text document (`ui/sheet/Sheet.svelte:166` passes its path): `nodeAt` already answers;
  - mid-publication (`#opened`, `files.svelte.ts:414-426`; its `genesis.nodeId` exists, `store/genesis.ts:90`, before
    the node is written to G): PF-2, nothing announced until `#bind` (`files.svelte.ts:2703`), then announced —
    the person shows online without a place for the publication's duration; acceptable (the sender must not announce
    `genesis.nodeId` early: a peer would resolve nothing, PF-3);
  - opted-out, refused, too big, over a bound (FD-8): no node, nothing announced — the E4 fix, intended.
  Spec: §9.5 PF-1, PF-2. Vectors: `docs/plans/drafts/fm1b4j1/vectors.md` (draft until the code, rule « freeze keeps
  main green »).
- **Q2** H as a pinned list (Unicode 16.0) versus « default-ignorable minus join controls » computed per engine: the
  plan pins it (E3); the cost is a table to bump by hand.
- **Q3** Which block owns serving `history-request` (rule H is only half-implemented)? To inscribe in PROGRESS.

## 7. Sources

- Parser differentials (LangSec): Momot et al., « The Seven Turrets of Babel », IEEE SecDev 2016,
  https://ieeexplore.ieee.org/document/7839788 ; ADR 0051 (this repo) for the differential as the executable model.
- Generating decoders from CDDL, rejected for now: zcbor (C only, https://github.com/NordicSemiconductor/zcbor),
  cddl-codegen (Rust/WASM, https://github.com/dcSpark/cddl-codegen), cddl2ts (types, no validation,
  https://npmjs.com/package/cddl2ts), cddlc (Go, « do not use in production », https://github.com/HannesKimara/cddlc),
  draft-jod-cbor-codegen (individual draft, https://datatracker.ietf.org/doc/draft-jod-cbor-codegen/). No maintained
  generator emits validating TS and Go. Also rejected: running Go's `protocol/repo` in the webview as WASM (one
  binary, but a JS↔WASM copy per message, a CSP `wasm-unsafe-eval`, and the loss of the second independent
  implementation that P-VEC and the differential rely on). Kept: two hand-written references plus the generator's
  oracle, the vectors as the shared schema artefact.
- PRECIS: RFC 8264 FreeformClass (§4.3, §9.8, §9.12, §9.13: controls and default-ignorable disallowed, join controls
  contextual), https://www.rfc-editor.org/rfc/rfc8264.html ; RFC 8266 nicknames, https://www.rfc-editor.org/rfc/rfc8266.html
  (adopted for H; NFKC and width mapping not adopted: display only, and version-dependent).
- Bidirectional spoofing: Trojan Source, CVE-2021-42574, https://trojansource.codes/
- `\p{…}` follows the engine's Unicode version: MDN, https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Regular_Expressions/Unicode_property_escapes ;
  Can I Unicode, https://mathiasbynens.github.io/caniunicode
- Known-failure ledgers and their staleness: WebKit test262 expectations,
  https://webkit.googlesource.com/WebKit/+/a2b35bb639b81f534190e4bd2c49738ff2186238/Tools/Scripts/test262/test262-expectations.yaml ,
  https://bugs.webkit.org/show_bug.cgi?id=202429
- automerge-repo 2.5.6 presence wire: `node_modules/@automerge/automerge-repo/dist/presence/Presence.js` (snapshot =
  whole local state).
