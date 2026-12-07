# Diff: dcd6f36..PQ1d2c4b (worktree inkwell-PQ1d2c4b, uncommitted diff and untracked files)

Reviewer: Opus 5.5 (integrator), 2026-12-07. Gate: `gates/PQ1d2c4br.toml` (supersedes PQ1d2c4b's on the owner's word).
Out of scope: `gates/PQ1d2c4b.toml` and `docs/plans/drafts/`.

## Review history before this pass

- **Opus round 1 (8 points)** on the first implementation, all addressed before round 2.
- **Root cause found during round 1: Wails v3 marshals a service's errors with the service's own `MarshalError`**,
  then with its default (the error's exported fields, `{}` for ours), never with the application's
  `Options.MarshalError` (`pkg/application/bindings.go`, `Bindings.Add`). Every coded error therefore reached the
  webview as "internal" (rule L-9). Fixed once for every bound service by `codedService` in `cmd/inkwell/main.go`,
  proved by `TestBoundServicesAreCoded`.
- **Round 2, F1–F7**, all addressed.
- **Round 3: test strength.** The named mutant cases (M2, M4, M7, M11, M12, M13) were made to fail on their mutant
  for the stated reason, and `TestOnPendingSnapshotsAreSerialized` was added to prove the `publish` lock's ordering.

## Applied

- **`AskJoin.ask`: one error path instead of three.** The same four lines (error text, "stopped", forget the
  operation, stop the workspace's wait) were repeated after `OwnWords`, after the synchronous `Ask` call and after
  awaiting it. They are one `try` now, with a `stop(e)` helper; the turn check is unchanged. The `as unknown as
  Promise & { cancel }` cast is gone: the generated binding already returns `$CancellablePromise<JoinResult>`.
  The M2 and M12 anchors (`own = await Session.OwnWords();`, `words = undefined;`) are kept verbatim.
- **`AskJoin`: `state` renamed `phase`.** A variable named `state` makes Svelte read `$state` as a store subscription:
  svelte-check reported 7 errors in this file (and they would have failed `fe:check` at step 4).
- **`AskJoin.dialogOpen` is a plain prop.** It was `$bindable` but the component never writes it; the test harness
  passes it down.
- **`JoinRequests`: the unused `requests` prop is removed.** No caller and no test passed it; the card reads the
  store. (`JoinRequestBanner` keeps its own: its test uses it.)
- **Test typing in `joinRequests.test.ts` and `joinRequestBanner.test.ts`.** 8 svelte-check errors: named `ana`/`bo`
  requests instead of `rows[i]`, `Promise<void>` for the held answer, an explicit guard before clicking the banner
  action (its count is asserted just before). No assertion changed. The mutant anchors containing `${…}` carry the
  same `biome-ignore` comment as in `askJoin.test.ts`.
- **`invites.newHost`: no `OnPending` without a hook.** A closure that returned early made the Host take a snapshot
  under its lock on every change for nothing; with `OnPending` nil, `publishPending` returns at once.
- **`joinRequests` has a doc comment** (never nil, so an empty snapshot reaches the webview as `[]`).

## Set aside

- **`emitterOf` and `joinRequestsHook` stay separate.** Merging saves a few lines, but each has its own test (nil
  emitter before the application exists; payload and event name), which a merged function would have to rebuild.
- **`TestBoundServicesAreCoded` reads Wails' unexported `options` field by reflection.** Fragile across a Wails
  upgrade, but it fails loudly there (`IsValid`), and it is the only cheap proof that the root cause stays fixed.
- **`Workspace.followJoin` resets `listPending` and rethrows, as its caller `join` also does.** Kept: `AskJoin`
  calls `followJoin` directly, without that caller.
- **The second mutex in `invite.Host` (`publish`).** It looks redundant with `mu`, but it orders callbacks after
  their snapshot is read without holding `mu` across the callback; `TestOnPendingSnapshotsAreSerialized` proves it.
- **`App.openJoinRequests` waits two ticks.** Not changed without the Playwright run that would show one suffices.
- **`AskJoinTestHarness.svelte` lives in `src/ui/`.** Vitest needs a component to drive `dialogOpen` from a parent;
  the folder already holds test-only helpers.

## UX walkthrough round (ux-tester, two WebKit instances, then two Opus reviews)

- **Applied.**
  - The asker's four words overlapped in one row: `.boxed > *` made the bare list a flex row. A shared
    `WordList.svelte` now renders the words for both sides.
  - The host's answer feedback was hidden under the modal dialog. A first fix moved the toast into the open dialog;
    Opus rejected it (it breaks when the dialog closes, with nested dialogs and with queued notices). Redone the
    Adwaita way: the dialog carries its own feedback, inline in `JoinRequests` (`aria-live="polite"`, errors as
    `role="alert"` under their row, which stays answerable). An answer that ends after the dialog closed, or an
    expiry while it is closed, uses the app toast. `Toast.svelte` is unchanged.
  - The host is told when a request expires (`HostConfig.OnExpired` → `invite:expired`).
  - Layout at 1100x700: the waiting card comes first in the DOM (keyboard order = visual order), rows carry the
    dialog's padding, and the visibility row is label-left, checkbox-right.
- **Set aside.**
  - A clock-based "no answer" label for the asker was tried and removed: latency and IV-5 retries mislabel it both
    ways, and the host's decline memory answers a fresh Ask at once. The spec's neutral text (« n'a pas accepté »)
    is true for both cases. Carrying the reason on the wire is PQ1d2c4c, with the person's name instead of the
    machine name (UX-ASK-4).
  - The four words stay in English (owner's decision).
- **Root cause fixed on the way.** In-test mutant copies were named `Foo.<tag>.svelte`, and the source-scanning
  tests (`ui/external`, `ui/i18n`, `i18n/i18n1b`) excluded only two tag families, so a copy written by a parallel
  mutant test was sometimes scanned (intermittent failures in a full run). Every copy is now `Foo.mutant-<tag>`,
  excluded once by `*.mutant-*`.
- **Interface elements (H-2).** Every site of `AskJoin`, `JoinRequests` and `ShareDialog` carries its `data-el`
  name (37 added), so ShareDialog's 16 pending sites leave `pending.json` and no file is added to it; the two
  Vitest harness components are marked too, as the walk has no test-only exclusion and none was added.
- **Gate-named test kept.** `TestInviteRequestsEventEmitted` (named by the frozen gate) had been renamed in round 2; its name is restored.
- **One justified skip (`gates/guard-overrides.json`).** `TestOnJoinRequestsReceivesSnapshotsOverMDNS` skips
  without multicast, like the existing `TestLanAskAndAnswer`; the deterministic `TestOnJoinRequestsReceivesSnapshots`
  proves the same hookup everywhere, and both now check that the refused Ask ends as `ask-declined`.

## Security and secrets (vuln-guard, secret-guard)

- Peer-supplied names and words reach the page only through Svelte text interpolation (escaped); no `{@html}`.
- The four words compared are read from the clicked row's DOM (M4), so the answer binds what the host saw.
- `invite:requests` goes only to this device's own webview; no secret, key or token in the diff. `INKWELL_LAN` is
  declared in `.env.reference` (`lint:env`).

## Verified

- Go, default and `-tags server`: `scripts/heavy.sh timeout 600 go test -count=1 ./cmd/inkwell/ ./internal/app/
  ./internal/invite/`, all three packages ok; gofmt and go vet clean.
- Vitest: `askJoin`, `joinRequests`, `joinRequestBanner`, `projectChange`: 4 files, 76 tests passed, mutant cases
  M2, M4, M7, M11, M12, M13 included.
- svelte-check: 0 errors (15 before this pass); Biome clean on the five touched frontend files.
- After the UX round: all of `src/ui` Vitest, svelte-check, Biome, i18n check; WebKit e2e `ASK-` 6 passed and
  `ASK-1` alone exactly 1 passed; every new test (ASK-UX1–UX9) shown to fail against its mutant.
