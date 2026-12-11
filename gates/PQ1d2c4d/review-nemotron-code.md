# PQ1d2c4d: free cross-family code review (Nemotron 3 Ultra, raw)

merge
| # | finding | severity | evidence | suggested fix |
|---|---------|----------|----------|---------------|
| 1 | Frontend `holds` timer runs while dialog closed, wasting CPU | minor | `AskJoin.svelte:81-86` `$effect` updates `now` via `setTimeout` regardless of `dialogOpen`; component stays mounted in `ShareDialog.svelte:215` | Gate the effect on `dialogOpen` or unmount `AskJoin` when dialog closed |
| 2 | `holds` map never purged, grows unbounded over session | minor | `AskJoin.svelte:63` `holds` only added in `stop:195`; `holding:89-91` checks expiry but never deletes | Delete `holds[peer]` when `holding(peer)` becomes false in the effect |
| 3 | `ShareDialog.rename` silently ignores `SetVisibleName` errors | minor | `ShareDialog.svelte:111-114` `.catch(() => undefined)` swallows `errNoProject`; UI shows new name but Go rejects it | Show a toast or revert field on error; or accept as benign (next `SetVisible` syncs) |
| 4 | `TestNearbyFollowsRename` uses real time/mDNS (30s, 200ms poll) — flaky integration test | minor | `internal/app/pq1d2c4d_test.go:1015-1050` `time.Sleep`, `time.Now()`, requires mDNS; gate criterion `app-lan` | Keep as LAN integration test; unit tests (T1-T3) use fake clock for correctness |
| 5 | `visibleUntil` timer in `ShareDialog` may drift from Go's window expiry | minor | `ShareDialog.svelte:59-71` sets timer from `Session.VisibleUntil()`; system clock drift causes UI/Go mismatch | Acceptable — Go is authority; timer is UI hint only |
| 6 | `AskJoin` `now` state updated from two sources (timer + `stop`) | minor | `AskJoin.svelte:84` timer callback `now = Date.now()`; `stop:194` `now = Date.now()` — both use real time, consistent in practice | No fix needed; both use `Date.now()` |
| 7 | `TestSetVisibleNameThroughSession` lacks concurrent `Rename`/`SetVisible` race test | minor | `internal/app/pq1d2c4d_test.go:972-1011` sequential only; locking in `flow.go:300-307,277-295` is correct but untested under contention | Add a `-race` test with concurrent goroutines calling `Rename`/`SetVisible`/`Hello` |
| 8 | `errNoWelcome`, `errNoRestart`, `errNoProject` remain uncoded (known) | minor | `PROGRESS.md:79`, `change.go:28,31,34` plain `errors.New`; webview shows « erreur interne » | Tracked for coherence block (owner); not in scope of this block |
| 9 | `JoinRequests` empty-row fix correct but `{#if waiting.length}` hides list structure | minor | `JoinRequests.svelte:50-55` wraps `<ul>`; `R1e` test passes; `.boxed > *` min-height 52px preserved | Correct per UX-ASK-10; no fix needed |
| 10 | CSS fix for UX-VER-3 correct: `min-width:160px` + `flex-wrap:wrap` | minor | `adwaita.css:253,264-265`; `UX-VER-3.spec.ts:173-218` verifies at 360px no overflow, fields ≥160px | Correct; no fix needed |
| 11 | `errLeaving` correctly coded with `restart-pending`; all callers use `errors.Is` | minor | `change.go:25` `i18n.Coded`; grep shows zero `errLeaving ==` comparisons; `pq1d2c4d_test.go:122-123` tests both | Correct; no fix needed |
| 12 | Privacy (UX-ASK-7) fully enforced: `Rename` cleans, never opens/extends window, `Hello` serves only while open | minor | `flow.go:300-307` `Rename` under lock, `openLocked` gate; `flow.go:475-481` `hello()` via `visibleName`; `pq1d2c4d_test.go:12-75` T1-T2 verify | Correct; no fix needed |
