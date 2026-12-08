# NI2b vectors (draft; they land with the code, not at the freeze)

Status: draft, 2026-12-08. Plan: `docs/plans/2026-12-08-ni2b-inbound-pause.md`. Spec: §8.7.3 P-18, §8.7.4, §8.7.5.

These vectors stay drafts at the freeze because a freeze must keep `main` green:
- `TestCorpus` requires every `proposed` vector of `protocol/vectors/`.
- `TestGenerateMatchesCommittedCorpus` requires the generator to reproduce the corpus.
- `TestLimitsMatchSpecification` requires each §16 row to match `protocol/testdata/limits.json`.

The implementer adds all of the following in the code commit, together:
- the generator (`protocol/cmd/vectors`);
- the JSON corpus;
- the reference automaton (written from the spec text, not from the code);
- the `protocol/syncack` functions;
- the §16 rows;
- `limits.json` and `limits.go`.

Each vector is `status: proposed`, `enforce: step-3`, `scope: transport`. Reset codes are written in decimal in
`context` or `events`, as in `syncorder.json`: `0x494B0001` = 1229651969, `0x494B0002` = 1229651970,
`0x494B0003` = 1229651971.

## 1. Code and protocol id (`protocol/syncack`, `protocol/limits.go`)

- `RestartCode = 0x494B0002` goes in `limits.go`, next to `SyncNotMemberCode`, as `SyncRestartCode`. It is re-exported
  by `syncack` as `RestartCode`, like `NotMemberCode`.
- `syncack.ProtocolID` becomes `/inkwell/sync/3.0.0`. `internal/transport/p2p.ProtocolSync` aliases it rather than
  repeating the string (one source of truth).
- `RefusalOf(code)` gains `Restart` for `RestartCode`. Spec §8.7.4 says RESTART « n'est pas un refus », so the type is
  renamed `ResetKind` or documented as the reading of a reset code, and the implementer records the choice in
  `SIMPLIFY.md`.
- `OnRefusal(role, Restart, …)`:
  - `RoleSession` → `RestartAction` (no close, paced by OB-6);
  - `RoleMove` → `AbandonRestartAction`.

## 2. `syncorder.json` (decoder `sync_refusal`): one changed vector, three new

| id | context.reset_code | role | expect.action | rule |
|---|---|---|---|---|
| `sync-refusal-near-not-member-code` (**changed**) | 1229651971 (was 1229651970, which is now RESTART) | session | `close_conn` | P-16: a nearby code is not a known code |
| `sync-refusal-restart` (new) | 1229651970 | session | `restart` | P-18 (S): RESTART before the ACK, nothing closed |
| `sync-refusal-restart-move` (new) | 1229651970 | move | `abandon_restart` | §8.7.5 move table |
| `sync-refusal-restart-late` (new) | 1229651970, `elapsed_ms` 14999, `attempt` 5 | session | `restart` | it depends on neither elapsed nor attempt (like not-member) |

The changed vector matters. It is the only place where the corpus states today that `0x494B0002` closes the
connection, so it must change in the same commit as the code. Otherwise `TestCorpus` turns red.

## 3. `syncack.json` (decoder `sync_ack_opener`): events after the ACK

New ops: `reset` takes an optional `code`; absent means another code, as in today's vectors. There are also
`conn_closed_other_alive`, `move_retire`, `peer_fin` and `restart_due`. New expects: `restart`, `paced` and
`watch_end`. Every vector starts with `open` / `return` / `byte 01` (expect `peer_up`, or `none` when
`peer_announced`). The list below gives the events after that.

| id | context | events after the ACK | rule |
|---|---|---|---|
| `sync-ack-opener-reset-restart` | session | `reset` code 1229651970 @200 → `restart` | P-18 (S) |
| `sync-ack-opener-reset-other-after-ack` | session | `reset` code 0 @200 → `close_conn` then `restart` (two expects, in order) | §8.7.5 « Ouvert … fin ou réinitialisation » |
| `sync-ack-opener-conn-lost-other-alive` | session | `conn_closed_other_alive` @200 → `restart` | P-18 (S) emitter, P-17 |
| `sync-ack-opener-conn-lost-last` | session | `conn_closed` @200 → `peer_down` | « plus de connexion » stays a departure |
| `sync-ack-opener-retired-reset` | session | `move_retire` @200 → `none`; `reset` on the retired stream @300 → `restart` | WatchRetired |
| `sync-ack-opener-retired-conn-lost` | session | `move_retire` @200; `conn_closed_other_alive` (the retired stream's) @300 → `restart` | WatchRetired |
| `sync-ack-opener-retired-peer-fin` | session | `move_retire` @200; `peer_fin` @300 → `watch_end`; a later `reset` on it → `none` | the watch ends when Y closes it |
| `sync-ack-opener-restart-paced` | session, `last_restart_ms` 0 | `reset` code 1229651970 @500 → `paced` (due at 2000); `restart_due` @2000 → `restart` | OB-6 pacing; a paced restart is due, never dropped |
| `sync-ack-opener-own-reset-carries-restart` | session | write failure @200 → `restart`, and the outgoing reset's code is 1229651970 | P-18 (S): own resets carry RESTART |

## 4. New decoder `sync_signal` (the receiver's decision), file `syncsignal.json`

Pure function `syncack.OnStreamEnd(end, code, hasSuccessor, openOthers int) Signal`, with
`Signal{ResetThis, RestartOn int}`. It has no I/O: the caller passes the set of X's accepted open streams.

| id | end | code | successor | open others | expect |
|---|---|---|---|---|---|
| `sync-signal-reset-other-with-successor` | reset | 0 | yes | 2 | `restart_on: 2` |
| `sync-signal-conn-lost-with-successor` | conn_lost | — | yes | 1 | `restart_on: 1` |
| `sync-signal-reset-restart` | reset | 1229651970 | yes | 2 | `restart_on: 0` (X restarted) |
| `sync-signal-no-open` | conn_lost | — | yes | 0 | `restart_on: 0` (X sees its own end) |
| `sync-signal-no-successor` | reset | 0 | no | 0 | `restart_on: 0` |
| `sync-signal-undeliverable` | undeliverable | — | — | 2 | `reset_this: RESTART`, `restart_on: 2`; no frame read |
| `sync-signal-order-give-up` | order_timeout | — | — | 1 | nothing; no frame dropped |
| `sync-signal-fin` | fin | — | yes | 1 | nothing (a clean end, rule P-11) |

`FuzzOnStreamEnd` is new: the function never panics, and `restart_on` never exceeds `open others`.

## 5. §16 rows that change with the code (`TestLimitsMatchSpecification`)

At the freeze no row changes: all 79 rows are byte-identical to `main`. In the code commit:
- « flux sync entrants par pair (§8.7.3) »: after « refus pour adhésion : code `0x494B0001` » add
  « ; signal `RESTART` : code `0x494B0002` (P-18), cadencé comme OB-6 ». In the « au-delà » column add
  « ; `RESTART` : l'émetteur redémarre, rien n'est fermé ». In `limits.json`, add `"SyncRestartCode": "1229651970"`
  to this row's constants.
- « accusé de session sync (§8.7) »: « refus, violation ou délai : flux réinitialisé, sa connexion fermée, elle seule
  (P-16), aucun événement » gains « ; `RESTART` n'est pas un refus (P-18) ». No constant.
- The OB-6 bullet of §16.3 already says the forced restarts follow its cadence. It is not a table row, so it is
  already in the freeze.

## 6. Points the implementer settles (and records in `SIMPLIFY.md`)

- `protocol/vectors/compat.json` (`versions-ok`, `versions-downgrade`) uses `/inkwell/sync/2.0.0` as the negotiated id
  of a HELLO example. It illustrates version negotiation and is not served. Either keep it with a note, or regenerate
  it with another example id. It must not suggest that 2.0.0 is still served (§20.6).
- `OnRefusal`'s type name (point 1).
