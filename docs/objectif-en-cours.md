# Objectif en cours

Registre lu par les outils (`scripts/gate.py`, `scripts/block_done.py`) : noms de blocs, lots et reports de critères.
Plus les décisions encore en vigueur. L'état d'avancement, l'ordre et le reste à faire vivent dans `PROGRESS.md`.
Récit des lots terminés et journal de pilotage : [`docs/archive/2026-11-objectif-journal.md`](archive/2026-11-objectif-journal.md).

## Registre des blocs

Une ligne par bloc (porte `gates/<bloc>.toml` quand elle existe) ; l'état et l'ordre vivent dans `PROGRESS.md`,
le récit de chaque bloc dans l'archive.

| Bloc | Rôle |
|---|---|
| L0, L1, L2, L3 | lots MVP : références et portes de performance, bac à sable, éditeur multi-fichiers (G-0a), tinymist (L3) |
| P2, P3 | protocole, étapes 2 et 3 d'ADR 0034 (signature N-1 ; profil CBOR et schémas) |
| RL1 | règle L de la spec sur sync/1, perte silencieuse corrigée |
| NI0, NI2a | réseau perturbé (netsim) et mesures de lien v1 ; réparation des attestations perdues (attente bornée, ATTEST_WANT, règle H) |
| WB, SP1, SP1b | budget d'écriture puis chemin d'envoi de sync/1 ; WB remplacé par SP1, SP1 par SP1b |
| CI1, CI1b | CI plus rapide (netsim dégradé seulement si touché) ; CI1 remplacé par CI1b |
| C5S | mesure de perte par la sonde de lien (ADR 0036) et clause C5 sûre |
| PB, RG | mesures de performance appariées et entrelacées ; garde de benchmark robuste à la mise en page du code |
| GR | reprise d'une porte critère par critère sur le même candidat |
| RC1 | reconnexion après redémarrage sans relais |
| SB1, SB1b | rapports de plantage et mémoire du bac à sable typst ; SB1 remplacé par SB1b |
| SI1, SI1b | indicateur de synchronisation honnête ; SI1 remplacé par SI1b |
| OI | une seule instance par profil et ouverture avec (OI1, OI2 : W41) |
| LF0, LF0a, LF0a2, LF0a3, LF0b | coloriage incrémental (W42) ; chaque variante remplace la précédente, LF0a3 livré, LF0b = analyseur Typst à état explicite |
| PR1 | présence correcte (W46 : départ, présence figée, couleurs ; R1) |
| SI1c | en-tête stable et lisible, amende DS-3 de SI1b (R1) |
| DU | mise à jour ciblée des dépendances pour R1 (`uuid` ≥ 11.1.1) |
| PF1 | light, no gate: every frontend build keeps the tracked `frontend/dist/.gitkeep` (Vite plugin `distPlaceholder`), so the PERF-START reference build no longer dirties its worktree; decision in `docs/autonomous-decisions.md` (2026-11-24) |
| PF2 | light, no gate: PERF-START timed on the measured program's own events (server readiness line, page mark), not on the driver's polling; ADR 0038 amendment 2026-11-25; decision in `docs/autonomous-decisions.md` (2026-11-25) |
| DEP1 | mises à jour des dépendances et audit des versions (W22, W48) |
| DEP4, DEP4r, DEP4s, DEP4p | Dependabot #12 (mise-action 5.4.0) et #14 sans Wails (xz, x/tools, blake3) ; DEP4r puis DEP4s (tout sauf la mesure) et DEP4p (la mesure seule) remplacent la porte DEP4, sur accord de l'utilisatrice du 2026-12-07 |
| CI3l, CI3lr | réutiliser le verdict de `fe:check` quand aucune de ses entrées n'a changé (empreinte SHA-256, jamais dans une porte ; W102) |
| JV1 | Java épinglé par mise (Temurin 25.0.5.1), en local et dans la CI formelle : un changement de JVM arrive par un commit, sa seule réexécution formelle complète est prévue |
| OBS1 | observabilité locale : point `metrics` du registre, mesures et état de débogage gardés sur l'appareil (W86) |
| Sans porte encore | AW1, PA, AA (audits), ST1, DG1, DG2, CP0 à CP5, LF0c, LF1, IM1, G-0b, G-0c, S13, N35, Fondations-extensibles |
| PQ1d2c1, PQ1d2c2a, PQ1d2c2b, PQ1d2c4, PQ1d2c4a, PQ1d2c4b, PQ1d2c4br, PQ1d2c5, PQ1d2c6 | bascule post-quantique de l'application (plan `docs/plans/2026-12-07-pq1d2c-switch.md`) : ouverture vérifiée en parallèle, écrivains v3, classique retiré entièrement (PQ1d2c3 fusionné dans PQ1d2c2b, W100), quatre mots du joignant, connexion reprouvée |
| FM1b-4j1, FM1b-4j2, FM1b-4j2b, FM1b-4j3 | un seul décodeur des messages repo par langage et présence fermée (plan `docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md`) : spécification, références et vecteurs ; application repliée sur la référence ; vecteurs hybrides en TS |
| WK1b | one application `import()` at a time on WebKitGTK 2.52 (plan `docs/plans/2026-12-20-wk1b-one-import-at-a-time.md`): the startup preloads after the root module, every entry import through `oneAtATime` |
| FM1b-4j4 | vectors for a demoted admin, a duplicate op and the sealed list (plan `docs/plans/2026-12-20-fm1b4j4-list-edge-vectors.md`): Go generates them, the TypeScript reference skips duplicates and seals at 1024 |
| CYC1 | a green candidate run before any code merge (plan `docs/plans/2026-12-20-cyc1-candidate-before-merge.md`): rule G-4 of `scripts/gate.py` and the shared checker `scripts/candidate_run.py`; Codex output cap documented |
| CYC1r | supersedes CYC1's gate (never green) after the owner's `/code-review`: closed exempt list `exempt()` in `scripts/gate.py`, G-4 self-contained in the base runner, one deadline in `scripts/candidate_run.py` |
| CYC1b | rule G-4 held at the push to `main`: the pre-push hook runs `scripts/candidate_run.py --pre-push` first, the pushed tip must be a green candidate run's head outside exempt paths and keep every `ci.yml` job key; `docs/autonomous-decisions.md` joins `BOOKKEEPING` |
| CMD1 | CLAUDE.md trimmed from 5,377 to at most 3,200 words without losing a rule: every removed unit accounted for in `gates/CMD1/MOVES.md` (`scripts/claude_md_moves.py`), each row judged by Codex; tool pitfalls in `docs/pitfalls.md` |
| FM1b-4j5 | the Go reference runner reads `hybrid_seal.json`, seals at 1024 after the held check and judges stands like the fold (plan `docs/plans/2026-12-20-fm1b4j5-runner-reads-seal.md`); spec §4.11.8 scope and `stored` defined |
| WC1g | the GTK walk waits on one deadline per subtest (`walkBudget` 240 s, capped 30 s before Go's test deadline) instead of unmeasured step bounds; named contracts `closeDeadline` and `gnomeQueryEndSessionReply`; the goodbye checked by its cause; the walk passes twice at a 25 % CPU quota |
| GG1b | gate-guard's `SCRIPT_REF` ends a script reference at its extension, so `scripts/<dir>/x.json` is no longer read as a script `x.js` (plan `docs/plans/2026-12-21-gg1b-script-ref-boundary.md`) |
| CG4 | rule G-4 also exempts another frozen gate's evidence (`gates/L.json`, `gates/L/<name>.md` with `gates/L.toml` present), so stacked blocks share one candidate run (plan `docs/plans/2026-12-21-cg4-g4-gate-evidence.md`) |
| CV1 | the tests of `protocol/cmd/vectors` read their vectors through one loader, kept so by a go/ast check run from the module's tests (plan `docs/plans/2026-12-21-cv1-vectors-loader.md`) |

## Lots suivants

L'ordre des blocs a une seule place : `PROGRESS.md`, « Cap à long terme » (la liste qui figurait ici, datée du
2026-11-08, est retirée le 2026-11-24 : elle contredisait cet ordre, G-0b compris).

### Lots connus et critères reçus en report

Chaque report (`status = "deferred"`) d'une porte vise un lot de cette liste ou un `gates/<lot>.toml`
existant, qui doit lister le critère à nouveau ; sinon `scripts/gate.py` le compte en échec. Un
critère reporté plusieurs fois figure dans chaque lot de la chaîne (PERF-MEM : L0 → L2 → G-0b).

```gate-lots
L2: PERF-TYPE-native PERF-MEM
L3: PERF-TYPE-native
G-0b: PERF-MEM
N35: native-cgo-darwin-windows seccomp-trace-arm64
Fondations-extensibles: PERF-START-plugins
```

## Décisions en vigueur

Déplacées le 2026-11-24 (une seule place par décision) : les décisions de l'utilisatrice dans
[`design/decisions-utilisatrice.md`](design/decisions-utilisatrice.md) (« Décisions de pilotage »), les décisions
techniques dans [`autonomous-decisions.md`](autonomous-decisions.md) (« Carried over from objectif-en-cours.md »).
Ce fichier ne garde que le registre lu par les outils.
| ORC2 | block worktrees are locked at creation (`git worktree add --lock`); `scripts/worktree.sh --remove` is the one removal path, fails closed (archive first) and is refused to Orca workers; `worktree-guard.sh` and the Codex and opencode denials refuse agent unlock/remove/move (plan `docs/plans/2026-12-21-orc2-worktree-lock.md`) |
| GE1 | `scripts/heavy.sh` clears every inherited `GIT_*` (but trace and debug) when entered from outside a job; `heavy-guard.sh` admits a test runner only when heavy.sh wraps it; `refbuild.py` and `pkg/selftest.sh` clear git's local variables; `gotest-caged.sh` retired (plan `docs/plans/2026-12-21-ge1-git-env-isolation.md`) |
| ED1u | ED1-E2E-1 waits until each side shows the other's name tag in the grid, then asserts the exact ADR 0026 bytes `C,"7"` on both disks (quoting while another person is in the file); ED1-E2E-3 starts from those bytes | `gates/ED1u.toml` |
| CG5 | `scripts/candidate_run.py --pre-push` exempts another frozen gate's evidence (`gates/L.json`, `gates/L/<name>.md`, gate read at the run head) as the gate mode does since CG4: one `at_head`, one `exempt_for(p, (lot, *lots), at_head)` filter for both modes; the refused push of GE1 (ORC2's GITHUB.md changed after the run) is replayed and passes | `gates/CG5.toml` |
| P2PT2 | a node-owned peerstore guard (libp2p.Peerstore) drops every `RecentlyConnectedAddrTTL` address write for a peer the node does not want, that is neither connected nor a relay, in one critical section with `ClearAddrs`, so identify can no longer resurrect a hung-up or dropped peer's addresses; TestHangupKeepsWant's race closed | `gates/P2PT2.toml` |
| P2PT3 | every dial of the node goes through `Node.connect`, which pins the caller's addresses in the node's peerstore guard for the call (`addrGuard.pin`, `Addrs`), so identify's last-disconnect sweep of `TempAddrTTL` addresses (or the store's cap, or a clear) can no longer leave a reconnect with « no addresses »; P2PT2-1..3 kept | `gates/P2PT3.toml` |
| RDV1 | the invitation rendezvous dial refuses every HTTP redirect (http.Client CheckRedirect returns http.ErrUseLastResponse through websocket.DialOptions.HTTPClient), with the typed errRedirected wrapping ErrRendezvous; a redirect loop, a 3xx to ws:// or to another origin no longer reaches a second request | `gates/RDV1.toml` |
| WC1h | a close retry no longer fails on an aborted attempt's write (a stale document save is excused only once a later save of the same document has succeeded), and each close-failed of the native walk names its cause, deadline, rejecting wait, rendered view and probe fate | `gates/WC1h.toml` |
| FR1 | a frozen gate is rehearsed by the machine before its freeze: `scripts/gate.py --rehearse` runs every criterion verbatim on the base plus the freeze delta and on the witness, records REHEARSAL.md with hashed logs, and rule G-5 recomputes the verdict at freeze | `gates/FR1.toml` |
| DEP5r | Dependabot #17 (go-minor-patch: coder/websocket 1.8.16, golang.org/x/{crypto,sys,text,tools}) and #15 (jdx/mise-action 5.6.1 on all four uses) applied; the deliberate deadcode analyzer pin moves to x/tools v0.54.0 with go.mod; DEP5-1..5 pin the rendezvous client's contract on the new websocket | `gates/DEP5r.toml` |
| FR1b | the rehearsal tests decide on a virtual clock, not on real sleeps: FR1-6 and FR1-7 run against a file-backed clock and a fake heavy.sh that holds its wait open until the runner's deadline check, and scripts/gate.py reads the clock before the deadline, so no interleaving or machine load changes a verdict | `gates/FR1b.toml` |
| TB1r | a test asserts a wall-clock bound only as a declared liveness bound: `scripts/clock_bounds.py --census` accounts for every time token of the test scope, `--check` (task `lint:clock`, in pregate and CI) refuses a new undeclared bound, a cost asserted by the clock or a real-time synchronization; values live in `testdata/clock-bounds.json` with measured evidence, today's sites in a shrink-only ledger removed by slices TB1a–TB1g (plan `docs/plans/2026-12-22-tb1-clock-bounds.md`) | `gates/TB1r.toml` |
| CG6 | one evidence classifier `gate.classify(path, owner, gated)` for gate mode and `--pre-push`, path-classification equivalence proved over mixed index states; the pushed range's lots no longer exempt the paths that select them (six-case probe); MQ1 measured and split out as MQ2 | `gates/CG6.toml` |
| SF1 | the sidecar fetch retries every transport fault not named final (at most four requests, full-jitter backoff 1-2-4 s capped at 8 s, Retry-After honoured on 429/503, an attempt abandoned under 32 KiB/s over a sliding 30 s window, a deadline per archive of its size at that floor plus 3 min), never a final one (pin mismatch, refused redirect, certificate, DNS not found, refused connection, 4xx but 408/429, 501, 505); every CI job that reaches `sidecar:fetch` restores the sidecar cache first, workspace path only (SF1-5); plan docs/plans/2026-12-22-sf1-sidecar-fetch-transient.md |
| CT1 | TestCloneThreeFallback observes threads at synchronous points: tinymist's count is read at its initialize answer, and a glibc fixture holding N threads on a barrier proves the clone3 → clone fallback under tier F (exact threads = N + 1); mutants MS14 and MC1 must fail raw, glibc, tinymist (and typst for MC1); green 20 of 20 on one CPU, where the old 1 ms sampler failed 13 to 19 of 20 |
| MQ2 | the pre-push hook runs only what a push still needs: a push to `main` proven by a green candidate run (not « no run needed ») from a clean tree equal to the tip, whose head..tip the netsim selector (CI1) calls inert, runs `ci:core` (only the netsim, which the run ran, is skipped); a `candidate/*` push runs `ci:publish` (`lint:actions`, gitleaks over the pushed commits); rule G-4 fails closed; anything else runs the full CI | `gates/MQ2.toml` |
| FR1c | a freeze rehearsal's base tree is prepared like a worktree: scripts/gate.py's REHEARSE_SETUP runs the build inputs of scripts/worktree-prepare.sh (the pinned sidecars, verified by cmd/sidecar-fetch against the base tree's manifest, and the Wails bindings), and a test keeps the two lists equal, so a Go or frontend test criterion runs on the base as on the witness | `gates/FR1c.toml` |
| FR1d | a witness may drop a frozen spec test's freeze guard and nothing else: a `*_test.go` of the freeze delta is admitted when its frozen content is exactly `//go:build <guard>`, a blank line, then the witness's content, mode unchanged, `<guard>` being a tag the gate's criteria pass with `-tags` and the lot's own (its id in lower case and a suffix); every other change stays a finding (FR1d-1, FR1d-2, 7 mutants) | `gates/FR1d.toml` |
| MB1 | the member-budget test asserts only what the host promises: concurrent same-key Asks supersede each other (IV-3) before the budget is consulted, so TestHostV2MemberBudget counts served, refused and superseded outcomes deterministically under testing/synctest, and mutants F1-F5 of the budget and supersede paths die | `gates/MB1.toml` |
| RDV2 | a rendezvous error's text is inkwell's alone (one `rendezvousFault` in `internal/invite/mailbox.go`: step and a closed class read from the error's type, a status or close code as a number, never a byte the server sent, nor its cause in the chain but a context's end); the host refuses, before claiming it, a nameplate that is not 1 to 30 digits through `protocol/invite.CheckNameplate` (bound from the word list; 13 vectors `invite_v2_nameplate`); a repeated JSON member is refused without its name; `Invitation.CodeError` is removed and an invitation without a code is logged at Info in those words; frozen after MB1 | `gates/RDV2r.toml` |
| DC1 | `scripts/deadcode.sh` compares both ways: a new unreachable exported name and a stale baseline line (now reachable or gone) each fail, named; `--report`/`--baseline` seam with fixture tests DC1-1..4; the six lines made reachable by PQ1d2c leave the baseline | `gates/DC1.toml` |
| RDV4 | a connect error's text is the client's alone: the ticket address enters it only printable-ASCII without a blank, at most 255 bytes and quoted (`boundAddr`), otherwise a placeholder naming only the length; a dial failure's text is rebuilt from the parsed addresses and a closed class per cause (`boundDial`), never the dialer's or the parser's own text, the typed chain intact; a known `error`-frame reason (« crowded ») maps by exact equality to inkwell's words | `gates/RDV4.toml` |
| MB2 | §8.2.1 states the supersession criterion (the requests of one device waiting for the admission lock: a Redeem, a member's Ask decided without asking anyone by IV-2, an accepted Ask; a stranger's Ask enters it only at the accept, and `3 Busy` is a stranger's answer), and `Invitation.tla` routes a member's Ask through the lock (`Enqueue`, `HostCommit` IV-2) with invariant S13 (`SupersededSilent`) in five sound configs and mutant MI22 that S13 catches, registered in `scripts/tla-check.sh` | `gates/MB2.toml` |
| MB3 | `TestNewerRequestSupersedes` (`internal/invite/admission_test.go`, IV-3) runs in a `synctest.Test` bubble and observes « n requests wait for the admission lock » with `synctest.Wait` and an exact `DecisionsWaiting` check, no 10 s wall-clock deadline nor millisecond poll; the TB1 ledger drops the retired `deadline` entry of that file and `lint:clock` passes | `gates/MB3.toml` |
| LOB1 | the node holds the lobby stream bound the specification promises (§16.1, salon 4 = `protocol.LobbyStreams`): `ProtocolLobbyV2` limits read `wire.LobbyStreams`, the private `maxLobbyStreams = 2` is gone; `TestLobbyStreamBound` (4 held at once, the 5th reset with StreamResourceLimitExceeded, no clock) and `TestLobbyRoundTrip` pass under `-race` (30 runs), mutants L1/L2 killed by the new test alone | `gates/LOB1.toml` |
| TB1c1 | the clock-bound measurement harness (`scripts/clock_p99.py`: `run`, `measure` in the pinned CI image through `scripts/ci-image.sh`, `host`), the Python runner first (unittest's own durations through the harness's in-process driver, alone and with its file, U and floor as the TB1 plan says), the `py` host factor measured by a step of the `checks` job, the Python census's enclosing test and `test:py` cap, `py` among the lint's runners, and the first row declared end to end (`py-qpush-stub-run`) | `gates/TB1c1.toml` |
| TB2a | the clock census and lint cover the Python tooling tests (`scripts/**/*_test.py` and the gate self-test, read as syntax trees, the TB1 classes and kinds); the ledger gains every Python site by transfer T2 with its reason, slices TB2b (cost, misuse) and TB2c (liveness, unattributed); `lint:clock` passes; PyCensus tests and the scanner's mutants P1-P91 killed | `gates/TB2a.toml` |
| ORC4 | the method uses Orca as ORC1 said: `scripts/worktree.sh` creates one orchestration Run per block (`inkwell block <bloc>`, id kept in the worktree metadata) and shows the tree `in-progress`; `scripts/candidate.sh` shows it `in-review` after the push; `scripts/orca/run.sh <bloc>` rebinds a new session to the block's Run; Orca lists block worktrees (`external-worktree-visibility show`); « main CI red » runs on Claude Haiku, report only; tests ORC4-1..7 and mutants A-J; the ORC1 verdict is measured in its Bilan | `gates/ORC4.toml` |
| MB4 | the synctest tests of `internal/invite/mb1_test.go` release every held goroutine on every exit: `release` and `held.release` are closed by a `sync.OnceFunc` deferred right after each channel is made, so a failing check fails its test alone instead of ending the bubble in a deadlock panic that stops the package (MB4-1..4; MB1 F1-F5 still killed, no « r » gate) | `gates/MB4.toml` |
| LOB2 | the check of CV1 is the package `protocol/cmd/vectors/internal/loadercheck`, its tests beside it and run by `go test ./...` (52 cases), and `TestVectorsReadOnlyThroughLoader` calls it in-process: no child process, no wall clock, no cached pass after a change to the checker; `testdata/loadercheck` stays as the thin command CV1 builds; it still fails with R2 and R6 on a corpus read outside the loader, the TB1 ledger drops the retired entry; `scripts/block_done.py` step 6 treats a package with no mutant at all as nothing to measure (uncovered mutants stay void) | `gates/LOB2.toml` |
| QT1 | `mise run quotas` reads the live state and return date of each executor (Antigravity, Grok, Codex, each Gemini model, OpenRouter, Groq, Cloudflare; Orca exposes none) through `scripts/quotas.py`, one reader per executor, tested offline on recorded scenarios (`--replay`); a Gemini verdict is reused so a run does not spend the 20 daily requests; no key is printed or kept and no redirect is followed; the static renewal file, its variable and the bash script are gone | `gates/QT1.toml` |
| TY1 | a typed key reaches the Automerge document within 100 ms whether or not the page paints: `afterNextPaint` (`frontend/src/ui/afterPaint.ts`, a task after the next paint or the deadline, once, cancellable) is the one yield after paint, shared by the editor sync and `afterPaint`; a flush or a rebase voids the pending write; a window that paints keeps the after-paint write (L3); proven by Vitest on fake timers and a held frame, code mutants and a two-person WebKit spec with the frames withheld | `gates/TY1.toml` |
| CL2 | a write as of past heads (merge of an outside edit, rebase of waiting keys, pending text) leaves the `before` and the `patches` of the handle's `change` event right: they bring that write's changes alone (with `fileWins` on a conflict, its correction too). Proved not a defect: the library's in-place `changeAt` (Automerge 3.5.0; 3.6.0 fixes the heads of `before`, not the patches) does report the earlier change again, and no product path takes it since ES1 (`writeAt`); regression on a real Repo, DocHandle and editor with its canary; no product change | `gates/CL2.toml` |
| SB2p | the `.deb` ships the AppArmor profile of ADR 0044 point 6 as a conffile, loads it on install and unloads it on removal; `inkwell --check` prints the sandbox tier and compiles and completes; the installed package opens a window with a rendered preview on a stock Ubuntu 24.04 (CI job `stock-window`, desktop VM), tier N with the profile and F without (plan `docs/plans/2026-12-30-sb2p-apparmor-package.md`) | `gates/SB2p.toml` |
