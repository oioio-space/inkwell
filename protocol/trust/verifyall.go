// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
)

// verifyOne verifies one check; the tests replace it to observe the pool.
var verifyOne = verifyV3

// Check is one signature to verify: the version 3 op and the ML-DSA key bound to its author in the op's causal past
// (§4.11.3 K-1), as [VerifyV3] takes them.
type Check struct {
	Op    Op
	Bound []byte
}

// VerifyAll verifies checks of project in a pool of at most GOMAXPROCS goroutines and returns one result per check, at
// the index of the check: nil when it was verified and passed, the verdict of [VerifyV3] when it did not, and ctx's
// error when ctx ended before the check was verified. Every check is verified once, whatever the scheduling, and a
// verdict already found is never replaced by ctx's error: no result is nil without a verification behind it.
func VerifyAll(ctx context.Context, project ProjectID, checks []Check) []error {
	errs := make([]error, len(checks))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(checks)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(checks) {
					return
				}
				if err := ctx.Err(); err != nil {
					errs[i] = err
					continue
				}
				errs[i] = verifyOne(checks[i].Op, project, checks[i].Bound)
			}
		})
	}
	wg.Wait()
	return errs
}
