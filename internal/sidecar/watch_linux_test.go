package sidecar

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// boundedSpec runs a helper that ends by itself after ms milliseconds, in tier
// tr, with an output folder bounded at 8 KiB.
func boundedSpec(t *testing.T, tr tier, ms string) Spec {
	t.Helper()
	s := spec("sleepms:" + ms)
	s.tier = tr
	s.WatchDir, s.MaxDirBytes = t.TempDir(), 8<<10
	s.WriteFiles = []string{"out"}
	return s
}

// openWatch watches dir and returns a count of the opens of dir itself since.
// Identical unread events are merged by the kernel, so the closes are watched
// too: they alternate with the opens.
func openWatch(t *testing.T, dir string) (count func() int) {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Fatalf("inotify: %v", err)
	}
	t.Cleanup(func() { _ = unix.Close(fd) })
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_OPEN|unix.IN_CLOSE_NOWRITE); err != nil {
		t.Fatalf("inotify watch %s: %v", dir, err)
	}
	return func() int {
		opens := 0
		buf := make([]byte, 64<<10)
		for {
			n, err := unix.Read(fd, buf)
			if errors.Is(err, unix.EAGAIN) {
				return opens
			}
			if err != nil {
				t.Fatalf("inotify read: %v", err)
			}
			// struct inotify_event: wd, mask, cookie, len, then len bytes of name.
			for b := buf[:n]; len(b) >= unix.SizeofInotifyEvent; {
				mask := binary.NativeEndian.Uint32(b[4:])
				name := int(binary.NativeEndian.Uint32(b[12:]))
				if mask&unix.IN_Q_OVERFLOW != 0 {
					t.Fatal("inotify queue overflow: the count is not complete")
				}
				if mask&unix.IN_OPEN != 0 && name == 0 {
					opens++
				}
				b = b[unix.SizeofInotifyEvent+name:]
			}
		}
	}
}

// SB2B-1 and SB2B-2: in mount mode (tier N) the host folder is never polled;
// without a mount (tier F, the control that the count sees a poll) it is.
func TestNoPollingInMountMode(t *testing.T) {
	for _, tr := range []tier{tierN, tierF} {
		t.Run(tr.String(), func(t *testing.T) {
			if !requireTier(t, tr) {
				return
			}
			s := boundedSpec(t, tr, "1000")
			opens := openWatch(t, s.WatchDir)
			out, err := Run(t.Context(), s)
			if err != nil || out.ExitCode != 1 {
				t.Fatalf("Run = %+v, %v; want the helper's own exit 1", out, err)
			}
			got := opens()
			if tr == tierN && got > 2 {
				t.Errorf("SB2B-1: host folder polled: %d opens in a run of 1 s, want at most 2", got)
			}
			if tr == tierF && got < 10 {
				t.Errorf("SB2B-2: host folder not polled: %d opens in a run of 1 s, want at least 10", got)
			}
		})
	}
}

// SB2B-2: without a mount, going over the folder's bound kills the run. The
// file is undeclared, so no per-file share holds it: only the poll can see it.
func TestPolledBoundKills(t *testing.T) {
	if !requireLaunch(t) {
		return
	}
	s := boundedSpec(t, tierF, "10000")
	s.afterReport = func() {
		if err := os.WriteFile(filepath.Join(s.WatchDir, "undeclared"), make([]byte, 8<<10+1), 0o600); err != nil {
			t.Errorf("write over the bound: %v", err)
		}
	}
	out, err := Run(t.Context(), s)
	// The signal is what counts: OutputLimit is also set from the size alone.
	if err != nil || out.Signal != int(syscall.SIGKILL) || !out.OutputLimit {
		t.Fatalf("SB2B-2: the polled bound did not kill: %+v, %v", out, err)
	}
}
