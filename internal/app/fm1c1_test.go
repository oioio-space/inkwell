package app

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// FM1c-1 (design spec §4.16.1, AR-1 to AR-5, AR-8 and AR-10): what Go says of the files on their way. The rule bounds are written
// here as literals: the test states them, the code must meet them.
const (
	pushEvery  = 250 * time.Millisecond // clock-data: AR-1's bound, asserted on the controlled clock
	stallAfter = 30 * time.Second       // clock-data: AR-4's bound, asserted on the controlled clock
	perSlice   = 8 * time.Second        // clock-data: a slow holder's delay, under AR-4's bound
)

// seenProgress records the status of each push, with its time.
type seenProgress struct {
	mu   sync.Mutex
	at   []time.Time
	list []BlobStatus
}

func (s *seenProgress) listen(f *Files) {
	f.SetOnProgress(func() {
		st := f.Status()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.at, s.list = append(s.at, time.Now()), append(s.list, st)
	})
}

func (s *seenProgress) got() ([]time.Time, []BlobStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at, s.list
}

// last is the status of the latest push.
func (s *seenProgress) last(t *testing.T) (time.Time, BlobStatus) {
	t.Helper()
	at, list := s.got()
	if len(list) == 0 {
		t.Fatal("no push: the page is never told")
	}
	return at[len(at)-1], list[len(list)-1]
}

// lagging is a holder that answers one request per tick: a slow one, on the controlled clock.
type lagging struct {
	transport.Transport
	tick <-chan time.Time
}

// newLagging starts its clock: call it inside the test's bubble.
func newLagging(t *testing.T, bulk transport.Transport) lagging {
	tick := time.NewTicker(perSlice)
	t.Cleanup(tick.Stop)
	return lagging{bulk, tick.C}
}

func (l lagging) Send(ctx context.Context, to transport.PeerID, payload []byte) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.tick:
	}
	return l.Transport.Send(ctx, to, payload)
}

// slow is Alice holding a blob of size bytes and Bob linked to her over a network that delays every message.
func slow(t *testing.T, size int, tune ...func(*Files)) (bob *filesPeer, seen *seenProgress, e project.TreeEntry) {
	t.Helper()
	net := memnet.New(1, memnet.Faults{MaxDelay: 400 * time.Millisecond})
	alice := newFilesPeer(t, net, "a", FilesOptions{Timeout: 10 * time.Second})
	seen = new(seenProgress)
	bob = startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Timeout: 10 * time.Second}, func(f *Files) {
		seen.listen(f)
		for _, tune := range tune {
			tune(f)
		}
	})
	net.Link("a", "b")
	e = alice.addBlob(t, "big.bin", data(size, 41))
	_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
	synctest.Wait()
	return bob, seen, e
}

func held(st BlobStatus, rel string) (int64, bool) {
	for _, a := range st.Awaited {
		if a.Path == rel {
			return a.Held, true
		}
	}
	return 0, false
}

// FM1c1-1, AR-2 and AR-3: the file is listed while it is due, its bytes held never go down, and it leaves the list
// once written.
func TestFM1c1ProgressMonotonicPerPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bob, seen, e := slow(t, 8<<20)
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		_, list := seen.got()
		var last int64
		var partial int
		for i, st := range list {
			h, ok := held(st, "big.bin")
			if !ok {
				continue
			}
			if h < last {
				t.Fatalf("push %d: %d bytes held after %d", i, h, last)
			}
			if h > 0 && h < int64(8<<20) {
				partial++
			}
			last = h
		}
		if partial < 2 {
			t.Errorf("%d pushes showed a part of the file, want at least 2 (pushes: %d)", partial, len(list))
		}
		if n := len(bob.files.Status().Awaited); n != 0 {
			t.Errorf("%d files still awaited after the arrival", n)
		}
	})
}

// FM1c1-2, AR-1: two pushes are never closer than 250 ms; the last leaves within 250 ms of the copy being written.
func TestFM1c1ProgressPushIsRateBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var wrote time.Time
		bob, seen, e := slow(t, 8<<20, func(f *Files) {
			write := f.writeBlob
			f.writeBlob = func(rel string, h [32]byte, src io.Reader) error {
				err := write(rel, h, src)
				wrote = time.Now()
				return err
			}
		})
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		at, list := seen.got()
		if len(at) < 3 {
			t.Fatalf("%d pushes for a file of %d MiB over a slow link, want at least 3", len(at), 8)
		}
		for i := 1; i < len(at); i++ {
			if d := at[i].Sub(at[i-1]); d < pushEvery {
				t.Errorf("pushes %d and %d are %v apart, want at least %v", i-1, i, d, pushEvery)
			}
		}
		if last := list[len(list)-1]; len(last.Awaited) != 0 || last.Stored != 1 {
			t.Errorf("the last push = %+v, want nothing awaited and the file stored", last)
		}
		if d := at[len(at)-1].Sub(wrote); wrote.IsZero() || d < 0 || d > pushEvery {
			t.Errorf("the last push left %v after the copy was written, want within %v", d, pushEvery)
		}
	})
}

// FM1c1-3, AR-8 and PRJ-11: over the quota, the wait reaches a question the page can answer; answering it brings the
// file in.
func TestFM1c1QuotaWaitAsksThePage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Blob: blob.Options{MaxProject: 100_000}}, seen.listen)
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(200_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		_, list := seen.got()
		if len(list) == 0 {
			t.Fatal("no push: the page is never told a question waits")
		}
		last := list[len(list)-1]
		if !last.NeedsConfirmation || len(last.Awaited) != 1 || last.Awaited[0].State != ArrivalPaused {
			t.Fatalf("over the quota the status = %+v, want NeedsConfirmation and one paused file", last)
		}
		bob.files.Confirm()
		time.Sleep(time.Second)
		synctest.Wait()
		if st := bob.files.Status(); st.Stored != 1 || st.NeedsConfirmation || len(st.Awaited) != 0 {
			t.Errorf("after the answer the status = %+v, want the file here", st)
		}
	})
}

// FM1c1-4, AR-4: nobody present holds the file: the page is told it waits for someone.
func TestFM1c1NobodyHoldsItIsSaid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Timeout: time.Second}, seen.listen)
		source := newFilesPeer(t, net, "a", FilesOptions{}) // never linked: nobody Bob can ask holds it
		e := source.addBlob(t, "lost.bin", data(40_000, 41))
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(10 * time.Minute) // several retries: the wait lasts until a verified slice
		synctest.Wait()
		_, last := seen.last(t)
		wantState(t, last, "lost.bin", ArrivalWaiting)
		_, list := seen.got()
		waited := false
		for i, st := range list {
			for _, a := range st.Awaited {
				if waited && a.State != ArrivalWaiting {
					t.Errorf("push %d: %q after « waiting », with nothing received", i, a.State)
				}
				waited = waited || a.State == ArrivalWaiting
			}
		}
	})
}

// FM1c1-5, AR-4 and AR-1: a holder that is up and silent does not hide the wait, and the change that only time
// causes is pushed. Four files are asked at once; the fifth waits for a place and stays queued.
func TestFM1c1SilentHolderIsSaid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		net.JoinBulk("a") // up, never answers
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Timeout: time.Minute}, seen.listen)
		source := newFilesPeer(t, net, "c", FilesOptions{})
		var tree []project.TreeEntry
		for i, name := range []string{"m1.bin", "m2.bin", "m3.bin", "m4.bin", "m5.bin"} {
			tree = append(tree, source.addBlob(t, name, data(40_000, uint64(i))))
		}
		net.Link("a", "b")
		_, _ = bob.files.SetTree(tree)
		time.Sleep(stallAfter - 5*time.Second)
		synctest.Wait()
		_, last := seen.last(t)
		wantCounts(t, last, map[ArrivalState]int{ArrivalReceiving: 4, ArrivalQueued: 1})
		time.Sleep(6 * time.Second)
		synctest.Wait()
		_, last = seen.last(t)
		wantCounts(t, last, map[ArrivalState]int{ArrivalWaiting: 4, ArrivalQueued: 1})
	})
}

// FM1c1-6, AR-4: a holder that answers one slice every 8 s is slow, not gone: never « waiting ».
func TestFM1c1SlowHolderStaysReceiving(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := startFilesPeer(t, newLagging(t, net.JoinBulk("a")), "a", FilesOptions{}, nil)
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, seen.listen)
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(3<<20, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Minute)
		synctest.Wait()
		_, list := seen.got()
		partial := false
		for i, st := range list {
			for _, a := range st.Awaited {
				// Before its first request a version may wait for a place (AR-4): never « waiting ».
				if a.State != ArrivalReceiving && (a.State != ArrivalQueued || a.Held != 0) {
					t.Errorf("push %d: %s is %q, want %q", i, a.Path, a.State, ArrivalReceiving)
				}
				partial = partial || a.Held > 0 && a.Held < a.Size
			}
		}
		if !partial {
			t.Error("no push showed a part of the file")
		}
		if st := bob.files.Status(); st.Stored != 1 || len(st.Awaited) != 0 {
			t.Errorf("after a minute the status = %+v, want the file here", st)
		}
	})
}

// FM1c1-7, AR-10: a file this device will not take (over the bound, or a size its node forged) reaches the page as a
// state: a push, the path named as refused or faulty, nothing awaited.
func TestFM1c1RefusalReachesThePage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		maxFile  int64
		forge    int64
		refused  []string
		sizeFail []string
	}{
		{name: "over the bound", maxFile: 10_000, refused: []string{"big.bin"}},
		{name: "forged size", forge: 1, sizeFail: []string{"big.bin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				net := memnet.New(1, memnet.Faults{})
				alice := newFilesPeer(t, net, "a", FilesOptions{})
				seen := new(seenProgress)
				bob := startFilesPeer(t, net.JoinBulk("b"), "b",
					FilesOptions{Blob: blob.Options{MaxFile: tc.maxFile}}, seen.listen)
				net.Link("a", "b")
				e := alice.addBlob(t, "big.bin", data(40_000, 41))
				_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
				synctest.Wait()
				e.Size += tc.forge
				_, _ = bob.files.SetTree([]project.TreeEntry{e})
				time.Sleep(time.Second)
				synctest.Wait()
				_, list := seen.got()
				if len(list) == 0 {
					t.Fatal("no push: the page is never told")
				}
				last := list[len(list)-1]
				if !slices.Equal(last.Refused, tc.refused) || !slices.Equal(last.SizeFaults, tc.sizeFail) ||
					len(last.Awaited) != 0 {
					t.Errorf("status = %+v, want refused %v, faulty %v, nothing awaited", last, tc.refused, tc.sizeFail)
				}
			})
		})
	}
}

// FM1c1-8, AR-3: the bytes held never go down when the holder leaves and another takes over; a new version at the
// same path starts from zero.
func TestFM1c1ProgressSurvivesAChangeOfHolder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := startFilesPeer(t, newLagging(t, net.JoinBulk("a")), "a", FilesOptions{}, nil)
		carol := startFilesPeer(t, newLagging(t, net.JoinBulk("c")), "c", FilesOptions{}, nil)
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, seen.listen)
		net.Link("a", "b")
		content := data(3<<20, 41)
		e := alice.addBlob(t, "big.bin", content)
		carol.addBlob(t, "big.bin", content)
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		_ = carol.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(perSlice + time.Second)
		synctest.Wait()
		if h, ok := held(bob.files.Status(), "big.bin"); !ok || h <= 0 || h >= e.Size {
			t.Fatalf("before the holder leaves %d bytes are held (listed %v), want a part", h, ok)
		}
		net.Link("c", "b")
		net.Partition("a", "b")
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		_, list := seen.got()
		var most int64
		for i, st := range list {
			if h, ok := held(st, "big.bin"); ok {
				if h < most {
					t.Fatalf("push %d: %d bytes held after %d", i, h, most)
				}
				most = h
			}
		}
		if st := bob.files.Status(); st.Stored != 1 {
			t.Fatalf("after the second holder the status = %+v, want the file here", st)
		}

		net.Partition("c", "b") // nobody answers: the new version is read before its first slice
		next := carol.addBlob(t, "v2.bin", data(3<<20, 42))
		next.Path = "big.bin" // the same node, a new content
		_ = carol.files.SetReferenced(hashes([]project.TreeEntry{next}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{next})
		synctest.Wait()
		for _, a := range bob.files.Status().Awaited {
			if a.Held != 0 || a.Hash != hex.EncodeToString(next.Hash[:]) {
				t.Errorf("the new version starts as %+v, want its own hash and nothing held", a)
			}
		}
		if n := len(bob.files.Status().Awaited); n != 1 {
			t.Errorf("%d files awaited for the new version, want 1", n)
		}
	})
}

// FM1c1-9, AR-2: a version already in the store (what a restart finds: every copy due again) is never awaited.
func TestFM1c1StoredVersionIsNeverAwaited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, seen.listen)
		e := bob.addBlob(t, "here.bin", data(40_000, 41))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		if st := bob.files.Status(); len(st.Awaited) != 0 {
			t.Errorf("at once the status = %+v, want nothing awaited", st)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		_, list := seen.got()
		for i, st := range list {
			if len(st.Awaited) != 0 {
				t.Errorf("push %d lists %+v", i, st.Awaited)
			}
		}
	})
}

// FM1c1-10, AR-2: a path held (her own file is there) or whose folder cannot be replaced safely has its banner: it
// is not awaited.
func TestFM1c1HeldAndUnsafeAreNotAwaited(t *testing.T) {
	for _, tc := range []struct {
		name string
		held bool
	}{{name: "held", held: true}, {name: "unsafe"}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				net := memnet.New(1, memnet.Faults{})
				alice := newFilesPeer(t, net, "a", FilesOptions{})
				seen := new(seenProgress)
				bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, func(f *Files) {
					seen.listen(f)
					if !tc.held {
						f.writeBlob = func(string, [32]byte, io.Reader) error { return project.ErrNoSafeReplace }
					}
				})
				net.Link("a", "b")
				e := alice.addBlob(t, "big.bin", data(40_000, 41))
				_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
				synctest.Wait()
				if tc.held {
					bob.addBlob(t, "big.bin", []byte("her own bytes")) // claimed: BN-5's held file
				}
				if rejected, err := bob.files.SetTree([]project.TreeEntry{e}); err != nil || len(rejected) != 0 {
					t.Fatalf("SetTree = %v, %v, want the entry taken", rejected, err)
				}
				time.Sleep(time.Second)
				synctest.Wait()
				if _, last := seen.last(t); len(last.Awaited) != 0 || last.Stored != 1 {
					t.Errorf("status = %+v, want the version stored and nothing awaited", last)
				}
			})
		})
	}
}

// FM1c1-11, AR-5: a disk that cannot take the file is said, not mistaken for a wait for someone.
func TestFM1c1FullDiskIsSaid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		seen := new(seenProgress)
		full := blob.Options{FreeSpace: func() (uint64, error) { return 0, nil }}
		bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Blob: full}, seen.listen)
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(40_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		_, last := seen.last(t)
		wantState(t, last, "big.bin", ArrivalFailed)
	})
}

// FM1c1-12, AR-5: a version counts its bytes once, stored or not, at however many paths.
func TestFM1c1VersionCountedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bob, seen, e := slow(t, 3<<20)
		twin := e
		twin.Path = "twin.bin"
		_, _ = bob.files.SetTree([]project.TreeEntry{e, twin})
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		_, list := seen.got()
		both := false
		for i, st := range list {
			both = both || len(st.Awaited) == 2
			if st.Files != 1 || st.ReceivedBytes > e.Size {
				t.Errorf("push %d: %d versions, %d bytes received, want 1 and at most %d", i, st.Files, st.ReceivedBytes, e.Size)
			}
		}
		if !both {
			t.Error("no push listed both paths")
		}
		if st := bob.files.Status(); st.ReceivedBytes != e.Size {
			t.Errorf("received %d bytes at the end, want %d", st.ReceivedBytes, e.Size)
		}
	})
}

// FM1c1-13, AR-8: the pause falls once the rest fits: the files over the quota left the tree.
func TestFM1c1QuotaPauseEndsWhenTheRestFits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := newFilesPeer(t, net, "a", FilesOptions{})
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Blob: blob.Options{MaxProject: 100_000}}, seen.listen)
		net.Link("a", "b")
		e := alice.addBlob(t, "big.bin", data(200_000, 41))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		if _, last := seen.last(t); !last.NeedsConfirmation {
			t.Fatalf("over the quota the status = %+v, want a question", last)
		}
		_, _ = bob.files.SetTree([]project.TreeEntry{})
		time.Sleep(time.Second)
		synctest.Wait()
		if _, last := seen.last(t); last.NeedsConfirmation || len(last.Awaited) != 0 {
			t.Errorf("without the file the status = %+v, want no question", last)
		}
	})
}

// FM1c1-14, AR-2 and AR-5: a copy that cannot be written is said, whether the version was just received or was in the
// store from the start.
func TestFM1c1FailedCopyIsSaid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stored bool
	}{{name: "received"}, {name: "already stored", stored: true}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				net := memnet.New(1, memnet.Faults{})
				alice := newFilesPeer(t, net, "a", FilesOptions{})
				seen := new(seenProgress)
				bob := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, func(f *Files) {
					seen.listen(f)
					f.writeBlob = func(string, [32]byte, io.Reader) error { return errors.New("write failed") }
				})
				net.Link("a", "b")
				content := data(40_000, 41)
				e := alice.addBlob(t, "big.bin", content)
				_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
				if tc.stored {
					bob.addBlob(t, "source.bin", content) // the store has the bytes; no copy at big.bin
				}
				synctest.Wait()
				_, _ = bob.files.SetTree([]project.TreeEntry{e})
				time.Sleep(time.Second)
				synctest.Wait()
				_, last := seen.last(t)
				if last.Stored != 1 || len(last.Awaited) != 1 {
					t.Fatalf("status = %+v, want the version stored and its path awaited", last)
				}
				wantState(t, last, "big.bin", ArrivalFailed)
			})
		})
	}
}

// FM1c1-15, AR-5 and AR-8: under a pause a transfer in flight keeps receiving and ends; a version nobody holds, no
// longer asked for, reads paused, not waiting.
func TestFM1c1PauseOverEachState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		alice := startFilesPeer(t, newLagging(t, net.JoinBulk("a")), "a", FilesOptions{}, nil)
		seen := new(seenProgress)
		bob := startFilesPeer(t, net.JoinBulk("b"), "b",
			FilesOptions{Blob: blob.Options{MaxProject: 10 << 20}}, seen.listen)
		source := newFilesPeer(t, net, "s", FilesOptions{}) // never linked
		net.Link("a", "b")
		running := alice.addBlob(t, "running.bin", data(8<<20, 41))
		lost := source.addBlob(t, "lost.bin", data(10_000, 42))
		over := source.addBlob(t, "over.bin", data(11<<20, 43))
		_ = alice.files.SetReferenced(hashes([]project.TreeEntry{running}))
		synctest.Wait()
		_, _ = bob.files.SetTree([]project.TreeEntry{running, lost, over})
		time.Sleep(5 * perSlice)
		synctest.Wait()
		_, last := seen.last(t)
		if !last.NeedsConfirmation {
			t.Fatalf("status = %+v, want the question", last)
		}
		wantState(t, last, "running.bin", ArrivalReceiving)
		wantState(t, last, "lost.bin", ArrivalPaused)
		wantState(t, last, "over.bin", ArrivalPaused)
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if st := bob.files.Status(); st.Stored != 1 || !st.NeedsConfirmation {
			t.Errorf("status = %+v, want the running transfer ended and the question still there", st)
		}
	})
}

func wantState(t *testing.T, st BlobStatus, rel string, want ArrivalState) {
	t.Helper()
	for _, a := range st.Awaited {
		if a.Path == rel {
			if a.State != want {
				t.Errorf("%s is %q, want %q", rel, a.State, want)
			}
			return
		}
	}
	t.Errorf("%s is not listed as awaited: %+v", rel, st.Awaited)
}

// wantCounts checks how many awaited paths are in each state.
func wantCounts(t *testing.T, st BlobStatus, want map[ArrivalState]int) {
	t.Helper()
	got := map[ArrivalState]int{}
	for _, a := range st.Awaited {
		got[a.State]++
	}
	if !maps.Equal(got, want) {
		t.Errorf("awaited by state = %v, want %v", got, want)
	}
}
