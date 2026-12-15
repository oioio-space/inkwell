package blob_test

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/transport"
)

// BN-9 (FM1b-2b code review round 2, finding 1): two versions of one hash, the right size and a forged one, fetched at
// once are each judged on their own: whichever leads the download, the forged version is ErrSizeMismatch and the right
// one is stored, never the answer of the other.
func TestFetchTwoSizesOfOneHash(t *testing.T) {
	for _, lead := range []string{"honest-leads", "forged-leads"} {
		t.Run(lead, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				n := newNet(t)
				b := n.join("b", blob.Options{}, blob.ServiceOptions{})
				holder, _ := openStore(t, "", blob.Options{})
				data := testData(2*blob.GroupSize+7, 5)
				h, err := holder.PutBytes(data)
				if err != nil {
					t.Fatal(err)
				}
				gate := make(chan struct{})
				s := newScripted(t, n, "s", holder)
				s.handle = func(_ transport.PeerID, _ blob.Want, def func() blob.Message) []blob.Message {
					<-gate // the leader's first answer waits until the follower has joined
					return []blob.Message{def()}
				}
				n.link("s", "b")
				honest, forged := blob.Ref{Hash: h, Size: int64(len(data))}, blob.Ref{Hash: h, Size: int64(len(data)) - 1}
				first, second := honest, forged
				if lead == "forged-leads" {
					first, second = forged, honest
				}
				errs := map[blob.Ref]chan error{first: make(chan error, 1), second: make(chan error, 1)}
				go func() { errs[first] <- b.svc.Fetch(t.Context(), first) }()
				synctest.Wait()
				go func() { errs[second] <- b.svc.Fetch(t.Context(), second) }()
				synctest.Wait()
				close(gate)
				if err := <-errs[honest]; err != nil {
					t.Errorf("Fetch at the right size = %v, want nil", err)
				}
				if err := <-errs[forged]; !errors.Is(err, blob.ErrSizeMismatch) {
					t.Errorf("Fetch at a forged size = %v, want ErrSizeMismatch", err)
				}
				if !b.store.Has(h) {
					t.Error("the blob is not stored")
				}
			})
		})
	}
}
