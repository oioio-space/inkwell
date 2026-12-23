# RDV2 — vectors (draft, step 1, 2026-12-22)

Spec: §8.4.1 (« le *nameplate* alloué »), §8.4.8 (decoder `invite_v2_nameplate`). Plan:
[2026-12-22-rdv2-handshake-error-text.md](../../2026-12-22-rdv2-handshake-error-text.md), « Design ».

## 0. Where they live

As `drafts/pq1d2c6/vectors.md` § 0 (memory rule « freeze keeps main green »): every case below fails today's code (no
decoder `invite_v2_nameplate`, no `protocol/invite.CheckNameplate`), so the freeze commit leaves `protocol/vectors`
untouched and this table is the frozen content. At the code step the generator gets the cases (never JSON by hand):
`protocol/cmd/vectors/invitev2.go`, after the `invite_v2_code` cases, through its helper `v` (status `proposed`,
enforce `step-3`, scope `transport`, ids `invite-v2-nameplate-<id>`); `invite.json` goes from 122 to 135 cases; the
gate's `vectors-match-draft` pins the generated ids, inputs, verdicts and expectations to this table.

Three implementations read the cases:

- the conformance reference (`protocol/conformance/invite.go`, decoder table): `invite.CheckNameplate(string(input))`,
  verdict through `inviteVerdict`, `{"nameplate": input}` when accepted;
- the independent runner (`protocol/cmd/vectors/invitev2_test.go`, `TestInviteV2CryptoVectors`): it derives the bound
  from the spec's text alone, 64 less three hyphens less the longest odd, even and odd words of `pgp-words.txt` (read
  by its own `pgpWords()`), and accepts exactly 1 to that many bytes `0`–`9`; it imports no `CheckNameplate`;
- `runnerDecoders` (`protocol/conformance/runner_mutation_test.go`) lists the decoder, so a runner that skips it fails.

## 1. `invite_v2_nameplate` (the rendezvous server's nameplate; status proposed, enforce step-3)

`input` is the nameplate's bytes (the `nameplate` member of the server's `allocated` frame, already decoded from
JSON); `expect` is `{"nameplate": <input>}` when accepted, `{"error": "malformed"}` when refused.

| id | input (shown as text; bytes in UTF-8) | verdict | why |
|---|---|---|---|
| one | `7` | accept | one digit, the shortest |
| zeros | `007` | accept | leading zeros are digits (the code keeps them) |
| longest | 30 × `9` | accept | the bound: with the longest three words the code has exactly 64 characters |
| too-long | 31 × `9` | reject | one digit past the bound: some three words make a code of 65 characters |
| empty | `` (no byte) | reject | no nameplate |
| plus | `+42` | reject | a sign is not a digit |
| minus | `-1` | reject | a hyphen would add a word to the code |
| letter | `4a` | reject | not a digit |
| space | ` 7` | reject | no blank is trimmed |
| newline | `7\n` (0x37 0x0a) | reject | a control byte (what would forge a log line) |
| hyphen | `7-8` | reject | the code would have five parts |
| arabic-indic | `٣` (U+0663) | reject | a Unicode digit is not an ASCII digit |
| fullwidth | `７` (U+FF17) | reject | likewise |

13 cases: 3 accepted, 10 refused. The bound 30 is the spec's number for the list it publishes; both references derive
it from the list, so a list with longer words lowers it everywhere at once.
