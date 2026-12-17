# FM1b-4f4: one document-URL grammar, owned by the protocol module (2026-12-17)

Tier: **complete** (bytes from a peer; `docs/engineering-principles.md` § 0). Base: main 4fe43264. Row: PROGRESS
« FM1b-4f4 » (→ FM1b-4f4), residuals `gates/FM1b-4e/SIMPLIFY.md` (« `admission.ts:155` validates a peer's url with its
own length and validity test ») and `gates/FM1b-4e/REVIEW.md` (« `setRoot` parses its url without checking it
first »). Gate: `gates/FM1b-4f4.toml`; freeze record: `gates/FM1b-4f4/FREEZE.md`.

## 0. Place on the map (`docs/architecture/coherence.md` §7)

The notion is « document URL ». The map's « Limites » row already lists it as incoherent (« adresse de document bornée
à 80, 128, 255 et 512 », COH1a) and the COH1a plan (`docs/plans/2026-12-04-coh1a-core-owners.md` §1 « Document URL »,
slice **a7**, decision D2) names its owner: `ParseDocumentURL` in the protocol module, base58check as automerge-repo
does, vectors run by Go and TypeScript. a7 was never built. This block builds that owner and moves onto it **every
reader of a peer-written or root URL**; the only readers left to COH1a7 are the tree entries (webview → Go, a local
boundary: `internal/bridge/tree.go` `maxURL = 255`, `frontend/src/store/tree.ts` `MAX_URL = 255`), which then call the
same owner. The map gains a row « URL de document » (owner below; blocks FM1b-4f4, COH1a7).

## 1. Defect and root cause (proved on main 4fe43264)

### 1.1 Ten readers, six rules

| Reader | Input from | Accepts |
|---|---|---|
| spec `cddl/repo.cddl:109` `automerge-url`, §9.3, §16.2 | — | `automerge:` + 1–70 base58 chars, ≤ 80; prose « URL Automerge valide » |
| spec §4.6 (l. 413), CDDL comment of `document-id` | — | « bs58check de 16 octets » |
| Go reference `protocol/repo/message.go:18,232` | handshake | regex `{1,70}`, ≤ 80; no checksum |
| TS reference `frontend/packages/protocol/src/repo.ts` `URL` | handshake | same |
| vector generator `protocol/cmd/repo-vectors/main.cjs:79` | — | same |
| app `frontend/src/net/admission.ts:150-158` | peer handshake | ≤ 80 in all + `isValidAutomergeUrl`: `#heads` accepted, checksum checked, any payload length |
| app `frontend/src/net/scope.ts` `documentOf` (K5) | G nodes, `meta.variants` | document part ≤ 80, valid, id ≤ 64, heads ignored; heads part unbounded |
| app `scope.ts:118-128` `setRoot` | root | nothing (`parseAutomergeUrl` after the epoch, ids and counters are reset) |
| app `workspace.svelte.ts:928,980`, `ui/history/history.svelte.ts:507,705`, `workspace/observe.ts:31` | recorded root, pending join root, variant lists | `isValidAutomergeUrl`, no bound |
| Go app `internal/app/projects.go:11,86` `validRootURL` (`join.go:168,489`, `takeover.go:78`) | signed genesis `root_url` (from a peer, via the invitation), webview roots | `automerge:` + `[0-9A-Za-z]+`, ≤ 128, no checksum |

### 1.2 Measured (node 24, `@automerge/automerge-repo` 2.5.6, `bs58check` 3.0.1)

- `automerge:<16-byte id>#<32-byte head>` (76 characters) passes `admission.ts`; the CDDL and both references refuse it.
- An id of a 46- or 47-byte payload (68, 69 characters) passes `admission.ts` and both references; `documentOf` and
  `id()` (`admission.ts:71`, every `sync`/`request` names `documentId` ≤ 64) refuse it.
- `automerge:3QJmnh` (empty payload) is valid for automerge-repo, hence for `documentOf`.
- `automerge:2akvofn6bxdksK3uVG6qU6m9fyEP` (a Go test fixture) passes `validRootURL`; its checksum is wrong.
- A url whose `#` part is 16 000 / 64 000 characters costs 0.58 s / 9.3 s in `isValidAutomergeUrl` (base-x decode is
  quadratic); `documentOf` memoizes only urls ≤ 160 characters (`MAX_ID_URL_LENGTH`), so a longer one is decoded on
  every call.
- Every id an inkwell device produces is 16 bytes: automerge-repo `generateAutomergeUrl` (`Uuid.v4(null, new
  Uint8Array(16))`, `dist/AutomergeUrl.js`), `fileids.ts` (`derive(...)[:16]` for G and file documents), spec §4.6
  (a variant's `DocId`). Its bs58check has 21 to 28 characters (derived in §2, DU-1).

### 1.3 Consequences (code paths)

- **D1, `#heads` root (from the inviter's handshake).** `#announced` → `open(url)`: `indexGenesis(projectId, url)`
  derives G's main node id from the url string (`store/genesis.ts:149`, `fileids.ts:36`, `BLAKE3("inkwell/main-node/v1"
  ‖ RootURL)`), so the joiner's G differs from every other device's; `repo.find(url)` returns `handle.view(heads)`
  (`Repo.js:419`), a frozen view that becomes the workspace's handle; `Projects.SetRootURL` (`workspace.svelte.ts:1075`)
  and `CompleteJoin` (`join.go:489`) refuse `#`, so `#resumeJoin` retries every `JOIN_RETRY_MS` forever.
- **D2, long-id root.** Admitted as the root, but every message naming it is refused (`id()`, CDDL `document-id`): the
  root never syncs; the join waits forever.
- **D3, Go and the webview disagree on the same root.** A genesis `root_url` with a bad checksum or a non-16-byte id is
  recorded by Go (`newHeldJoin`, `validRootURL`) and refused by the webview (`isValidAutomergeUrl(pending.root)`); the
  webview then waits for the inviter's announced root, which `CompleteJoin` refuses (`url != rec.Root`,
  `errJoinRoot`): a livelock any writer of the genesis can cause.
- **D4, the references disagree with inkwell.** Both accept checksum-less and 65–70-character ids the app refuses, and
  refuse heads the app accepts; README « inkwell utilise lui-même ces paquets » is false for this field. The TS
  conformance test runs at `INKWELL_PROTOCOL_STEP=1` by default, so step-3 `repo.json` vectors bind nobody in TS.
- **D5, history.** It lists every variant `isValidAutomergeUrl` accepts, including those the admitted set never
  admits: a 15 s wait, then « missing ».
- **D6, CPU from a writer peer.** One G node (or `meta.variants` entry) `automerge:<id>#` + 64 000 base58 characters,
  well inside the change guard (16 MiB), costs ≈ 9 s of the webview's main thread per decode, and the index's
  reconciliation decodes it several times after every change (`fileIndex.ts:81,92,116`, `urlHistory.ts:102`,
  `scope.ts` `refreshIndex`/`refreshVariants`), on every device.
- Latent: `setRoot` resets the epoch, ids and counters before it parses; a throwing parse would leave an epoch with an
  empty set and a stale `#rootId`. Unreachable today (callers pre-validate); made impossible by the type (§3.3).

### 1.4 Root cause

The document URL has no single owner. Each reader re-derives the grammar from a different source (spec regex, spec
prose, automerge-repo, its own bound), the classic shotgun parser of LangSec, and the differences between them are
parser differentials (Momot et al.; Bratus et al.). K5 (ED1) made `documentOf` the one id parser for G nodes, but the
handshake, the root and Go kept theirs, and the spec states the id two ways (16 bytes in prose, 64/70 characters in
regexes). The fix is one grammar, written once in the spec, implemented once per language in the protocol module,
read by every reader: « parse, don't validate » (King, 2019), the parsed value carried to `setRoot` as a type.

## 2. The rule (spec change, new §9.2.4 « URL de document »; spec text in French)

- **DU-1, document URL.** `automerge:` followed by the base58 (Bitcoin alphabet) encoding of exactly 20 bytes `p ‖ c`,
  `p` the 16 bytes of the document id, `c` the first 4 bytes of SHA-256(SHA-256(`p`)), and nothing else. The encoded
  id is **21 to 28 characters**, so the whole URL is **31 to 38**, all ASCII. Its `documentId` is the part after
  `automerge:`. Canonical: base58 maps strings to byte strings one to one, so two DU-1 URLs name the same document iff
  they are equal. Bounds, derived exhaustively: each leading zero byte of `p ‖ c` gives one `1`, and the integer value
  of the rest fixes its digit count. For k = 0…15 leading zero bytes of `p` and each first nonzero byte b, the rest
  lies in [b·2^(8m), (b+1)·2^(8m)) with m = 19 − k; over all (k, b) the length is 21 to 28. The minimum 21 is reached
  for k = 14 and 15 (`p` = 15 zero bytes then 0x01: `1111111111111118k14cG`); the all-zero `p` has a fixed checksum
  and gives 22; the maximum 28 is reached by 16 × 0xff. Checked with `bs58check` 3.0.1.
- **DU-2, where `#` may follow.** A handshake's `projectUrl`, the genesis `root_url` taken as the root (§4.10), and a
  recorded root are DU-1 URLs exactly. A G node's `url` and a `meta.variants[].url` are a DU-1 URL, optionally followed
  by `#` and zero or more heads separated by `|`, each head the base58check of 32 bytes (a change hash); in all at
  most **160** characters, the length tested before any decoding; the heads name a version, never another document
  (K5), and admission ignores them.
- **DU-3, refusal.** A handshake whose `projectUrl` is not DU-1 is refused (§9.3, as today). A node or variant whose
  url is not DU-2 is ignored (ED-4, as today). A genesis whose `root_url` is not DU-1 names no root: the inviter's
  announcement binds (what Go's join already does for an invalid one). A recorded root that is not DU-1 is no root.
- **DU-4, one implementation.** The protocol module's parsers (Go `protocol.ParseDocumentURL`/`ParseNodeURL`, TS
  `parseDocumentUrl`/`parseNodeUrl` of `@inkwell/protocol`) are the reference; every reader calls them.

### 2.1 Why 16 bytes, not « id ≤ 64 characters »

(O1) compose the existing 64-character id bound into the URL: keeps a free parameter the spec contradicts (§4.6),
keeps `automerge:3QJmnh` (empty id) and 46-byte ids nobody produces. (O2, chosen) pin the 16 bytes the spec already
states and every producer uses: the URL becomes canonical and its length a consequence (≤ 38), which bounds every
decode. The message field `documentId` keeps its profile bound (≤ 64, CDDL `document-id`): membership in the admitted
set already limits it to parsed or derived 16-byte ids, and changing it would be a wire change with no defect behind
it. Rejected too: (O3) accept anything automerge-repo accepts (the grammar would widen silently on an upgrade: 2.6
adds `automerge:<id>/path#heads`, `RefUrl`); (O4) a new dependency `@scure/base` (`createBase58check`, audited at 1.0):
`bs58check` 3.0.1, which automerge-repo itself uses, is already in the lockfile.

### 2.2 Spec, vectors, limits (`docs/protocol/README.md`, ten points)

- `spec.md`: new §9.2.4 (DU-1 to DU-4, with the 160 bound and « length before decode » as a MUST); §9.3 `projectUrl`
  sentence → « une URL de document (DU-1) » (drop « ≤ 80 caractères »); §4.10 « racine » bullet → DU-3; §4.10.1 ED-4
  bullet « dont la partie document dépasse la longueur des URL de projet » → « qui n'est pas une URL de nœud (DU-2) »;
  §16.2 row « identifiants » → `| identifiants | PeerID, DocumentId ≤ 64 ; URL de document : 16 octets, 31 à 38 ;
  URL de nœud ≤ 160 | — | refus | — |`.
- `cddl/repo.cddl:109`: `automerge-url = tstr .regexp "automerge:[1-9A-HJ-NP-Za-km-z]{21,28}"   ; DU-1 (§9.2.4) :
  bs58check de 16 octets`. RFC 8610 §3.8.3 `.regexp` is XSD, anchored; the checksum is prose, as « valide » was.
- `protocol/limits.go` and `protocol/testdata/limits.json`: `DocumentIDPayloadBytes = 16`, `MinDocumentURLBytes = 31`,
  `MaxDocumentURLBytes = 38`, `MaxNodeURLBytes = 160` replace `MaxProjectURLBytes = 80` (same commit as the §16.2 row:
  `TestLimitsMatchSpecification`).
- `CHANGES.md`: « # Bloc FM1b-4f4 : une seule grammaire d'URL de document (2026-12-17) », a table Constat /
  Changement / Où (D1–D6 → DU-1–DU-4), and « Pas de modèle TLA+ ni Alloy : grammaire sans état ; modèle exécutable
  par différentiel de parseurs, ADR 0051 » (point 9).
  `inventaire.md` row « Messages automerge-repo » → « URL de document DU-1 ».
- Vectors, generated by Node from the text alone with `node:crypto` and its own base58 (an implementation independent
  of `bs58check` and of Go: § 0 item 3):
  - new `protocol/vectors/docurl.json`, decoder `document_url`, `context: {mode: "strict"|"node", url}`, `expect:
    {document_id}`, generator `protocol/cmd/repo-vectors/docurl.mjs` (pnpm script `vectors:docurl`; fixed bytes, the file written to
    stdout like `main.cjs`, so the gate regenerates and compares both), listed in
    `protocol/cmd/vectors/main_test.go` `notGenerated`. Strict accept: `docurl-min` (the shortest: 15 zero bytes then
    0x01, 21 characters), `docurl-zero` (16 zero bytes, 22), `docurl-max` (16 × 0xff, 28), `docurl-typical` (the
    `arrive` vector's root). Strict reject: `docurl-heads`,
    `docurl-empty-heads`, `docurl-bad-checksum`, `docurl-15-bytes`, `docurl-17-bytes`, `docurl-empty-payload`,
    `docurl-long-id` (47-byte payload), `docurl-not-base58` (`0`), `docurl-prefix-case` (`Automerge:`),
    `docurl-no-prefix`, `docurl-trailing-space`, `docurl-path` (`/text`, automerge-repo 2.6's form). Node accept:
    `nodeurl-bare`, `nodeurl-one-head` (ED1-K5b's form), `nodeurl-two-heads`, `nodeurl-empty-heads`. Node reject:
    `nodeurl-bad-head-checksum`, `nodeurl-head-31-bytes`, `nodeurl-over-160` (three valid heads, about 190 characters),
    `nodeurl-long-head` (`#` + 4 000 `z`), `nodeurl-bad-id`, `nodeurl-17-bytes`, `nodeurl-empty-head` (two valid heads around an empty
    one, `#h||h`).
  - `repo.json` (generator `main.cjs`, same independent check): `project-url-min` (accept), `project-url-heads`,
    `project-url-bad-checksum`, `project-url-17-bytes`, `project-url-long-id` (reject), each an `arrive` whose
    `projectUrl` is the URL of the same-named `docurl-*` case. The existing `arrive` stays.
  - Every vector `status: "proposed"`, `enforce: "step-3"` (Go's `conformance.CurrentStep`).
- Compatibility (point 7): draft 2.0.0-brouillon.11, no third-party implementation; refused URLs are ones no inkwell
  device produces. A device fed a D1 root before this block would announce it and see its handshakes refused: it was
  already broken (D1).

## 3. Design

### 3.1 The owner

**Go, `protocol/url.go` (package `protocol`, beside `ValidPeerID`):**

```go
// ParseDocumentURL returns the documentId of s when s is a DU-1 document URL (spec §9.2.4).
func ParseDocumentURL(s string) (id string, ok bool)
// ParseNodeURL returns the documentId of s when s is a DU-2 node URL; its heads are checked, then ignored.
func ParseNodeURL(s string) (id string, ok bool)
```

`ParseDocumentURL`: (1) `len(s)` outside `MinDocumentURLBytes`…`MaxDocumentURLBytes` → false, before anything else (bounds the decode to 28 digits,
as Bitcoin Core's `DecodeBase58` bounds its work by `max_ret_len`); (2) prefix `automerge:`; (3) base58 decode into a
fixed `[25]byte` (multiply-add per digit, leading `1` → zero byte; any non-alphabet byte → false); (4) decoded length
== 20; (5) `sha256.Sum256(sha256.Sum256(p[:16]))[:4] == p[16:]`. O(28 × 25), no allocation besides `id`.
`ParseNodeURL`: `len(s) > MaxNodeURLBytes` → false first; cut at the first `#`; the document part through
`ParseDocumentURL`; each `|`-separated head non-empty, ≤ 50 characters, decoded to 36 bytes with its checksum.
`protocol/repo/message.go` `handshake` calls `protocol.ParseDocumentURL`; `urlRE` goes. `protocol/conformance`
gains decoder `document_url`.

**TS, `frontend/packages/protocol/src/url.ts`** (re-exported by `index.ts`):

```ts
export type DocumentUrl = { readonly documentId: string; readonly binary: Uint8Array; readonly url: string };
export function parseDocumentUrl(s: unknown): DocumentUrl | undefined; // DU-1; url = "automerge:" + documentId
export function parseNodeUrl(s: unknown): DocumentUrl | undefined;     // DU-2; url without its heads
```

Same steps, length first; base58check through `bs58check` 3.0.1 (exact pin in `packages/protocol/package.json`), the
decoder automerge-repo 2.5.6 runs on the same string in `repo.find`. `repo.ts` `URL` and `reference.ts` (decoder
`document_url`) call it.

### 3.2 Readers moved onto it

- `admission.ts`: `projectUrl` through `parseDocumentUrl` (not `scope.ts`, which imports `admission.ts`);
  `MAX_PROJECT_URL_LENGTH` goes; the `Handshake` carries `parsed.url`.
- `scope.ts`: `documentOf` = memoized `parseNodeUrl` (answer `{id, nodeId}`; `MAX_ID_URL_LENGTH` = the node bound, so
  every acceptable url is memoizable and a longer one is refused without a decode: D6); `rootOf(url: unknown):
  RootRef | undefined` = `parseDocumentUrl`.
- `workspace.svelte.ts`: `open(root: RootRef)`; `openStart` reads the recorded root with `rootOf` (refused → RT1
  A-1's « invalid saved root » path, unchanged); `#resumeJoin` reads `pending.root` and the announced url with
  `rootOf`; a fresh root is `rootOf(repo.create().url)` (undefined would be a bug: throw).
- `history.svelte.ts:507,705`, `observe.ts:31`: `documentOf`. `ed1kit.ts` (test kit) and test mocks pass real
  URLs (`"root"` mocks become valid ids).
- Go `internal/app/projects.go` `validRootURL` = `protocol.ParseDocumentURL`; `maxRootURL` goes; `joinRecord`
  (`join.go:461`) reads a `Root` outside DU-1 as `""` (DU-3), so `PendingJoin` and `CompleteJoin` agree with the
  webview; `newHeldJoin` and `takeOverGenesis` already go through `validRootURL`. Go and the webview then accept the
  same roots, which closes D3 in both directions.

### 3.3 `setRoot` takes a parsed root

`type RootRef = { readonly url: AutomergeUrl; readonly id: DocumentId; readonly [rootBrand]: true }` (a `unique
symbol` brand, built only by `rootOf`); `AdmittedSet.setRoot(root: RootRef)` sets `#rootId = root.id`, no parse, so the
transition is atomic, as `AdmissionHold.tla` assumes; `openScope(admitted, root: RootRef, …)`. A string can no longer
reach `setRoot` (a `@ts-expect-error` test, checked by svelte-check).

### 3.4 One way in, enforced

`frontend/biome.json` override on `src/**` minus `**/*.test.ts`: `style/noRestrictedImports` forbids
`isValidAutomergeUrl` and `parseAutomergeUrl` from `@automerge/automerge-repo` (message: use `parseDocumentUrl` /
`parseNodeUrl` / `documentOf` / `rootOf`). The gate's structure check also greps for them.

### 3.5 Not in this block

- Tree entries (webview → Go): COH1a7, now « call `protocol.ParseDocumentURL` »; its PROGRESS row is narrowed.
- **FM1b-4j** (new row, → FM1b-4j): `parsePeerMessage` is a private copy of `decodeRepoMessage` (CLAUDE.md « sans
  copie privée de ses codecs »): it accepts the presence channel `file` that the CDDL's closed `snapshot-state` refuses,
  and the TS conformance binds step-3 vectors only with `INKWELL_PROTOCOL_STEP=3` (68 other vectors then fail as
  unsupported decoders). Fold the app onto the reference, with a spec decision on presence; this block runs only the
  handshake vectors through both.

## 4. Proof (rule 16: the cheapest layer that holds each class)

**Model.** No TLA+ or Alloy (point 9: the reason is ADR 0051, `docs/adr/0051-document-url-parser-differential.md`,
status proposed until the cross-family specification review accepts it; CHANGES.md cites it): DU-1/DU-2 are total, stateless functions; the one
state touched, `setRoot`, gains a precondition, and a refused URL is a stuttering step of `AdmissionHold.tla`, whose
actions already take `setRoot` as atomic (the type makes the code match). The executable model is a **parser
differential** (LangSec): three independent implementations from the text (Go, the Node generator, the gate's Python
check of every `docurl.json` verdict) agree on the vectors; the TS owner is compared by fast-check with an oracle
built on automerge-repo 2.5.6's own parser (the url's consumer) plus DU's length and size rules, over arbitrary
strings and structured near-misses (prefix variants; payloads 0–48 bytes with leading zeros; one character flipped,
inserted, deleted or replaced outside the alphabet; `#`, heads, `/path`; lengths around 38 and 160). Fuzzing: that
property (the TS fuzzer) and Go's `FuzzDocumentURL` (60 s; `FuzzRepoMessage` 30 s, its seeds now include the new
handshakes).

| Test | Rule | What |
|---|---|---|
| FM1b4f4-V1 `<id>` | DU-1–4 | every `docurl.json` vector and every `repo_message` vector of `repo.json` through the TS reference (`reference.ts`), required whatever the step |
| FM1b4f4-P1 … seed N | DU-1 | `parseDocumentUrl(s)` defined ⇔ oracle (`isValidAutomergeUrl(s)` ∧ no `#` ∧ 16-byte binary ∧ 31 to 38 characters); equal id and bytes; `url === s`; 2 000 runs, seeds 1–6 |
| FM1b4f4-P2 … seed N | DU-2 | `parseNodeUrl` ⇔ oracle (valid ∧ 16 bytes ∧ ≤ 160 ∧ every head 32 bytes); id = the part before `#`; seeds 1–6 |
| FM1b4f4-B1 | DU-2, D6 | a node url of 64 000 characters and a document url of 39 are refused with **zero** calls to the base58 decoder (`vi.mock("bs58check")` counting), no timing |
| FM1b4f4-A1 `<id>` | DU-3 | `arrive`, `welcome` and every `project-url-*` vector through the app's `parsePeerMessage`: same verdict, same `projectUrl` |
| FM1b4f4-A2 … seed N | DU-4 | generated `arrive` handshakes: `parsePeerMessage` accepts ⇔ `decodeRepoMessage` accepts; seeds 1–6 |
| FM1b4f4-R1 | DU-2 | `rootOf` and `documentOf` give the owner's answers on every `docurl.json` url; ED1-K5b's form names its bare url's id |
| FM1b4f4-R2 | §3.3 | `setRoot` with a string is a type error (`@ts-expect-error`, svelte-check); `rootOf` refuses each strict reject |
| FM1b4f4-W1 | DU-3 | (RT1 harness, `rootKept.test.ts`) a recorded root that is not DU-1 (heads; 47-byte id) is never set as root nor announced; the RT1 A-1 path decides |
| FM1b4f4-W2 | DU-3, D3 | a pending join whose recorded root is not DU-1 opens the inviter's announced DU-1 root |
| FM1b4f4-H1 | DU-2, D5 | the history lists exactly the variants `documentOf` accepts (47-byte id, bad checksum, over-160 among the list) |
| `TestDocumentURLVectors` | DU-1, DU-2 | (Go, `protocol/url_test.go`, package `protocol_test`) every `docurl.json` vector through both Go parsers |
| `FuzzDocumentURL` | DU-1, DU-2 | never panics; an accepted URL is ASCII, within its bound, re-encodes to itself, decodes to 20 (36 per head) bytes with a good checksum; seeds: the vectors and the Go test fixtures |
| `TestRepoVectors`, `TestCorpus`, `TestLimitsMatchSpecification` | DU, §16.2 | existing, now over the new vectors and row |
| `TestMessageProjectUrlBounds` | DU-1 | rewritten: it accepted `automerge:` + 70 × `a` (the old rule); now the DU-1 boundaries (a rule change, reviewed, never a weakening) |
| `TestValidRootURLMatchesProtocol` | DU-4, D3 | (Go, `internal/app`) `validRootURL` = the `docurl.json` strict verdicts |
| `TestJoinRefusesAWelcomeRootWithABadChecksum` | DU-3 | (a7's name) a Welcome whose genesis `root_url` fails DU-1 holds a record with no root |
| `TestJoinRecordRootOutsideDU1ReadsAsNone` | DU-3, D3 | a record written with a root Go accepted before (`…2akvofn6…`) reads as none; `CompleteJoin` takes the inviter's DU-1 root |

Titles are exact: `FM1b4f4-V1 <id>` and `FM1b4f4-A1 <id>` one per vector, the properties end in `seed N`.

**Mutants**, each killed by its named test in a copy (TS) or through `go test -overlay` (Go):

| Id | Where | Change | Killed by |
|---|---|---|---|
| tsum | `url.ts` | checksum not checked | FM1b4f4-V1 |
| tsize | `url.ts` | any payload length | FM1b4f4-V1 |
| theads | `url.ts` | strict mode cuts at `#` | FM1b4f4-V1 |
| tnodeheads | `url.ts` | heads not checked | FM1b4f4-V1 |
| tbound | `url.ts` | the 160 test moved after the decode | FM1b4f4-B1 |
| tadmit | `admission.ts` | back to `url.length <= 80 && isValidAutomergeUrl(url)` | FM1b4f4-A1, and Biome |
| tsaved | `workspace.svelte.ts` `openStart` | `isValidAutomergeUrl(saved)` | FM1b4f4-W1, and Biome |
| tpending | `workspace.svelte.ts` `#resumeJoin` | `isValidAutomergeUrl(pending.root)` | FM1b4f4-W2, and Biome |
| thistory | `history.svelte.ts` | `isValidAutomergeUrl(v.url)` | FM1b4f4-H1, and Biome |
| gsum | `protocol/url.go` | checksum not compared | `TestDocumentURLVectors`; `TestValidRootURLMatchesProtocol` (through `replace`) |
| gsize | `protocol/url.go` | decoded length unchecked | `TestDocumentURLVectors` |
| gheads | `protocol/url.go` | strict mode cuts at `#` | `TestDocumentURLVectors` |
| gnodebound | `protocol/url.go` | node bound 160 removed | `TestDocumentURLVectors` (`nodeurl-over-160`) |
| grepo | `protocol/repo/message.go` | handshake back to its `{1,70}` regex | `TestRepoVectors` |
| gapp | `internal/app/projects.go` | `validRootURL` back to `[0-9A-Za-z]+` ≤ 128 | `TestValidRootURLMatchesProtocol`, `TestJoinRefusesAWelcomeRootWithABadChecksum` |
| grecord | `internal/app/join.go` | `joinRecord` keeps the raw `Root` | `TestJoinRecordRootOutsideDU1ReadsAsNone` |

Catalogues: `frontend/src/net/fm1b4f4.mutants.toml`, `protocol/fm1b4f4.mutants.toml`,
`internal/app/fm1b4f4.mutants.toml`. Equivalent, not catalogued: Go's 38-byte pre-check removed (the size test still
refuses; cost only, and Go reads at most 512-byte roots). `mise run done` then runs gremlins on `protocol` and
`protocol/repo` (≥ 95 %, step 5).

## 5. Steps for go-dev (TDD, in the worktree; never commit, stash or restore)

1. Spec text, CDDL, limits row, `limits.go`, `limits.json`, CHANGES.md, inventaire.md (§2.2), in one change.
2. Generators: `docurl.mjs` (+ `vectors:docurl`), `main.cjs` DU check and five handshake vectors; regenerate both files;
   `notGenerated` += `docurl.json`.
3. Go owner (`url.go`, `url_test.go`, `FuzzDocumentURL`), then `repo.handshake`, the conformance decoder, the rewritten
   `TestMessageProjectUrlBounds`; then `internal/app` (`validRootURL`, `joinRecord`) and its three tests; Go test
   fixtures that used invalid roots (`automerge:abc`, `…2akvofn6…`) get valid ids where they reach `validRootURL`.
4. TS owner (`url.ts`, `url.test.ts`: V1, P1, P2, B1; `reference.ts`, `repo.ts`), then admission (A1, A2), scope
   (`rootOf`, `RootRef`, `setRoot`, R1, R2), workspace (W1, W2), history (H1), observe, `ed1kit.ts`, mocks.
5. Biome override; the three mutant catalogues; coherence.md §7 row; ADR 0051 to « accepted » once reviewed; PROGRESS (FM1b-4f4 done, COH1a7 narrowed,
   **FM1b-4j** row).

## 6. Risks

- Test churn: fixtures with fake roots (`"root"`, `automerge:abc`) in TS and Go; each becomes a real id, never a
  relaxed check.
- `bs58check` is CommonJS: Vite pre-bundles it for automerge-repo already; the protocol package's Vitest run proves it.
- A heads root an old device recorded before this block: none exists outside D1; RT1 A-1 handles a refused saved root
  without writing (A-4).

## 7. Open questions for the integrator

- Absorbing COH1a7's peer-facing half here (and narrowing COH1a7 to tree entries): recorded in
  `docs/autonomous-decisions.md`.
- O2 (16 bytes) changes what the spec accepts on the wire (draft); the cross-family specification review must accept
  it before the freeze.

## Sources

- automerge-repo 2.5.6 `dist/AutomergeUrl.js` (`parseAutomergeUrl`, `isValidAutomergeUrl`, `generateAutomergeUrl`),
  `dist/Repo.js:394-419` (`find` with heads → `handle.view`); `bs58check` 3.0.1 `base.js` (read in `node_modules`).
- automerge-repo API, `AutomergeUrl` and 2.6 `RefUrl`: https://automerge.org/automerge-repo/types/_automerge_automerge_repo.AutomergeUrl.html,
  https://automerge.org/automerge-repo/types/_automerge_react..RefUrl.html
- Base58Check: https://en.bitcoin.it/wiki/Base58Check_encoding ; Bitcoin Core `src/base58.cpp` (`DecodeBase58Raw`
  stops at `max_ret_len`): https://github.com/bitcoin/bitcoin/blob/master/src/base58.cpp ; bound before decoding,
  « a megabyte of Base58 takes minutes »: https://github.com/bitcoin/bitcoin/pull/17511 ; quadratic core:
  https://github.com/bitcoin/bitcoin/pull/29473
- A. King, « Parse, don't validate » (2019): https://lexi-lambda.github.io/blog/2019/11/05/parse-don-t-validate/
- LangSec, shotgun parsing and parser differentials: Momot, Bratus, Hallberg, Patterson, « The Seven Turrets of Babel »,
  IEEE SecDev 2016, https://ieeexplore.ieee.org/document/7839788 ; Bratus et al., ;login: winter 2020,
  https://www.usenix.org/system/files/login/articles/login_winter20_06_bratus.pdf
- RFC 8610 §3.8.3 (`.regexp`, XSD, anchored): https://www.rfc-editor.org/rfc/rfc8610#section-3.8.3
- `@scure/base` `createBase58check` (considered): https://jsr.io/@scure/base
- Go fuzzing: https://go.dev/doc/security/fuzz/ ; fast-check: https://fast-check.dev/ ; Biome `noRestrictedImports`:
  https://biomejs.dev/linter/rules/no-restricted-imports/
