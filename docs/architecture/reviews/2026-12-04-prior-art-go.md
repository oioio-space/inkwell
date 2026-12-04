# Prior-art audit of the Go code (W92, 2026-12-04)

Scope: `internal/*` and `protocol/*` on `main` @ 554a1ca. Question per homemade piece: does an existing,
maintained library do it better (more reliable, faster, less code) within the invariants of `CLAUDE.md` and the
ADRs? Maintenance and licence were checked on GitHub on 2026-12-04 (`gh api`). Internal duplicates (five copies of
the atomic write, two folder-name sanitisers…) are already listed in `2026-12-03-coh1-go.md` and are not repeated.

Verdict: the code base already leans on libraries where they fit (libp2p, yamux, quic-go, fsnotify,
wormhole-william, lukechampine BLAKE3/Bao, x/text, filippo edwards25519, `testing/synctest` in 65 test files) and
most homemade pieces carry a written reason. No production component should be replaced. The gains are in
**test oracles** and **upstreaming**.

## Ranked table

| # | Piece (1 line) | Best alternatives (licence, status) | Verdict | Gain | Cost / risk |
|---|---|---|---|---|---|
| 1 | `protocol/repo/cbor.go`: strict CBOR decoder of the validity profile (§9.2), first code to touch peer bytes | [fxamacker/cbor v2.10.0](https://github.com/fxamacker/cbor) (MIT, released 2026-10-28; `DecOptions`: `MaxNestedLevels`, `MaxArrayElements`, `MaxMapPairs`, `DupMapKeyEnforcedAPF`, `IndefLength`, `TagsMd`, UTF-8 rejection; fuzzed via [cbor-fuzz](https://github.com/fxamacker/cbor-fuzz)) | **ADOPT-PART (test only)**: differential fuzz target in `protocol/repo` — every input our decoder accepts must be accepted by fxamacker under the profile's options and decode to the same value; profile-only rules (total item budget 4096, integers ≤ 2^53−1) stay ours | An independent, widely used decoder checks the Byzantine-facing path; catches accept-what-should-be-refused bugs that self-written vectors miss | ½ day; test dependency of the `protocol` module only (no runtime import, the core stays dependency-light) |
| 2 | go-libp2p fork (`replace` in `go.mod`, 3 commits over v0.52.0) | upstream [go-libp2p](https://github.com/libp2p/go-libp2p) v0.52.0 (2026-11-14) | **ADOPT upstream**: [PR 3576](https://github.com/libp2p/go-libp2p/pull/3576) and [PR 3586](https://github.com/libp2p/go-libp2p/pull/3586) are still **open**; the PU1c quicreuse window patch has no upstream link in `go.mod` — file it | Drop the fork: no rebase at each libp2p release (monthly cadence), govulncheck sees the real module | Review cycles upstream; nothing to change locally until merged |
| 3 | `internal/blob` `extractSlice`: walks Bao's pre-order outboard tree, seeking over parents outside the range | [lukechampine.com/blake3/bao](https://github.com/lukechampine/blake3) `ExtractSlice` (MIT, active) reads the outboard sequentially | **ADOPT-PART**: upstream the seeking variant (outboard as `io.ReadSeeker`), then call the library | ~55 lines and one hand-coded tree layout removed; the result is still re-verified by `bao.DecodeSlice`, so the risk today is cost, not safety | Small PR upstream; benchmark `BenchmarkReadSlice` before/after (HOT_PATHS) |
| 4 | BLAKE3 hashing in `internal/blob` / `protocol/blob` (lukechampine) | [zeebo/blake3](https://github.com/zeebo/blake3) (AVX2/SSE4.1; licence to confirm, GitHub reports NOASSERTION); an old [informal benchmark](https://dev.to/jodhi/blake3-go-libraries-simple-comparison-28ef) shows zeebo far faster on AVX2-only CPUs, lukechampine has AVX-512 | **KEEP, measure**: paired benchstat of `BenchmarkPut` with zeebo for `Sum256` only; zeebo has no Bao, so a switch means two BLAKE3 deps | Possibly several × faster import of large binaries on AVX2 laptops — unproven | 1 h measurement; switch only on a significant gain (rule « Performance mesurée ») |
| 5 | `internal/i18n` `rightToLeftRune`: hand ranges of RTL code points for bidi isolation | [`golang.org/x/text/unicode/bidi`](https://pkg.go.dev/golang.org/x/text/unicode/bidi) `LookupRune` (already a dependency) | **ADOPT-PART**: generate the Go and TS range tables from the UCD (or use `LookupRune` in Go and check parity with the TS table by vector) | Ranges are over-inclusive (e.g. U+FEFF, a BN mark, counts as RTL): harmless extra isolation today, but a hand table drifts with Unicode versions | Small; TS has no `Bidi_Class` regex property, so a shared generated table keeps parity |
| 6 | `internal/i18n` `parseSimple`: MF2 subset (text + `{$name}`) for native.* keys | [kaptinlin/messageformat-go](https://github.com/kaptinlin/messageformat-go) (MIT, active, claims the Unicode MF2 test suite) | **KEEP** | 60 lines, rule L-10 forbids anything beyond the subset; adopt the library only if Go ever needs plurals/selectors | — |
| 7 | `internal/store` KV: file per key, `IKV1`+SHA-256 header, quarantine + backup, `WriteAtomic` under `os.Root` | bbolt/SQLite (single-file DB); [google/renameio v2](https://pkg.go.dev/github.com/google/renameio/v2) (Unix only, exports nothing on Windows, no `os.Root`); natefinch/atomic (no directory fsync); [cplieger/atomicfile](https://pkg.go.dev/github.com/cplieger/atomicfile/v2) (`WriteFileInRoot`, young) | **KEEP** | Mirrors automerge-repo's own file-per-key adapter (ADR 0020); per-key corruption domain; no library offers `os.Root` + Windows + dir fsync + streaming check. The remaining gain is internal (COH1 I-12: make the 5 copies call `store.WriteAtomic`) | — |
| 8 | `transport/mux` (channel byte, 32 KiB fragments, fair share) and `transport/frame` (length prefix, `Budget`) | yamux/QUIC stream per channel; [go-msgio](https://github.com/libp2p/go-msgio) (already a dependency) | **KEEP** | ADR 0034 option C requires one ordered stream per peer (cross-channel order, `Wake`); separate QUIC streams lose it. msgio allocates the length a peer claims, `frame` grows as bytes arrive — justified by the Byzantine threat model | — |
| 9 | `p2p/addrbook.go`: persistent address book of members | libp2p `pstoreds` — [deprecated since v0.30](https://discuss.libp2p.io/t/go-libp2p-v0-30-0-released/2036), `pstoremem` forgets addresses 15 min after disconnect | **KEEP** | No maintained persistent peerstore exists | — |
| 10 | `protocol/admit` bucket with exact refunds | `golang.org/x/time/rate` | **KEEP** | Documented in the file: `Reservation.CancelAt` restores nothing once past | — |
| 11 | `protocol/sig`: Ed25519 verify stricter than `crypto/ed25519` (canonical S, small-order A refused, cofactorless) | [ed25519consensus](https://github.com/hdevalence/ed25519consensus) (ZIP-215, deliberately *more* permissive) | **KEEP** | Spec §3.3 fixes the exact verdict; [ed25519-speccheck](https://github.com/novifinancial/ed25519-speccheck) cases already in `protocol/testdata` | — |
| 12 | `protocol/trust`, `linkprobe`, `blob`, `invite` fixed binary layouts | protobuf, CBOR (COSE) | **KEEP** | Signed bytes must be canonical; protobuf is not canonical, deterministic CBOR adds a codec for no gain; layouts are public (docs/protocol) and fuzzed | — |
| 13 | `sidecar` seccomp: hand-assembled classic BPF (151 lines, per-pid `tgkill` argument rule) | [elastic/go-seccomp-bpf](https://github.com/elastic/go-seccomp-bpf) (Apache-2.0, pure Go, argument conditions); libseccomp-golang (cgo) | **KEEP** | Policy is small, already executed in a BPF VM test (`TestSeccompPolicyVM`) and by attack tests; the library would not remove the arch/ABI fail-stop logic | — |
| 14 | `sidecar` Landlock via `x/sys/unix` on the locked launcher thread | [landlock-lsm/go-landlock](https://github.com/landlock-lsm/go-landlock) (MIT, active) | **KEEP** | go-landlock restricts the whole process (all threads), not one thread before `exec`; its best-effort mode had [GHSA-vv6c-69r6-chg9](https://advisories.gitlab.com/pkg/golang/github.com/landlock-lsm/go-landlock/GHSA-vv6c-69r6-chg9) (TCP rules silently dropped) — the ADR 0044 refusal table is stricter. Borrow its ABI-compat tests as a checklist | — |
| 15 | `sidecar` supervisor (backoff, stable-after reset, give-up) | [thejerf/suture v4](https://github.com/thejerf/suture) (goroutine trees), cenkalti/backoff | **KEEP** | 320 lines bound to confinement and process death (pidfd, cgroup scope); suture supervises goroutines, not confined children | — |
| 16 | `instance` kernel lock + socket hand-over with peer credentials | [gofrs/flock](https://github.com/gofrs/flock) (BSD-3, v0.13.2 2026-11-08) | **KEEP** | Our lock code is 67 lines over `x/sys`; flock would add a dependency and cover none of the hand-over, peer-cred or TLA+-modelled parts (ADR 0037) | — |
| 17 | `invite` | [wormhole-william](https://github.com/psanford/wormhole-william) (MIT, v1.0.8 2025-03, pushed 2026-11) already used | **KEEP** | Only the lobby protocol is ours (public spec) | Watch: last release 20 months old |
| 18 | `obs` local daily stats; `typst/packages` pinned `.tar.gz` extraction under `os.Root`; `project/names` portable names with TS vectors; `project/watch` on fsnotify | OpenTelemetry metrics SDK; mholt/archives; filename sanitisers | **KEEP** | OTel is for export, obs never leaves the device; archives are build-time and pinned; no library shares rules and vectors with the TypeScript validator | — |

## Notes

- **Why test oracles rather than replacement (rows 1, 13).** The decoders and the sandbox are the two places where a
  bug is a security bug and where the project's own rules are deliberately stricter than any library. Replacing them
  would lose the spec-exact verdict; using a mature library as an *oracle* adds an independent check at no runtime
  cost. Row 1 is the only one with no existing independent check (row 13 already has a VM test).
- **Upstreaming (rows 2, 3)** removes code we own without changing behaviour; it is the cheapest durable gain.
- **Measured, not supposed (row 4).** The only performance claim found is an informal 2020-era benchmark; it is a
  hypothesis to measure with benchstat on `internal/blob` (a HOT_PATHS package), not a finding.
- **Nothing found that violates an invariant**: Go never imports Automerge, libp2p stays in `transport/p2p` (and
  the planned `protocol/libp2p`), pinned sidecars are never fetched at run time.

## Sources (read 2026-12-04)

fxamacker/cbor <https://github.com/fxamacker/cbor>, <https://pkg.go.dev/github.com/fxamacker/cbor/v2> ·
go-libp2p PRs <https://github.com/libp2p/go-libp2p/pull/3576>, <https://github.com/libp2p/go-libp2p/pull/3586> ·
lukechampine BLAKE3/Bao <https://github.com/lukechampine/blake3> · zeebo/blake3 <https://github.com/zeebo/blake3> ·
x/text bidi <https://pkg.go.dev/golang.org/x/text/unicode/bidi> · messageformat-go
<https://pkg.go.dev/github.com/kaptinlin/messageformat-go> · renameio <https://pkg.go.dev/github.com/google/renameio/v2> ·
atomicfile <https://pkg.go.dev/github.com/cplieger/atomicfile/v2> · pstoreds deprecation
<https://discuss.libp2p.io/t/go-libp2p-v0-30-0-released/2036> · go-landlock
<https://pkg.go.dev/github.com/landlock-lsm/go-landlock/landlock> and GHSA-vv6c-69r6-chg9 · go-seccomp-bpf
<https://pkg.go.dev/github.com/elastic/go-seccomp-bpf> · suture <https://pkg.go.dev/github.com/thejerf/suture/v4> ·
gofrs/flock <https://pkg.go.dev/github.com/gofrs/flock> · ed25519-speccheck
<https://github.com/novifinancial/ed25519-speccheck> · ed25519consensus <https://github.com/hdevalence/ed25519consensus>.
