# PQ1d2c6 — named tests, mutants, texts (draft, step 1, 2026-12-09)

Each test names the rule it proves. Layer per method v2 rule 16: the entry's reading and the comparison's inputs are
pure (vectors, protocol module); the order « compare, then write », the retry and step 8 are Go tests over the
in-memory lobby with real link keys; one app test over two real runtimes (mDNS); Vitest for what the screens render;
one two-instance Playwright walkthrough. No netsim scenario: Ask is LAN-only and no netsim topology shares a LAN
(`drafts/pq1d2c4/current-state.md` §6), as in PQ1d2c4c's gate.

## 1. Code shape the tests assume (for `go-dev`)

- `protocol/fingerprint`: `ParseEntry(s string) ([4]uint16, error)` (errors `ErrEntryCount`, `ErrNotAWord`,
  `ErrNotASCII`), the spec's « Saisie des mots »; `@inkwell/protocol`: `parseEntry`, same contract, for the inline
  feedback only (Go decides).
- `protocol/invite`: `Joiner` gains `Host ed25519.PublicKey` and `HostKey []byte` (Ask only); `ReadWelcomeV2` runs step 8
  after step 7 when they are set (`WelcomeError{Step: 8}`).
- `protocol/invite`: `AskCheck(host, provenKey []byte, entry string) error` (`ErrEntryIllegible`, `ErrWordsDiffer`), the one
  pure comparison, called by `internal/invite` and by the conformance reference.
- `internal/transport`: `LobbyStream` gains `ProvenKey() []byte`, the key proven on the stream's own connection (p2p:
  `n.linkKey(s.Conn())`, read once in `CallLobby` right after `awaitScoped` on the connection the stream is opened on,
  and held by the stream given to `exchange`; never looked up again by peer, e.g. through `bestConn`: spec AV-1, « la
  connexion comparée », model mutant MA10; the in-memory transport: the key its fake link was given).
- `internal/invite`: `Joiner.Ask(ctx, host, want [4]uint16)`; in `call`, for an Ask, before `framing.Write`:
  `fingerprint.Indices(Tag(Digest(host, s.ProvenKey())))` must equal `want`, else return the final `ErrWordsDiffer`
  (no byte written, stream reset, no IV-5 retry); the Welcome is read with `Host`/`HostKey` = this stream's.
- `internal/app`: `Session.Ask(ctx, peer, name, hostWords string)`: `ParseEntry` first (coded `ask-words-illegible`,
  nothing connected); `askCoded` maps `ErrWordsDiffer` to `ask-words-differ`.
- Frontend: `AskJoin.svelte` gains the phase `verify` between `list` and `asking`; `ShareDialog.svelte`'s visible card
  shows the device's own words (AV-4).

## 2. Named tests

| id | test | layer | rule |
|---|---|---|---|
| T1 | `protocol/fingerprint` `TestParseEntryVectors` (all `fingerprint_entry` cases) | pure | « Saisie des mots » |
| T2 | `protocol/fingerprint` `FuzzParseEntry` (60 s; properties of vectors.md § 4) | fuzz | « Saisie des mots » |
| T3 | `@inkwell/protocol` `fingerprint.test.ts` runs `fingerprint_entry` | pure, TS | « Saisie des mots » |
| T4 | `protocol/conformance` `TestCorpus` and independent `protocol/cmd/vectors` `TestLobby2Vectors` (`lobby_ask_check`, step-8 cases); `protocol/invite` `TestAskCheckOrder` | pure | AV-1, AV-2 |
| T5 | `protocol/invite` `TestWelcomeStep8Vectors` (`lobby_welcome_v2` step-8 cases, Redeem unchanged) | pure | §8.9.3 step 8 |
| T6 | `internal/invite` `TestAskComparesBeforeWrite`: a host on a link proving another key reads zero request bytes; the call returns `ErrWordsDiffer` | Go, in-memory | AV-1 |
| T7 | `internal/invite` `TestAskWordsDifferNoRetry`: exactly one attempt, no reconnection | Go, fake clock | AV-1, IV-5 |
| T8 | `internal/invite` `TestAskRetryRechecks`: attempt 1 on H matches and is lost; attempt 2's link (same PeerID) proves another key: stop, nothing written on it | Go | AV-1 (MA5) |
| T9 | `internal/invite` `TestAskWordsOfTheAskConnection`: two links to **one PeerID**: A (key KA) served the Hello and is the peer's first live link, B (key KB) carries the Ask's stream; entry = words(KA): stop, zero request bytes on B | Go, in-memory | AV-1 (MA3, MA10 at the invite layer) |
| T10 | `internal/invite` `TestAskStep8HostBound`: a host whose words match serves a list binding it to another key: `ErrBadProject`, nothing kept | Go | AV-3 (MA6) |
| T11 | `internal/invite` `TestAskHonestJoins` (rapid model: random losses ≤ 2, entry right) joins; with a random wrong word never writes | Go, rapid | AV-1, `HonestJoins` |
| T12 | `internal/app` `TestLanAskWithHostWords`: two runtimes over mDNS; entry = host's `OwnWords` joins; a wrong entry returns `ask-words-differ` and the host's `Pending()` stays empty | Go, two runtimes | AV-1, AV-4 |
| T13 | `internal/app` `TestAskIllegibleConnectsNothing`: `ask-words-illegible`, no `Connect` on the fake node | Go | AV-2 |
| T14 | Vitest `askJoin.test.ts` « J6v shows the entry's reading and enables Send only on four read words »: after « Ask to join », the field and the words it read are shown; « Send » disabled until four words are read | component | AV-2 |
| T15 | Vitest « J7v shows words-differ next to the field and keeps the entry »: `ask-words-differ` shows the error next to the field, keeps the entry, sends nothing more | component | AV-1, rule 31 |
| T16 | Vitest « J8v never renders words that the entry did not give »: no host words are ever rendered (the component has no input that could carry them; the DOM holds only the entry's reading) | component | AV-2 |
| T17 | Vitest (a `src/ui` test) « S9w shows the device's own words while visible, not when hidden »: the own four words are shown while visible, not when hidden | component | AV-4 |
| T18 | Playwright ASK-6 (two instances, `mise run e2e:webkit`): the joiner types the host's words, the host sees the request with the joiner's words, accepts, the joiner is in | e2e | both ways |
| T19 | Playwright ASK-7: a wrong entry shows « words differ », and the host never shows a request | e2e | AV-1 |
| T20 | `internal/transport/p2p` `TestLobbyCallProvenKey`: one host identity reaches the joiner on two connections, A proving KA and B proving KB (two raw hosts with one Ed25519 key, the second proving another ML-DSA key: the model's forger `Q`; fixture of `linkproof_test.go`, `newRawPeer` with the same seed); each raw host serves the lobby and records the stream it got. Twice, the stream steered once to A and once to B (an idle stream the node opens on that connection wins `bestConn`'s « more streams » rule): `ProvenKey()` is the key proven on the connection the stream arrived on, and still that key once that connection closes | Go, node + raw hosts | AV-1 (MA10 at the transport layer) |

## 3. Mutants

Go (`internal/invite/pq1d2c6.mutants.toml`, G1-G13, each must make a named test fail):

| id | mutation | caught by |
|---|---|---|
| G1 | skip the comparison (model MA1) | T6, T12 |
| G2 | write the request, then compare (MA9) | T6 |
| G3 | compare the words of the first live connection to the peer, not the stream's (MA3, MA10 at the invite layer) | T9 |
| G4 | `ErrWordsDiffer` wrapped as `ErrNoAnswer` (retried) | T7 |
| G5 | compare on the first attempt only (MA5) | T8 |
| G6 | words over the identity with a zero key (MA7) | T4, T6 |
| G7 | step 8 skipped (MA6) | T5, T10 |
| G8 | step 8 compares the joiner's bound key instead of the host's | T5 |
| G9 | `ParseEntry` accepts a 3-letter prefix (`exp` → `expect`) | T1 |
| G10 | `ParseEntry` folds with `strings.ToLower` (Unicode) | T1 (`rj-turkish-i`, `rj-fullwidth`) |
| G11 | `ParseEntry` accepts 3 or 5 words | T1 |
| G12 | `askCoded` maps `ErrWordsDiffer` to the generic join error | `TestAskOutcomeCodes` |
| G13 | `CallLobby`: `ProvenKey` reads the key of the peer's first connection (`n.h.Network().ConnsToPeer(id)[0]`), not of the stream's (MA10 at the transport layer) | T20 |

UI (`withMutant` cases inside Vitest, tagged by id): U1 « Send » enabled with an illegible entry (J6v); U2 a mismatch
clears the entry (J7v); U3 the verify step also shows the joiner's own words (two sets on one screen, J8v); U4 the
visible card hides the own words (S9w). Gremlins on `protocol/fingerprint` (touched): efficacy ≥ 95 % (definition of done, step 5).

## 4. Texts (both catalogues; exact strings pinned by the gate's `i18n-strings`)

| key | EN | FR |
|---|---|---|
| `join.verify.title` | Check that this is {$name}'s device | Vérifiez que c'est l'appareil de {$name} |
| `join.verify.help` | Ask {$name} to read you the four words shown on their screen, under “Visible nearby”, and type them here. | Demandez à {$name} de vous lire les quatre mots affichés sur son écran, sous « Visible à proximité », et tapez-les ici. |
| `join.verify.label` | Their four words | Ses quatre mots |
| `join.verify.read` | Read as: {$words} | Lu : {$words} |
| `join.verify.send` | Send request | Envoyer la demande |
| `join.verify.cancel` | Cancel | Annuler |
| `join.verify.notAWord` | “{$word}” is not one of the words Inkwell uses. Check the spelling with {$name}. | « {$word} » n'est pas un des mots d'Inkwell. Vérifiez l'orthographe avec {$name}. |
| `join.verify.differ` | These are not the words of the device you reached. Nothing was sent. Check the words with {$name}; if they are right, this is not {$name}'s device. | Ce ne sont pas les mots de l'appareil joint. Rien n'a été envoyé. Vérifiez les mots avec {$name} ; s'ils sont justes, ce n'est pas l'appareil de {$name}. |
| `error.ask-words-differ` (code) | These are not the words of the device you reached. Nothing was sent. | Ce ne sont pas les mots de l'appareil joint. Rien n'a été envoyé. |
| `error.ask-words-illegible` (code) | These are not four words Inkwell uses. Nothing was sent. | Ce ne sont pas quatre mots d'Inkwell. Rien n'a été envoyé. |
| `share.visible.words` | Your four words | Vos quatre mots |
| `share.visible.wordsHelp` | Read them to a person who asks to join. | Lisez-les à la personne qui demande à rejoindre. |

Go returns codes only (rule L-9): `error.ask-words-*` are the static texts of the codes; the texts with `{$name}` or
`{$word}` are built by the webview from the row it asked and from its own reading of the entry, as `join.ask.no-answer`
(PQ1d2c4c). `docs/ux-principles.md` rules 31 (an error near its source, keeps the entry, says the remedy, never accuses)
and 33 (one column, a visible label) apply.
