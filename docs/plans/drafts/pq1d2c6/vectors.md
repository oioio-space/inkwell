# PQ1d2c6 — vectors (draft, step 1, 2026-12-09)

Spec: §8.9.6 (AV-1 to AV-4, « Saisie des mots »), §8.9.3 step 8, §8.9.8 (decoders `fingerprint_entry`,
`lobby_ask_check`, `lobby_welcome_v2` context `host_hex`/`host_key_hex`). Model: `docs/protocol/tla/AskMutual.tla`.

## 0. Where they live

As `drafts/pq1d2c4c/vectors.md` § 0 (memory rule « freeze keeps main green »): every case below fails today's code (no
decoder `fingerprint_entry` nor `lobby_ask_check`, no step 8), so the freeze commit leaves `protocol/vectors` untouched
and these tables are the frozen content. At the code step the generators get the cases (never JSON by hand):
`fingerprint_entry` in `protocol/cmd/fingerprint-vectors/main.mjs` (independent, Node; `fingerprint.json` has no
`scope`, so `@inkwell/protocol` runs it too), `lobby_ask_check` and the step-8 cases in the lobby2 generator; the
gate's `vectors-match-draft` pins the generated ids, verdicts and expectations to these tables.

Keys and identities are those of existing `fingerprint.json` cases, by id: `fp-golden` (host H: words « expect maid
patient cushion », indices 642 1072 1288 435), `fp-key-last-byte` (H's identity, another key: the forger Q; « unknown
leisure grant sell »), `fp-id-other` (another identity, H's key; « kitchen rubber size wine »).

## 1. `fingerprint_entry` (« Saisie des mots »; status proposed, enforce step-3)

| id | entry (UTF-8) | verdict | expect |
|---|---|---|---|
| en-exact | `expect maid patient cushion` | accept | indices [642, 1072, 1288, 435] |
| en-upper | `EXPECT Maid PATIENT cushion` | accept | same |
| en-separators | ` expect·maid, patient-cushion\n` (U+00B7, comma, hyphen, newline, spaces) | accept | same |
| en-prefix4 | `expe maid pati cush` | accept | same |
| en-beyond4 | `expectation maid patients cushy` (letters after the fourth ignored) | accept | same |
| en-short-exact | `act add zoo abandon` | accept | [19, 25, 2047, 0] |
| en-short-not-prefix | `act` read as `act` (19), not `action` (20): `act maid patient cushion` | accept | [19, 1072, 1288, 435] |
| en-four-of-action | `acti maid patient cushion` | accept | [20, 1072, 1288, 435] |
| rj-three | `expect maid patient` | reject | why `count` |
| rj-five | `expect maid patient cushion zoo` | reject | why `count` |
| rj-empty | `` | reject | why `count` |
| rj-only-separators | ` · , ` | reject | why `count` |
| rj-not-a-word-4 | `expx maid patient cushion` (no entry starts with `expx`) | reject | why `not-a-word` |
| rj-not-a-word-short | `exp maid patient cushion` (three letters, no entry `exp`) | reject | why `not-a-word` |
| rj-accent | `élève maid patient cushion` (a letter outside a–z) | reject | why `not-a-z` |
| rj-digit | `expect ma1d patient cushion` (a digit inside a word) | reject | why `not-a-z` |
| rj-fullwidth | `ｅｘｐｅｃｔ maid patient cushion` (U+FF45…: letters, not ASCII) | reject | why `not-a-z` |
| rj-turkish-i | `EXPECT MAİD PATIENT CUSHION` (U+0130: no locale folding) | reject | why `not-a-z` |

`not-a-z` (a digit, or a letter outside a–z, kept by a word) is checked before `not-a-word`, `count` last: the first
failing token from the left decides `why`; a reject case names one cause only.

## 2. `lobby_ask_check` (AV-1, AV-2; status proposed, enforce step-3, scope transport)

| id | host_hex / proven_key_hex | entry | expect |
|---|---|---|---|
| ac-match | fp-golden id / fp-golden key | `expect maid patient cushion` | `send` |
| ac-match-prefix | fp-golden | `EXPE maid pati cush` | `send` |
| ac-forger | fp-key-last-byte (H's identity, another key) | H's words | `stop`, `words-differ` |
| ac-lookalike | fp-id-other (another identity, H's key) | H's words | `stop`, `words-differ` |
| ac-one-word | fp-golden | `expect maid patient cute` (last word differs) | `stop`, `words-differ` |
| ac-order | fp-golden | `maid expect patient cushion` (two words swapped) | `stop`, `words-differ` |
| ac-own-words | fp-golden | the joiner's own words, `describe animal together latin` (fp-real-keys: a person who types her own) | `stop`, `words-differ` |
| ac-illegible | fp-golden | `expect maid patient` | `stop`, `entry-illegible` |
| ac-key-size | fp-golden id / 1951-byte key | H's words | `stop`, `words-differ` (no words for a key of the wrong size: the check never matches, as `FingerprintV2`'s placeholder) |

## 3. `lobby_welcome_v2`, step 8 (Ask; status proposed, enforce step-3)

Each Ask case gains `host_hex` and `host_key_hex`; existing Ask cases get the host's identity and key that their list
already binds (no change of verdict). New cases, on a single-admin list built as the existing Ask cases:

| id | list | host_hex / host_key_hex | expect |
|---|---|---|---|
| wv-ask-host-bound | genesis by H (key KH), Add of the joiner by H | H / KH | `joined` |
| wv-ask-host-other-key | the same list | H / KQ (the connection proved another key) | `stop`, at `end`, step 8 |
| wv-ask-host-not-admin | genesis by A, Add of H as writer, Add of the joiner by A | H / KH | `stop`, at `end`, step 8 |
| wv-ask-host-absent | genesis by A, Add of the joiner by A (H not a member) | H / KH | `stop`, at `end`, step 8 |
| wv-redeem-no-step8 | an existing Redeem case | absent | unchanged (step 8 is Ask-only) |

Step 7 (own key) is checked before step 8: a list failing both stops at step 7.

## 4. Seeds and fuzz

The entries of § 1 seed a new fuzz target `FuzzParseEntry` (`protocol/fingerprint`): never panics; an accepted entry
gives four indices < 2048; re-reading the words of those indices accepts with the same indices; any entry made of four
list words separated by spaces is accepted.
