package app

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// BenchmarkFilesStatus measures the status the page asks for after each progress push (AR-1), at both ends of a
// reception: every file of the tree still awaited, and every file stored.
func BenchmarkFilesStatus(b *testing.B) {
	for _, n := range []int{1_000, 10_000} {
		for _, stored := range []bool{false, true} {
			b.Run(fmt.Sprintf("files=%d/stored=%t", n, stored), func(b *testing.B) {
				f, _ := benchFiles(b, n, stored)
				b.ReportAllocs()
				for b.Loop() {
					if st := f.Status(); st.Files != n {
						b.Fatalf("Status counts %d files, want %d", st.Files, n)
					}
				}
			})
		}
	}
}

// BenchmarkFilesSetTree measures a new tree once every copy is written: the work each change of G costs then.
func BenchmarkFilesSetTree(b *testing.B) {
	for _, n := range []int{1_000, 10_000} {
		b.Run(fmt.Sprintf("files=%d/written", n), func(b *testing.B) {
			f, tree := benchFiles(b, n, true)
			f.mu.Lock()
			for v, paths := range f.wanted {
				for _, p := range paths {
					f.marks[p] = pathMark{v: v, st: pathWritten}
				}
			}
			clear(f.awaited)
			f.mu.Unlock()
			b.ReportAllocs()
			for b.Loop() {
				if _, err := f.SetTree(tree); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// benchSeed is a seeded device, built once per process: putting 10 000 blobs costs far more than what is measured.
type benchSeed struct {
	files *Files
	tree  []project.TreeEntry
}

var (
	benchSeeds = map[string]benchSeed{}
	// benchSeedDir holds them all, and benchSeedClosers what to close before it goes.
	benchSeedDir     string
	benchSeedClosers []func() error
)

// RemoveBenchSeeds closes the seeded devices and removes their folders; TestMain calls it.
func RemoveBenchSeeds() {
	for _, closer := range slices.Backward(benchSeedClosers) {
		_ = closer()
	}
	if benchSeedDir != "" {
		_ = os.RemoveAll(benchSeedDir)
	}
}

// benchFiles returns a Files whose tree names n small blobs, held by its store when stored is set, and that tree.
// It is not run.
func benchFiles(b *testing.B, n int, stored bool) (*Files, []project.TreeEntry) {
	b.Helper()
	key := fmt.Sprintf("%d-%t", n, stored)
	if s, ok := benchSeeds[key]; ok {
		return s.files, s.tree
	}
	if benchSeedDir == "" {
		dir, err := os.MkdirTemp("", "inkwell-bench-")
		if err != nil {
			b.Fatal(err)
		}
		benchSeedDir = dir
	}
	// A folder of its own: a seeding that failed half way leaves the next one free.
	dir, err := os.MkdirTemp(benchSeedDir, key+"-")
	if err != nil {
		b.Fatal(err)
	}
	base, err := os.OpenRoot(dir)
	if err != nil {
		b.Fatal(err)
	}
	benchSeedClosers = append(benchSeedClosers, base.Close)
	proj, err := project.Create(base, "p", "automerge:root")
	if err != nil {
		b.Fatal(err)
	}
	benchSeedClosers = append(benchSeedClosers, proj.Close)
	f, err := NewFiles(proj, memnet.New(1, memnet.Faults{}).JoinBulk("a"), FilesOptions{
		Allowed: func(transport.PeerID) bool { return true },
	})
	if err != nil {
		b.Fatal(err)
	}
	benchSeedClosers = append(benchSeedClosers, f.Close)
	tree := make([]project.TreeEntry, n)
	data := make([]byte, 8)
	for i := range tree {
		binary.LittleEndian.PutUint64(data, uint64(i))
		var h blob.Hash
		if stored {
			if h, err = f.blobs.PutBytes(data); err != nil {
				b.Fatal(err)
			}
		} else {
			binary.LittleEndian.PutUint64(h[:], uint64(i)+1)
		}
		tree[i] = project.TreeEntry{
			Path: fmt.Sprintf("files/f%05d.bin", i), Type: project.NodeBlob, Hash: h, Size: int64(len(data)),
		}
	}
	if _, err := f.SetTree(tree); err != nil {
		b.Fatal(err)
	}
	benchSeeds[key] = benchSeed{f, tree}
	return f, tree
}
