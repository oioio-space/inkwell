package bridge_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
)

// br1Burst is how many faulty frames one case sends within one limiter interval.
const br1Burst = 50

// TestBR1StoreFaultLogsAreRateLimited (BR1-5): a page that sends faulty frames or requests in a
// burst makes the store stream log each reason once per interval, then again with the count
// suppressed, as the router does. The faults of a burst differ in what the page chooses, so the
// limit can only be keyed by the reason; two reasons in one interval each get their line.
func TestBR1StoreFaultLogsAreRateLimited(t *testing.T) {
	malformed := func(c *storeClient, i int) {
		c.conn.push(make([]byte, i%5)) // truncated header of a varying length: no id, no answer
	}
	failed := func(c *storeClient, i int) {
		c.call(bridge.OpStoreBlob, []string{fmt.Sprintf("refused-%d.bin", i)}, "")
	}
	refused := func(c *storeClient, i int) {
		path := fmt.Sprintf("../escape-%d", i)
		entry := project.TreeEntry{Path: path, Type: project.NodeText, URL: "automerge:x"}
		b, err := bridge.EncodeTree([]project.TreeEntry{entry})
		if err != nil {
			c.t.Fatal(err)
		}
		c.call(bridge.OpTree, nil, string(b))
	}
	const (
		dropped    = "store stream: dropped request"
		notDone    = "store stream: request failed"
		notEntered = "store stream: tree entries refused"
	)
	cases := []struct {
		name string
		msgs []string
		send func(c *storeClient, i int)
	}{
		{name: "malformed frame", msgs: []string{dropped}, send: malformed},
		{name: "failed request", msgs: []string{notDone}, send: failed},
		{name: "refused tree entry", msgs: []string{notEntered}, send: refused},
		{name: "two reasons", msgs: []string{dropped, notDone}, send: func(c *storeClient, i int) {
			malformed(c, i)
			failed(c, i)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var buf syncBuffer
				st, _ := newFakeStorage(t)
				fs := br1Failing{st}
				srv := bridge.NewStoreServer(fs, fs, fs, slog.New(slog.NewTextHandler(&buf, nil)))
				c := &storeClient{t: t, conn: newFakeConn(t)}
				done := wait(func() { srv.Serve(c.conn) })
				for i := range br1Burst {
					tc.send(c, i)
				}
				synctest.Wait()
				for _, msg := range tc.msgs {
					if got := bytes.Count(buf.bytes(), []byte(msg)); got != 1 {
						t.Errorf("%q logged %d times for %d faults, want 1", msg, got, br1Burst)
					}
				}
				// The next interval says it again, with what was left out.
				time.Sleep(time.Second)
				tc.send(c, br1Burst)
				synctest.Wait()
				for _, msg := range tc.msgs {
					if got := bytes.Count(buf.bytes(), []byte(msg)); got != 2 {
						t.Errorf("%q logged %d times after the interval, want 2", msg, got)
					}
				}
				want := fmt.Sprintf("suppressed=%d", br1Burst-1)
				if got := bytes.Count(buf.bytes(), []byte(want)); got != len(tc.msgs) {
					t.Errorf("%d lines with %s, want %d", got, want, len(tc.msgs))
				}
				c.conn.close()
				<-done
			})
		})
	}
}

// br1Failing is a storage whose blob store refuses every path.
type br1Failing struct{ *fakeStorage }

func (br1Failing) StoreBlob(string) ([bridge.HashSize]byte, int64, error) {
	return [bridge.HashSize]byte{}, 0, errors.New("disk said no")
}
