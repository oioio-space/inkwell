# Origin of this copy

- Upstream: `salsa.debian.org/vasudev/gospake2` v0.0.0-20210510093858-d91629950ad1 (the version wormhole-william
  v1.0.8 requires), MIT licence (`LICENSE`, unchanged), copied from the Go module cache on 2026-12-05.
- Why: inkwell runs magic-wormhole's client protocol itself (block PQ1e, `docs/protocol/spec.md` §8.4.1, ADR 0032
  amendment). The upstream module encodes about 1 Ed25519 element in 256 on 31 bytes (`big.Int.Bytes()` drops a
  leading zero), so its key differs from python-spake2 0.9's; the fix exists only in wormhole-william's internal
  copy (commit `f4634821`, 2026-11-08, « Always encode Ed25519 elements as 32 bytes »), which cannot be imported.
- Changes: `ed25519group/affine.go` `Compress` uses `FillBytes` into 32 bytes (the upstream fix, one line);
  `python_vectors_test.go` replays `protocol/testdata/spake2-python.json`; `go.mod` added; `cmd/`, `scripts/` and
  `Makefile` removed (an interop tool importing a module that does not exist, and build helpers); `gofmt -w` applied
  (the repository's lint formats every Go file).
- Used through `replace salsa.debian.org/vasudev/gospake2 => ./third_party/gospake2` in the root `go.mod`; only
  `internal/invite` imports it. Drop this copy when an upstream release carries the fix.
