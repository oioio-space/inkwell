package app

import (
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// BN-3: a replacement's bytes are served once its claim stands, never before: a refused claim leaves them unserved.
// Only a creation serves them at once (StoreBlob, FO-6).
func TestFM1c2a1RefusedReplacementServesNothing(t *testing.T) {
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	wantEdited(t, c.files, herPicture, c.entry.Hash)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.files.PublishBlob("pic.png", node, c.entry.Hash); err != nil {
		t.Fatal(err)
	}
	// Her file changes while that claim is pending: a second replacement of other bytes is refused.
	other := []byte("a third picture")
	if err := c.base.WriteFile(c.proj.Dir()+"/pic.png", other, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.files.PublishBlob("pic.png", node, c.entry.Hash); err == nil {
		t.Fatal("PublishBlob over a pending claim of other bytes was accepted")
	}
	if c.files.referenced(blob.HashOf(other)) {
		t.Error("the bytes of a refused replacement are served")
	}
}

// FO-6 « changé »: a claim of the content of an earlier reading is refused, whatever the memory holds since.
func TestFM1c2a1OlderContentIsNotClaimed(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		a.writeFile(t, "a.png", data(4000, 1))
		old := a.store(t, "a.png")
		a.writeFile(t, "a.png", data(4000, 2))
		a.store(t, "a.png")
		if err := a.files.ClaimStoredBlob("a.png", ranked, old); !errors.Is(err, project.ErrExternalEdit) {
			t.Errorf("a claim of the earlier bytes = %v, want ErrExternalEdit", err)
		}
	})
}

// FD-1, T9a: a file judged again at each pass (never claimed) is not read again while its stat stands.
func TestFM1c2a1StoreAgainReadsNothing(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the bytes a process reads are counted by /proc/self/io, on Linux only")
	}
	const size = 32 << 20
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		a.writeFile(t, "big.png", make([]byte, size))
		first := a.store(t, "big.png")
		stored := bytesRead(t)
		if again := a.store(t, "big.png"); again != first {
			t.Errorf("StoreBlob again = %+v, want %+v", again, first)
		}
		if n := bytesRead(t) - stored; n > size/4 {
			t.Errorf("StoreBlob again read %d bytes, want none of the file", n)
		}
	})
}

// BN-3: asking again for an unchanged file does not serve its bytes for a further hour.
func TestFM1c2a1StoreAgainRenewsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{})
		a.writeFile(t, "a.png", data(4000, 1))
		c := a.store(t, "a.png")
		time.Sleep(recentFor / 2)
		a.store(t, "a.png")
		time.Sleep(recentFor/2 + time.Second)
		if a.files.referenced(c.Hash) {
			t.Error("the bytes are still served an hour after they were stored")
		}
	})
}

// BN-3, FD-4: a claim makes its bytes servable, also when no StoreBlob comes just before it (a resumption).
func TestFM1c2a1ClaimServesItsBytes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{})
		a.writeFile(t, "a.png", data(4000, 1))
		c := a.store(t, "a.png")
		time.Sleep(recentFor + time.Second)
		if err := a.files.ClaimStoredBlob("a.png", ranked, c); err != nil {
			t.Fatal(err)
		}
		if !a.files.referenced(c.Hash) {
			t.Error("the bytes of a claim are not servable")
		}
	})
}
