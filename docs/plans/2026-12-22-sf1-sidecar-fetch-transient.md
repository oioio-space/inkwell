# SF1 — the sidecar fetch survives a transient network fault, and every CI job caches the sidecars

Date: 2026-12-22. Tier: light (build tooling and CI; the shipped executable holds no download code,
`scripts/arch-check.sh`). Gate: `gates/SF1.toml`. Born from main's red CI run 51129591782.

## 1. Defect

Main run 51129591782 (push of 81df2ab5, CG6's manifest) failed in job `netsim`, step « Network simulation », before
any test: `sidecar-fetch: typst linux_amd64: Get "https://release-assets.githubusercontent.com/…": read tcp
172.18.0.2:59168->185.199.110.133:443: read: connection reset by peer`. Every other job passed. A main CI run is
the first point of PROGRESS « Cap à long terme »: `mise run inventory` refuses every push until it is green.

## 2. Root cause (three parts, all proved)

1. **One job depends on the network for the sidecars.** Seven jobs of `.github/workflows/ci.yml` restore the sidecar
   cache (`actions/cache` keyed on `hashFiles('internal/sidecar/manifest.json')`); `netsim`, which runs
   `mise run e2e:netsim` (it depends on `sidecar:fetch`), has none, so it downloads typst and tinymist from GitHub's
   release CDN on every run. Proof: SF1-5 enumerates the jobs that reach the fetch (tasks, scripts, goreleaser's hook)
   and is red on main.
2. **The cache only half-restores in the five container jobs** (`checks`, `ci`, `netsim`, `desktop-pkg`,
   `desktop-walk`). The step cached `internal/sidecar/bin/**/*.gz` and `~/.cache/inkwell/sidecar-dl`. `actions/cache`
   stores a path outside the workspace relative to it; host jobs (`/home/runner/work/…`) and container jobs (`/__w/…`,
   HOME=/github/home) share one key, so the archive's `../../../.cache/inkwell/sidecar-dl` lands on `/.cache` in a
   container: job `ci` of run 51129591782 logs « Cache hit … tar: ../../../.cache/inkwell/sidecar-dl: Cannot mkdir …
   Failed to restore ». The `.gz` files still extracted (tar carries on after the error), which is why `ci` logged
   « up to date » by accident (Opus review, finding 8).
3. **The fetcher treated a transient transport fault as final.** `internal/sidecar/fetch` issued one GET per archive;
   a reset connection, a cut body or a 5xx from the CDN ended the build. Proof: SF1-1 fails on main (the package does
   not even build against the retry tests).

The first part is the cause of this failure; the third is why a single reset of a hash-verified, idempotent GET
failed the run, and it also bites every job on a cold cache (a new manifest) and release.yml, which restores no cache.

## 3. Fix and why it removes the cause

**Cache.** `netsim` gets the « Cache the sidecar binaries » step before its first `mise run`. Every cache step keeps
the workspace path `internal/sidecar/bin/**/*.gz` alone, which restores identically in host and container jobs (a
workspace path is stored relative to the workspace, whatever its absolute place). `~/.cache/inkwell/sidecar-dl` is
dropped: it is `fetch`'s default `CacheDir` (`cmd/sidecar-fetch`, `sidecar.DefaultDir()/sidecar-dl`), which keeps
verified archives so that a missing or damaged `.gz` is rebuilt without the network. In CI it never serves: the
key is the manifest's hash and there is no `restore-keys`, so a hit restores the `.gz` files themselves (`upToDate`
then makes no request and never opens the archive), and a miss (new manifest) finds no archive of the new pins
anyway. Dropping it also shrinks the entry from 104 MB to the `.gz` files. The alternative, a key per environment,
would double the entries and keep a path that serves nothing; rejected.

SF1-5 (`scripts/ci_image_test.py`, `SidecarCache`, run by `test:py`) keeps every future job honest: a job that
reaches the fetch must restore the cache, in that one form, before the first step that reaches it. Reaching is
followed transitively (Opus review, finding 7): `go run ./cmd/sidecar-fetch`; a mise task through `depends` or a
nested `mise run`; a repository script named by path (`scripts/….sh|py|mjs`, also a Python
`subprocess.run(["mise", "run", …])`), followed through every script it names; goreleaser, which runs the
`before.hooks` of `.goreleaser.yaml` (`desktop-pkg`: `pkg:build` → `scripts/pkg/build.sh` → goreleaser →
`scripts/pkg/prebuild.sh` → `sidecar:fetch`; `desktop-walk`: `scripts/wc1-webkit.sh` → `mise run e2e:build`). A
comment runs nothing, nor does a name quoted in backticks (the repository's form for a mention in a message). One
job reaches the fetch textually but cannot run it, and is exempted with the condition the test re-checks:
`desktop-install` checks out `scripts/pkgtest` alone and `scripts/pkgtest/run.sh` rebuilds only with `PKG_SIGN=1`,
which the job does not set. The test also deletes each existing cache step in memory and requires its job to be
flagged, and requires the set of fetching jobs to equal the set of cached jobs. Scope: ci.yml only; release.yml
restores no cache by design, sandbox-probe.yml is run by hand.

**Retry.** `download` retries a transient fault, at most `retryAttempts` = 4 requests in all. The classifier is
inverted, as hashicorp/go-retryablehttp's `DefaultRetryPolicy` (Opus review, finding 1): the final faults are named,
and every other fault of the transport (`client.Do`, or a read of the response body, both marked `errTransport` by
`downloadOnce`) is transient, so an HTTP/2 stream error, an EOF before the headers, a cut body, a reset under any
platform's name (WSAECONNRESET), a timeout or a stall are all retried. Final, never retried:

- the context ended (cancelled, or the download deadline passed);
- a fault of this machine, not of the transport: bytes that do not match their pin (`ErrMismatch`, from the
  `store.Write` check), a full disk;
- a refused host or redirect (`errRefusedHost`), too many redirects (`errTooManyRedirects`), both sentinels matched by
  `errors.Is`;
- a certificate that does not verify (`tls.CertificateVerificationError`, `x509.UnknownAuthorityError`,
  `HostnameError`, `CertificateInvalidError`). A TLS alert from the server or a server that does not speak TLS are not
  named: over TCP, net/http reports them as a « remote error » `*net.OpError` and as « server gave HTTP response to
  HTTPS client », never as `tls.AlertError` (the QUIC form) or `tls.RecordHeaderError` (re-check, finding 2, probed
  in `.task/review-opus/probe2`). They are retried, which is harmless: bounded by `retryAttempts`, 7 s of waits;
- a name that does not exist (`*net.DNSError` with `IsNotFound`), a refused connection (`ECONNREFUSED`);
- an HTTP status other than 408, 429 and the 5xx; 501 and 505 are final, as the same request gets them again
  (Opus review, finding 11).

The wait before retry i (from 0) is full jitter, a uniform draw in [0, `backoffBound(i)`] with
`backoffBound(i)` = min(`retryCap` 8 s, `retryBase` 1 s · 2^i), saturated at the cap before the shift could overflow
(i ≥ 4 gives the cap, for every i up to `math.MaxInt`). On a 429 or 503 with `Retry-After` (RFC 9110 § 10.2.3,
delay-seconds or an HTTP-date) the wait is the server's, bounded by `retryCap` (Opus review, finding 9). The wait
honours the context.

**Time bound** (Opus review, finding 10; re-check, finding 1). The default client has no timeout of its own any more
(it had 15 min per attempt, so 4 attempts could pass netsim's 50 min job timeout). Two rules replace it:

- **A low-speed abort**, the rule of curl's `--speed-limit` / `--speed-time` (« If a transfer runs slower than
  speed-limit bytes per second during a speed-time period, the transfer is aborted », `man curl`): an attempt that
  receives fewer than `lowSpeedLimit` = 32 KiB/s × `lowSpeedTime` = 30 s of body bytes over the last 30 s is
  abandoned, a transient fault (`errTooSlow`). `watchSpeed` samples the byte count each second, so the window slides.
  A stall, before the headers or mid-body, is the extreme case (0 bytes): one rule, no separate stall timer.
- **A deadline per archive derived from its size** (`downloadDeadline`): the whole archive at the floor plus
  `deadlineSlack` = 3 min, which holds four windows of 30 s and the waits between them. It ends all the attempts at
  one archive, waits included, as a final fault (`errDeadlinePassed`). A transfer that keeps above the floor finishes
  before it; it stops a transfer that is cut again and again just short of the end. The size is bounded at 1 TiB so
  that no pin overflows the duration.

Numbers (pins of `internal/sidecar/manifest.json`, linux_amd64): typst 17.5 MB → deadline 533 s + 180 s = 11.9 min;
tinymist 33.0 MB → 1006 s + 180 s = 19.8 min. A cold-cache job fetches both: at most 31.7 min, inside netsim's 50 min
job timeout and release.yml's 60 min build job. Four stalled attempts take 4 × 30 s + 1 + 2 + 4 s = 127 s. On a slow
developer link (`mise run sidecar:fetch`, `scripts/worktree-prepare.sh`) any rate held above 32 KiB/s (≈ 260 kbit/s;
the header latency counts against the first window, so a rate of exactly the floor is cut) completes — tinymist in 16.8 min at worst — where the old 15 min client needed 37 KB/s and the 5 min budget of the
previous revision 110 KB/s; under the floor the fetch fails in about 2 min, naming the floor.

Each attempt writes through `store.Write` (temporary file, then rename), so a failed attempt leaves nothing, and the
pinned size and SHA-256 are checked on every attempt, so a retry can never let unverified bytes through. The wait and
the jitter are seams (`Config.wait`, `Config.jitter`) so that the tests run in virtual time and read the bounds asked
for (rule TB1); the timing tests (SF1-7, SF1-9) run the production wait in a `testing/synctest` bubble.

Sources: AWS Builders' Library, « Timeouts, retries and backoff with jitter »
(https://aws.amazon.com/builders-library/timeouts-retries-and-backoff-with-jitter) — full jitter, capped attempts;
AWS Well-Architected REL05-BP03 « Control and limit retry calls »
(https://docs.aws.amazon.com/wellarchitected/latest/framework/rel_mitigate_interaction_failure_limit_retries.html) —
retry only idempotent calls, cap them; Microsoft Azure Architecture Center, « Transient fault handling »
(https://learn.microsoft.com/azure/architecture/best-practices/transient-faults) — retry transient faults only, fail
fast on permanent ones; hashicorp/go-retryablehttp `DefaultRetryPolicy` and `DefaultBackoff`
(https://github.com/hashicorp/go-retryablehttp/blob/main/client.go) — retry every transport error but the named
permanent ones (redirect limit, scheme, invalid header, certificate), 429 and the 5xx except 501, Retry-After on 429
and 503 (SF1 adds 408, which RFC 9110 § 15.5.9 lets a client repeat, and makes 505 final); RFC 9110
§ 10.2.3 Retry-After (https://www.rfc-editor.org/rfc/rfc9110#section-10.2.3); actions/cache, paths outside the
workspace (https://github.com/actions/cache/blob/main/tips-and-workarounds.md: « Avoid using directory pointers such as
`${{ github.workspace }}` or `~` (home) which eventually evaluate to an absolute path that does not match »).

Sources for the time bound: curl's `--speed-limit` / `--speed-time` (https://curl.se/docs/manpage.html#-y).

Rejected: a fixed budget per archive (the previous revision's 5 min: final, and a regression on slow links, re-check
finding 1); re-running the failed job (silences the symptom, refused by the method); raising the client timeout (a
reset is not slowness); vendoring the sidecars into the repository (≈ 40 MB of binaries in git, ADR 0024 pins them
by URL and hash instead); a retry on every error, local ones included (would replay a mismatch or a full disk); a
list of transient errors (the original design: it missed h2 stream errors and EOF before headers, finding 1); a
cache key per environment (finding 8, above).

## 4. Spec (executable)

| Id | Rule | Test |
|---|---|---|
| SF1-1 | a cut body then a 503 are retried, waits at the bounds 1 s, 2 s; every transport fault (reset or close before the headers, cut body, stream abort before or mid-body) × {HTTP/1.1, HTTP/2} is retried once then succeeds; the download cache then holds the verified archive only | `TestFetchRetriesTransient`, `TestFetchRetriesEveryTransportFault` |
| SF1-2 | a server that cuts every body: 4 requests, 3 waits at the bounds 1 s, 2 s, 4 s, the last error returned; the download cache and the output hold nothing | `TestFetchRetryBounded` |
| SF1-3 | a 404, a pin mismatch, a refused redirect, too many redirects, a certificate that does not verify, a refused connection: one attempt, no wait, nothing left | `TestFetchNoRetryPermanent` |
| SF1-4 | a context cancelled during a wait: no further request, `context.Canceled` returned | `TestFetchRetryHonoursContext` |
| SF1-5 | every ci.yml job that reaches the fetch (task, script, goreleaser hook, direct run) restores the sidecar cache first, workspace path only; each cache step deleted is seen | `scripts/ci_image_test.py` `SidecarCache` |
| SF1-6 | the transient/final split per fault class as `net/http` reports it and `downloadOnce` marks it: statuses (408, 429, 5xx retried; 3xx, 4xx, 501, 505 final), certificate kinds, DNS, refused, low speed, local faults; none after the context ends | `TestTransientClasses` |
| SF1-7 | the backoff literally: bounds 1, 2, 4, 8 s, then 8 s for every i up to `math.MaxInt`; full jitter in [0, bound] reaching both halves; the production wait elapses exactly d in virtual time and returns the context's error | `TestBackoffBound`, `TestFullJitter`, `TestSleepCtxVirtualTime` |
| SF1-8 | Retry-After on 429 and 503, seconds or date, bounded by 8 s (`0` is a 0 s wait); ignored on another status or unreadable | `TestRetryAfter`, `TestFetchHonoursRetryAfter` |
| SF1-9 | in virtual time: a stall before the headers or mid-body, and 16 KiB/s, are abandoned at 30 s and retried (31 s); 40 KiB/s completes in one request; 1 MiB at once then nothing is abandoned at 31 s (the window slides); four stalls take 127 s; 34 KiB/s cut one byte short each time ends at the deadline, final; the deadline literally: size at 32 KiB/s plus 3 min, bounded at 1 TiB | `TestFetchLowSpeedAndDeadline`, `TestDownloadDeadline` |

Go mutants (`internal/sidecar/fetch/sf1.mutants.toml`, 40, through `scripts/go_mutants.py`), each killed by its named
test: a 5xx not retried (SF1-1); one final clause per transport fault kind of the matrix — ECONNRESET, EOF, unexpected
EOF, HTTP/2 stream error — as with the inverted classifier the transient side has no guard of its own (SF1-1); one
attempt more, five attempts, a bound that does not grow (SF1-2); the named final transport faults retried, a local
fault retried, a refused redirect, too many redirects, a refused connection, a certificate failure retried (SF1-3);
408 not retried, 501 or 505 retried, the DNS split inverted (SF1-6); zero backoff, no exponent, the cap at 1 h, the
shift unsaturated, the jitter outside [0, bound], no jitter, the production wait at d/2 or deaf to its context (SF1-7);
Retry-After ignored, uncapped in seconds or as a date, read on every status, `0` falling back to the backoff (SF1-8);
an attempt under the floor never abandoned, only a stall taken as too slow, the window not sliding, the floor at
8 KiB/s, the window at 60 s, no deadline, the deadline without its slack, ignoring the size, or overflowing on a huge
size (SF1-9). Measured on the witness: 40 killed of 40.

No mutant, argued: SF1-4 is held three times over (the wait returns the context's error, `transient` refuses an ended
context, the next request fails at once on it), so removing one guard is equivalent — as is the context check against
a passed deadline (the wait then returns the deadline at once, with the same requests and error). « Nothing left
behind » is `store.Write`'s guarantee (temporary file, then rename, tested in `internal/store`), asserted end to end
by SF1-1, SF1-2 and SF1-3, with no guard of fetch's own to break.

The catalogue lands with the freeze (its ids and tests are spec, mapped one by one in the gate); its anchors are lines
of the implementation, so the base reports « anchor found 0 times » for each of them.

## 5. Residual

None. Cold-cache runs rely on the retry alone: release.yml (no cache by design), the first run after a manifest
change, and the first CI run after SF1 merges: the cache step's paths change, and actions/cache folds the paths into
the entry's version, so that run misses on every job and each job downloads once, in parallel (re-check, finding 5).
A slower first run is expected, not a regression. SF1-1 to SF1-9 cover these runs (transport faults, 429/503 with
Retry-After, low speed and stalls, the deadline). Windows reports a refused connection as WSAECONNREFUSED, which `errors.Is` does not
match to `ECONNREFUSED`, so it is retried there: four attempts and 7 s at most, bounded; the build runs on Linux and
macOS (ADR 0003). The CT1 flake (`TestCloneThreeFallback/tinymist`, DC1's candidate run 51133940587) is a separate
block.

## Reviews

Spec review by Codex: finding 1 (direct `cmd/sidecar-fetch` runs reach the fetch) and finding 2 (the DNS split, now
SF1-6) applied. Blind spec review by Opus 5.5 (2026-12-22, `.task/review-opus/REVIEW.md`, verdict REVISE), 13
findings:

1. Classifier missed h2 stream errors, EOF before headers, Windows resets → inverted (§ 3), final faults named,
   sentinels for the refused host or redirect and too many redirects, local faults final.
2. SF1-1 did not exercise the run's signature → fault matrix {reset, close before headers, cut body, stream abort
   before and mid-body} × {h1, h2}, the reset by SO_LINGER 0; one mutant per error signature met (R1, E1, U1, H1).
3. Permanent side under-tested → SF1-3 adds a refused redirect, too many redirects, a certificate failure and a
   refused connection, one attempt and no wait each; mutants P1, RD1, RD2, C1, RF1.
4. Backoff unpinned, shift overflow → jitter seam records the bounds; SF1-1/SF1-2 assert 1, 2, 4 s literally,
   `TestBackoffBound` the 8 s cap up to `math.MaxInt` (saturated with `bits.Len64`); mutants W1 to W5, N1, J1, J2.
5. Production wait never run → `TestSleepCtxVirtualTime` (synctest: not returned at d − 1 ns, returned at d, context
   error on cancel); SF1-9 runs it too; mutants S1, S2.
6. « Nothing left behind » checked in the wrong place → SF1-1 asserts the cache holds the archive only after a cut
   body; SF1-2 cuts every body and asserts cache and output empty; SF1-3 likewise.
7. SF1-5 false negatives (desktop-pkg, desktop-walk) → transitive reach through scripts, goreleaser's hook and Python
   subprocesses; positive and negative fixtures; each cache step deleted in memory is flagged; fetching jobs = cached
   jobs, one exemption re-checked.
8. Container half-restore → workspace path only in every job, `~/.cache/inkwell/sidecar-dl` dropped (justified § 3);
   SF1-5 refuses any other path.
9. Retry-After and cold-cache paths → honoured on 429/503, bounded by the cap (SF1-8); § 5 names release.yml and a
   new manifest.
10. Unbounded time → a stall timeout and a fixed budget, replaced after the re-check by a low-speed abort and a
    size-derived deadline (SF1-9, § 3).
11. 408 retried; 501 and 505 final (SF1-6, mutants T2, T3, T4).
12. go-mutants red reason → the catalogue lands with the freeze; the regex matches « anchor found 0 times ».
13. Caps not rehearsed → testlogs recorded in the worktree (`gate_pkgs.py` derives 9 packages, `internal/app` the
    longest); each criterion command run three times verbatim on the witness: go-tests 130.1, 141.1, 154.7 s (cap
    300), go-mutants 32, 17.9, 16.8 s after the re-check, 40 of 40 killed each time (cap 180), ci-cache under 1 s (cap 60);
    `max_minutes` 14 (rule G-1); G-1 to G-4 return none.

Opus re-check (2026-12-22, `.task/review-opus/REVIEW-2.md`, verdict REVISE; the 13 findings above confirmed):

1. The fixed 5 min budget was final and a regression on slow links → low-speed abort (32 KiB/s over a sliding 30 s
   window, stalls included) and a deadline derived from the archive's size (§ 3, numbers there); SF1-9 rewritten;
   mutants ST1 to ST5 and BG1 to BG4.
2. Two synthetic TLS classes (`tls.AlertError`, `tls.RecordHeaderError`) that net/http over TCP never returns →
   clauses and SF1-6 rows dropped; these faults are retried within `retryAttempts` (§ 3).
3. `Retry-After: 0` unpinned → case « 503 0 → 0 s » in SF1-8; mutant RA5 (`>= 0` → `> 0`).
4. Caps rest on this tree's testlogs → for the integrator: `gate.py --rehearse SF1` alone, in the tree where the gate
   runs, before the freeze.
5. Cold cache after the merge → § 5.

Rule TB1: `retry_test.go` reads no clock (waits recorded), so its durations are data; the timing tests live in
`stall_test.go`, inside `testing/synctest` bubbles; `scripts/clock_lint.py --check` reports 0 problems.
