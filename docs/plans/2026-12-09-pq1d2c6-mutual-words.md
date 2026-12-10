# PQ1d2c6: the joining device also verifies the host's four words

Tier: **complete** (authentication of a peer and admission; `docs/engineering-principles.md` § 0). Requirement W104,
owner's decisions of 2026-12-07 15:30 and 15:37 (`docs/design/decisions-utilisatrice.md`: both ways; words always in
English, W105). Place: lot PQ1 of `docs/architecture/coherence.md` §5 and of the ordered list in `PROGRESS.md`; screens:
the existing cards of « Écrire à plusieurs » (`ShareDialog.svelte`: the nearby card `AskJoin.svelte`, the « Visible
nearby » card); no new panel. Drafts: `docs/plans/drafts/pq1d2c6/` (`vectors.md`, `tests-and-mutants.md`).

## Need and threat

Léa asks Marc's laptop, seen nearby, to let her in. Today only Marc compares four words (Léa's, proven on the link,
§8.9.2). Nothing proves Marc's laptop to Léa: a device on the same LAN can answer Hello with Marc's title, chosen name
and machine name (nothing authenticates them, `drafts/pq1d2c4/current-state.md` §7.6), accept Léa itself, and admit her
into a project of its own, where she writes believing it is Marc's. No quantum power is needed. Marc's comparison does
not help: the look-alike never forwards the request, or forwards one under its own key that Marc refuses while Léa is
already in. Also covered: a quantum adversary answering under Marc's identity (it forges Ed25519, holds only its own
ML-DSA key, §8.9.6), on the first attempt or on an IV-5 retry; a verified host serving a list that binds it to another
key.

## Prior art, and what we take from it

- **One shared code per session** (ZRTP SAS, [RFC 6189] §4.5.2; Bluetooth LE Secure Connections numeric comparison,
  [Bluetooth SIG]; Matrix SAS, [Matrix spec], commitment in `m.key.verification.accept` as in [mautrix-go]; Magic
  Wormhole `--verify`, [wormhole docs]): both screens show one value derived from the session. It is short only because
  a **commitment** forces the attacker to one guess per session ([RFC 6189] §4.4.1.1: the hash commitment « constrains
  the attacker to only one guess »). Without commitment, a combined code over two static keys falls to a birthday
  search (about 2^22 tries each side for 44 bits). Set aside: it needs a new message round, its words change at every
  join and at every IV-5 retry (a new session), and the owner chose each device's four words (W104).
- **Per-identity fingerprints shown as one** (Signal safety numbers, [Signal 2016]: « a sorted concatenation of two
  30-digit individual numeric fingerprints », made per-conversation because users struggled to know which values to
  compare). We keep the per-device words, and take the lesson: never ask a person to compare two sets at once. Each
  screen asks for one set at a time (the host's words before the request, the joiner's after it).
- **How people compare** ([Tan 2017], 661 participants): attacks missed from 6 % to 72 % depending on the
  representation; compare-and-select « should be strongly discouraged »; « when security is paramount, the best option
  is likely … manually copying … into a device and having software on that device make the comparison ».
  [Kainda 2009]: compare-and-confirm is the most usable but users are « not obliged to make an effort », copy-and-enter
  is not subject to that failure. BIP-39 ([BIP-39]): « it's enough to type the first four letters to unambiguously
  identify the word », similar words avoided; the owner chose English « to avoid keyboard problems » (W105).

Beyond the prior art: copy-and-enter over the existing per-device words gives the machine comparison of a SAS without
its extra round, keeps words stable across retries, and the four-letter property of the list makes the typing short
and typo-tolerant beyond the fourth letter, with nothing lost to security (only indices are compared).

## Decisions

1. **Per-device words, both ways** (W104). The host's words are those of its Ed25519 identity and the ML-DSA-65 key it
   proves on every link (§8.8); unchanged derivation (§8.9.6, `fingerprint.json`).
2. **AV-1, compare before writing, per connection.** On each lobby stream that would carry an Ask, before its first
   byte, the joiner computes the words of the identity TLS authenticated on **this** connection and of the key proven
   on **this** connection, and compares the indices with the person's entry. Equal: write the Ask. Different: write
   nothing, reset, end the request without IV-5 retry. Each retry compares again. Chosen over « pin the first proven
   key » (the Redeem path, §8.8.10): nothing to hold or release, no race between pin and display, and the property is
   local to the stream that carries the request and its Welcome; a retry on a forged connection is caught by the same
   rule. Nothing (name, key) ever reaches a device whose words differ.
3. **AV-2, the person types the host's words; the device compares.** The joiner never displays words derived from
   a host key: no « host words from Hello » mistake is possible in the UI. Host side unchanged (compare-and-confirm,
   `Answer` bound to the words shown, PQ1d2c4a); whether it too should move to typing is a question for the pending
   R14 session of PQ1d2c4b (row R1 of `PROGRESS.md`), not decided here.
4. **AV-3, step 8 of §8.9.3** (Ask only): the host is admin of the received list and `liée(list, host)` is the key
   compared. The kept project is the verified device's, and every later connection to it proves that same key
   (§8.8.10), as Matrix MACs the device keys after its SAS.
5. **AV-4, the host shows its own words** in the « Visible nearby » card while visible (`Session.OwnWords`, existing).
6. **Entry reading** (« Saisie des mots », normative so that Go and `@inkwell/protocol` share vectors): split on non
   letters/digits, ASCII lowercase, four-letter prefix or exact short word, exactly four. Go decides; TS gives inline
   feedback (« read as: … », the entry's reading, never the expected words).
7. No wire change: `/inkwell/lobby/2.0.0` unchanged (§8.9.7).

## Data flow (joiner)

nearby row (Hello label only) → « Ask to join » → phase `verify`: one field, the reading shown under it, « Send
request » enabled once four words are read → `Session.Ask(peer, name, entry)`: `ParseEntry` (illegible: coded, nothing
connected) → `enter` connects (IV-7 window) → per attempt: open the lobby stream, `ProvenKey()` of its connection,
compare (≈ 55 ms Argon2id, LRU-cached) → write the Ask → wait (phase `asking`, own words shown, as today) → Welcome
verified (steps 1-8) → kept. Mismatch: coded `ask-words-differ`, the error next to the field, entry kept.

## Specification (French, in place; `CHANGES.md` entry « Bloc PQ1d2c6 »)

§8.2.3 IV-5 (a word mismatch ends without retry); §8.9 intro; §8.9.3 step 8; §8.9.4 joiner's Ask machine and the « both
ways » paragraph; §8.9.6 Ask bullet, new bullets « Ask, dans les deux sens » (AV-1 to AV-4) and « Saisie des mots », and
points (3) and (4) of what the comparison leaves; §8.9.7 no wire change; §8.9.8 decoders `lobby_ask_check`,
`fingerprint_entry`, `lobby_welcome_v2` context `host_hex`/`host_key_hex`; §8.9.9 model `AskMutual`.

## Model

`docs/protocol/tla/AskMutual.tla` (README « AskMutual »): host, joiner, a look-alike with its own identity, a quantum
forger under the host's identity, typos, a verified host that may bind another key; `MaxTries` 4 (the spec's
`RetryAttempts`) and `MaxLoss` 3. Verdicts (2026-12-09, after review round 2, TLC 1.8.0, `heavy.sh`, 16 runs, 10 s):
`AskMutual` and `AskMutualHonest` exhaustive with liveness, no error (420 and 27 distinct states, depth 17 and 15); all
ten mutants caught: no comparison, words of a claimed key, words of the Hello's connection, mismatch not stopping, first
attempt only, step 8 absent, words on the identity alone, host admitting without comparing, Ask written before the
comparison, Ask written on another connection than the one compared (MA10, review round 1); four witnesses reached
(look-alike connection, retry on the forger, step-8 stop, typo stop). `KeptBindsCompared` and `Receive` state step 8 as
the spec does: the bound key equals `ckey`, a ghost holding the key compared on the attempt that led to the Welcome. The
first form of the property (bound = the current connection's key) passed MA10 (1 140 distinct states, no error); MA10 is
caught by `AskOnlyToHost` (4 states). A connection's identity and proven key are constant, so there is no interval
between the comparison and the write (spec AV-1; TLS 1.3 has no renegotiation, [RFC 8446] §4.1.2); MA10 is the only way
the key written to can differ from the key compared.

## Residuals

Accepted properties of the spec (§8.9.6), not work left; tagged with this block until its review
accepts them (then « [accepted ADR NNNN] » if an ADR records them, as the integrator decides).

1. 44 bits per direction. Forging a device's words needs a key whose tag has the same top 44 bits, a second preimage of
   one fixed value: 2^44 ≈ 1.76 × 10^13 Argon2id evaluations on average. Estimate, not measured: an upper bound on the
   rate, set by memory bandwidth. One evaluation (Argon2id v0x13, t = 1, m = 65 536 KiB, p = 1, 8-byte tag; [RFC 9106]
   §3.2 step 5) computes each of its 65 536 one-KiB blocks from the previous block and one reference block, so it at
   least writes its 64 MiB once and reads 64 MiB of reference blocks: 128 MiB (1.34 × 10^8 B) of DRAM traffic. The
   previous block can stay on chip, but 64 MiB exceeds the H100's 50 MB L2, and a grind runs thousands of evaluations at
   once. At 3.35 TB/s ([NVIDIA H100]) one H100 does at most 3.35 × 10^12 / 1.34 × 10^8 ≈ 2.5 × 10^4 evaluations/s, so
   the grind takes at least 1.76 × 10^13 / 2.5 × 10^4 ≈ 7.0 × 10^8 s ≈ 22 H100-years per targeted device. The best known
   time-memory trade-off on one-pass Argon2id lowers the time-area product by about 2.1 ([RFC 9106] §7.2); counted in
   full against bandwidth, the floor is about 10 H100-years. A GPU with more bandwidth scales it down in proportion (8
   TB/s: about 4 years, trade-off counted). Conversely, 1-2 × 10^5 evaluations/s on one H100 (review round 1, #10) would
   need 13-27 TB/s of DRAM traffic, 4 to 8 times what the card has. The first draft counted 3 × 64 MiB per evaluation
   (the previous block read back) and gave about 30 GPU-years; 2 × 64 MiB is the minimum, hence the lower figure. The
   bound holds until that device's key changes. It is the same order as the existing host-side residual. A
   commitment-based session code would cut it to one online guess per join, but that option was set aside above.
   [PQ1d2c6]
2. The words are only as good as their path: words dictated by someone other than the host, not read on its screen,
   protect nothing (spec residual 4). [PQ1d2c6]
3. Denial of service by a look-alike (a request ends « words differ ») stays, as residual (1) of §8.9.6.
   [PQ1d2c6]

## Gate (draft for `gates/PQ1d2c6.toml`, cross-family review before the freeze)

Criteria and caps (s), measured on the step-1 tree (`docs/plans/drafts/pq1d2c6/gate-timings.md`): lint 60; pregate 90;
spec (the §8.9.x sentences and CHANGES entry) 20; tla (`INKWELL_TLA_ONLY`, 18 runs) 100; vectors-match-draft 30;
vectors-go 110; vectors-ts 60; fuzz-entry (target must exist) 60; go-named (`-race`, twice) 180; app-lan 120; go-mutants
G1-G12 300 (rehearsed: 12 s); ts-named 60; ts-mutants U1-U4 50; i18n-strings 30; e2e (ASK-1, 2, 4, 5, 6, 7; exactly six
passes) 360; regression (protocol `./...`; `-race` on transport, invite, app, i18n, cmd/inkwell; the p2p lobby,
link-proof and proven-key tests) 510. Sum 2140 s = 35.7 min ≤ 45 (9.3 min margin); the first draft (2660 s) left none,
so the regression was narrowed to the touched packages and their consumers. Red today for the right reasons: no
`ParseEntry`, no `lobby_ask_check` or `fingerprint_entry` decoder, no step 8, `Session.Ask` takes no words, no `verify`
phase, none of the named tests or mutants; the spec and model criteria already pass. Exit proof: T18 records the host's
words typed on the joiner and the joiner's words accepted on the host before admission; T19 shows a mismatch with no
request on the host. Then the `ux-walkthrough` (both screens) and an R14 session.

## Gate errata (owner's approval, 2026-12-10)

Three errata of the frozen gate, found at step 2 and replayed, corrected with the owner's approval (`docs/design/decisions-utilisatrice.md`, 2026-12-10): `ac-one-word` uses `cute` (a list word), the i18n type line follows the generator's sorted order, and the e2e grep excludes `UX-ASK-`. Detail and evidence: `gates/PQ1d2c6/REVIEW.md`, « Errata ». No criterion or bound is weakened.

## Sources

[RFC 6189]: https://www.rfc-editor.org/rfc/rfc6189.html
[Bluetooth SIG]: https://www.bluetooth.com/blog/bluetooth-pairing-part-4/
[Matrix spec]: https://spec.matrix.org/latest/client-server-api/#short-authentication-string-sas-verification
[mautrix-go]: https://git.sudo.is/matrix/mautrix-go/src/branch/main/crypto/verificationhelper/sas.go
[wormhole docs]: https://magic-wormhole.readthedocs.io/en/latest/welcome.html
[Signal 2016]: https://signal.org/blog/safety-number-updates/
[Tan 2017]: https://users.ece.cmu.edu/~lbauer/papers/2017/chi2017-fingerprints-author.pdf
[Kainda 2009]: https://cups.cs.cmu.edu/soups/2009/proceedings/a11-kainda.pdf
[BIP-39]: https://github.com/bitcoin/bips/blob/master/bip-0039.mediawiki
[RFC 9106]: https://www.rfc-editor.org/rfc/rfc9106.html
[RFC 8446]: https://www.rfc-editor.org/rfc/rfc8446#section-4.1.2
[NVIDIA H100]: https://www.nvidia.com/en-us/data-center/h100/
