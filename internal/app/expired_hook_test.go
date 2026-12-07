package app

import (
	"testing"

	"github.com/oioio-space/inkwell/internal/invite"
)

// TestExpiredHook: the host's webview is told which request expired, in the shape of its waiting list.
func TestExpiredHook(t *testing.T) {
	if expiredHook(nil) != nil {
		t.Fatal("no callback must leave the Host without a hook")
	}
	var got JoinRequest
	expiredHook(func(r JoinRequest) { got = r })(invite.Pending{ID: 3, Name: "Mina", Words: [4]string{"a", "b", "c", "d"}})
	if got.ID != 3 || got.Name != "Mina" || got.Words != [4]string{"a", "b", "c", "d"} {
		t.Fatalf("expired request = %+v", got)
	}
}
