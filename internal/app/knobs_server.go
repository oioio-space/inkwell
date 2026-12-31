//go:build server

package app

import (
	"context"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/oioio-space/inkwell/internal/transport"
)

// The two test settings of the headless build the end-to-end tests run (`-tags server`): without them a loopback
// transfer is too fast to watch, and the quota takes over 2 GB of files to reach. The desktop build has neither.

// testBulk paces what t sends to INKWELL_TEST_BULK_RATE bytes per second, all peers together.
func testBulk(t transport.Transport) transport.Transport {
	rate, err := strconv.ParseInt(os.Getenv("INKWELL_TEST_BULK_RATE"), 10, 64)
	if err != nil || rate <= 0 {
		return t
	}
	return &paced{Transport: t, rate: rate}
}

// testProjectQuota is INKWELL_TEST_PROJECT_QUOTA, the project quota in bytes; 0, the product's, when unset.
func testProjectQuota() int64 {
	n, _ := strconv.ParseInt(os.Getenv("INKWELL_TEST_PROJECT_QUOTA"), 10, 64)
	return n
}

type paced struct {
	transport.Transport
	rate int64 // bytes per second
	mu   sync.Mutex
	free time.Time // when the line is free again
}

// Send waits for the line to have carried payload at the rate, then sends it.
func (p *paced) Send(ctx context.Context, to transport.PeerID, payload []byte) error {
	p.mu.Lock()
	if now := time.Now(); p.free.Before(now) {
		p.free = now
	}
	p.free = p.free.Add(time.Duration(len(payload)) * time.Second / time.Duration(p.rate))
	done := p.free
	p.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(done)):
	}
	return p.Transport.Send(ctx, to, payload)
}
