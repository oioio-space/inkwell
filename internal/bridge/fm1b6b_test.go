package bridge_test

import (
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
)

// FM1b6b-5: NotifyStored pushes StatusStored, id 0, no payload, to the connected stream only; a stream that
// connects afterwards is told nothing.
func TestFM1b6b5NotifyStoredPushesToTheConnectedStreamOnly(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())

	srv.NotifyStored() // no page yet: nothing is kept

	conn := newFakeConn(t)
	c := &storeClient{t: t, conn: conn}
	done := wait(func() { srv.Serve(conn) })
	if got := c.call(bridge.OpLoad, []string{"x"}, ""); got.Status != bridge.StatusNotFound {
		t.Fatalf("first answer after a Stored with no page = %+v, want only the response", got)
	}

	srv.NotifyStored()
	if got := c.recv(); got.ID != 0 || got.Status != bridge.StatusStored || len(got.Payload) != 0 {
		t.Errorf("NotifyStored pushed %+v, want the Stored frame, id 0, no payload", got)
	}
	conn.close()
	<-done

	conn2 := newFakeConn(t)
	c2 := &storeClient{t: t, conn: conn2}
	done2 := wait(func() { srv.Serve(conn2) })
	if got := c2.call(bridge.OpLoad, []string{"x"}, ""); got.Status != bridge.StatusNotFound {
		t.Errorf("first answer on a later stream = %+v, want only the response", got)
	}
	conn2.close()
	<-done2
}
