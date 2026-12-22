# MQ2 — measurement of A and D (2026-12-22)

Window: since CYC1, 2026-12-20 12:00 local (CET) → 2026-12-22 19:30. Sources: the metrics store's push events
(`~/.local/state/inkwell/metrics/events.jsonl`, written by `scripts/qpush.sh`: start and end of each attempt, outcome,
failing task) and `gh run list --workflow ci.yml --limit 100 --json databaseId,headBranch,event,conclusion,createdAt,updatedAt,headSha,attempt`
(times in UTC, one hour behind the push events). A push is classed by the checkout it came from: a block worktree
(`inkwell-<block>`) is a candidate push (A), the main checkout a push to `main` (D); approximate, since a candidate can
be pushed from the main checkout. « Full CI » = an `ok` attempt longer than 5 min.

## Local pre-push CI (the script below, run on 2026-12-22 19:40)

```
## candidate: 39 attempts, 32 full CI passes, mean 20.9 min, median 20.8 min
   not ok: 12-20 18:47 inkwell-CMD1 pregate_failed pregate 0.3
   not ok: 12-20 23:10 inkwell-WC1g pregate_failed pregate 0.3
   not ok: 12-20 23:13 inkwell-WC1g push_failed fe:check 2.2
   not ok: 12-21 12:38 inkwell-NC2b pregate_failed inventory 0.1
   not ok: 12-21 16:36 inkwell-ED1u pregate_failed lint 0.4
   not ok: 12-21 19:58 inkwell-P2PT2 pregate_failed lint:mutants 0.0
   not ok: 12-22 03:51 inkwell-WC1h pregate_failed inventory 0.1
## main: 27 attempts, 22 full CI passes, mean 18.0 min, median 16.8 min
   not ok: 12-21 11:54 inkwell push_failed  0.3
   not ok: 12-21 13:03 inkwell push_failed  0.3
   not ok: 12-21 14:55 inkwell push_failed  0.4
   not ok: 12-21 18:56 inkwell push_failed lint 0.5
   not ok: 12-21 21:04 inkwell push_failed  0.7
```

- A stopped one candidate in its CI (WC1g, `fe:check`, 2.2 min); the six other stops were `pregate`, which MQ2 keeps.
- D's five stops all took under 1 min: four G-4 refusals (empty failing task, before the CI) and one `lint` stop at
  18:56 on 2026-12-21 whose tip, CG5's `6d8441f4`, was pushed unchanged and green at 19:13 (run 50866606807): no
  defect of the pushed tree.

```python
"""MQ2 measurement: local pre-push CI per push kind since CYC1 (2026-12-20 12:00), from the metrics store's push events."""
import json, datetime, statistics, sys
since = datetime.datetime(2026, 12, 20, 12, 0).timestamp()
ev = [json.loads(l) for l in open(sys.argv[1]) if '"kind":"push"' in l]
starts, out = {}, {"candidate": [], "main": []}
for e in ev:
    if e["phase"] == "start":
        starts[e["cwd"]] = e["ts"]; continue
    s = starts.pop(e["cwd"], None)
    if s is None or e["ts"] < since: continue
    kind = "main" if e["cwd"].rstrip("/").endswith("/inkwell") else "candidate"
    out[kind].append((datetime.datetime.fromtimestamp(e["ts"]).strftime("%m-%d %H:%M"), e["cwd"].split("/")[-1], e["outcome"], e["failing_task"], round((e["ts"]-s)/60, 1)))
for kind, rows in out.items():
    ok = [r[4] for r in rows if r[2] == "ok" and r[4] > 5]
    print(f"## {kind}: {len(rows)} attempts, {len(ok)} full CI passes, mean {statistics.mean(ok):.1f} min, median {statistics.median(ok):.1f} min")
    for r in rows:
        if r[2] != "ok": print("   not ok:", *r)
```

## GitHub runs of ci.yml in the window

Red candidate runs, all after a green A: 50649762940 (desktop-walk), 50689858781 (netsim), 50819475902 (ci-e2e-2),
50870727486 (desktop-walk), 51014053541 (ci), 51034650456 (ci), 51133940587 (sandbox-tier-n). Red runs of `main`
after a green D: 50954406869 (desktop-walk), 51129591782 (netsim). Failed jobs read with
`gh run view <id> --json jobs`.

| Created (UTC) | Event | Branch | Conclusion | Minutes | Head | Run |
|---|---|---|---|---|---|---|
| 12-20T12:37 | workflow_dispatch | candidate/cyc1 | success | 20.8 | 9fa0d742 | 50626080795 |
| 12-20T13:48 | workflow_dispatch | candidate/cyc1-2 | cancelled | 2.6 | 67664dde | 50633319257 |
| 12-20T14:33 | workflow_dispatch | candidate/cyc1r | success | 21.4 | 362fc5b0 | 50638026348 |
| 12-20T15:42 | push | main | success | 22.2 | e8cd97a6 | 50645406891 |
| 12-20T16:22 | workflow_dispatch | candidate/cyc1b | failure | 21.0 | a5356a92 | 50649762940 |
| 12-20T16:45 | workflow_dispatch | candidate/cyc1b | success | 26.8 | a5356a92 | 50652283163 |
| 12-20T17:46 | push | main | success | 22.1 | c516fce3 | 50658775891 |
| 12-20T18:11 | workflow_dispatch | candidate/cmd1 | success | 26.8 | 5d9edc5b | 50661463527 |
| 12-20T19:04 | push | main | success | 27.8 | a40360d2 | 50667071498 |
| 12-20T22:40 | workflow_dispatch | candidate/wc1g | failure | 27.3 | 64ea2458 | 50689858781 |
| 12-21T00:06 | workflow_dispatch | candidate/fm1b4j5 | success | 21.9 | 1602eb93 | 50698620346 |
| 12-21T00:53 | push | main | success | 23.7 | cf8d5f90 | 50703799906 |
| 12-21T01:16 | workflow_dispatch | candidate/wc1g2 | success | 22.2 | bf4fc099 | 50706418724 |
| 12-21T02:31 | push | main | success | 20.1 | c53d3cd4 | 50714852747 |
| 12-21T06:01 | workflow_dispatch | candidate/gg1b | success | 19.9 | c57b93c9 | 50739618428 |
| 12-21T07:12 | push | main | success | 20.2 | ce7bf5b5 | 50749254696 |
| 12-21T07:44 | workflow_dispatch | candidate/cg4 | success | 23.2 | e3886844 | 50753855986 |
| 12-21T08:28 | push | main | success | 22.7 | d4dd9b44 | 50760286946 |
| 12-21T10:01 | workflow_dispatch | candidate/cv1 | success | 20.5 | 40ada50a | 50775792866 |
| 12-21T10:31 | workflow_dispatch | candidate/orc2 | success | 20.7 | 0a8b6ab2 | 50781057198 |
| 12-21T11:24 | pull_request | dependabot/go_modules/go-minor-patch-187c69c909 | failure | 20.3 | f62b9063 | 50790029507 |
| 12-21T11:24 | pull_request | dependabot/github_actions/actions-868c541262 | success | 22.4 | 8ab97dcd | 50790036250 |
| 12-21T11:38 | workflow_dispatch | candidate/cv1orc2 | success | 22.9 | 155e8075 | 50792285631 |
| 12-21T11:59 | workflow_dispatch | candidate/nc2c | success | 21.1 | b6fa78ab | 50795663997 |
| 12-21T12:19 | push | main | success | 25.1 | 89371af1 | 50799219880 |
| 12-21T13:19 | workflow_dispatch | candidate/ge1 | success | 20.5 | dfc1dd01 | 50809666233 |
| 12-21T14:13 | workflow_dispatch | candidate/ge1main | failure | 19.9 | a748b7a2 | 50819475902 |
| 12-21T16:08 | workflow_dispatch | candidate/ed1u | success | 21.8 | 9ca5396c | 50842168444 |
| 12-21T17:03 | push | main | success | 22.9 | 11e94ef8 | 50853283845 |
| 12-21T17:26 | workflow_dispatch | candidate/cg5 | success | 27.4 | 57b07b60 | 50857836627 |
| 12-21T18:13 | push | main | success | 20.9 | 6d8441f4 | 50866606807 |
| 12-21T18:34 | workflow_dispatch | candidate/dep5 | failure | 19.8 | ef047cf1 | 50870727486 |
| 12-21T19:23 | workflow_dispatch | candidate/p2pt2 | success | 26.0 | c77f575a | 50879720852 |
| 12-21T20:25 | push | main | success | 21.0 | 9799211d | 50891282450 |
| 12-22T00:02 | workflow_dispatch | candidate/p2pt3 | success | 19.8 | 1558ca82 | 50930966165 |
| 12-22T00:58 | push | main | success | 22.2 | e6ff8abd | 50940099126 |
| 12-22T01:37 | workflow_dispatch | candidate/rdv1 | success | 27.2 | 2dedc422 | 50946399945 |
| 12-22T02:29 | push | main | failure | 20.7 | f2e0f176 | 50954406869 |
| 12-22T03:14 | workflow_dispatch | candidate/wc1h | success | 28.2 | 0a17fc06 | 50961283504 |
| 12-22T04:04 | push | main | success | 19.7 | b5ecadb0 | 50968677671 |
| 12-22T04:42 | workflow_dispatch | candidate/fr1 | success | 20.8 | 411e55ac | 50974394752 |
| 12-22T05:25 | push | main | success | 22.4 | c2a1b3a9 | 50980799923 |
| 12-22T06:22 | workflow_dispatch | candidate/dep5r | success | 20.4 | e7724959 | 50989548576 |
| 12-22T07:03 | push | main | success | 20.0 | 508f2a32 | 50996257322 |
| 12-22T08:20 | workflow_dispatch | candidate/DC1 | success | 49.6 | d9e9f0ae | 51009442302 |
| 12-22T08:45 | workflow_dispatch | candidate/TB1 | failure | 22.2 | af4ec576 | 51014053541 |
| 12-22T10:30 | workflow_dispatch | candidate/TB1r | failure | 22.5 | 1723db05 | 51034650456 |
| 12-22T12:02 | workflow_dispatch | candidate/FR1b | success | 22.1 | c6250f9b | 51052317433 |
| 12-22T13:11 | push | main | success | 26.7 | 89887504 | 51066012058 |
| 12-22T14:11 | workflow_dispatch | candidate/TB1r | success | 19.9 | ca159685 | 51078614081 |
| 12-22T14:52 | workflow_dispatch | candidate/CG6 | success | 21.9 | b25e2b1f | 51087808174 |
| 12-22T15:31 | workflow_dispatch | candidate/DC1 | success | 26.7 | bcc292e7 | 51096714916 |
| 12-22T16:15 | push | main | success | 22.7 | e9b516e7 | 51106826411 |
| 12-22T16:56 | workflow_dispatch | candidate/CG6 | success | 23.4 | c03e0077 | 51115992692 |
| 12-22T17:57 | push | main | failure | 24.6 | 81df2ab5 | 51129591782 |
| 12-22T18:17 | workflow_dispatch | candidate/DC1 | failure | 20.7 | 3af8327a | 51133940587 |

## D by task (revision 1)

The heavy-job events of the last five full pushes to `main` (`metrics/events.jsonl`, kind `heavy`, between each push's
start and end; `.task/dbreak.py`, the script below) give D's long jobs, in parallel under mise:

| Push (local) | Total | `test:py` (two lines) | `test:ci` | `fe:check` (frontend) | netsim impaired (root) |
|---|---|---|---|---|---|
| 12-22 06:08 | 16.8 min | 11 s + 155 s | ≈ 24 s | 522 s (+ 140 s waiting for a slot) | 814 s |
| 12-22 07:46 | 16.7 min | 15 s + 124–160 s | ≈ 23–25 s | 501–522 s | 806–814 s |

(The three other pushes have the same shape.) The netsim is the critical path; `fe:check` waits for a heavy slot
behind it. Besides `fe:check`, the rest of `ci:core` ends within ≈ 3 min (`test:py` ≈ 2.5–3 min the longest); the other
tasks, from DC1's push log of 2026-12-22 (mise's « Finished in »): `lint:actions` 216 ms, `scan:secrets` 9.45 s,
`scan:code` (gosec and govulncheck) 7.15 s, `sbom` 5.6 s, `scan:sbom` (grype) 7.8 s, `lint:clock` 19.35 s,
`test:ci` 29.7 s. `lint` and `deadcode` do not go through heavy.sh and are not in that log's excerpt; they run beside
`test:py`. The first pushes after MQ2 measure the proven `ci:core` as a whole (`plan=` in qpush's end event, rule 15).

```python
import json, datetime, sys
ev = []
for l in open('/home/mathieu/.local/state/inkwell/metrics/events.jsonl'):
    if '"kind":"push"' in l or '"kind":"heavy"' in l:
        try: ev.append(json.loads(l))
        except ValueError: pass
pushes = []; start = {}
for e in ev:
    if e['kind'] == 'push':
        if e.get('phase') == 'start': start[e['cwd']] = e['ts']
        elif e['cwd'].endswith('/inkwell') and e.get('outcome') == 'ok' and e['cwd'] in start and e['ts'] - start[e['cwd']] > 300:
            pushes.append((start[e['cwd']], e['ts']))
for s, t in pushes[-int(sys.argv[1]):]:
    print('== main push', datetime.datetime.fromtimestamp(s).strftime('%m-%d %H:%M'), round((t - s) / 60, 1), 'min')
    for e in ev:
        if e['kind'] == 'heavy' and s <= e['ts'] <= t + 5 and '/inkwell-' not in e['cwd']:
            print('  ', e['cwd'], 'run', round(e['run_s']), 's wait', round(e['wait_s']), 'exit', e['exit'])
```

## ci:publish (revision 1)

`gitleaks git --redact --log-opts=<range> .` on this worktree (2026-12-22, gitleaks 8.30.1), against the full history:

| Range | Exit | Time |
|---|---|---|
| `HEAD --not --remotes=origin` (what a push publishes; none here) | 0 | 0.33 s |
| `HEAD~5..HEAD` | 0 | 0.40 s |
| `HEAD~20..HEAD` | 0 | 0.48 s |
| full history (today's `scan:secrets`) | 0 | 6.36 s |

With `lint:actions` (216 ms, above), `ci:publish` takes ≈ 1 s. Soundness, measured in a scratch repository: a commit
written by `git commit-tree` that no ref names (the image pin of `candidate.sh --image`) and holds a GitHub token is
missed by the full-history scan (exit 0) and found by `--log-opts="<sha> --not --remotes=origin"` (exit 1); MQ2-7
repeats this with the task's own command.

## The differential (revisions 2 and 3)

The gate's `differential` criterion runs on copies of this tree, each committed afresh, where the 970 exempt-looking
files of every lot are rewritten, deleted or renamed.
- Revision 3 (the netsim selector only): 18.3, 18.1 and 19.9 s, green; 40 netsim packages; the positive control
  (`cmd/inkwell/main.go`) made the selector run the netsim.
- Revision 2 also compared the formal closures (unchanged) and fe:check's key (`suite_cache.key`). That key changed
  under all three variants, because `suite_cache.declared_inputs()` lists `docs/exigences.md` and
  `docs/autonomous-decisions.md`. They come from the highlighting corpus,
  `frontend/src/editor/testdata/highlight/markdown-corpus.txt`, lines 78 and 101. `fe:check` therefore runs locally
  (it is in `ci:core`).

## Decision inputs

- A: 20.9 min per candidate push; stopped 1 of 32; expected cost of dropping it ≈ (1/32) × (23 − 2.2) ≈ 0.7 min per
  block; gain ≈ 20 min (`ci:publish`, ≈ 1 s, kept).
- D: 16.8 min median; stopped no defect of a tip. Revision 3 runs `ci:core` for a proven push, so only the netsim
  (≈ 13.5 min, the critical path) is skipped; what is left ends with `fe:check` (501–522 s, ≈ 9 min with its
  dependencies). The gain is ≈ 8 min per block, the same as revision 2's skip map: the formal models it also skipped
  take ≈ 1 s per model from their user-wide verdict cache (Opus R2). Revision 1 expected ≈ 14 min by skipping
  `fe:check` too, which the differential showed unsound.
- Together ≈ 28 min per block.
