# SF1 — /simplify

Reviewer: Claude Opus 5.5 (medium), Orca worker, on the whole implementation diff (fetch.go, ci.yml), 2026-12-22;
applied by the integrator.

## Applied

- One stop signal for the speed watcher: watchSpeed returns on its context, and downloadOnce's deferred
  `cancel(nil); watch.Wait()` replaces the `done` channel (the watcher now also stops at the deadline) [done].
- The HTTP client and its redirect policy are built once per download (`Config.client`), not per attempt [done].

## Set aside

- A shared backoff/jitter helper with internal/app (equal jitter) and internal/instance: different policies in
  runtime and build-time packages [obsolete: not a duplicate, three distinct semantics].
- A shorter backoffBound: the frozen W4 anchor holds its saturation line [obsolete: frozen catalogue].
- A smaller tlsFailure: the frozen SF1-6 rows assert the bare x509 errors it names [obsolete: frozen tests].
- errors.AsType for *net.DNSError and the URL repeated in a status error's log: style only, and D1 anchors the DNS
  line [obsolete: frozen catalogue, no gain].

## Verified

- go test -race -count=2 of ./internal/sidecar/fetch and ./cmd/sidecar-fetch OK; go-mutants criterion verbatim exit
  0, 40 of 40 killed; gate-guard pass (override ids recomputed for the edited fetch.go diff).
- After candidate run 51175972782: `arch` gains `depends = ["sidecar:fetch"]`, the edge lint and test:ci already
  have; the cold cache this block causes exposed the missing edge (arch's build read a sidecar mid-download) [done].
