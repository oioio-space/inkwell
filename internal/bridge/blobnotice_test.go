package bridge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
)

// BN-8, ED-14: the arrival's notice of a blob path ends once the webview read the path's state and found nothing of
// hers there (absent, visible); a held or unsafe path's notice is sent again to the next connection, so its banner
// comes back after a reload; a text path's notice is not the blob state's to end.
func TestStoreServerBlobStateEndsResolvedNotice(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())
	all := []string{"absent.png", "held.png", "notes.typ", "unsafe.png", "visible.png"}
	for _, rel := range all {
		srv.NotifyExternal(rel)
	}
	serve := func(n int) (*storeClient, []string, func()) {
		conn := newFakeConn(t)
		c := &storeClient{t: t, conn: conn}
		done := wait(func() { srv.Serve(conn) })
		var got []string
		for range n {
			r := c.recv()
			if r.ID != 0 || r.Status != bridge.StatusExternal {
				t.Fatalf("notice = %+v, want an external notice", r)
			}
			got = append(got, string(r.Payload))
		}
		slices.Sort(got)
		return c, got, func() { conn.close(); <-done }
	}
	c, got, stop := serve(len(all))
	if !slices.Equal(got, all) {
		t.Fatalf("notices = %q, want %q", got, all)
	}
	for _, rel := range all {
		if r := c.call(bridge.OpBlobState, strings.Split(rel, "/"), ""); r.Status != bridge.StatusOK {
			t.Fatalf("BlobState(%q) = %+v", rel, r)
		}
	}
	stop()
	c, got, stop = serve(3)
	defer stop()
	if want := []string{"held.png", "notes.typ", "unsafe.png"}; !slices.Equal(got, want) {
		t.Errorf("notices after the states were read = %q, want %q", got, want)
	}
	if r := c.call(bridge.OpLoad, []string{"x"}, ""); r.Status != bridge.StatusNotFound {
		t.Errorf("first frame after the notices = %+v, want the answer", r)
	}
}

// Code review 4.2: the arrival's notice of a blob path whose node then left the tree (BlobState « none ») ends when
// the webview reads that state, as for an absent or visible path, never sent again to every connection; an outside
// edit's notice of a text path, which reads « none » too, stays its follower's.
func TestStoreServerBlobNoticeEndsWhenNodeGone(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())
	srv.NotifyBlob("gone.png")
	srv.NotifyExternal("notes.typ")
	serve := func(n int) (*storeClient, []string, func()) {
		conn := newFakeConn(t)
		c := &storeClient{t: t, conn: conn}
		done := wait(func() { srv.Serve(conn) })
		var got []string
		for range n {
			if r := c.recv(); r.ID == 0 && r.Status == bridge.StatusExternal {
				got = append(got, string(r.Payload))
			}
		}
		slices.Sort(got)
		return c, got, func() { conn.close(); <-done }
	}
	c, got, stop := serve(2)
	if want := []string{"gone.png", "notes.typ"}; !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	for _, rel := range got {
		if r := c.call(bridge.OpBlobState, []string{rel}, ""); r.Status != bridge.StatusOK || r.Payload[0] != byte(project.BlobNone) {
			t.Fatalf("BlobState(%q) = %+v, want OK « none »", rel, r)
		}
	}
	stop()
	c, _, stop = serve(0)
	defer stop()
	if got, want := noticesBeforeAnswer(c), []string{"notes.typ"}; !slices.Equal(got, want) {
		t.Errorf("notices after « none » was read = %q, want %q", got, want)
	}
}

// Code review round 2, finding 3: an outside edit that comes after the arrival's notice of a blob path keeps that
// notice the blob state's to end: once the node left the tree and the webview read « none », the notice is not sent
// again to every connection.
func TestStoreServerBlobNoticeSurvivesOutsideEdit(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv := bridge.NewStoreServer(st, st, st, quietLogger())
	srv.NotifyBlob("gone.png")
	srv.NotifyExternal("gone.png") // her edit of the held file, seen by the watcher
	srv.NotifyExternal("notes.typ")
	serve := func(n int) (*storeClient, []string, func()) {
		conn := newFakeConn(t)
		c := &storeClient{t: t, conn: conn}
		done := wait(func() { srv.Serve(conn) })
		var got []string
		for range n {
			if r := c.recv(); r.ID == 0 && r.Status == bridge.StatusExternal {
				got = append(got, string(r.Payload))
			}
		}
		slices.Sort(got)
		return c, got, func() { conn.close(); <-done }
	}
	c, got, stop := serve(2)
	if want := []string{"gone.png", "notes.typ"}; !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	if r := c.call(bridge.OpBlobState, []string{"gone.png"}, ""); r.Status != bridge.StatusOK || r.Payload[0] != byte(project.BlobNone) {
		t.Fatalf("BlobState(gone.png) = %+v, want OK « none »", r)
	}
	stop()
	c, _, stop = serve(0)
	defer stop()
	if got, want := noticesBeforeAnswer(c), []string{"notes.typ"}; !slices.Equal(got, want) {
		t.Errorf("notices after « none » was read = %q, want %q", got, want)
	}
}

// noticesBeforeAnswer sends a request on c, which a new connection answers after its initial notices, and returns
// the paths of the external notices sent before the answer, sorted: every notice Go still keeps.
func noticesBeforeAnswer(c *storeClient) []string {
	c.t.Helper()
	id := c.send(bridge.OpLoad, []string{"x"}, "")
	var got []string
	for r := c.recv(); r.ID != id; r = c.recv() {
		if r.ID == 0 && r.Status == bridge.StatusExternal {
			got = append(got, string(r.Payload))
		}
	}
	slices.Sort(got)
	return got
}
