package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// FM1c-1 (design spec §4.16.1): the witness's own tests of rules the frozen ones leave free.

// copyFails makes the writes of a visible copy of f return err, the first [refusals] of them: past that they succeed,
// so that a hot loop ends and fails the test.
func copyFails(err error) func(*Files) {
	return func(f *Files) {
		var writes atomic.Int64
		f.writeBlob = func(string, [32]byte, io.Reader) error {
			if writes.Add(1) > refusals {
				return nil
			}
			return err
		}
	}
}

// AR-2, AR-5: a file over the bound is refused as soon as the tree names it, whatever stops its fetch: a pause.
func TestFM1c1AR5OverTheBoundIsRefusedUnderAPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		source := newFilesPeer(t, net, "s", FilesOptions{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Blob: blob.Options{MaxProject: 100_000, MaxFile: 300_000}}, nil)
		over := source.addBlob(t, "over.bin", data(200_000, 1))
		_, _ = bob.files.SetTree([]project.TreeEntry{over})
		time.Sleep(time.Second)
		synctest.Wait()
		if !bob.files.Status().NeedsConfirmation {
			t.Fatal("no pause: the case under test is not reached")
		}
		huge := source.addBlob(t, "huge.bin", data(400_000, 2))
		_, _ = bob.files.SetTree([]project.TreeEntry{over, huge})
		st := bob.files.Status()
		if len(st.Refused) != 1 || st.Refused[0] != "huge.bin" {
			t.Errorf("status = %+v, want huge.bin refused at once", st)
		}
		for _, a := range st.Awaited {
			if a.Path == "huge.bin" {
				t.Errorf("huge.bin is awaited as %q", a.State)
			}
		}
	})
}

// AR-2, AR-5: the refusal does not wait for a transfer place behind smaller files nobody answers for.
func TestFM1c1AR5OverTheBoundIsRefusedBehindTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		net.JoinBulk("a") // up, never answers
		source := newFilesPeer(t, net, "s", FilesOptions{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Timeout: time.Minute, Blob: blob.Options{MaxFile: 300_000}}, nil)
		net.Link("a", "b")
		var tree []project.TreeEntry
		for i := range maxFetching {
			tree = append(tree, source.addBlob(t, string(rune('a'+i))+".bin", data(1000, uint64(i))))
		}
		tree = append(tree, source.addBlob(t, "huge.bin", data(400_000, 99)))
		_, _ = bob.files.SetTree(tree)
		if st := bob.files.Status(); len(st.Refused) != 1 || len(st.Awaited) != maxFetching {
			t.Errorf("status = %+v, want huge.bin refused and %d awaited", st, maxFetching)
		}
	})
}

// AR-2, AR-4: a file entirely here whose copy takes over 30 s to write reads « receiving », never « waiting ».
func TestFM1c1AR4SlowCopyIsNotWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, func(f *Files) {
			write := f.writeBlob
			f.writeBlob = func(rel string, h [32]byte, src io.Reader) error {
				time.Sleep(time.Minute) // fake clock: a slow folder
				return write(rel, h, src)
			}
		})
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(40_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(stallAfter + 10*time.Second)
		synctest.Wait()
		st := bob.files.Status()
		wantState(t, st, "big.bin", ArrivalReceiving)
		if h, _ := held(st, "big.bin"); h != e.Size {
			t.Errorf("%d bytes held, want %d", h, e.Size)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if st := bob.files.Status(); len(st.Awaited) != 0 {
			t.Errorf("once written the status = %+v, want nothing awaited", st)
		}
	})
}

// AR-5: a node that forges a smaller size on the hash of a download in flight never holds more than it says.
func TestFM1c1AR5HeldNeverExceedsTheSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := startFilesPeer(t, newLagging(t, net.JoinBulk("a")), "a", FilesOptions{}, nil)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, nil)
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(3<<20, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(perSlice + time.Second)
		forged := e
		forged.Path, forged.Size = "forged.bin", 1
		_, _ = bob.files.SetTree([]project.TreeEntry{e, forged})
		st := bob.files.Status()
		if len(st.Awaited) != 2 {
			t.Fatalf("status = %+v, want both versions awaited", st)
		}
		for _, a := range st.Awaited {
			if a.Held > a.Size {
				t.Errorf("%s holds %d of %d", a.Path, a.Held, a.Size)
			}
		}
		if st.ReceivedBytes > st.Bytes {
			t.Errorf("%d bytes received of %d", st.ReceivedBytes, st.Bytes)
		}
	})
}

// AR-8: a version whose size is a fault is never fetched, so its forged size does not hold the pause.
func TestFM1c1AR8ForgedSizeDoesNotHoldThePause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		source := newFilesPeer(t, net, "s", FilesOptions{}) // never linked
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Blob: blob.Options{MaxProject: 100_000}}, nil)
		net.Link("a", "b")
		forged := alice.addBlob(t, "forged.bin", data(40_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{forged}))
		synctest.Wait()
		forged.Size = 90_000
		_, _ = bob.files.SetTree([]project.TreeEntry{forged})
		time.Sleep(time.Second)
		synctest.Wait()
		if st := bob.files.Status(); len(st.SizeFaults) != 1 {
			t.Fatalf("status = %+v, want the size fault found", st)
		}
		big := source.addBlob(t, "big.bin", data(200_000, 42))
		_, _ = bob.files.SetTree([]project.TreeEntry{forged, big})
		time.Sleep(time.Second)
		synctest.Wait()
		if !bob.files.Status().NeedsConfirmation {
			t.Fatal("no pause: the case under test is not reached")
		}
		small := source.addBlob(t, "small.bin", data(20_000, 43))
		_, _ = bob.files.SetTree([]project.TreeEntry{forged, small})
		if st := bob.files.Status(); st.NeedsConfirmation {
			t.Errorf("status = %+v, want the pause to fall: the rest fits", st)
		}
	})
}

// AR-2, AR-6: a stored version whose copy failed stays awaited through a new tree that gives it again.
func TestFM1c1AR2FailedCopyStaysAwaitedThroughATree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, copyFails(errors.New("write failed")))
		content := data(40_000, 41)
		source := newFilesPeer(t, net, "a", FilesOptions{})
		e := source.addBlob(t, "big.bin", content)
		bob.addBlob(t, "source.bin", content) // the store has the bytes; no copy at big.bin
		for range 2 {
			_, _ = bob.files.SetTree([]project.TreeEntry{e})
			time.Sleep(time.Second)
			synctest.Wait()
			wantState(t, bob.files.Status(), "big.bin", ArrivalFailed)
		}
	})
}

// AR-4: a verified slice ends the wait for someone.
func TestFM1c1AR4VerifiedSliceEndsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := startFilesPeer(t, newLagging(t, net.JoinBulk("a")), "a", FilesOptions{}, nil)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, nil)
		e := alice.addBlob(t, "big.bin", data(3<<20, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		wantState(t, bob.files.Status(), "big.bin", ArrivalWaiting)
		net.Link("a", "b")
		time.Sleep(2 * perSlice)
		synctest.Wait()
		st := bob.files.Status()
		if h, ok := held(st, "big.bin"); !ok || h == 0 || h == e.Size {
			t.Fatalf("%d bytes held, want a part: the case under test is not reached", h)
		}
		wantState(t, st, "big.bin", ArrivalReceiving)
	})
}

// AR-5: a pause goes before an unwritable disk.
func TestFM1c1AR5PausedGoesBeforeFailed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		source := newFilesPeer(t, net, "s", FilesOptions{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Blob: blob.Options{
			MaxProject: 100_000, FreeSpace: func() (uint64, error) { return 0, nil },
		}}, nil)
		small := source.addBlob(t, "small.bin", data(1_000, 1))
		_, _ = bob.files.SetTree([]project.TreeEntry{small})
		time.Sleep(time.Second)
		synctest.Wait()
		wantState(t, bob.files.Status(), "small.bin", ArrivalFailed)
		big := source.addBlob(t, "big.bin", data(200_000, 2))
		_, _ = bob.files.SetTree([]project.TreeEntry{small, big})
		time.Sleep(time.Second)
		synctest.Wait()
		wantState(t, bob.files.Status(), "small.bin", ArrivalPaused)
	})
}

// AR-5: a blob found damaged in the store is fetched again, never said to be an unwritable disk.
func TestFM1c1AR5DamagedBlobIsNotFailed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, func(f *Files) {
			seen.listen(f)
			copyFails(project.ErrBlobMismatch)(f)
		})
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(40_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(20 * time.Minute) // several retries of a damaged blob
		synctest.Wait()
		_, list := seen.got()
		for i, st := range list {
			for _, a := range st.Awaited {
				if a.State == ArrivalFailed {
					t.Errorf("push %d: %s reads failed", i, a.Path)
				}
			}
		}
	})
}

// AR-2: a copy the tree no longer places there (ErrBlobMoved) is awaited until the next tree says where.
func TestFM1c1AR2MovedCopyStaysAwaited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, copyFails(project.ErrBlobMoved))
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(40_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		st := bob.files.Status()
		if st.Stored != 1 || len(st.Awaited) != 1 {
			t.Errorf("status = %+v, want the version stored and its path still awaited", st)
		}
	})
}

// AR-4: a version waiting for someone stays so through an attempt that fails otherwise, here a quota refusal, and
// reads « waiting » once the pause that hid it is lifted.
func TestFM1c1AR4WaitingSurvivesAnotherFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		source := newFilesPeer(t, net, "s", FilesOptions{})
		var paused *Files
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Blob: blob.Options{MaxProject: 100_000}}, func(f *Files) {
				f.paused, paused = true, f // the loop starts nothing: the attempt below is the only one
			})
		e := source.addBlob(t, "big.bin", data(200_000, 1))
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		ref := blob.Ref{Hash: blob.Hash(e.Hash), Size: e.Size}
		f := paused
		f.mu.Lock()
		f.paused, f.heard[ref] = true, time.Time{} // no peer had it
		f.mu.Unlock()
		f.fetch(t.Context(), ref, []transport.PeerID(nil))
		// Read where the pause is lifted: the loop, woken by the attempt, may pause again as soon as the lock is free.
		here := f.hereLocked(ref)
		f.mu.Lock()
		f.paused = false
		state := f.stateLocked(ref, here, f.now())
		f.mu.Unlock()
		if state != ArrivalWaiting {
			t.Errorf("state = %q, want %q", state, ArrivalWaiting)
		}
	})
}

// pausedByBig starts a device whose quota is 100 000 bytes, paused over a 200 000 byte file that it names.
func pausedByBig(t *testing.T) (bob *filesPeer, big project.TreeEntry) {
	t.Helper()
	net := memnet.New(1, memnet.Faults{})
	source := newFilesPeer(t, net, "s", FilesOptions{}) // never linked
	bob = startFilesPeer(t, net.JoinBulk("b"), "b",
		FilesOptions{Blob: blob.Options{MaxProject: 100_000, MaxFile: 300_000}}, nil)
	big = source.addBlob(t, "big.bin", data(200_000, 1))
	_, _ = bob.files.SetTree([]project.TreeEntry{big})
	time.Sleep(time.Second)
	synctest.Wait()
	if !bob.files.Status().NeedsConfirmation {
		t.Fatal("no pause: the case under test is not reached")
	}
	return bob, big
}

// AR-8: a second node that forges another size on the hash of the file over the quota, a smaller one or one over the
// file bound, never ends the pause.
func TestFM1c1AR8ForgedTwinKeepsThePause(t *testing.T) {
	for name, size := range map[string]int64{"smaller": 1, "over the file bound": 400_000} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bob, big := pausedByBig(t)
				twin := big
				twin.Path, twin.Size = "twin.bin", size
				for i := range 100 { // the sizes were met in map order
					_, _ = bob.files.SetTree([]project.TreeEntry{big, twin})
					if !bob.files.Status().NeedsConfirmation {
						t.Fatalf("tree %d: the pause fell though big.bin is still over the quota", i)
					}
				}
			})
		})
	}
}

// stoppedDownloadPeers leaves bob paused by b, beside the room held for the stopped download of a deleted file.
func stoppedDownloadPeers(t *testing.T) (bob, carol *filesPeer, b project.TreeEntry) {
	t.Helper()
	net := memnet.New(1, memnet.Faults{})
	alice := startFilesPeer(t, newLagging(t, net.JoinBulk("a")), "a", FilesOptions{}, nil)
	carol = newFilesPeer(t, net, "c", FilesOptions{})
	bob = startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Blob: blob.Options{MaxProject: 4 << 20}}, nil)
	net.Link("a", "b")
	net.Link("c", "b")
	a := alice.addBlob(t, "a.bin", data(3<<20, 1))
	_ = alice.files.SetReferenced(hashes([]project.TreeEntry{a}))
	synctest.Wait()
	_, _ = bob.files.SetTree([]project.TreeEntry{a})
	time.Sleep(perSlice + time.Second)
	net.Partition("a", "b")
	time.Sleep(5 * time.Minute)
	b = carol.addBlob(t, "b.bin", data(2<<20, 2))
	_ = carol.files.SetReferenced(hashes([]project.TreeEntry{b}))
	_, _ = bob.files.SetTree([]project.TreeEntry{b})
	time.Sleep(time.Second)
	synctest.Wait()
	if !bob.files.Status().NeedsConfirmation {
		t.Fatal("no pause: the case under test is not reached")
	}
	return bob, carol, b
}

// AR-8: the room held for a stopped download of a file since deleted counts when the pause is judged: the pause
// stays at each tree while the rest does not fit beside it, and nothing new starts.
func TestFM1c1AR8StoppedDownloadKeepsThePause(t *testing.T) {
	t.Run("at each tree", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bob, _, b := stoppedDownloadPeers(t)
			for i := range 20 {
				_, _ = bob.files.SetTree([]project.TreeEntry{b})
				if !bob.files.Status().NeedsConfirmation {
					t.Fatalf("tree %d: the pause fell and came back", i)
				}
				time.Sleep(time.Second)
				synctest.Wait()
			}
		})
	})
	t.Run("a small new file", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bob, carol, b := stoppedDownloadPeers(t)
			c := carol.addBlob(t, "c.bin", data(10_000, 3))
			_ = carol.files.SetReferenced(hashes([]project.TreeEntry{b, c}))
			_, _ = bob.files.SetTree([]project.TreeEntry{b, c})
			time.Sleep(time.Second)
			synctest.Wait()
			if st := bob.files.Status(); !st.NeedsConfirmation || st.Stored != 0 {
				t.Errorf("status = %+v, want still paused and nothing new brought in", st)
			}
		})
	})
}

// replaying sends the first slice it is given and keeps it, dropping the later ones.
type replaying struct {
	transport.Transport
	first chan []byte // holds the slice once sent
}

func (r replaying) Send(ctx context.Context, to transport.PeerID, p []byte) error {
	if len(p) < blob.GroupSize {
		return r.Transport.Send(ctx, to, p)
	}
	select {
	case r.first <- bytes.Clone(p):
		return r.Transport.Send(ctx, to, p)
	default:
		return nil
	}
}

// AR-4: a slice that brings nothing new does not end the wait for someone: a holder that replays one is not received
// from.
func TestFM1c1AR4ReplayedSliceDoesNotEndWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		r := replaying{net.JoinBulk("a"), make(chan []byte, 1)}
		alice := startFilesPeer(t, r, "a", FilesOptions{}, nil)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, nil)
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(3<<20, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		synctest.Wait()
		slice := <-r.first
		r.first <- slice // full again: every later slice is dropped
		for range 9 {
			time.Sleep(10 * time.Second)
			if err := r.Transport.Send(t.Context(), "b", slice); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		st := bob.files.Status()
		if h, _ := held(st, "big.bin"); h == 0 || h == e.Size {
			t.Fatalf("%d bytes held, want a part: the case under test is not reached", h)
		}
		wantState(t, st, "big.bin", ArrivalWaiting)
	})
}

// AR-4: a version that leaves the tree and comes back starts its wait again, « en file » first.
func TestFM1c1AR4PrunedHeardLeavesAndComesBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		source := newFilesPeer(t, net, "s", FilesOptions{})
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, nil)
		e := source.addBlob(t, "big.bin", data(40_000, 1))
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		wantState(t, bob.files.Status(), "big.bin", ArrivalWaiting)
		_, _ = bob.files.SetTree(nil)
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		wantState(t, bob.files.Status(), "big.bin", ArrivalQueued)
	})
}
