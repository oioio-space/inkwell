package bridge_test

import (
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
)

// TestStoreServerDisplacedPendingUntilAck (spec §14 point 8, choice 4): NotifyDisplaced pushes
// StatusDisplaced (its number, path, 0, kept name), keeps it, and sends it again to a new connection
// until the webview acknowledges that number with OpAckDisplaced (FM1b-2b, choice 21).
func TestStoreServerDisplacedPendingUntilAck(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())
	srv.NotifyDisplaced("img/a.png", "img/a (ma version).png") // no webview yet: remembered
	const want = "\x00\x00\x00\x01img/a.png\x00img/a (ma version).png"

	conn := newFakeConn(t)
	c := &storeClient{t: t, conn: conn}
	done := wait(func() { srv.Serve(conn) })
	if got := c.recv(); got.ID != 0 || got.Status != bridge.StatusDisplaced || string(got.Payload) != want {
		t.Fatalf("pending notice on attach = %+v", got)
	}
	srv.NotifyDisplaced("main.typ", "main (ma version).typ") // live push
	if got := c.recv(); got.Status != bridge.StatusDisplaced || string(got.Payload) != "\x00\x00\x00\x02main.typ\x00main (ma version).typ" {
		t.Fatalf("live notice = %+v", got)
	}
	conn.close()
	<-done

	// A reloaded page gets both again; it acknowledges one.
	conn2 := newFakeConn(t)
	c2 := &storeClient{t: t, conn: conn2}
	done2 := wait(func() { srv.Serve(conn2) })
	seen := map[string]bool{}
	for range 2 {
		got := c2.recv()
		if got.Status != bridge.StatusDisplaced {
			t.Fatalf("notice after reload = %+v", got)
		}
		seen[string(got.Payload)] = true
	}
	if !seen[want] || len(seen) != 2 {
		t.Fatalf("notices after reload %v", seen)
	}
	if got := c2.call(bridge.OpAckDisplaced, []string{"img", "a.png"}, "\x00\x00\x00\x01"); got.Status != bridge.StatusOK {
		t.Fatalf("OpAckDisplaced = %+v", got)
	}
	conn2.close()
	<-done2

	conn3 := newFakeConn(t)
	c3 := &storeClient{t: t, conn: conn3}
	done3 := wait(func() { srv.Serve(conn3) })
	if got := c3.recv(); got.Status != bridge.StatusDisplaced || string(got.Payload) != "\x00\x00\x00\x02main.typ\x00main (ma version).typ" {
		t.Errorf("after the acknowledgement, notice = %+v; want only the one not acknowledged", got)
	}
	if got := c3.call(bridge.OpLoad, []string{"x"}, ""); got.Status != bridge.StatusNotFound {
		t.Errorf("first answer after the notices = %+v", got)
	}
	conn3.close()
	<-done3
}

// TestWatchOptionsCarryDisplaced (choice 4): the options the store server gives the project's
// watcher carry its displaced-file sink and its listing sink: one road for a kept name.
func TestWatchOptionsCarryDisplaced(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())
	o := srv.WatchOptions(quietLogger())
	if o.OnDisplaced == nil || o.OnListed == nil || o.Log == nil {
		t.Fatalf("WatchOptions = %+v, want OnDisplaced, OnListed and Log", o)
	}
	o.OnDisplaced("a.md", "a (ma version).md")
	conn := newFakeConn(t)
	c := &storeClient{t: t, conn: conn}
	done := wait(func() { srv.Serve(conn) })
	if got := c.recv(); got.Status != bridge.StatusDisplaced || string(got.Payload) != "\x00\x00\x00\x01a.md\x00a (ma version).md" {
		t.Errorf("OnDisplaced reached the webview as %+v", got)
	}
	conn.close()
	<-done
}

// TestStoreServerNoSafeReplaceNotEditedOutside (choice 16): a write the folder cannot make safely,
// or one refused once the lease is lost, answers StatusError, never StatusEditedOutside, which
// would make the webview read, merge and write again, forever.
func TestStoreServerNoSafeReplaceNotEditedOutside(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	for _, name := range []string{"nosafe.typ", "leaselost.typ"} {
		if got := c.call(bridge.OpWriteProjection, []string{name}, "x"); got.Status != bridge.StatusError {
			t.Errorf("WriteProjection(%s) = %+v, want StatusError", name, got)
		}
	}
	if got := c.call(bridge.OpWriteProjection, []string{"locked.typ"}, "x"); got.Status != bridge.StatusEditedOutside {
		t.Errorf("WriteProjection(locked.typ) = %+v, want StatusEditedOutside (the control)", got)
	}
}
