package project

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// meminfoKB reads one field of /proc/meminfo, in KiB; 0 where there is none.
func meminfoKB(field string) int64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(line, field+":"); ok {
			n, _ := strconv.ParseInt(strings.Fields(rest)[0], 10, 64)
			return n
		}
	}
	return 0
}

// TestMaxWatchedDirsMeasure is the measure behind [MaxWatchedDirs] (FM1a FD-12, gate step): what
// one more inotify subscription costs, in time, in the process's heap and in the kernel's
// unreclaimable memory, and how long the walk of a project takes. It runs only with FM1A_BENCH=1
// and logs its figures (go test -run TestMaxWatchedDirsMeasure -v).
func TestMaxWatchedDirsMeasure(t *testing.T) {
	if os.Getenv("FM1A_BENCH") != "1" {
		t.Skip("FM1A_BENCH=1 measures the inotify cost of MaxWatchedDirs")
	}
	for _, n := range []int{512, 2048, 8192} {
		root := t.TempDir()
		for i := range n {
			if err := os.MkdirAll(filepath.Join(root, fmt.Sprintf("d%02d", i%64), fmt.Sprintf("s%d", i)), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		w, err := fsnotify.NewWatcher()
		if err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		kBefore := meminfoKB("SUnreclaim")
		start := time.Now()
		added := 0
		err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			if err := w.Add(path); err != nil {
				return err
			}
			added++
			return nil
		})
		took := time.Since(start)
		if err != nil {
			t.Fatalf("after %d watches: %v", added, err)
		}
		runtime.ReadMemStats(&after)
		heap := int64(after.HeapAlloc) - int64(before.HeapAlloc) // #nosec G115 -- a heap of a test.
		kernel := meminfoKB("SUnreclaim") - kBefore
		t.Logf("%5d folders: %d watches in %v (%v each); Go heap %+d KiB (%d B each); kernel SUnreclaim %+d KiB (%d B each)",
			n, added, took, took/time.Duration(added), heap/1024, heap/int64(added), kernel, kernel*1024/int64(added))
		_ = w.Close()
	}
}
