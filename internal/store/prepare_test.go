package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"testing"
)

// TestPrepareLeavesNameUntouched: Prepare writes only the temporary it is given, synced and
// closed, and never publishes it; a failed check removes the temporary and is returned. The
// projection write of package project publishes it itself (spec §14 point 8).
func TestPrepareLeavesNameUntouched(t *testing.T) {
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if err := os.WriteFile(dir+"/name", []byte("hers"), 0o600); err != nil {
		t.Fatal(err)
	}
	var size int64
	o := WriteOptions{Perm: 0o600, Check: func(n int64) error { size = n; return nil }}
	if err := Prepare(r, "tmp", bytes.NewReader([]byte("new bytes")), o); err != nil {
		t.Fatalf("Prepare = %v", err)
	}
	if got, err := os.ReadFile(dir + "/tmp"); err != nil || string(got) != "new bytes" {
		t.Errorf("tmp = %q, %v; want the new bytes", got, err)
	}
	if size != int64(len("new bytes")) {
		t.Errorf("Check saw %d bytes, want %d", size, len("new bytes"))
	}
	if got, _ := os.ReadFile(dir + "/name"); string(got) != "hers" {
		t.Errorf("name = %q, want it untouched", got)
	}
	if err := Prepare(r, "tmp", bytes.NewReader(nil), WriteOptions{Perm: 0o600}); !errors.Is(err, fs.ErrExist) {
		t.Errorf("Prepare over an existing temporary = %v, want fs.ErrExist (O_EXCL)", err)
	}
	bad := errors.New("bad content")
	o.Check = func(int64) error { return bad }
	if err := Prepare(r, "tmp2", bytes.NewReader([]byte("x")), o); !errors.Is(err, bad) {
		t.Errorf("Prepare with a failing check = %v, want it", err)
	}
	if _, err := os.Lstat(dir + "/tmp2"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a failed check left the temporary: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Errorf("folder holds %d names, want name and tmp only", len(entries))
	}
}
