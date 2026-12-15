package blob_test

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/blob"
)

// BN-9 (model mutant StoredSizeUnchecked): a blob already in the store is checked against the node's size before
// Fetch says it is there: another length is ErrSizeMismatch, the node's fault, and no peer is asked.
func TestFetchStoredSizeMismatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNet(t)
		b := n.join("b", blob.Options{}, blob.ServiceOptions{})
		holder, _ := openStore(t, "", blob.Options{})
		s := newScripted(t, n, "s", holder)
		data := testData(2*blob.GroupSize+7, 3)
		h, err := b.store.PutBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := holder.PutBytes(data); err != nil {
			t.Fatal(err)
		}
		n.link("s", "b")
		for _, size := range []int64{int64(len(data)) + 1, int64(len(data)) - 1, 1} {
			if err := b.svc.Fetch(t.Context(), blob.Ref{Hash: h, Size: size}); !errors.Is(err, blob.ErrSizeMismatch) {
				t.Errorf("Fetch of a stored blob of %d bytes announced as %d = %v, want ErrSizeMismatch", len(data), size, err)
			}
		}
		if err := b.svc.Fetch(t.Context(), blob.Ref{Hash: h, Size: int64(len(data))}); err != nil {
			t.Errorf("Fetch of a stored blob at its size = %v, want nil", err)
		}
		synctest.Wait()
		if got := s.requested(); len(got) != 0 {
			t.Errorf("%d requests sent for a blob already stored, want none", len(got))
		}
		if got := b.log.security(); got != 0 {
			t.Errorf("%d security events, want none: the stored blob is the truth", got)
		}
	})
}
