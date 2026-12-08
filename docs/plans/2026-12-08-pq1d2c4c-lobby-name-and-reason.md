# PQ1d2c4c: the nearby lobby names the person, and an Ask says how it ended

Tier: complete (admission and what a device reveals on the LAN; `docs/engineering-principles.md` § 0). Findings
UX-ASK-4 and UX-ASK-3 of the 2026-12-07 walkthrough (`gates/PQ1d2c4br/SIMPLIFY.md` « Set aside »,
`docs/autonomous-decisions.md` row of 2026-12-07 on the neutral answer text).

## Need, from the person's side

Léa looks for Marc's document nearby. Today she reads « Rapport — fedora.home »: the machine's host name, which
Marc never chose and Léa may not recognise. She asks; Marc is away; after two minutes Léa reads « n'a pas accepté »
and believes Marc said no. Wanted: Léa reads « Rapport — Marc », and, when nobody answered, a message that says so
(« Marc n'a pas répondu »), distinct from a refusal.

## Today (evidence: `current-state.md` of this folder's drafts and the step-1 survey of 2026-12-08)

- mDNS (`_inkwell._udp`) announces the PeerID only (spec §18). The names come from the lobby's `Hello` reply
  `{machine str8 ; title str8}` (§8.9.1, `/inkwell/lobby/2.0.0`), served only while the admin's « Visible à
  proximité » window (10 min, runtime only) is open (`protocol/invite/decide.go`, `StageHello`). `machine` is
  `identity.MachineName()` (`os.Hostname()` cleaned, 40 runes).
- The person's chosen name lives only in the webview (`workspace.myName`, sent to members as presence `name`, at
  most 128 UTF-16 units). Go has no copy of it.
- IV-4 (§8.2.2): refusal, `T_ask` (120 s) expiry and the end of the window all answer `3 Refused (2 Declined)`
  (`decide.go`, `StageAnswer`). The joiner maps Declined to `CodeAskDeclined` (`internal/app/invites.go`, `askCoded`).
  Decline memory (64 devices, `T_ask`) answers Declined at once to a device refused by a person or by `T_ask`.
- Registry §20.7: `1` Invalid, `2` Declined, `3` Busy, `4` Failed, `5` reserved (ex-TooLarge).

## Decisions

1. **The sharer's chosen name in `Hello`.** The reply becomes `{machine str8 ; title str8 ; name str8}`. `name` is
   the name the person chose in Inkwell (the one members already see in presence), cleaned like an Ask's `name`
   (`identity.CleanName`, ≤ 40 runes), empty when the person chose none; the joiner shows `name` and falls back to
   `machine` when it is empty. The webview gives it to Go when the window opens: `Session.SetVisible(on, name)`
   (the name is captured at opening, so a rename shows at the next opening). **What it reveals:** the name is given
   only while the person has explicitly opened the 10-minute window to be found by people nearby, to any device on
   the LAN, as the machine name and title already are; outside the window nothing is served. This is the model of
   AirDrop's « Everyone for 10 Minutes » (Apple, iOS 16.2: receiving from everyone is a time-boxed opt-in that reverts to
   Contacts Only after 10 minutes, « to prevent unwanted requests »). Spec §18 is updated to list the name. Alternatives set aside: the member-list
   name (empty for the creator, chosen by an admin, not by the person); a name in mDNS TXT (visible without the window,
   and to every scanner, RFC 8882 § 3.2.2 analyses the leak of service instance names, read by any passive observer on the link).
2. **The end reason of an Ask.** A new reason `6 NoAnswer` (registry §20.7; `5` stays reserved): IV-4's `T_ask`
   expiry and the end of the window answer `6 NoAnswer`; only a person's refusal answers `2 Declined`. Decline memory
   keeps the reason it answered (a device refused by a person reads Declined again, one that timed out reads NoAnswer
   again) and still never remembers the window's end. The joiner maps NoAnswer to a new `CodeAskNoAnswer` with its
   own text, never a refusal's. Why the wire and not the clock: a timer on the joiner mislabels retries (IV-5), the
   decline memory and latency (tried and removed in PQ1d2c4br, `docs/autonomous-decisions.md`).
   What it reveals: that the person did not decide, which the joiner could already infer from the time it waited.
3. **No version bump.** §8.9 is « proposé », no release ever shipped the lobby, and nobody has used the application
   (owner, 2026-12-07): `/inkwell/lobby/2.0.0` is amended in place, recorded in `docs/protocol/CHANGES.md`. A peer of
   the earlier draft is not supported.
4. **Words in English, both sides (W105), unchanged.** The new texts follow the existing catalogs (fr, en).

## What must be proven

- Spec: §8.9.1 Hello reply, §8.2.2 IV-4 causes and reasons, decline memory, §20.7, §18 privacy line, CHANGES.
- Vectors `protocol/vectors/lobby2.json`: Hello with and without `name`, `name` of 255 bytes, over-long refused;
  Refused NoAnswer; reason 5 still refused at decode; an unknown reason refused.
- Model `docs/protocol/tla/Invitation.tla`: the reason the joiner reads equals the cause at the host (a person's
  refusal ⇒ Declined; expiry or window end ⇒ NoAnswer; the stream's end ⇒ no reply); decline memory replays the
  remembered reason. Mutants: expiry answers Declined; refusal answers NoAnswer; memory replays the other reason;
  window end remembered.
- Go: host emits the right reason per cause (`decide.go` table test, `rapid` model test over causes and memory);
  `Hello` carries the name given to `SetVisible`, cleaned, empty allowed; `askCoded` maps NoAnswer.
- Webview: the nearby row shows the name (machine when empty); the ask ending shows the no-answer text for
  `CodeAskNoAnswer`, the refusal text for Declined.
- One Playwright walkthrough with two instances (LAN loopback, as ASK-1): name shown; host does not answer, joiner
  reads « … n'a pas répondu »; host refuses, joiner reads the refusal.
- No netsim scenario: Ask is LAN-only and no netsim topology shares a LAN (PQ1d2c4 `current-state.md` § 6).

## Sources

- Apple, iOS 16.2 release notes and « Minimum system requirements for AirDrop » (support.apple.com/guide/iphone/aside/
  iphb1a2c7033/ios): « Everyone for 10 Minutes », then back to Contacts Only; MacRumors, 2022-12-07,
  https://www.macrumors.com/2022/12/07/airdrop-everyone-limit-ios-16-2.
- RFC 8882 (Huitema, Kaiser, 2020), « DNS-SD Privacy and Security Requirements », § 3.2.2 « Privacy Implication of
  Publishing Service Instance Names », https://www.rfc-editor.org/rfc/rfc8882.html.
- RFC 6763, DNS-SD, § 6 (TXT records are readable by every querier).
