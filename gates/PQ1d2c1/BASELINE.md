# PQ1d2c1 — baseline of the cold open of a 1024-op hybrid project (recorded before the code)

Measured 2026-12-07 on today's code (branch PQ1d2c, base e69192e), at rest (load average 0.4), through
`./scripts/heavy.sh go test ./internal/app -run '^$' -bench '^BenchmarkOpenHybrid1024$/^Sequential$' -benchmem -count=10`.
Machine: 13th Gen Intel Core i7-1370P, GOMAXPROCS 20, linux/amd64. `Sequential` is today's open written out (readAll, then
`ApplyAll` on a fresh hybrid list): median 301.7 ms, range 293.9-307.5 ms (±2.3 %), 78.81 MB/op, 148 687 allocs/op
(constant over the ten runs). The plan's ≈165 ms estimate and PQ1d2a's 215 ms integration (PROGRESS.md) exclude reading
and decoding the 1024 files; the measured whole is 302 ms, already above OP1's 200 ms budget by itself.

`benchstat` input of the gate's `cold-open-benchmark` criterion (lines starting with `Benchmark` only):

```
BenchmarkOpenHybrid1024/Sequential-20         	       4	 307513896 ns/op	78806548 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 307365961 ns/op	78806568 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 303429398 ns/op	78806544 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 294375753 ns/op	78806544 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 293934425 ns/op	78806500 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 296692544 ns/op	78806496 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 299907436 ns/op	78806556 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 298959605 ns/op	78806536 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 304890026 ns/op	78806544 B/op	  148687 allocs/op
BenchmarkOpenHybrid1024/Sequential-20         	       4	 304105696 ns/op	78806504 B/op	  148687 allocs/op
```

## Classical baseline (added 2026-12-07, same machine, same invocation as a second Sequential sample)

`BenchmarkOpenHybrid1024/Classical` is today's open of a classical (version 1) list of 1024 ops through `openTrust`:
what PERF-START (ADR 0038) holds today and PQ1d2c2's switch to hybrid must not make slower. Median 191.9 ms
(183.7-198.7), 73.71 MB/op, 51 788 allocs/op. In that run the Sequential control measured a median of 299.9 ms
(294.7-323.2) and Open (still sequential) 303.6 ms: the hybrid open costs 1.57x the classical one today.

```
BenchmarkOpenHybrid1024/Classical-20          	       6	 198674211 ns/op	73704977 B/op	   51787 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 197489779 ns/op	73706866 B/op	   51790 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 194678141 ns/op	73705490 B/op	   51788 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 188963305 ns/op	73705916 B/op	   51788 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 197279531 ns/op	73705485 B/op	   51788 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 198651145 ns/op	73704557 B/op	   51787 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 184661038 ns/op	73706761 B/op	   51789 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 188690624 ns/op	73704998 B/op	   51788 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 183747142 ns/op	73705934 B/op	   51789 allocs/op
BenchmarkOpenHybrid1024/Classical-20          	       6	 195545036 ns/op	73706817 B/op	   51789 allocs/op
```
