package bridge_test

import (
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
)

// FM1c1-16, AR-1: NotifyProgress pushes StatusProgress, id 0, no payload, to the connected stream only; a page that
// connects afterwards asks for the status itself and is told nothing.
func TestFM1c1NotifyProgressPushesToTheConnectedStreamOnly(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())

	srv.NotifyProgress() // no page yet: nothing is kept

	conn := newFakeConn(t)
	c := &storeClient{t: t, conn: conn}
	done := wait(func() { srv.Serve(conn) })
	if got := c.call(bridge.OpLoad, []string{"x"}, ""); got.Status != bridge.StatusNotFound {
		t.Fatalf("first answer after a Progress with no page = %+v, want only the response", got)
	}
	srv.NotifyProgress()
	if got := c.recv(); got.ID != 0 || got.Status != bridge.StatusProgress || len(got.Payload) != 0 {
		t.Errorf("NotifyProgress pushed %+v, want the Progress frame, id 0, no payload", got)
	}
	conn.close()
	<-done
}
