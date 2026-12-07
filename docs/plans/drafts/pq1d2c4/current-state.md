# PQ1d2c4 — current state (step 1 evidence, 2026-12-07)

All paths are relative to the worktree root; every claim was replayed on this tree (base 175e208).

## 1. Derivation: spec and code agree on the digest; the word mapping is not normative

- Spec §8.9.6 (`docs/protocol/spec.md:3040-3045`): host and joiner both show a « empreinte v2 » computed on
  `SHA-256("inkwell/fingerprint/v2" || id [32] || key [1952])`, `id` the Ed25519 identity, `key` the ML-DSA-65 key
  **proven on the link** (host) or **held** (joiner). Then: « la mise en mots est celle de l'application » (line 3044):
  the digest-to-words step is not normative anywhere (`grep -n "Argon2\|BIP39" docs/protocol/spec.md` finds nothing).
- Code (`internal/identity/fingerprint.go`):
  - digest, lines 117-124: `SHA-256(fpDomainV2 || id || key)`, `fpDomainV2 = "inkwell/fingerprint/v2"` (line 35) —
    identical to the spec;
  - sizes, lines 110-115: `len(id) == 32 && len(key) == protocol.BoundKeyBytes (1952)`, otherwise the placeholder
    `????` ×4 (lines 41-43), never cached;
  - words, lines 175-187: `Argon2id(password = digest, salt = "inkwell-fp-v2", t = 1, m = 65536 KiB, p = 1, 8-byte
    tag)` (constants lines 23-32), the top 44 bits of the tag read big-endian, four 11-bit indices MSB first;
  - lists, lines 17-21 and 56-62: embedded BIP-39 English and French (`"fr"` selects French, anything else
    English). `sha256sum` of `internal/identity/wordlist/{en,fr}.txt` = `2f5eed53…24dbda` and `ebc3959a…517e59`,
    byte-identical to `bitcoin/bips` `bip-0039/english.txt` and `french.txt` fetched today. The French list is NFKD
    (`fingerprint_test.go:27-28`), so « élève » is `élève`;
  - cache, lines 77-173: bounded LRU (1024) with per-key singleflight, keyed by the 32-byte digest (typed
    `[ed25519.PublicKeySize]byte` / `ed25519.PublicKey`, a misleading type for a SHA-256 digest: a `/simplify` note).
- The two drafts' inconsistency (« SHA-256 » vs « Argon2id ») is resolved: both are true. SHA-256 is the normative
  preimage digest; Argon2id is the application's (non-normative) digest-to-words step. The plan's Argon2id sentence
  (`docs/plans/2026-12-07-pq1d2c-switch.md`, PQ1d2c4) matches the code.
- Independent recomputation (scratch, not committed): Node 24.22.1 `crypto.argon2Sync` (OpenSSL 3.5.9) and
  `@noble/hashes` 2.4.0 `argon2id` (already a dependency of `frontend/packages/protocol`) both reproduce
  `TestFingerprintV2Golden` (`fingerprint_test.go:21-42`): digest `d9586fc9…ac2ac1`, tag `5050c2841b3cd472`, indices
  `[642 1072 1288 435]`, « expect maid patient cushion » / « élève jambe musicien compact ». Cost: 55 ms (OpenSSL),
  224 ms (noble), one call.
- `docs/glossary.md:24` still says the fingerprint is « 4 mots dérivés de la clé Ed25519 » (v1 wording).

## 2. Who computes which words, in which language

- Host: `Host.ServeV2` computes `rq.fp = identity.FingerprintV2(key, bound, h.cfg.Lang)` (`internal/invite/flow.go:379`)
  **after** `r.BindIn(…, key, proven)` (line 371), so over the requester's authenticated identity (`h.requester(from)`,
  line 367) and the key proven on the link (§8.9.2); a request whose `key` differs from the proven key is reset before
  any pending exists. Covered by `TestAskFingerprintV2` (`internal/invite/lobby2_test.go:468-495`).
- Host language: `fingerprintLang = "fr"`, a constant (`internal/app/invites.go:31-32`), passed as `HostConfig.Lang`
  (line 161). The interface language Go knows (`internal/app/language.go:11-36`) is not used. An English-interface
  joiner computing its words in English would show other words than the host for the same indices.
- Joiner: no caller computes the joiner's own words (`grep -rn FingerprintV2 internal cmd` → `flow.go:379` and tests
  only). The request carries `j.Key` (`flow.go:850`, `Joiner.call`: `p.RequestV2{Request: req, Key: j.Key}`) and `Joiner`
  is built from `inv.dev.Public()` / `inv.dev.MLDSAPublicKey()` (`internal/app/invites.go:468-472`). Device keys are
  loaded once per process and have no setter (`internal/identity/device.go:90`, `232-258`), and the libp2p identity
  is the same Ed25519 key (`Libp2pKey`, line 284): the joiner's words are constant for the process.

## 3. How the words reach the webview today

- `invite.Pending{Name, Fingerprint string, Peer, ID}` (`flow.go:86-96`); `addAsk` joins the words with « · »
  (`flow.go:582`); `Host.Pending()` (`flow.go:291-300`).
- `app.JoinRequest{ID, Peer, Name, Fingerprint string}` (`internal/app/invites.go:88-98`), returned by
  `Session.Requests()` (`internal/app/session.go:222-233`), a poll; no Wails event (the only Go→webview event is
  `i18n:language`, `internal/app/language.go:11`, `frontend/src/main.ts:12`).
- `Session.Answer(id int, decision string)` (`session.go:235-249`) → `Host.Answer(id, accept, role)`
  (`flow.go:303-323`): the answer names the request **by ID only**; nothing ties it to the words that were on
  screen. IDs come from `h.nextID` (`flow.go:580`), per `Host` value; the `Host` is built once per runtime
  (`internal/app/invites.go:144`), so a restarted runtime reuses ID 1.
- `Session.Ask(ctx, peer, name)` (`session.go:212-220`) blocks until the end of the request (≤ 2 min `T_ask`,
  `protocol/limits.go:118`, plus retries, `LobbyAskDeadline`, line 128); a Wails `CancellablePromise` cancels `ctx`.

## 4. Admission: only an explicit accept admits a stranger's Ask

- `p.Decide` (`protocol/invite/decide.go:124-160`): « only a stranger's Redeem of an outstanding ticket or an accepted
  Ask signs ». `StageAnswer` with `EndDecline`, `EndTimeout`, `EndWindow` → `Refused(declined)`; `EndStream` → no
  answer; only `EndAccept` reaches the Add.
- `Host.ask` (`flow.go:471-494`): a non-member's Ask waits in `await` (lines 498-535) for a person's answer, the 2-min
  timer, the end of the « visible » window or the stream; anything but `EndAccept` declines (and IV-4 remembers it).
  The decline control is `Host.Answer(id, false, 0)` ← `Session.Answer(id, "refuse")`.
- Paths that admit without a person's accept: a **Redeem** of an outstanding ticket (by design: the ticket is the
  consent, pinned, §8.9.6 « Redeem »), and a **member's** Ask (IV-2), which signs nothing and only re-sends the Welcome
  (`decide.go:152-154`). No other path. The TLA model assumes the person accepts only on matching words
  (`docs/protocol/tla/Invitation.tla:191-193` `FPMatch`, `590-600` `HostAnswer`); mutant `IV1PQFingerprintEdOnly`
  is caught.

## 5. Frontend: there is no Ask interface at all

- No source calls `Session.Ask`, `Nearby`, `SetVisible`, `Visible`, `VisibleUntil`, `Requests` or `Answer`
  (`grep` over `frontend/src` and `frontend/e2e`: none). The bindings exist
  (`frontend/bindings/github.com/oioio-space/inkwell/internal/app/session.ts:26,43,156,197,237,296,304`).
- `frontend/src/ui/JoinWaiting.svelte` is **not** an Ask view: it stands in place of the editor after a join
  restarted Inkwell, while the inviter's root document has not arrived (PC1b, rule J-2); keys `join.waitingRoot`,
  `join.waitingRootUnnamed`, `join.waitingNext`, `join.return` (`en.json:584-587`, `fr.json:584-587`).
- `frontend/src/ui/ShareDialog.svelte` (« Écrire à plusieurs ») holds today: the name row (`share.name`), the host
  card (`share.host`, `share.host.help|adminOnly|notMember|loading`, the invitation text with `share.copy`, `share.used`,
  `share.expired`, `share.renew`), the join form for an invitation text or code (`share.join`, `share.join.help`,
  `share.join.foreignHelp`, `share.join.placeholder`; states `join.connecting`, `join.cancelled`,
  `join.restart.note|kept`), errors (`error.join`, `error.host`) and `share.trust` (`en.json:22-45`, `575-591`, same
  lines in `fr.json`). `JoinConfirmDialog.svelte` confirms a join into another document (`join.confirm.*`).
- The question banner exists (`frontend/src/ui/banners/banners.svelte.ts:9-27`, class `question`, at most two
  actions, BN-1).
- No string mentions words, a fingerprint, nearby people, visibility or requests to join, in either catalog.
- The design spec describes the missing screens: `docs/design/spec.md:3263-3266` (§5.3: nearby people with their four
  words, « Me rendre invisible », received requests « Accepter · Refuser ») and `3270-3290` (§5.4 step 3: compare the
  four words, « Ce sont les mêmes » / « Ils sont différents », and the error « empreintes différentes »; admin side:
  question banner « Léa demande à rejoindre · Accepter · Refuser »). Two of these predate the protocol: §5.3 has the
  **host** inviting nearby people (Go and §8.9 have the **joiner** ask a visible host), and §5.4 puts the comparison
  in the **invitation** flow, which ticket v2 pins (§8.9.6 « Redeem »: no comparison). The step-2 plan fixed the
  host's choices: « Accepter (écriture) / Lecture seule / Refuser » (`docs/plans/2026-10-25-etape-2-reseau.md:337-338`).

## 6. Tests and environments that exist

- Go: `TestFingerprintV2Golden`, `TestWordlists2048Unique4Prefix` (identity); `TestAskFingerprintV2`,
  `TestLanAskAcceptReject`, `TestAskEndsWithStream`, `TestAskEndsWithWindow`, `TestMemberAskOutsideWindow`,
  `TestAskBounded`, `TestAskAdmissionAddCarriesTheProvenKey` (invite); `TestLanAskAndAnswer`
  (`internal/app/invites_test.go:301-345`, two real runtimes over mDNS; it ran, not skipped, on this machine, and
  skips where mDNS is absent).
- Vectors: no fingerprint vector in `protocol/vectors/` (`lobby2.json` covers the request key binding only).
- e2e: `frontend/e2e/join.spec.ts` (JOIN-3) joins by invitation text (Redeem); its instances link over the LAN
  (`kind=LinkLAN` in the run log).
- Netsim: scenarios 1-9 (`frontend/e2e/netsim.spec.ts:48,66,80,97,810,1055,1136,1242,1528`) all join by invitation;
  their topologies put the devices behind distinct NATs (`scripts/netsim/topology.sh`), where mDNS does not cross.
  There is **no Ask/Redeem-comparison scenario** and none can run Ask without a new shared-LAN topology.

## 7. Contradictions with the plan section

1. « Show … on the join screen »: there is no Ask join screen, and no host request view either; the whole Ask
   interface (visible switch, nearby list, request, waiting, host comparison) is missing. Built to the plan's
   « 35 min » block it does not fit; see the split in `spec.md` §7.
2. « Vectors cover … four-word output »: the four-word output is application-defined (§8.9.6 line 3044); vectors of a
   non-normative mapping would freeze nothing a second implementation must follow. Making the mapping normative is a
   §8.9.6 contract change (the plan's « Shared gate and evidence rules » require a separately reviewed change).
3. « Netsim: Ask flow shows both fingerprints … »: no netsim scenario can host Ask today (NATs, no shared LAN). By rule
   16 the cheapest layer that keeps the defect class is a Go integration test plus a two-instance Playwright run on
   the loopback LAN; netsim adds no environment hypothesis here.
4. « Race between request identity and rendered key »: on the joiner side it cannot happen (one immutable key per
   process); on the host side it is real: `Answer` binds by a reusable integer ID, not by what was shown.
5. Language: the host shows French words whatever the interface language; nothing says which language a joiner uses. → Decided (W105, 2026-12-07 15:37): English words on both sides, whatever the interface language.
6. « Both people compare … a mismatch stops admission »: the comparison is one-directional. It proves the joiner's key
   to the host; it does not prove the host to the joiner (an unpinned Ask host can be a look-alike advertising the same
   title and machine name in Hello — no quantum power needed on a LAN). §8.9.6's residuals do not list it. → Decided (W104): mutual check in block PQ1d2c6.
