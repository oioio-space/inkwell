package app

import (
	"errors"
	"testing"
	"time"
)

// TestNearbyShowsChosenName (§8.9.1, block PQ1d2c4c): the wiring of the name, over two real runtimes on the LAN:
// Session.SetVisible(true, "Marc") on one makes Nearby() of the other list it with Name "Marc"; opened with no name,
// the row has no Name and keeps the machine's name. This test never skips: a machine without mDNS fails it.
func TestNearbyShowsChosenName(t *testing.T) {
	a, _ := startRuntime(t, nil, true)
	b, _ := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError()); err != nil {
		t.Fatalf("mDNS is not available here (this test never skips): %v", err)
	}
	row := func(want string) NearbyPerson {
		t.Helper()
		var found NearbyPerson
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			for _, n := range b.Session.Nearby(t.Context()) {
				if n.Peer == a.Session.LocalPeer() && n.Name == want {
					return n
				}
				if n.Peer == a.Session.LocalPeer() {
					found = n
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("Nearby() lists %+v for the host, want the name %q", found, want)
		return NearbyPerson{}
	}

	if err := a.Session.SetVisible(true, "Marc"); err != nil {
		t.Fatal(err)
	}
	if n := row("Marc"); n.Machine == "" || n.Title == "" {
		t.Errorf("the row of a named host = %+v, want the machine and the title besides the name", n)
	}
	if err := a.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	if n := row(""); n.Machine == "" {
		t.Errorf("the row of an unnamed host = %+v, want the machine's name to show", n)
	}
}
