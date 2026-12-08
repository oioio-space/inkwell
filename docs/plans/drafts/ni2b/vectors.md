# NI2br vectors: none

Status: 2026-12-08, block NI2br (it supersedes NI2b). Plan: `docs/plans/2026-12-08-ni2b-inbound-pause.md`. Spec:
§8.7.3 P-18, §8.7.5, §9.3.

NI2b's drafts (the `RESTART = 0x494B0002` code in `limits.json` and `syncack`, the end-of-stream decision vectors of
`syncack.json` and `syncorder.json`, the new `syncsignal.json`, the move of `sync-refusal-near-not-member-code` to
`0x494B0003`, `/inkwell/sync/3.0.0`) are withdrawn with that design: none of them is written.

NI2br has no vector, because it has no wire format of its own:
- no byte, code, field or protocol id changes (`/inkwell/sync/2.0.0` stays; `syncack.ProtocolID` unchanged);
- the rule lives in each end's reaction to a stream end (`internal/transport/p2p`, `serveInbound` and
  `dropQueuedLocked`) and in the webview adapter's handshake (`WailsNetworkAdapter.ts`, `admission.ts`), whose
  messages (`arrive`, `welcome`) and budget (§9.3, §16 row « poignée de main ») are unchanged;
- a decision function « end of an accepted stream → restart or not » would be one boolean (a FIN at a frame boundary
  or anything else); a vector corpus for it would test the classifier `readEnd`, already covered by the `inbound.json`
  decoders of PU1c (`inbound_lifecycle`). The proof is the named Go tests on real transports, the Vitest tests on the
  real adapters, and the model `NoSilentLoss`.

The gate `gates/NI2br.toml` checks this (criterion `spec`): no `RESTART`, no `0x494B0002` and no `sync/3.0.0` in the
spec, `limits.json` or `syncack`, and `syncack.ProtocolID` is still `/inkwell/sync/2.0.0`.
