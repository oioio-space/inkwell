// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"sync"
	"time"

	transport "github.com/oioio-space/inkwell/protocol"
)

const (
	// budgetCapacity is B in nanobytes: the bucket counts in billionths of a byte, so that the refill at r bytes per
	// second is exact at every nanosecond (§8.9.5: "le compte est exact").
	budgetCapacity = int64(transport.LobbyWelcomeBudgetBytes) * int64(time.Second)
	// budgetFill is the time an empty bucket takes to fill (128 s): past it, the refill is capped.
	budgetFill = time.Duration(transport.LobbyWelcomeBudgetBytes / transport.LobbyWelcomeRefillRate * int64(time.Second))
)

// Budget is the Welcome bucket of one member device on the host (rule IV-8, version 2, §8.9.5; one token bucket of
// RFC 2697): B bytes, full at the start, refilled at r bytes per second, capped at B. A member's Welcome is served only
// when the bucket holds its total, reserved at the decision; what its stream did not write comes back when it ends. The
// zero value is a full bucket (a host that restarts starts full); a Budget is safe for concurrent use and must not be
// copied after first use.
type Budget struct {
	last    time.Time
	missing int64 // nanobytes below B
	mu      sync.Mutex
}

// Grant is one Welcome served under a [Budget]: [Grant.End] refunds what was not written, once per reservation, even
// through copies of the Grant (they share it).
type Grant struct {
	r *reservation
}

// reservation is what a Welcome took from its bucket; reserved is guarded by b.mu and zeroed by the first End.
type reservation struct {
	b        *Budget
	reserved int64 // nanobytes
}

// Reserve decides, at now, on a Welcome of total bytes: an admission's Welcome (the one after the Add is signed) is
// not charged; a member's is served only when the bucket holds total, which is then taken. It returns false when the
// request is to be reset without a reply, nothing having changed.
func (b *Budget) Reserve(now time.Time, total int, admission bool) (*Grant, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	if admission {
		return &Grant{r: &reservation{b: b}}, true
	}
	want := int64(total) * int64(time.Second)
	if budgetCapacity-b.missing < want {
		return nil, false
	}
	b.missing += want
	return &Grant{r: &reservation{b: b, reserved: want}}, true
}

// End closes the Welcome at now, its stream having written written bytes of ops (see [WelcomeV2.Send]): the rest of
// its reservation goes back to the bucket. Only the first call on the reservation refunds, whichever copy it is made
// on.
func (g *Grant) End(now time.Time, written int) {
	r := g.r
	b := r.b
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	refund := r.reserved - min(int64(written)*int64(time.Second), r.reserved)
	b.missing = max(b.missing-refund, 0)
	r.reserved = 0
}

// refill adds what the time since the last event brought, capped at B; a clock that goes back brings nothing.
func (b *Budget) refill(now time.Time) {
	if d := now.Sub(b.last); d > 0 {
		b.missing = max(b.missing-int64(min(d, budgetFill))*transport.LobbyWelcomeRefillRate, 0)
		b.last = now
	}
}
