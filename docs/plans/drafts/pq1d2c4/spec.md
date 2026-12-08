# PQ1d2c4 — joiner's own four words: specification (step 1 draft, 2026-12-07)

Evidence for every « today » below: `current-state.md` (same folder). Tier: complete (trust/admission). New text is
English; the §8.9.6 addition is French because `docs/protocol/spec.md` is. The four words are English (W105).

## 0. Need, from the person's side

Léa, next to Marc, wants to join Marc's document without an invitation text. Marc makes his Inkwell visible nearby;
Léa sees « Rapport — portable-de-marc » and asks to join; her screen shows four words; Marc's screen shows « Léa
demande à rejoindre » and four words; Léa reads hers aloud; Marc lets her in only if they are the same. Anything else
(different words, Marc declines, nobody answers, Léa cancels) admits nobody and changes nothing.

## 1. Derivation (normative; contract change to §8.9.6) — APPLIED in the worktree

Owner's decisions (2026-12-07, W105, `docs/design/decisions-utilisatrice.md`): one fixed language for the four words
on both sides whatever the interface language, **English** (15:37 correction of « French »: no accents, so no keyboard
problem). Mutual check (the joiner compares the host's words too): W104, block PQ1d2c6, out of scope here.

Today (base 39d8ebe) the digest is normative and the mapping to words is « celle de l'application » (spec.md:3044):
two implementations, or two interface languages, could show different words for one key. Applied changes, uncommitted
(`git diff -- docs/protocol docs/glossary.md protocol/cmd/vectors/main_test.go`):

| File | Change |
|---|---|
| `docs/protocol/spec.md` §8.9.6 « Ask » | « la mise en mots est celle de l'application » → « la mise en mots, ci-dessous, est normative » |
| `docs/protocol/spec.md` §8.9.6, new bullet « Mise en mots (normatif, bloc PQ1d2c4a) » | `d = SHA-256("inkwell/fingerprint/v2" ‖ id ‖ key)`; `t = Argon2id(d, sel "inkwell-fp-v2", t=1, m=65 536 Kio, p=1, v0x13, 8 octets)` (RFC 9106); top 44 bits of `t` big-endian; `i_k = (v >> 11(3−k)) & 0x7FF`; word = entry `i_k` of the **English** BIP-39 list (SHA-256 `2f5eed53…24dbda`, lowercase ASCII); same English words on both devices whatever the interface language (W105); no other list is used for the comparison; cost note (2^44 Argon2id trials; RFC 9106 §4 profiles do not apply; salt is a domain label); vectors `fingerprint.json` |
| `docs/protocol/spec.md` §8.9.8 | `fingerprint.json` (`proposed`, no `scope`), generator `protocol/cmd/fingerprint-vectors/main.mjs`; decoders `fingerprint_v2` (`digest_hex`, `tag_hex`, `indices`, `words_en`), `fingerprint_indices`, `fingerprint_wordlist` |
| `docs/protocol/spec.md` § « Générateurs » | names `protocol/cmd/fingerprint-vectors/main.mjs` (Node, `node:crypto` only) |
| `docs/protocol/spec.md` link list | `[RFC 9106]` added |
| `docs/protocol/CHANGES.md` | new section « Bloc PQ1d2c4a : mise en mots de l'empreinte v2 » (two rows) |
| `docs/glossary.md:24` | « empreinte … 4 mots dérivés de la clé Ed25519 » → UI « les quatre mots » / « the four words »: 4 English BIP-39 words from the Ed25519 identity and the ML-DSA-65 key (§8.9.6), English whatever the interface language (W105); never say « empreinte », « clé publique », « hash » |
| `protocol/cmd/vectors/main_test.go` | `notGenerated` gains `fingerprint.json` (it comes from the Node generator, as `repo.json` does) |

What happens to the French list: no longer used for the comparison (spec: « aucune autre liste ne sert à la
comparaison »). `internal/identity/wordlist/fr.txt` and the `lang` parameter of `FingerprintV2` become dead in 4a:
4a removes them (one source, `mise run deadcode` and `TestWordlists2048Unique4Prefix` adjusted to the English list).
Notes. The input is a 256-bit digest, not a password, so RFC 9106's password profiles do not apply; the existing cost
is kept (plan: « retain the existing derivation cost »). Wrong sizes cannot reach the mapping (§8.9.1 decoding); the Go
`????` placeholder stays an implementation detail. The English list is ASCII: no normalization step.

## 2. Go surface (types, bindings, event)

- `protocol/fingerprint` (new, pure, no I/O; the normative derivation lives in the protocol module, which inkwell
  imports without a private copy): `Domain`, `Salt`, `Digest(id, key []byte) ([32]byte, error)`, `Tag([32]byte)
  [8]byte`, `Indices([8]byte) [4]uint16`, `Words([4]uint16) [4]string` (English only); the English BIP-39 list
  embedded with its MIT notice (moved from `internal/identity/wordlist`). Adds `golang.org/x/crypto` to
  `protocol/go.mod` (already in the root module).
- `internal/identity.FingerprintV2(id, key)` (the `lang` parameter goes) keeps its LRU and singleflight and calls
  `protocol/fingerprint`; the digest-keyed cache gets a digest type (simplify note).
- `internal/invite`:
  - `Joiner.Words() [4]string` = `FingerprintV2(j.Self, j.Key)`: the same two fields `Joiner.call` writes into the
    request (`flow.go:850`) and whose identity the link authenticates. One source, so the words shown are those of the
    request sent.
  - `Pending.Words [4]string` replaces `Pending.Fingerprint string` (no « · » join, no parsing in the webview);
    `HostConfig.Lang` goes.
  - `HostConfig.OnPending func([]Pending)`: called with the full snapshot, outside `h.mu`, after `addAsk` registers a
    request and after `await` removes one.
  - `Host.Answer(id int, shown [4]string, accept bool, role trust.Role) error`: `ErrNoRequest` unless a pending `id`
    exists **and** its `Words == shown`; nothing is sent on `a.answer` otherwise. This is the binding to the immutable
    request: a person's decision applies only to the request whose words were on screen (stale row, ID reused by a new
    `Host`, a retry that replaced the request).
- `internal/app`:
  - `fingerprintLang = "fr"` (`internal/app/invites.go:32`) disappears with the `lang` parameter: English is the only
    output (W105), pinned by `TestOwnWordsAreEnglish` and mutant M5.
  - `JoinRequest{ID int; Peer string; Name string; Words [4]string}` (`json:"words"`).
  - `Session.OwnWords() ([4]string, error)`: `inv.joiner("").Words()`; `errNoProject` without invitations. No race:
    device keys are immutable for the process (`device.go:90`, no setter), so the words read before `Ask` are those
    every attempt of that `Ask` carries (IV-5 retries resend the same key).
  - `Session.Answer(id int, decision string, words [4]string) error`; `invite.ErrNoRequest` maps to code
    `request-gone`.
  - Event `JoinRequestsEvent = "invite:requests"`, payload `[]JoinRequest`, emitted from `OnPending` (wired in
    `cmd/inkwell/main.go` as `i18n:language` is); the webview also reads `Session.Requests()` once on mount.
  - Ask outcomes as `i18n.Coded` errors (codes generated from the catalogs; the catalog keys land in 4a with
    placeholder-free texts of §4): `RefusedError{ReasonDeclined}` → `ask-declined`, `ReasonBusy` → `ask-busy`,
    `ReasonFailed` → `ask-failed`, transport stop (`OutcomeClosed`) → `ask-unreachable`, `ErrHostNeedsUpdate` →
    `host-update`, a reply that does not verify → `join-invalid`.
- Dependency: `pgregory.net/rapid` enters the root module's test dependencies (v1.3.0, already pinned by `protocol`)
  for `TestAskAnswerModel`.

## 3. State machines

Joiner (join card of « Écrire à plusieurs »). `words` are rendered only from `OwnWords`; never from `Requests`.

| State | Shows | Event → next |
|---|---|---|
| J0 idle | « Personnes à proximité » + « Chercher » | search → J1 |
| J1 searching | « Recherche… » | `Nearby` resolves: n ≥ 1 → J2; n = 0 → J2e |
| J2 list | rows « {title} — {machine} » + « Demander à rejoindre » | ask(peer) → J3; search → J1 |
| J2e empty | `share.nearby.none` + « Chercher » | search → J1 |
| J3 asking(peer) | `join.ask.sent`, the four words (numbered), `join.ask.next`, « Annuler » | `Ask` resolves → J4; rejects with code → J5(code); cancel or dialog closed → J6 |
| J4 joined | existing join tail: `joinOffer` → `JoinConfirmDialog`, or follow the open document | — |
| J5 stopped(code) | `error.<code>` + « Chercher » | search → J1 |
| J6 cancelled | `join.ask.cancelled` | search → J1 |

J3 renders its words only once `OwnWords` resolved (a placeholder « … » before, never other words); while J3 every
other « Demander à rejoindre » and the invitation « Rejoindre » are disabled (`workspace.joining`). Cancel and dialog
close cancel the `Ask` promise; Go ends the stream; the host's pending ends with `EndStream` (no answer, nothing
signed, `TestAskEndsWithStream`).

Host (host card of the same dialog, and the question banner).

| State | Shows | Event → next |
|---|---|---|
| H0 hidden | switch « Visible à proximité pendant 10 minutes », off (admin only; others see it disabled, the reason `share.host.adminOnly` being said once, in the invitation row above) | on → H1 |
| H1 visible(until) | switch on, `share.visible.until` | requests event with n ≥ 1 → H2; window ends → H0; off → H0 |
| H2 pending(id, name, words) | per request: `share.request.who`, `share.request.compare`, the four words (numbered), « Refuser » « Lecture seule » « Accepter (écriture) » — none focused or styled suggested | refuse → H3(refuse); reader → H3(reader); writer → H3(writer); request leaves the snapshot → H1 |
| H3 answering | buttons disabled | ok → toast (`share.request.accepted` / `share.request.declined`) and H1; `request-gone` → `share.request.gone`, row removed, H1 |

Banner (class `question`): `banner.joinRequest` with one action `banner.joinRequest.open` (opens the dialog on the
request). No accept in the banner: an accept control exists only next to the four words it answers. With several
pending requests the banner names the oldest (L-8 lists the rest).

Redeem (invitation text or code) is unchanged: no words computed, shown or compared, no pending, no new state; the
pin of the ticket (§8.3) is its protection. `JOIN-3` and the Redeem Go tests stay green unchanged.

## 4. Strings (both catalogs; codes `error.*` generate `internal/i18n/codes_gen.go`)

| Key | fr | en |
|---|---|---|
| `share.nearby.title` | Personnes à proximité | People nearby |
| `share.nearby.search` | Chercher | Look |
| `share.nearby.searching` | Recherche… | Looking… |
| `share.nearby.none` | Personne n'est visible à proximité. Demandez à la personne qui partage le document de se rendre visible, puis cherchez de nouveau. | No one nearby is visible. Ask the person who shares the document to make themselves visible, then look again. |
| `share.nearby.item` | {$title} — {$machine} | {$title} — {$machine} |
| `share.nearby.ask` | Demander à rejoindre | Ask to join |
| `join.ask.sent` | Demande envoyée à {$machine}. Lisez-lui ces quatre mots : | Request sent to {$machine}. Read them these four words: |
| `join.ask.words` | Vos quatre mots | Your four words |
| `join.ask.next` | Cette personne vous acceptera si elle voit les mêmes mots sur son écran. | They will let you in if they see the same words on their screen. |
| `join.ask.cancel` | Annuler | Cancel |
| `join.ask.cancelled` | Demande annulée. Rien n'a changé. | Request cancelled. Nothing has changed. |
| `share.visible` | Visible à proximité pendant 10 minutes | Visible nearby for 10 minutes |
| `share.visible.until` | Visible jusqu'à {$time} | Visible until {$time} |
| `share.requests.title` | Demandes pour rejoindre | Requests to join |
| `share.request.who` | {$name} demande à rejoindre. | {$name} asks to join. |
| `share.request.compare` | Demandez à {$name} de lire les quatre mots de son écran. Acceptez seulement s'ils sont exactement ceux-ci : | Ask {$name} to read the four words on their screen. Accept only if they are exactly these: |
| `share.request.words` | Les quatre mots de {$name} | {$name}'s four words |
| `share.request.refuse` | Refuser | Decline |
| `share.request.reader` | Lecture seule | Read only |
| `share.request.writer` | Accepter (écriture) | Accept (write) |
| `share.request.accepted` | {$name} a rejoint le document. | {$name} has joined the document. |
| `share.request.declined` | Demande de {$name} refusée. | {$name}'s request declined. |
| `share.request.gone` | Cette demande n'est plus en attente : rien n'a changé. | This request is no longer waiting: nothing has changed. |
| `banner.joinRequest` | {$name} demande à rejoindre ce document. | {$name} asks to join this document. |
| `banner.joinRequest.open` | Comparer les mots | Compare the words |
| `error.ask-declined` | La personne n'a pas accepté votre demande. Vérifiez avec elle, puis demandez de nouveau dans quelques minutes. | They did not accept your request. Check with them, then ask again in a few minutes. |
| `error.ask-busy` | Trop de demandes attendent chez cette personne. Réessayez dans un moment. | Too many requests are waiting for this person. Try again in a moment. |
| `error.ask-unreachable` | Cette personne ne répond pas. Elle doit avoir Inkwell ouvert et être visible. | This person is not answering. They need Inkwell open and visible. |
| `error.ask-failed` | Cette personne n'a pas pu vous ajouter. Demandez de nouveau. | This person could not add you. Ask again. |
| `error.host-update` | Cette personne doit mettre Inkwell à jour. | This person needs to update Inkwell. |
| `error.join-invalid` | Par prudence, Inkwell n'a pas rejoint ce document. Rien n'a changé. | To be safe, Inkwell did not join this document. Nothing has changed. |
| `error.request-gone` | Cette demande n'est plus en attente. | This request is no longer waiting. |

Glossary: « personne », never « pair »; no « empreinte », « clé », « hash » in these strings; one word for the concept,
« les quatre mots » (UF-22). Words render as an ordered list (`<ol>`, numbers 1-4), each word its own item, in the
monospace-free body font at `--text-large`, so a screen reader reads them one by one.

## 5. Invariants (each has a test, `tests-and-mutants.md`)

- I1 joiner words = W(identity on the link, key in the request) — decoded from the request bytes.
- I2 host words = W(requester's authenticated identity, key proven on the link) (existing).
- I3 both sides show English words (W105), whatever the interface language; same device ⇒ same words on both screens.
- I4 an answer applies only if its words equal the pending request's words; otherwise nothing is signed.
- I5 an accept control is reachable only beside all four words of its request; the banner offers none.
- I6 no admission without an explicit accept (Decide unchanged); decline, timeout, window end, cancel admit nobody.
- I7 Redeem shows no words, creates no pending, asks for no comparison.
- I8 words are shown numbered, in order, as lowercase ASCII.

## 6. Research basis and what it changes on screen

- Matrix SAS (`m.sas.v1`, client-server spec « Short Authentication String (SAS) verification »): both devices show the
  same short string; users answer « match » or « don't match »; a mismatch cancels (`m.mismatched_sas`); the hash
  commitment limits an attacker to one guess, which is why 40-42 bits suffice there. Here the target is fixed (the
  joiner's key is known before the request), so no commitment is needed for a second preimage, and Argon2id prices
  each guess. → explicit « Refuser » as an answer, not an absence of action.
- Signal safety numbers (signal.org/blog/safety-number-updates): one number covers both identity keys, identical on
  both phones. → our comparison covers only the joiner's key; the host's is not shown to the joiner (residual R1).
- Kainda, Flechais, Roscoe, SOUPS 2009 (compare-and-confirm vs compare-and-select vs copy-and-enter): words in
  compare-and-confirm had 3.3 % security failures on non-matching strings; copy-and-enter reduces them to one random
  guess. Tan et al., CHI 2017: compare-and-select missed 72 % of attacks (« should be strongly discouraged »); textual
  forms 6-21 % missed on near matches; recommendation: remove the human where possible. Dechand et al., USENIX
  Security 2016: language-based forms detect partial-preimage attacks better than hex. Shirvanian, Saxena, George
  (arXiv 1707.05285): remote comparison is markedly worse than in proximity. → keep compare-and-confirm (design spec
  3.3.8 « on compare, on ne retape pas »), never compare-and-select; Ask is LAN-only, so people are usually together;
  number the words and say « lisez-lui ces quatre mots » (read aloud, not a glance); no default or suggested accept;
  decline is one click; accept is never offered without the words beside it.

## 7. Split (accepted by the coordinator, 2026-12-07)

The plan sized PQ1d2c4 on the assumption that a join screen existed. It does not, on either side.
- **PQ1d2c4a** (complete; draft gate `gates/PQ1d2c4a.toml`): §1 contract change (applied), `protocol/fingerprint`,
  vectors and runners, §2 Go surface, Go tests, mutants M1, M3h, M3j, M4 (Go half), M5, M6, M8, M9, M10. No visible
  change (bindings and error catalog keys only).
- **PQ1d2c4b** (complete; `ux-walkthrough`; séance R14 inscribed at R1): §3 screens, §4 strings, banner, e2e
  walkthrough, mutants M2 (end to end), M4 (UI half), M7, M11, M12, M13; design spec §5.3/§5.4 rewritten to the Ask
  direction and to « no comparison for an invitation ».
- Mutual check (host's words compared by the joiner): **PQ1d2c6** (owner, W104). UX harness surface `share` states
  (`docs/ux/elements/surfaces.toml`) → **UX1-D** (Partager surface), unless PQ1d2c4b's integrator takes them.
